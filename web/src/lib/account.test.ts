// The account state of a browser: where a sign-in leads, which pages wait for it, what the labels
// and counters read, and what each step asks the server and makes of its answer.
import { describe, expect, it, vi } from 'vitest';
import {
  Accounts,
  daysLeft,
  gated,
  InviteCancelled,
  InviteUnavailable,
  LastDevice,
  loginLabel,
  phaseOf,
  providerName,
  removable,
  secondsLeft,
  seenAgo,
  shortLabel,
  type AccountDevice,
  type AccountServer,
  type SentInvite,
  type SignIn,
} from './account';

const account = {
  name: 'Lin',
  logins: [{ provider: 'google' as const, handle: 'lin@example.com' }],
};
const dev = (id: string, self = false): AccountDevice => ({
  id,
  kind: 'browser',
  name: id,
  online: true,
  seen: 0,
  fingerprint: 'AAAA BBBB CCCC',
  self,
});
const two = [dev('this', true), dev('phone')];
const pending = { code: 47, deadline: 1000 };

function server(found: Partial<SignIn> = {}) {
  return {
    signIn: vi.fn(async () => ({ kind: 'in', account, devices: two, ...found }) as SignIn),
    bind: vi.fn(async () => two),
    resend: vi.fn(async () => ({ code: 48, deadline: 2000 })),
    answer: vi.fn(async (_: string, code?: number) => code === 47),
    remove: vi.fn(async (id: string) => two.filter((each) => each.id !== id)),
    signOut: vi.fn(async () => {}),
    restart: vi.fn(async () => [dev('this', true)]),
    link: vi.fn(async () => ({ ...account, logins: [...account.logins] })),
    find: vi.fn(async (query: string) =>
      query === 'kai'
        ? { name: 'Kai', login: { provider: 'github' as const, handle: '@kai' } }
        : undefined,
    ),
    invite: vi.fn(async (g: string, person): Promise<SentInvite> => ({
      id: 'i2',
      g,
      person,
      expires: 9,
    })),
    withdraw: vi.fn(async () => {}),
    accept: vi.fn(async () => 'g1'),
    ignore: vi.fn(async () => {}),
    admitted: vi.fn(async () => ({ account, devices: two })),
  } satisfies AccountServer;
}

/** Accounts over a fake server, started with `start`. */
function made(api: AccountServer = server(), start = {}) {
  const state = new Accounts();
  const heard = state.provide(api, start, { u1: { avatar: 'a.svg', login: account.logins[0] } });
  return { state, heard, api };
}

describe('the pure rules', () => {
  it('leads each kind of sign-in to its screen', () => {
    expect(
      ['new', 'in', 'bind', 'conflict', 'pending'].map((kind) => phaseOf(kind as never)),
    ).toEqual(['welcome', 'in', 'bind', 'conflict', 'waiting']);
  });

  it('holds back every page but onboarding and an invitation until the browser is in', () => {
    expect(gated(true, 'login', 'groups')).toBe(true);
    expect(gated(true, 'waiting', 'settings')).toBe(true);
    expect(gated(true, 'login', 'onboarding')).toBe(false);
    expect(gated(true, 'login', 'join')).toBe(false);
    expect(gated(true, 'in', 'groups')).toBe(false);
    expect(gated(false, 'login', 'groups')).toBe(false);
  });

  it('never lets the last device go', () => {
    expect(removable(two)).toBe(true);
    expect(removable([dev('this', true)])).toBe(false);
  });

  it('counts whole days and seconds left', () => {
    const day = 86_400_000;
    expect(daysLeft(7 * day, 0)).toBe(7);
    expect(daysLeft(6 * day - 1, 0)).toBe(6);
    expect(secondsLeft(20_000, 0)).toBe(20);
    expect(secondsLeft(1500, 1000)).toBe(1);
    expect(secondsLeft(0, 5000)).toBe(0);
  });

  it('says how long ago a device was seen', () => {
    const now = 10 * 86_400_000;
    expect(seenAgo(now - 3 * 86_400_000, now, 'en')).toBe('3 days ago');
    expect(seenAgo(now - 2 * 3_600_000, now, 'en')).toBe('2 hours ago');
    expect(seenAgo(now - 5 * 60_000, now, 'en')).toBe('5 minutes ago');
    expect(seenAgo(now - 2 * 3_600_000, now, 'zh-CN')).toBe('2小时前');
  });

  it('labels a login', () => {
    expect(loginLabel({ provider: 'google', handle: 'lin@example.com' })).toBe(
      'Google · lin@example.com',
    );
    expect(loginLabel({ provider: 'github', handle: '@lin' })).toBe('GitHub @lin');
    expect(shortLabel({ provider: 'google', handle: 'lin@example.com' })).toBe('Google');
    expect(shortLabel({ provider: 'github', handle: '@kai-dev' })).toBe('GitHub @kai-dev');
  });
});

