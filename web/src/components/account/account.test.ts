// The account screens over a fake server: the login and what follows it on onboarding, the new
// device's wait and how it ends, recovery, the question on a device already in, settings,
// logging out, inviting by account and a received invitation; and none of it without accounts.
import { IDBFactory } from 'fake-indexeddb';
import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, closePage, fill, one, read, show, text, texts } from '../../../features/page';
import {
  accounts,
  Accounts,
  InviteCancelled,
  InviteRefused,
  InviteUnavailable,
  type AccountDevice,
  type AccountServer,
  type State,
} from '../../lib/account';
import { JoinError } from '../../lib/join';
import { prefs } from '../../lib/prefs.svelte';
import nodesMounts from '../nodes/mounts';
import stopMounts from '../stop/mounts';
import Avatar from '../Avatar.svelte';
import AccountFlow from './AccountFlow.svelte';
import Admit from './Admit.svelte';
import AccountMenu from './AccountMenu.svelte';
import AccountSettings from './AccountSettings.svelte';
import AccountTag from './AccountTag.svelte';
import Gate from './Gate.svelte';
import mounts from './mounts';
import Received from './Received.svelte';
import DeviceSettings from './DeviceSettings.svelte';
import InviteByAccount from './InviteByAccount.svelte';
import LoginRequest from './LoginRequest.svelte';
import LogoutDialog from './LogoutDialog.svelte';
import ReceivedCard from './ReceivedCard.svelte';

const account = {
  name: 'Lin',
  avatar: 'lin.svg',
  logins: [{ provider: 'google' as const, handle: 'lin@example.com' }],
};
const dev = (id: string, kind: AccountDevice['kind'], more: Partial<AccountDevice> = {}) => ({
  id,
  kind,
  name: id,
  online: true,
  seen: 0,
  fingerprint: 'AAAA BBBB CCCC',
  self: false,
  ...more,
});
const devices = [
  dev('Desk', 'node', { os: 'macOS' }),
  dev('Home', 'node', { os: 'Windows', online: false, seen: Date.now() - 3 * 86_400_000 }),
  dev('Mac', 'browser', { self: true }),
  dev('Phone', 'browser', { online: false, seen: Date.now() - 2 * 3_600_000 }),
];
const kai = { name: 'Kai', login: { provider: 'github' as const, handle: '@kai-dev' } };

function server() {
  return {
    signIn: vi.fn(async () => ({
      kind: 'pending' as const,
      account,
      devices,
      pending: { code: 47, deadline: Date.now() + 600_000 },
    })),
    bind: vi.fn(async () => devices),
    resend: vi.fn(async () => ({ code: 47, deadline: Date.now() + 600_000 })),
    answer: vi.fn(async (_: string, code?: number) => code === 47),
    remove: vi.fn(async (id: string) => devices.filter((each) => each.id !== id)),
    signOut: vi.fn(async () => {}),
    restart: vi.fn(async () => [dev('Mac', 'browser', { self: true })]),
    link: vi.fn(async () => ({
      ...account,
      logins: [...account.logins, { provider: 'github' as const, handle: '@lin' }],
    })),
    find: vi.fn(async (query: string) => (query === '@kai-dev' ? kai : undefined)),
    invite: vi.fn(async (g: string, person: typeof kai) => ({
      id: 'i1',
      g,
      person,
      expires: Date.now() + 7 * 86_400_000,
    })),
    withdraw: vi.fn(async () => {}),
    accept: vi.fn(async (_id: string, _name: string, _signal?: AbortSignal) => 'g1'),
    ignore: vi.fn(async () => {}),
    admitted: vi.fn(async () => ({ account, devices })),
  } satisfies AccountServer;
}

let api: ReturnType<typeof server>;
let heard: ReturnType<Accounts['provide']>;

/** Provides the page's accounts from the fake server, starting at `start`. */
function provide(start: Partial<State>) {
  api = server();
  heard = accounts.provide(api, start, {
    mina: { avatar: 'mina.svg', login: { provider: 'google', handle: 'mina@example.com' } },
    kai: { avatar: 'kai.svg', login: kai.login },
  });
}

const button = (label: string) =>
  all<HTMLButtonElement>('button').find((each) => read(each) === label)!;
/** A choice of the logout dialog, by its name (it also says what it means). */
const logout = (name: string) =>
  all<HTMLButtonElement>('.account-logout button').find(
    (each) => read(each.querySelector('b')!) === name,
  )!;
