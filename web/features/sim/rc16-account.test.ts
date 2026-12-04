// The account world of the demo: who the browser starts as, what a sign-in finds, a new device
// confirmed, refused or left to time out, the iPad asking this browser, removal as revocation,
// colleagues found by their login, invitations, and a server without accounts.
import { IDBFactory } from 'fake-indexeddb';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { accounts } from '../../src/lib/account';
import { ids } from './ids';
import {
  AccountSim,
  accountSim,
  avatarOf,
  installAccounts,
  ownDevices,
  shuffled,
  start,
} from './rc16-account';
import type { World } from './world';

const world = {
  mode: 'full',
  me: 'me-user',
  home: (g: string) => g === ids.site,
} as unknown as World;

/** The sim on a fresh store, started as `identity` and provided to the page's account state. */
function sim(
  identity?: Parameters<typeof start>[0],
  outcome?: Parameters<typeof start>[1],
  conflict = false,
) {
  localStorage.clear();
  const made = new AccountSim(world, localStorage, true);
  if (identity) made.become(identity);
  if (outcome) made.setOutcome(outcome);
  made.setConflict(conflict);
  made.provide();
  return made;
}

const names = () => accounts.state.devices.map((each) => each.name);

/** What `promise` resolves to, letting the sim's answers (300 ms) and IndexedDB come. */
async function settled<T>(promise: Promise<T>): Promise<T> {
  let done = false;
  void promise.then(() => (done = true));
  while (!done) {
    await new Promise((resolve) => setImmediate(resolve));
    await vi.advanceTimersByTimeAsync(300);
  }
  return promise;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
  vi.stubGlobal('indexedDB', new IDBFactory());
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('the account world', () => {
  it('holds the person, three computers and two browsers, with drawn avatars', () => {
    const devices = ownDevices(true);
    expect(devices.map((each) => [each.name, each.os, each.online, each.self])).toEqual([
      ['工作站', 'macOS', true, false],
      ['家里台式机', 'Windows', false, false],
      ['Linux 服务器', 'Linux', true, false],
      ['Mac · Chrome', undefined, true, true],
      ['iPhone · Safari', undefined, false, false],
    ]);
    expect(devices[0].fingerprint).toBe('7C1E 90A4 3B5D');
    expect(avatarOf('Mina')).toMatch(/^data:image\/svg\+xml,/);
    expect(avatarOf('Mina')).toBe(avatarOf('Mina'));
    expect(avatarOf('Kai')).not.toBe(avatarOf('Mina'));
  });

  it('starts each identity as it would find the server', () => {
    expect(start('signedin')).toMatchObject({ exists: true, in: true });
    expect(start('signedout')).toMatchObject({ exists: true, in: false });
    expect(start('new')).toMatchObject({ exists: false, in: false, devices: [] });
    const { sent, received } = start('signedin');
    expect(sent.map((each) => [each.person.name, each.person.login.handle])).toEqual([
      ['Kai', '@kai-dev'],
    ]);
    expect(received.map((each) => [each.from, each.group])).toEqual([['王总', '官网改版']]);
  });

  it('keeps what it became across a reload, unless reset', () => {
    sim('signedout');
    expect(new AccountSim(world, localStorage, false).saved.identity).toBe('signedout');
    expect(new AccountSim(world, localStorage, true).saved.identity).toBe('signedin');
  });

  it('gives the people of the groups with an account their avatar and login', () => {
    sim('signedin');
    expect(accounts.known(ids.mina)?.login).toEqual({
      provider: 'google',
      handle: 'mina@example.com',
    });
    expect(accounts.known(world.me)?.login.handle).toBe('linzhou@example.com');
    expect(accounts.known(ids.leo)).toBeUndefined();
  });
});

describe('logging in', () => {
  it('lets a signed-in browser straight in', () => {
    sim('signedin');
    expect(accounts.state.phase).toBe('in');
    expect(accounts.state.account?.name).toBe('林舟');
  });

  it('makes a new account for a new person', async () => {
    sim('new');
    accounts.choose('google');
    await settled(accounts.agree(false));
    expect(accounts.state.phase).toBe('welcome');
  });

  it('offers to bind a new account to the devices of a paired browser, or tells of a conflict', async () => {
    sim('new');
    accounts.choose('google');
    await settled(accounts.agree(true));
    expect(accounts.state.phase).toBe('bind');
    expect(names()).toHaveLength(5);
    sim('new', undefined, true);
    accounts.choose('github');
    await settled(accounts.agree(true));
    expect(accounts.state.phase).toBe('conflict');
    expect(accounts.state.bound.map((each) => each.name)).toEqual(['旧笔记本']);
    expect(accounts.state.account?.logins.map((each) => each.handle)).toEqual([
      'linzhou@example.com',
      '@linzhou-dev',
    ]);
  });

  async function waiting(outcome: Parameters<typeof start>[1]) {
    sim('signedout', outcome);
    accounts.choose('google');
    await settled(accounts.agree(false));
    expect(accounts.state.phase).toBe('waiting');
    expect(accounts.state.pending?.code).toBe(47);
  }

  it('adds a new device once another device confirms it', async () => {
    await waiting('confirmed');
    await vi.advanceTimersByTimeAsync(6000);
    expect(accounts.state.phase).toBe('confirmed');
    expect(accounts.state.devices.filter((each) => each.self)).toHaveLength(1);
  });

  it('waits only for the answer to the newest number when it is sent again', async () => {
    await waiting('confirmed');
    await vi.advanceTimersByTimeAsync(3000);
    await settled(accounts.resend());
    await vi.advanceTimersByTimeAsync(3000);
    expect(accounts.state.phase).toBe('waiting');
    await vi.advanceTimersByTimeAsync(3000);
    expect(accounts.state.phase).toBe('confirmed');
    await vi.advanceTimersByTimeAsync(6000);
    expect(accounts.state.devices.filter((each) => each.id === 'this')).toHaveLength(1);
  });

  it('lets in a browser a computer of the account added by its own key (recovery)', async () => {
    const made = sim('signedout');
    await settled(accounts.admitted());
    expect(accounts.state.phase).toBe('in');
    expect(accounts.state.devices.filter((each) => each.self)).toHaveLength(1);
    expect(made.saved.in).toBe(true);
  });

  it('refuses a new device another device turned down', async () => {
    await waiting('denied');
    await vi.advanceTimersByTimeAsync(6000);
    expect(accounts.state.phase).toBe('denied');
    expect(accounts.state.devices.some((each) => each.self)).toBe(false);
  });

  it('lets a wait run out after 20 seconds when the panel asks for it', async () => {
    await waiting('timeout');
    expect(accounts.state.pending!.deadline - Date.now()).toBe(19_700);
    await vi.advanceTimersByTimeAsync(6000);
    expect(accounts.state.phase).toBe('waiting');
  });
});

describe('a signed-in browser', () => {
  it('is asked about the iPad, and adds it only for the number 47', async () => {
    const made = sim('signedin');
    made.someoneLogsIn();
    expect(accounts.state.request).toMatchObject({
      device: 'iPad',
      browser: 'Safari',
      place: 'Asia/Bangkok',
    });
    expect([...accounts.state.request!.choices].sort()).toEqual([12, 47, 85]);
    await settled(accounts.answer(12));
    expect(accounts.state.answered).toBe('refused');
    expect(names()).not.toContain('iPad · Safari');
    made.someoneLogsIn();
    await settled(accounts.answer(47));
    expect(accounts.state.answered).toBe('added');
    made.someoneLogsIn();
    await settled(accounts.answer(47));
    expect(names().filter((each) => each === 'iPad · Safari')).toHaveLength(1);
  });

  it('removes a device for good, and logs out when it removes itself', async () => {
    const made = sim('signedin');
    await settled(accounts.remove('iphone'));
    expect(names()).not.toContain('iPhone · Safari');
    expect(made.saved.devices.map((each) => each.id)).not.toContain('iphone');
    await settled(accounts.remove('mac'));
    expect(accounts.state.phase).toBe('login');
    expect(made.saved.in).toBe(false);
  });

  it('logs out, keeping or removing this device', async () => {
    let made = sim('signedin');
    await accounts.signOut(false);
    expect(made.saved).toMatchObject({ in: false });
    expect(made.saved.devices.some((each) => each.self)).toBe(true);
    made = sim('signedin');
    await settled(accounts.signOut(true));
    expect(made.saved.devices.some((each) => each.self)).toBe(false);
  });

  it('finds colleagues by their login, invites and withdraws', async () => {
    const made = sim('signedin');
    const find = (query: string) => settled(accounts.find(query));
    expect((await find('Mina@example.com'))?.name).toBe('Mina');
    expect((await find('kai-dev'))?.name).toBe('Kai');
    expect((await find('@kai-dev'))?.login).toEqual({ provider: 'github', handle: '@kai-dev' });
    expect(await find('nobody@example.com')).toBeUndefined();
    const mina = (await find('mina@example.com'))!;
    await settled(accounts.invite(ids.site, mina));
    expect(made.saved.sent.map((each) => each.person.name)).toEqual(['Kai', 'Mina']);
    await settled(accounts.withdraw('inv-kai'));
    expect(accounts.state.sent.map((each) => each.person.name)).toEqual(['Mina']);
  });

  it('joins the website group by accepting the invitation', async () => {
    const made = sim('signedin');
    expect(await settled(accounts.accept('inv-wang', '林舟'))).toBe(ids.site);
    expect(made.saved.received).toEqual([]);
  });

  it('starts over with this browser alone', async () => {
    sim('signedout');
    await settled(accounts.restart());
    expect(accounts.state.phase).toBe('welcome');
    expect(accounts.state.devices.map((each) => each.id)).toEqual(['this']);
  });
});

describe('installing', () => {
  it('provides no accounts on a server without them, and keeps that in the address', () => {
    history.replaceState(null, '', '/?demo#/groups');
    installAccounts(world, new URLSearchParams('demo&noaccounts'));
    expect(accountSim()).toBeUndefined();
    expect(`${location.search}${location.hash}`).toBe('?demo&noaccounts#/groups');
  });

  it('provides the account server otherwise', () => {
    installAccounts(world, new URLSearchParams('demo&reset'));
    expect(accountSim()?.saved.identity).toBe('signedin');
    expect(accounts.on).toBe(true);
  });
});

describe('the three numbers', () => {
  it('come in a new order each time, the same three', () => {
    const steps = [0.1, 0.9];
    let at = 0;
    const random = () => steps[at++ % steps.length];
    expect(shuffled([47, 12, 85], random)).toEqual([85, 12, 47]);
    expect(shuffled([47, 12, 85], () => 0.99)).toEqual([47, 12, 85]);
    expect(shuffled([47, 12, 85], () => 0)).toEqual([12, 85, 47]);
  });
});

describe('the last device', () => {
  it('is never removed by the server either', async () => {
    const made = sim('signedin');
    made.saved.devices = made.saved.devices.filter((each) => each.self);
    await expect(made.remove('mac')).rejects.toThrow('last device');
    await expect(made.signOut(true)).rejects.toThrow('last device');
    expect(made.saved.devices.map((each) => each.id)).toEqual(['mac']);
  });
});