describe('a browser and its account', () => {
  it('is off, and at the login, until a server with accounts is provided', () => {
    const state = new Accounts();
    expect(state.on).toBe(false);
    expect(state.state.phase).toBe('login');
    const { state: provided } = made();
    expect(provided.on).toBe(true);
    expect(provided.known('u1')?.avatar).toBe('a.svg');
    expect(provided.known('u2')).toBeUndefined();
  });

  it('signs in through the consent to what the server knows', async () => {
    const { state, api } = made(server({ kind: 'pending', pending }));
    state.choose('github');
    expect(state.state).toMatchObject({ phase: 'consent', provider: 'github' });
    await state.agree(true);
    expect(api.signIn).toHaveBeenCalledWith('github', true);
    expect(state.state).toMatchObject({
      phase: 'waiting',
      account,
      devices: two,
      bound: [],
      pending,
    });
  });

  it('keeps the devices of a conflict apart, and binds again when asked', async () => {
    const { state, api } = made(server({ kind: 'conflict', bound: [dev('old')] }));
    state.choose('google');
    await state.agree(true);
    expect(state.state.phase).toBe('conflict');
    expect(state.state.bound.map((each) => each.id)).toEqual(['old']);
    state.go('rebind');
    await state.bind(true);
    expect(api.bind).toHaveBeenCalledWith(true);
    expect(state.state).toMatchObject({ phase: 'in', devices: two, bound: [] });
  });

  it('ends a wait as the other device settles it, or by its deadline', () => {
    const { state, heard } = made(server(), { phase: 'waiting' });
    heard.settled('denied');
    expect(state.state.phase).toBe('denied');
    heard.settled('confirmed');
    expect(state.state.phase).toBe('denied');
    state.timeout();
    expect(state.state.phase).toBe('denied');
    const other = made(server(), { phase: 'waiting' }).state;
    other.timeout();
    expect(other.state.phase).toBe('timeout');
  });

  it('asks again with a new number', async () => {
    const { state } = made(server(), { phase: 'timeout', pending });
    await state.resend();
    expect(state.state).toMatchObject({ phase: 'waiting', pending: { code: 48, deadline: 2000 } });
  });

  it('goes back from recovery to where it came from, and starts again with this browser', async () => {
    const { state } = made(server(), { phase: 'denied' });
    state.go('recovery');
    state.go('restart');
    state.go('recovery');
    expect(state.state.back).toBe('denied');
    await state.restart();
    expect(state.state.phase).toBe('welcome');
    expect(state.state.devices.map((each) => each.id)).toEqual(['this']);
  });

  it('answers a login on another device by the number picked', async () => {
    const { state, heard, api } = made(server(), { phase: 'in' });
    const request = {
      id: 'r1',
      device: 'iPad',
      browser: 'Safari',
      place: 'x',
      at: 0,
      fingerprint: 'f',
      choices: [47, 12, 85],
    };
    heard.request(request);
    await state.answer(47);
    expect(api.answer).toHaveBeenCalledWith('r1', 47);
    expect(state.state.answered).toBe('added');
    heard.request(request);
    expect(state.state.answered).toBeUndefined();
    await state.answer(undefined);
    expect(state.state.answered).toBe('refused');
    state.dismiss();
    expect(state.state.request).toBeUndefined();
  });

  it('follows the device list the server sends', () => {
    const { state, heard } = made(server(), { phase: 'in' });
    heard.devices(two);
    expect(state.state.devices).toEqual(two);
  });

  it('removes another device, and is logged out when it removes itself', async () => {
    const { state } = made(server(), { phase: 'in', account, devices: two });
    await state.remove('phone');
    expect(state.state.devices.map((each) => each.id)).toEqual(['this']);
    expect(state.state.phase).toBe('in');
    const other = made(server(), { phase: 'in', account, devices: two }).state;
    await other.remove('this');
    expect(other.state).toEqual({ phase: 'login', devices: [], bound: [], sent: [], received: [] });
  });

  it('logs out, with or without removing this device', async () => {
    const { state, api } = made(server(), { phase: 'in', account, devices: two });
    await state.signOut(true);
    expect(api.signOut).toHaveBeenCalledWith(true);
    expect(state.state).toEqual({ phase: 'login', devices: [], bound: [], sent: [], received: [] });
  });

  it('adds a login to the account', async () => {
    const { state, api } = made(server(), { phase: 'in', account });
    await state.link('github');
    expect(api.link).toHaveBeenCalledWith('github');
    expect(state.state.account).toEqual(account);
  });

  it('consumes a one-time link failure from Settings', () => {
    const { state } = made(server(), { phase: 'in', account, devices: two });
    expect(state.takeLinkFailed()).toBe(false);
    expect(state.state.linkFailed).toBeUndefined();

    const failed = made(server(), { phase: 'in', account, devices: two, linkFailed: true }).state;
    expect(failed.state.linkFailed).toBe(true);
    expect(failed.takeLinkFailed()).toBe(true);
    expect(failed.state.linkFailed).toBe(false);
    expect(failed.takeLinkFailed()).toBe(false);
  });

  it('finds, invites and withdraws by account', async () => {
    const mock = server();
    const { state } = made(mock, { phase: 'in' });
    expect(await state.find('  kai ')).toMatchObject({ name: 'Kai' });
    expect(mock.find).toHaveBeenCalledWith('kai');
    expect(await state.find('nobody')).toBeUndefined();
    const kai = (await state.find('kai'))!;
    const otherGroup = { id: 'og', g: 'g2', person: kai, expires: 9 };
    const otherProvider = {
      id: 'op',
      g: 'g1',
      person: { name: 'Kai', login: { provider: 'google' as const, handle: '@kai' } },
      expires: 9,
    };
    const otherHandle = {
      id: 'oh',
      g: 'g1',
      person: { name: 'Other', login: { provider: 'github' as const, handle: '@other' } },
      expires: 9,
    };
    state.provide(mock, { phase: 'in', sent: [otherGroup, otherProvider, otherHandle] });
    await state.invite('g1', kai);
    expect(state.state.sent).toEqual([
      otherGroup,
      otherProvider,
      otherHandle,
      { id: 'i2', g: 'g1', person: kai, expires: 9 },
    ]);
    // Re-inviting the same person in the same group replaces only that entry.
    mock.invite.mockResolvedValueOnce({ id: 'i3', g: 'g1', person: kai, expires: 12 });
    await state.invite('g1', kai);
    expect(state.state.sent).toEqual([
      otherGroup,
      otherProvider,
      otherHandle,
      { id: 'i3', g: 'g1', person: kai, expires: 12 },
    ]);
    await state.withdraw('i3');
    expect(mock.withdraw).toHaveBeenCalledWith('i3');
    expect(state.state.sent).toEqual([otherGroup, otherProvider, otherHandle]);
    // Re-inviting by Google matches an existing list entry (which has an empty handle) by user id.
    const googleListed = {
      id: 'g-old',
      g: 'g1',
      user: 'user-kai',
      person: { name: 'Kai', login: { provider: 'google' as const, handle: '' } },
      expires: 9,
    };
    const otherUser = {
      id: 'g-other',
      g: 'g1',
      user: 'user-other',
      person: { name: 'Other', login: { provider: 'google' as const, handle: '' } },
      expires: 9,
    };
    const googleKai = {
      name: 'Kai',
      login: { provider: 'google' as const, handle: 'kai@example.com' },
    };
    state.provide(mock, { phase: 'in', sent: [googleListed, otherUser] });
    mock.invite.mockResolvedValueOnce({
      id: 'g-new',
      g: 'g1',
      user: 'user-kai',
      person: googleKai,
      expires: 20,
    });
    await state.invite('g1', googleKai);
    expect(state.state.sent).toEqual([
      otherUser,
      { id: 'g-new', g: 'g1', user: 'user-kai', person: googleKai, expires: 20 },
    ]);
    expect(new InviteUnavailable().message).toBe('invitation unavailable');
    expect(new InviteCancelled().message).toBe('invitation cancelled');
    const refreshDevices = vi.fn();
    state.provide({ ...mock, refreshDevices }, { phase: 'in' });
    const fakeLog = { user: 'u1' } as never;
    state.refreshDevices(fakeLog);
    expect(refreshDevices).toHaveBeenCalledExactlyOnceWith(fakeLog);
    state.provide({ ...mock, refreshDevices: undefined }, { phase: 'in' });
    expect(() => state.refreshDevices(fakeLog)).not.toThrow();
    state.clear();
    expect(() => state.refreshDevices(fakeLog)).not.toThrow();
  });

  it('accepts or ignores an invitation, which then leaves the list', async () => {
    const received = [
      { id: 'a', from: 'W', group: 'Site', expires: 9 },
      { id: 'b', from: 'X', group: 'Blog', expires: 9 },
    ];
    const { state, api } = made(server(), { phase: 'in', received });
    const ctrl = new AbortController();
    expect(await state.accept('a', 'Lin', ctrl.signal)).toBe('g1');
    expect(api.accept).toHaveBeenCalledWith('a', 'Lin', ctrl.signal);
    await state.ignore('b');
    expect(api.ignore).toHaveBeenCalledWith('b');
    expect(state.state.received).toEqual([]);
  });

  it('replaces sent invitations for a group via list, receives invitations, and syncs rows when signed in', async () => {
    const kai = { name: 'Kai', login: { provider: 'github' as const, handle: '@kai' } };
    const other = { id: 'old-g2', g: 'g2', person: kai, expires: 9 };
    const fresh = { id: 'new-g1', g: 'g1', person: kai, expires: 10 };
    const list = vi.fn(async () => [fresh]);
    const sync = vi.fn();
    const known = vi.fn((id: string) =>
      id === 'u1' ? { avatar: 'data:image/png;base64,a', login: kai.login } : undefined,
    );
    const { state, heard } = made(
      { ...server(), list, sync, known },
      { phase: 'in', account, sent: [{ id: 'stale', g: 'g1', person: kai, expires: 1 }, other] },
    );
    await state.list('g1');
    expect(list).toHaveBeenCalledWith('g1');
    expect(state.state.sent).toEqual([other, fresh]);

    heard.received!({ id: 'r1', g: 'g3', from: 'Lin', group: 'Docs', expires: 99 });
    expect(state.state.received).toEqual([
      { id: 'r1', g: 'g3', from: 'Lin', group: 'Docs', expires: 99 },
    ]);

    expect(state.known('u1')).toEqual({ avatar: 'data:image/png;base64,a', login: kai.login });
    expect(state.known('nobody')).toBeUndefined();

    const homes = [{ id: 'h1' }];
    state.sync(homes);
    expect(sync).toHaveBeenCalledExactlyOnceWith(homes);

    // Not signed in (even with account set): sync does nothing.
    const out = made({ ...server(), sync }, { phase: 'waiting', account }).state;
    out.sync(homes);
    expect(sync).toHaveBeenCalledOnce();

    // Server without list or sync: both are no-ops.
    const plain = made(server(), { phase: 'in', account }).state;
    await plain.list('g1');
    plain.sync(homes);
    expect(plain.state.sent).toEqual([]);
  });
});