const settle = async () => {
  await tick();
  await Promise.resolve();
  await tick();
  flushSync();
};

beforeEach(() => {
  prefs.lang = 'en';
  vi.stubGlobal('indexedDB', new IDBFactory());
  location.hash = '#/onboarding';
});
afterEach(closePage);

describe('onboarding with an account', () => {
  it('opens on the login, with no way on without one, and tells how to host it', () => {
    provide({ phase: 'login' });
    show(AccountFlow, {});
    expect(text('h1')).toBe('Log in to SoloDawn');
    expect(texts('.account-login .provider')).toEqual(['Log in with Google', 'Log in with GitHub']);
    expect(text('.account-login .hint')).toBe(
      'We store your account, never your chats or code; through a relay we see only ciphertext.',
    );
    button('Rather not log in? Host it yourself').click();
    expect(one<HTMLDialogElement>('dialog').open).toBe(true);
    expect(text('dialog h2')).toBe('Host it yourself');
  });

  it('shows the simulated consent page, labelled as such, and goes on to the wait', async () => {
    provide({ phase: 'login' });
    show(AccountFlow, {});
    button('Log in with GitHub').click();
    await vi.waitFor(() => expect(text('h1')).toBe('SoloDawn wants to use your GitHub account'));
    expect(text('.account-consent [role=note] .badge')).toBe('Demo');
    expect(text('.account-consent [role=note]')).toContain(
      'A simulated consent page, not the real Google / GitHub page',
    );
    expect(texts('li')).toEqual(['Name', 'Profile picture', 'Email address']);
    button('Agree').click();
    await vi.waitFor(() => expect(accounts.state.phase).toBe('waiting'));
    expect(api.signIn).toHaveBeenCalledWith('github', false);
  });

  it('greets a new person and leads to pairing the first computer', () => {
    provide({ phase: 'welcome', account });
    show(AccountFlow, {});
    expect(text('h1')).toBe('Welcome, Lin');
    button('Next: connect your first computer').click();
    expect(accounts.state.phase).toBe('in');
  });

  it('binds the account to the devices this browser has', async () => {
    provide({ phase: 'bind', account, devices });
    show(AccountFlow, {});
    expect(text('h1')).toBe('Bind this account to the devices you have now?');
    expect(texts('.account-bind li b')).toEqual(['Desk', 'Home', 'Mac', 'Phone']);
    button('Bind').click();
    await vi.waitFor(() => expect(accounts.state.phase).toBe('in'));
    expect(api.bind).toHaveBeenCalledWith(false);
    expect(location.hash).toBe('#/groups');
  });

  it('cannot merge two sets of devices, and rebinds only when confirmed again', async () => {
    provide({ phase: 'conflict', account, devices, bound: [dev('Old laptop', 'node')] });
    show(AccountFlow, {});
    expect(text('h1')).toBe('This account is already bound to other devices');
    button('Rebind to my devices now').click();
    await settle();
    expect(text('h1')).toBe('Rebind this account?');
    expect(text('.account-rebind p')).toContain('Old laptop will no longer belong to this account');
    button('Rebind').click();
    await vi.waitFor(() => expect(api.bind).toHaveBeenCalledWith(true));
  });

  it('offers no rebind when this browser forked from the account, and says why', () => {
    provide({ phase: 'conflict', forked: true, account, devices, bound: [dev('Old', 'node')] });
    show(AccountFlow, {});
    expect(text('.account-conflict > p')).toContain('rebinding would not mend it');
    expect(texts('.account-conflict footer button')).toEqual(['Cancel']);
    expect(one('.account-conflict footer button').classList.contains('btn-ghost')).toBe(false);
  });

  it('says a sign-in did not go through under the providers, and what to try', () => {
    provide({ phase: 'login', failed: true });
    show(AccountFlow, {});
    expect(texts('.account-login .provider')).toEqual(['Log in with Google', 'Log in with GitHub']);
    expect(text('.account-login [role=alert] b')).toBe('Sign-in did not go through.');
    expect(text('.account-login [role=alert]')).toContain('bound to another account');
  });

  it('says the sign-in service cannot be reached, with no provider to press, while it retries', () => {
    accounts.provide({ ...server(), providers: [] }, { phase: 'login', failed: true });
    show(AccountFlow, {});
    expect(document.querySelector('.account-login .provider')).toBeNull();
    expect(document.querySelector('.account-login [role=alert]')).toBeNull();
    expect(text('.account-login [role=status] b')).toBe('The sign-in service cannot be reached.');
    expect(text('.account-login [role=status]')).toContain('Trying again on its own');
  });
});

describe('a new device waiting', () => {
  // The countdown ticks on a 1 s interval: the clock is fake, so a second passes only when a
  // test says so.
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  const wait = (deadline = Date.now() + 600_000) =>
    provide({ phase: 'waiting', account, devices, pending: { code: 47, deadline } });

  it('shows the number, its fingerprint, the computers greyed and the time left', async () => {
    wait();
    show(AccountFlow, {});
    expect(text('h1')).toBe("Confirm it's you on a device that is logged in");
    expect(text('.account-code .sr')).toBe('Pick this number on the other device: 47');
    expect(texts('.account-waiting li b')).toEqual(['Desk', 'Home']);
    expect(text('.account-waiting [role=timer]')).toBe('Expires in 10 min 0 s');
    expect(texts('.account-waiting li .hint')).toEqual([
      'Available once confirmed',
      'Available once confirmed',
    ]);
    await vi.waitFor(() =>
      expect(text('.account-waiting .print code')).toMatch(/^[0-9A-F]{4}( [0-9A-F]{4})+$/),
    );
  });

  it('counts down a second at a time, and times out at the deadline', async () => {
    wait(Date.now() + 2000);
    show(AccountFlow, {});
    expect(text('.account-waiting [role=timer]')).toBe('Expires in 2 s');
    vi.advanceTimersByTime(999);
    await settle();
    expect(text('.account-waiting [role=timer]')).toBe('Expires in 2 s');
    vi.advanceTimersByTime(1);
    await settle();
    expect(text('.account-waiting [role=timer]')).toBe('Expires in 1 s');
    vi.advanceTimersByTime(1000);
    await settle();
    expect(accounts.state.phase).toBe('timeout');
  });

  it('keeps the countdown track to the number, not to other news of the account', async () => {
    wait();
    show(AccountFlow, {});
    await settle();
    const track = () => one<HTMLElement>('.track span').style.transform;
    expect(track()).toBe('scaleX(1)');
    // A second later the track has a second less; news of the devices does not refill it.
    vi.advanceTimersByTime(1000);
    await settle();
    expect(track()).toBe(`scaleX(${599 / 600})`);
    heard.devices(devices);
    await settle();
    expect(track()).toBe(`scaleX(${599 / 600})`);
  });

  it('times out when the deadline passes, and waits again on resend', async () => {
    wait(Date.now());
    show(AccountFlow, {});
    await settle();
    expect(accounts.state.phase).toBe('timeout');
    expect(text('h1')).toBe('The wait timed out');
    button('Send again').click();
    await vi.waitFor(() => expect(accounts.state.phase).toBe('waiting'));
  });

  it('tells it was refused, and offers recovery', async () => {
    wait();
    show(AccountFlow, {});
    heard.settled('denied');
    await settle();
    expect(text('h1')).toBe('This login was refused');
    button('None of my devices are at hand').click();
    await settle();
    expect(text('h1')).toBe('None of your devices are at hand');
    expect(texts('.account-recovery code')).toEqual(['solodawn pair-browser', 'solodawn open']);
    button('Back').click();
    await settle();
    expect(text('h1')).toBe('This login was refused');
  });

  it('starts over only after a warning', async () => {
    provide({ phase: 'recovery', back: 'timeout', account, devices });
    show(AccountFlow, {});
    button('Start over').click();
    await settle();
    expect(text('h1')).toBe('Start over?');
    expect(text('.note')).toContain('This cannot be undone.');
    button('Start over').click();
    await vi.waitFor(() => expect(accounts.state.phase).toBe('welcome'));
  });

  it('goes on to the groups once confirmed', async () => {
    wait();
    show(AccountFlow, {});
    const card = one('.account-waiting');
    heard.settled('confirmed');
    await settle();
    expect(text('h1')).toBe('Confirmed: this device is ready');
    // The same card changes in place: the locks of the computers turn into ticks.
    expect(one('.account-confirmed')).toBe(card);
    expect(document.querySelector('.account-code')).toBeNull();
    expect(texts('.account-confirmed li .chip')).toEqual(['Available', 'Available']);
    expect(text('.groups .soon')).toBe(
      'Your computers know this browser now. Your groups live on your computers and appear once they are reached.',
    );
    one<HTMLAnchorElement>('.account-confirmed a').click();
    expect(accounts.state.phase).toBe('in');
  });
});