describe('the last device', () => {
  it('is never removed, by removal or by logging out with it, even past the button', async () => {
    const { state, api } = made(server(), { phase: 'in', account, devices: [dev('this', true)] });
    await expect(state.remove('this')).rejects.toBeInstanceOf(LastDevice);
    await expect(state.signOut(true)).rejects.toBeInstanceOf(LastDevice);
    expect(api.remove).not.toHaveBeenCalled();
    expect(api.signOut).not.toHaveBeenCalled();
    expect(state.state.phase).toBe('in');
    await state.signOut(false);
    expect(api.signOut).toHaveBeenCalledWith(false);
  });

  it('may go once another device is there', async () => {
    const { state, api } = made(server(), { phase: 'in', account, devices: two });
    await state.remove('phone');
    expect(api.remove).toHaveBeenCalledWith('phone');
  });
});

describe('a browser added by a computer of the account', () => {
  it('is in without a number, with the account as it now stands', async () => {
    const { state, api } = made(server(), { phase: 'login' });
    await state.admitted();
    expect(api.admitted).toHaveBeenCalled();
    expect(state.state).toMatchObject({ phase: 'in', account, devices: two });
  });
});

describe('what the screens read', () => {
  it('names the providers', () => {
    expect(providerName).toStrictEqual({ google: 'Google', github: 'GitHub' });
  });

  it('says why the last device stays', () => {
    expect(new LastDevice().message).toBe('the last device of an account cannot be removed');
  });

  it('says a day ago as yesterday, and counts from exactly one day and one hour', () => {
    const now = 10 * 24 * 3_600_000;
    expect(seenAgo(now - 24 * 3_600_000, now, 'en')).toBe('yesterday');
    expect(seenAgo(now - 24 * 3_600_000 + 1, now, 'en')).toBe('23 hours ago');
    expect(seenAgo(now - 3_600_000, now, 'en')).toBe('1 hour ago');
    expect(seenAgo(now - 3_600_000 + 1, now, 'en')).toBe('59 minutes ago');
    expect(seenAgo(now, now, 'en')).toBe('this minute');
    expect(seenAgo(now - 24 * 3_600_000, now, 'zh-CN')).toBe('昨天');
  });

  it('offers the providers the server has, or all of them', () => {
    expect(new Accounts().providers).toStrictEqual(['google', 'github']);
    const { state } = made(Object.assign(server(), { providers: ['github' as const] }));
    expect(state.providers).toStrictEqual(['github']);
  });

  it('leaves for the provider when the server has its own page, else asks the consent', () => {
    const authorize = vi.fn();
    const { state } = made(Object.assign(server(), { authorize }));
    state.choose('github');
    expect(authorize).toHaveBeenCalledExactlyOnceWith('github');
    expect(state.state.phase).toBe('login');
    const consent = made();
    consent.state.choose('google');
    expect(consent.state.state).toMatchObject({ phase: 'consent', provider: 'google' });
  });

  it('removes a device the list no longer holds without logging out', async () => {
    const { state, api } = made(server(), { phase: 'in', devices: two });
    await state.remove('gone');
    expect(api.remove).toHaveBeenCalledWith('gone');
    expect(state.state.phase).toBe('in');
    expect(state.state.devices.map((each) => each.id)).toEqual(['this', 'phone']);
  });

  it('drops the devices of a conflict once admitted', async () => {
    const { state } = made(server(), { phase: 'waiting', bound: two });
    await state.admitted();
    expect(state.state.bound).toStrictEqual([]);
  });

  it('keeps the other invitations when one goes', async () => {
    const person = { name: 'Kai', login: { provider: 'github' as const, handle: '@kai' } };
    const sent = [
      { id: 'i1', g: 'g', person, expires: 9 },
      { id: 'i2', g: 'g', person, expires: 9 },
    ];
    const received = [
      { id: 'r1', from: 'Kai', group: 'G', expires: 9 },
      { id: 'r2', from: 'Ana', group: 'H', expires: 9 },
    ];
    const { state } = made(server(), { phase: 'in', sent, received });
    await state.withdraw('i1');
    expect(state.state.sent.map((each) => each.id)).toStrictEqual(['i2']);
    await state.ignore('r2');
    expect(state.state.received.map((each) => each.id)).toStrictEqual(['r1']);
  });

  it('applies a pushed state patch and clears back to self-hosted', () => {
    const { state, heard } = made(server(), { phase: 'conflict', forked: true });
    heard.state?.({ phase: 'in', forked: false, devices: two });
    expect(state.state).toMatchObject({ phase: 'in', forked: false, devices: two });
    state.clear();
    expect(state.on).toBe(false);
    expect(state.state.phase).toBe('login');
  });
});