describe('a device already in the account', () => {
  const request = {
    id: 'r1',
    device: 'iPad',
    browser: 'Safari',
    place: 'Asia/Bangkok',
    at: Date.UTC(2026, 0, 1, 8, 30),
    fingerprint: 'B81F 2E6C 94D3',
    choices: [47, 12, 85],
  };

  it('asks whether a login is the person, and adds the device for the right number', async () => {
    provide({ phase: 'in', account, devices });
    show(LoginRequest, {});
    heard.request(request);
    await settle();
    expect(text('dialog h2')).toBe('Is this you logging in?');
    // The three things the new device says of itself stand together, marked as not checked.
    expect(text('dialog .said-head')).toBe('Self-reported by the new device, not checked');
    expect(texts('dialog .said dt')).toEqual(['Device', 'Browser', 'Time zone']);
    expect(texts('dialog .said dd')).toEqual(['iPad', 'Safari', 'Asia/Bangkok']);
    expect(texts('dialog .seen dt')).toEqual(['Time', "New device's fingerprint"]);
    expect(text('dialog dd code')).toBe('B81F 2E6C 94D3');
    expect(texts('.account-choices button')).toEqual(['47', '12', '85']);
    expect(text('dialog header p')).toBe('iPad · Safari is logging in to your account.');
    button('47').click();
    flushSync();
    expect(one('.account-choices .picked').textContent).toBe('47');
    await vi.waitFor(() => expect(text('dialog [role=status]')).toBe('iPad added'));
    expect(api.answer).toHaveBeenCalledWith('r1', 47);
  });

  it('refuses a wrong number or "not me", with advice to secure the account', async () => {
    provide({ phase: 'in', account, devices });
    show(LoginRequest, {});
    heard.request(request);
    await settle();
    button('Not me').click();
    await vi.waitFor(() => expect(text('dialog [role=alert] b')).toBe('Refused'));
    expect(text('dialog [role=alert]')).toContain('change the password');
    button('Close').click();
    await settle();
    expect(accounts.state.request).toBeUndefined();
  });

  it('starts with focus on the question, never on a number', async () => {
    provide({ phase: 'in', account, devices });
    show(LoginRequest, {});
    heard.request(request);
    await settle();
    expect(document.activeElement).toBe(one('dialog h2'));
  });

  it('keeps a request put away unanswered under a pill, which opens it again', async () => {
    provide({ phase: 'in', account, devices });
    show(LoginRequest, {});
    heard.request(request);
    await settle();
    one<HTMLDialogElement>('dialog').close();
    await settle();
    expect(one<HTMLDialogElement>('dialog').open).toBe(false);
    expect(accounts.state.request).toBe(request);
    expect(text('.later')).toBe('A login is waiting for your answer');
    one<HTMLButtonElement>('.later').click();
    await settle();
    expect(one<HTMLDialogElement>('dialog').open).toBe(true);
    expect(document.querySelector('.later')).toBeNull();
  });

  it('says when an answer fails, and lets the person answer again', async () => {
    provide({ phase: 'in', account, devices });
    api.answer.mockRejectedValueOnce(new Error('lost'));
    show(LoginRequest, {});
    heard.request(request);
    await settle();
    button('47').click();
    await vi.waitFor(() =>
      expect(text('dialog [role=alert]')).toBe('That did not work. Try again.'),
    );
    expect(one<HTMLFieldSetElement>('.account-choices').disabled).toBe(false);
    button('47').click();
    await vi.waitFor(() => expect(text('dialog [role=status]')).toBe('iPad added'));
  });

  it('asks nothing of a device that is not in', () => {
    provide({ phase: 'waiting', account, devices, request });
    show(LoginRequest, {});
    expect(document.querySelector('dialog')).toBeNull();
  });
});

describe('settings', () => {
  it('shows the account, adds a login and opens the logout', async () => {
    provide({ phase: 'in', account, devices });
    show(AccountSettings, {});
    expect(texts('.set-row ul li')).toEqual(['Google · lin@example.com']);
    expect(text('[aria-label="Add GitHub"]')).toBe('Add another');
    one('[aria-label="Add GitHub"]').click();
    await vi.waitFor(() => expect(texts('.set-row ul li')).toHaveLength(2));
    expect(api.link).toHaveBeenCalledWith('github');
    button('Log out').click();
    await settle();
    expect(texts('dialog .account-logout button b')).toEqual([
      'Log out of the account only',
      'Log out and remove this device',
    ]);
    expect(texts('dialog .account-logout button small')).toEqual([
      'This device keeps its key and can still command your computers.',
      "For someone else's computer: its key is revoked and it can never reach your computers again.",
    ]);
  });

  it('shows a failed link once in English and Chinese and clears it on retry or revisit', async () => {
    provide({ phase: 'in', account, devices, linkFailed: true });
    show(AccountSettings, {});
    await settle();
    expect(text('.account-card .fail [role=alert]')).toBe('Linking failed. Try again.');
    expect(accounts.state.linkFailed).toBe(false);

    prefs.lang = 'zh-CN';
    await settle();
    expect(text('.account-card .fail [role=alert]')).toBe('绑定失败，请再试一次。');
    prefs.lang = 'en';
    await settle();

    // Clicking "Add another" clears the shown alert while retrying.
    one('[aria-label="Add GitHub"]').click();
    await vi.waitFor(() =>
      expect(document.querySelector('.account-card .fail [role=alert]')).toBeNull(),
    );
    expect(api.link).toHaveBeenCalledWith('github');

    // Remounting Settings does not show the consumed failure again.
    await closePage();
    show(AccountSettings, {});
    await settle();
    expect(document.querySelector('.account-card .fail [role=alert]')).toBeNull();
  });

  it('lists every device, marks this one, and removes another after a confirmation', async () => {
    provide({ phase: 'in', account, devices });
    show(DeviceSettings, {});
    expect(texts('.set-row b')).toEqual(['Desk', 'Home', 'Mac', 'Phone']);
    expect(texts('.set-row p')).toEqual([
      'Computer · macOS · Online',
      'Computer · Windows · Last online 3 days ago',
      'Browser · Online',
      'Browser · Last online 2 hours ago',
    ]);
    expect(texts('.set-row .badge')).toEqual(['This device']);
    one('[aria-label="Remove Phone"]').click();
    await settle();
    expect(text('dialog h2')).toBe('Remove Phone?');
    expect(text('dialog p')).toBe(
      'Once removed it can never reach your computers again. This cannot be undone.',
    );
    all<HTMLButtonElement>('dialog button').at(-1)!.click();
    await vi.waitFor(() => expect(texts('.set-row b')).toEqual(['Desk', 'Home', 'Mac']));
    expect(api.remove).toHaveBeenCalledWith('Phone');
  });

  it('logs this browser out when it removes itself', async () => {
    location.hash = '#/settings';
    provide({ phase: 'in', account, devices });
    show(DeviceSettings, {});
    one('[aria-label="Remove Mac"]').click();
    await settle();
    expect(text('dialog .note')).toBe(
      'This is the device you are using: removing it logs this browser out.',
    );
    all<HTMLButtonElement>('dialog button').at(-1)!.click();
    await vi.waitFor(() => expect(location.hash).toBe('#/onboarding'));
    expect(accounts.state.phase).toBe('login');
  });

  it('cannot confirm a removal once the list is down to one, and says why', async () => {
    provide({ phase: 'in', account, devices });
    show(DeviceSettings, {});
    one('[aria-label="Remove Phone"]').click();
    await settle();
    heard.devices([devices[2]]);
    await settle();
    const confirm = all<HTMLButtonElement>('dialog button').at(-1)!;
    expect(confirm.disabled).toBe(true);
    expect(text('dialog .hint')).toBe('The last device cannot be removed');
  });

  it('never removes the last device, and says why', () => {
    provide({ phase: 'in', account, devices: [devices[2]] });
    show(DeviceSettings, {});
    expect(one<HTMLButtonElement>('[aria-label="Remove Mac"]').disabled).toBe(true);
    expect(text('.set .hint')).toBe('The last device cannot be removed');
  });

  it('logs out keeping this device, or removing it, and not the last one', async () => {
    location.hash = '#/settings';
    provide({ phase: 'in', account, devices });
    show(LogoutDialog, { open: true });
    logout('Log out of the account only').click();
    await vi.waitFor(() => expect(location.hash).toBe('#/onboarding'));
    expect(api.signOut).toHaveBeenCalledWith(false);
    await closePage();
    provide({ phase: 'in', account, devices: [devices[2]] });
    show(LogoutDialog, { open: true });
    expect(logout('Log out and remove this device').disabled).toBe(true);
    expect(text('dialog .hint')).toBe(
      'This is the last device of the account; it cannot be removed.',
    );
  });

  it('puts the account in the top bar, with settings and logout', async () => {
    provide({ phase: 'in', account, devices });
    show(AccountMenu, {});
    const opener = one('[aria-label="Account: Lin"]');
    expect(opener.querySelector('img')?.getAttribute('src')).toBe('lin.svg');
    opener.click();
    await settle();
    expect(text('.pop-menu p')).toBe('Lin Google · lin@example.com');
    expect(text('.pop-menu a')).toBe('Settings');
    expect(texts('.pop-menu button')).toEqual(['Log out']);
  });
});

describe('invitations by account', () => {
  it('finds a person by their login and sends them an invitation, or says none was found', async () => {
    provide({ phase: 'in', account, devices });
    show(InviteByAccount, { g: 'g1' });
    const query = one<HTMLInputElement>('.account-invite input');
    fill(query, 'nobody@example.com');
    flushSync();
    button('Find').click();
    await vi.waitFor(() =>
      expect(text('.account-invite .hint')).toBe(
        'No account found. Use a one-time link or an invitation code instead.',
      ),
    );
    fill(query, '@kai-dev');
    flushSync();
    button('Find').click();
    await vi.waitFor(() => expect(text('.pick-row')).toContain('Kai GitHub @kai-dev'));
    button('Send invitation').click();
    await vi.waitFor(() => expect(accounts.state.sent).toHaveLength(1));
    expect(api.invite).toHaveBeenCalledWith('g1', kai);
    expect(text('.account-invite h4')).toBe('Waiting to be accepted · 1');
    expect(text('.account-invite section .hint')).toBe('Waiting to be accepted · Valid for 7 days');
    one('[aria-label="Withdraw the invitation to Kai"]').click();
    await vi.waitFor(() => expect(accounts.state.sent).toEqual([]));
  });

  it('keeps the Enter of an input method from the outer form without searching', () => {
    provide({ phase: 'in', account, devices });
    show(InviteByAccount, { g: 'g1' });
    const query = one<HTMLInputElement>('.account-invite input');
    fill(query, '@kai-dev');
    flushSync();
    const enter = new KeyboardEvent('keydown', {
      key: 'Enter',
      keyCode: 229,
      bubbles: true,
      cancelable: true,
    });
    query.dispatchEvent(enter);
    expect(enter.defaultPrevented).toBe(true);
    expect(api.find).not.toHaveBeenCalled();
  });

  it('accepts a received invitation under a chosen name, the account name by default', async () => {
    const invite = {
      id: 'w',
      from: 'Wang',
      group: 'Website',
      expires: Date.now() + 6 * 86_400_000,
    };
    provide({ phase: 'in', account, devices, received: [invite] });
    show(ReceivedCard, { invite });
    expect(text('.account-received h2')).toBe('Wang invited you to “Website”');
    expect(text('.account-received .hint')).toBe('6 days left');
    button('Accept').click();
    await settle();
    expect(one<HTMLInputElement>('.account-received input').value).toBe('Lin');
    button('Join').click();
    await vi.waitFor(() =>
      expect(api.accept).toHaveBeenCalledWith('w', 'Lin', expect.any(AbortSignal)),
    );
    await vi.waitFor(() => expect(location.hash).toBe('#/groups/g1'));
  });

  it('joins under no blank name', async () => {
    const invite = { id: 'w', from: 'Wang', group: 'Website', expires: Date.now() };
    provide({ phase: 'in', account, devices, received: [invite] });
    show(ReceivedCard, { invite });
    button('Accept').click();
    await settle();
    fill(one<HTMLInputElement>('.account-received input'), '   ');
    await settle();
    expect(button('Join').disabled).toBe(true);
    one<HTMLFormElement>('.account-received form').requestSubmit();
    await settle();
    expect(api.accept).not.toHaveBeenCalled();
  });

  it('ignores a received invitation', async () => {
    const invite = { id: 'w', from: 'Wang', group: 'Website', expires: Date.now() };
    provide({ phase: 'in', account, devices, received: [invite] });
    show(ReceivedCard, { invite });
    button('Ignore').click();
    await vi.waitFor(() => expect(api.ignore).toHaveBeenCalledWith('w'));
    expect(accounts.state.received).toEqual([]);
  });
});

describe('people with an account', () => {
  it('draws their account avatar, and the initial for anyone without one', () => {
    provide({ phase: 'in' });
    show(Avatar, { id: 'mina', name: 'Mina' });
    show(Avatar, { id: 'leo', name: 'Leo' });
    show(Avatar, { id: 'x', name: 'Xu', image: 'xu.svg' });
    show(Avatar, { id: 'mina', name: 'Mina', cli: 'claude' });
    expect(
      all('.av').map((each) => each.querySelector('img')?.getAttribute('src') ?? read(each)),
    ).toEqual(['mina.svg', 'L', 'xu.svg', '']);
  });

  it('labels the account beside the name', () => {
    provide({ phase: 'in' });
    show(AccountTag, { id: 'mina' });
    show(AccountTag, { id: 'kai' });
    show(AccountTag, { id: 'leo' });
    expect(texts('.account-tag')).toEqual(['Google', 'GitHub @kai-dev']);
  });
});

describe('the account in the shell', () => {
  it('mounts the menu in the top bar, the hold and the question over every page, the invitations in the banner', () => {
    expect(mounts).toEqual({
      bar: [{ order: 30, component: AccountMenu }],
      banner: [{ order: 5, component: Received }],
      layer: [
        { order: 0, component: Gate },
        { order: 5, component: LoginRequest },
      ],
    });
    const menuOrder = mounts.bar[0].order;
    const dynamicOrders = [...nodesMounts.bar, ...stopMounts.bar].map((m) => m.order);
    expect(menuOrder).toBeGreaterThan(Math.max(...dynamicOrders));
  });

  it('sends every page but onboarding and an invitation link to the login', async () => {
    provide({ phase: 'waiting' });
    location.hash = '#/settings';
    show(Gate, {});
    await vi.waitFor(() => expect(location.hash).toBe('#/onboarding'));
    await closePage();
    location.hash = '#/groups';
    provide({ phase: 'in' });
    show(Gate, {});
    await settle();
    expect(location.hash).toBe('#/groups');
  });

  it('shows invitations received above the group list only', async () => {
    const invite = { id: 'w', from: 'Wang', group: 'Website', expires: Date.now() };
    provide({ phase: 'in', account, received: [invite] });
    location.hash = '#/groups';
    show(Received, {});
    await vi.waitFor(() => expect(all('.account-received')).toHaveLength(1));
    location.hash = '#/settings';
    await vi.waitFor(() => expect(all('.account-received')).toHaveLength(0));
  });
});

describe('a browser a computer of the account took back by its own key', () => {
  const link = { role: 'b', stage: 'ready' } as const;

  it('is let in once its pairing is ready, asked once however the state changes', async () => {
    provide({ phase: 'recovery', account, devices });
    api.admitted.mockReturnValueOnce(new Promise(() => {}));
    show(Admit, { session: link });
    await settle();
    heard.devices(devices);
    await settle();
    expect(api.admitted).toHaveBeenCalledOnce();
  });

  it('is in once the server answers', async () => {
    provide({ phase: 'recovery', account, devices });
    show(Admit, { session: link });
    await vi.waitFor(() => expect(accounts.state.phase).toBe('in'));
    expect(api.admitted).toHaveBeenCalledOnce();
  });

  it('is not asked about for the onboarding role, before ready, or once in', async () => {
    for (const [phase, session] of [
      ['login', { role: 'a', stage: 'ready' }],
      ['recovery', { role: 'b', stage: 'linking' }],
      ['in', link],
    ] as const) {
      provide({ phase, account, devices });
      show(Admit, { session });
      await settle();
      expect(api.admitted).not.toHaveBeenCalled();
      await closePage();
    }
  });

  it('says when the server fails, in one line', async () => {
    provide({ phase: 'recovery', account, devices });
    api.admitted.mockRejectedValueOnce(new Error('lost'));
    show(Admit, { session: link });
    await vi.waitFor(() => expect(text('[role=alert]')).toBe('That did not work. Try again.'));
    expect(accounts.state.phase).toBe('recovery');
  });
});

describe('received invitation timeout, cancel, and withdraw refusal', () => {
  const invite = { id: 'w', from: 'Wang', group: 'Website', expires: Date.now() + 86_400_000 };

  it('shows unavailable wording when accept times out', async () => {
    provide({ phase: 'in', account, received: [invite] });
    api.accept.mockRejectedValueOnce(new InviteUnavailable());
    show(ReceivedCard, { invite });
    button('Accept').click();
    await settle();
    button('Join').click();
    await vi.waitFor(() =>
      expect(text('[role=alert]')).toBe(
        "The group owner's computer did not answer. It may be offline, or the invitation may have been withdrawn.",
      ),
    );
  });

  it.each([
    [
      new JoinError('join', 'conflict'),
      'You are already in this group, or someone in it already uses this name. Try another name.',
    ],
    [new JoinError('join', 'forbidden'), 'This invitation is no longer valid. Ask for a new one.'],
    [new InviteRefused('expired'), 'This invitation is no longer valid. Ask for a new one.'],
    [new JoinError('hello', 'lost'), 'That did not work. Try again.'],
  ])('says why joining was refused: %s', async (error, words) => {
    provide({ phase: 'in', account, received: [invite] });
    api.accept.mockRejectedValueOnce(error);
    show(ReceivedCard, { invite });
    button('Accept').click();
    await settle();
    button('Join').click();
    await vi.waitFor(() => expect(text('[role=alert]')).toBe(words));
  });

  it('names no inviter when they have left the group', async () => {
    provide({ phase: 'in', account, received: [] });
    show(ReceivedCard, { invite: { ...invite, from: '' } });
    expect(text('.account-received h2')).toBe('You are invited to “Website”');
    prefs.lang = 'zh-CN';
    await settle();
    expect(text('.account-received h2')).toBe('你被邀请加入『Website』');
  });

  it('cancels an in-flight accept without showing an alert', async () => {
    provide({ phase: 'in', account, received: [invite] });
    let captured: AbortSignal | undefined;
    api.accept.mockImplementationOnce(
      (_id: string, _name: string, signal?: AbortSignal) =>
        new Promise((_res, rej) => {
          captured = signal;
          signal?.addEventListener('abort', () => rej(new InviteCancelled()), { once: true });
        }),
    );
    show(ReceivedCard, { invite });
    button('Accept').click();
    await settle();
    button('Join').click();
    await vi.waitFor(() => expect(captured).toBeDefined());
    button('Cancel').click();
    await settle();
    expect(captured?.aborted).toBe(true);
    expect(document.querySelector('[role=alert]')).toBeNull();
  });

  it('cancels an in-flight accept when ReceivedCard unmounts', async () => {
    provide({ phase: 'in', account, received: [invite] });
    let captured: AbortSignal | undefined;
    api.accept.mockImplementationOnce(
      (_id: string, _name: string, signal?: AbortSignal) =>
        new Promise((_res, rej) => {
          captured = signal;
          signal?.addEventListener('abort', () => rej(new InviteCancelled()), { once: true });
        }),
    );
    show(ReceivedCard, { invite });
    button('Accept').click();
    await settle();
    button('Join').click();
    await vi.waitFor(() => expect(captured).toBeDefined());
    closePage();
    await settle();
    expect(captured?.aborted).toBe(true);
  });

  it('shows failure via Busy when withdraw is refused', async () => {
    const kai = { name: 'Kai', login: { provider: 'github' as const, handle: '@kai' } };
    provide({
      phase: 'in',
      account,
      sent: [{ id: 's1', g: 'g1', person: kai, expires: Date.now() + 86_400_000 }],
    });
    api.withdraw.mockRejectedValueOnce(new Error('lost'));
    show(InviteByAccount, { g: 'g1' });
    button('Withdraw').click();
    await vi.waitFor(() => expect(text('[role=alert]')).toBe('That did not work. Try again.'));
    api.withdraw.mockRejectedValueOnce(new InviteRefused('forbidden'));
    button('Withdraw').click();
    await vi.waitFor(() =>
      expect(text('[role=alert]')).toBe('Only an admin can manage invitations.'),
    );
  });

  it.each([
    [
      'conflict',
      'Not sent: they are already in this group or in another group on the same computer, or 12 invitations are still waiting.',
    ],
    ['forbidden', 'Only an admin can manage invitations.'],
    ['busy', 'That did not work. Try again.'],
  ])('says why an invitation was not sent: %s', async (code, words) => {
    provide({ phase: 'in', account });
    api.invite.mockRejectedValueOnce(new InviteRefused(code));
    show(InviteByAccount, { g: 'g1' });
    fill(one<HTMLInputElement>('.account-invite input'), '@kai-dev');
    await settle();
    button('Find').click();
    await vi.waitFor(() => expect(text('.pick-row')).toContain('Kai'));
    button('Send invitation').click();
    await vi.waitFor(() => expect(text('[role=alert]')).toBe(words));
  });
});
