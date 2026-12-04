// The account world of the demo (rc.16 preview): an official service with Google and GitHub
// logins, the person's account and its devices, a new device logging in, colleagues found by their
// login and invitations by account. The demo panel's "账号" group picks who this browser is, what
// becomes of a new device's login and whether the server has accounts at all (`?demo&noaccounts`:
// self-hosted, none of it shows). It is kept in localStorage beside the world. Avatars are drawn
// shapes, never photos; every address is at example.com.
import {
  accounts,
  LastDevice,
  removable,
  type Account,
  type AccountDevice,
  type AccountServer,
  type Heard,
  type Known,
  type Login,
  type Person,
  type Provider,
  type ReceivedInvite,
  type SentInvite,
  type SignIn,
} from '../../src/lib/account';
import { browserLabel } from '../../src/lib/browserlabel';
import { runTx } from '../../src/lib/idbtx';
import { ids, users } from './ids';
import type { World } from './world';

export type Identity = 'signedout' | 'signedin' | 'new';
export type Outcome = 'confirmed' | 'denied' | 'timeout';

const storageKey = 'sd-demo-account';
const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

/** A drawn avatar: a ground, a disc and a triangle placed by the name, in hues drawn from it. */
export function avatarOf(name: string) {
  const n = [...name].reduce((sum, letter) => (sum * 31 + letter.charCodeAt(0)) % 9973, 7);
  const hue = n % 360;
  const svg = [
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40">',
    `<rect width="40" height="40" fill="hsl(${hue} 55% 62%)"/>`,
    `<circle cx="${10 + (n % 20)}" cy="${12 + (n % 13)}" r="9" fill="hsl(${(hue + 120) % 360} 60% 78%)"/>`,
    `<path d="M4 38 L${18 + (n % 16)} ${16 + (n % 9)} L38 38 Z" fill="hsl(${(hue + 220) % 360} 45% 40%)"/>`,
    '</svg>',
  ].join('');
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

const google = (handle: string): Login => ({ provider: 'google', handle });
const github = (handle: string): Login => ({ provider: 'github', handle });

const people: Record<string, Person> = {
  'mina@example.com': { name: 'Mina', avatar: avatarOf('Mina'), login: google('mina@example.com') },
  '@kai-dev': { name: 'Kai', avatar: avatarOf('Kai'), login: github('@kai-dev') },
};

const device = (
  id: string,
  kind: AccountDevice['kind'],
  name: string,
  fingerprint: string,
  more: Partial<AccountDevice> = {},
): AccountDevice => ({
  id,
  kind,
  name,
  fingerprint,
  online: true,
  seen: Date.now(),
  self: false,
  ...more,
});

/** The person's devices as the account lists them; `self` marks the Mac's browser as this one. */
export const ownDevices = (self: boolean): AccountDevice[] => [
  device('ws', 'node', '工作站', '7C1E 90A4 3B5D', { os: 'macOS' }),
  device('home-pc', 'node', '家里台式机', '2F8B 61D0 C47A', {
    os: 'Windows',
    online: false,
    seen: Date.now() - 3 * day,
  }),
  device('linux', 'node', 'Linux 服务器', '9A3C 05E7 D218', { os: 'Linux' }),
  device('mac', 'browser', 'Mac · Chrome', '4D72 B9E1 0C6F', { self }),
  device('iphone', 'browser', 'iPhone · Safari', 'E05B 3A98 71C4', {
    online: false,
    seen: Date.now() - 2 * hour,
  }),
];

/** This browser, when it is not the Mac's: named as it names itself when it pairs. */
const thisBrowser = () =>
  device('this', 'browser', browserLabel(navigator.userAgent), '5E19 C0A7 82BD', { self: true });

const oldLaptop = () =>
  device('old', 'node', '旧笔记本', '0B6D 47F2 A913', { os: 'Windows', online: false, seen: 0 });

const ipad = () => device('ipad', 'browser', 'iPad · Safari', 'B81F 2E6C 94D3');

interface Saved {
  identity: Identity;
  outcome: Outcome;
  conflict: boolean;
  /** Whether the account exists on the server yet. */
  exists: boolean;
  in: boolean;
  logins: Login[];
  devices: AccountDevice[];
  sent: SentInvite[];
  received: ReceivedInvite[];
}

/** The account world a browser starts with as `identity`. */
export function start(identity: Identity, outcome: Outcome = 'confirmed', conflict = false): Saved {
  const now = Date.now();
  return {
    identity,
    outcome,
    conflict,
    exists: identity !== 'new',
    in: identity === 'signedin',
    logins: [google('linzhou@example.com')],
    devices: identity === 'new' ? [] : ownDevices(identity === 'signedin'),
    sent: [{ id: 'inv-kai', g: ids.site, person: people['@kai-dev'], expires: now + 7 * day }],
    received: [{ id: 'inv-wang', from: '王总', group: '官网改版', expires: now + 6 * day }],
  };
}

/** The people of the world's groups who have an account, by user and member id. */
function knownOf(world: World): Record<string, Known> {
  const me = { avatar: avatarOf('林舟'), login: google('linzhou@example.com') };
  const mina = { avatar: people['mina@example.com'].avatar!, login: google('mina@example.com') };
  return {
    [world.me]: me,
    [ids.me]: me,
    [users.mina]: mina,
    [ids.mina]: mina,
    [ids.minaTalk]: mina,
  };
}

/** The number shown and two others, in a new order each time: the server shuffles them, so the
 *  right one has no fixed place (and a stray Enter cannot count on it). */
export function shuffled(numbers: number[], random = Math.random) {
  const order = [...numbers];
  for (let i = order.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [order[i], order[j]] = [order[j], order[i]];
  }
  return order;
}

const wait = <T>(value: T) => new Promise<T>((resolve) => setTimeout(() => resolve(value), 300));

/** The server of the demo: what it answers, and what the panel sets off. */
export class AccountSim implements AccountServer {
  saved: Saved;
  heard!: Heard;
  /** The confirmation or refusal on another device that the current number waits for. */
  #settling: ReturnType<typeof setTimeout> | undefined;

  constructor(
    readonly world: World,
    readonly storage: Storage,
    reset: boolean,
  ) {
    const kept = reset ? undefined : read(storage);
    this.saved = kept ?? start(world.mode === 'full' ? 'signedin' : 'new');
    this.save();
  }

  save() {
    this.storage.setItem(storageKey, JSON.stringify(this.saved));
  }

  get account(): Account {
    return { name: '林舟', avatar: avatarOf('林舟'), logins: this.saved.logins };
  }

  /** Tells the client where this browser stands, as it would at start. */
  provide() {
    const { saved } = this;
    const signedIn = saved.in && { account: this.account, devices: saved.devices };
    this.heard = accounts.provide(
      this,
      { phase: saved.in ? 'in' : 'login', ...signedIn, sent: saved.sent, received: saved.received },
      knownOf(this.world),
    );
  }

  #set(patch: Partial<Saved>) {
    Object.assign(this.saved, patch);
    this.save();
  }

  // The panel.
  /** Who this browser is; the page opens again as that browser would find it. */
  become(identity: Identity) {
    this.saved = start(identity, this.saved.outcome, this.saved.conflict);
    this.save();
  }

  setOutcome(outcome: Outcome) {
    this.#set({ outcome });
  }

  setConflict(conflict: boolean) {
    this.#set({ conflict });
  }

  /** Someone logs in to the account on an iPad: this browser is asked whether it is them. */
  someoneLogsIn() {
    this.heard.request({
      id: 'req-ipad',
      device: 'iPad',
      browser: 'Safari',
      place: 'Asia/Bangkok',
      at: Date.now(),
      fingerprint: 'B81F 2E6C 94D3',
      choices: shuffled([47, 12, 85]),
    });
  }

  // The server.
  async signIn(provider: Provider, paired: boolean): Promise<SignIn> {
    const { saved } = this;
    if (!saved.logins.some((each) => each.provider === provider))
      this.#set({ logins: [...saved.logins, this.#login(provider)] });
    return wait(this.#found(paired));
  }

  #login(provider: Provider) {
    return provider === 'google' ? google('linzhou@example.com') : github('@linzhou-dev');
  }

  #found(paired: boolean): SignIn {
    const { saved } = this;
    const account = this.account;
    if (!saved.exists && paired && saved.conflict)
      return { kind: 'conflict', account, devices: ownDevices(true), bound: [oldLaptop()] };
    if (!saved.exists && paired) return { kind: 'bind', account, devices: ownDevices(true) };
    if (!saved.exists) {
      this.#set({ exists: true, in: true, devices: [thisBrowser()] });
      return { kind: 'new', account, devices: saved.devices };
    }
    if (saved.devices.some((each) => each.self)) {
      this.#set({ in: true });
      return { kind: 'in', account, devices: saved.devices };
    }
    return { kind: 'pending', account, devices: saved.devices, pending: this.#pending() };
  }

  /** The number 47 on this new device, and the end of the wait: 10 minutes, or 20 s when the
   *  panel lets it run out; a confirmation or a refusal on another device comes after 6 s. */
  #pending() {
    const { outcome } = this.saved;
    const deadline = Date.now() + (outcome === 'timeout' ? 20_000 : 10 * minute);
    // A number sent again replaces the one before: only its answer is still to come.
    clearTimeout(this.#settling);
    if (outcome !== 'timeout') this.#settling = setTimeout(() => this.#settle(outcome), 6000);
    return { code: 47, deadline };
  }

  #settle(outcome: 'confirmed' | 'denied') {
    if (outcome === 'confirmed') {
      this.#set({ in: true, devices: this.#withThis() });
      this.heard.devices(this.saved.devices);
    }
    this.heard.settled(outcome);
  }

  /** The devices with this browser among them, once. */
  #withThis() {
    const { devices } = this.saved;
    return devices.some((each) => each.self) ? devices : [...devices, thisBrowser()];
  }

  async bind() {
    this.#set({ exists: true, in: true, devices: ownDevices(true) });
    return wait(this.saved.devices);
  }

  async resend() {
    return wait(this.#pending());
  }

  async answer(request: string, code: number | undefined) {
    const added = code === 47;
    if (added && !this.saved.devices.some((each) => each.id === 'ipad')) {
      this.#set({ devices: [...this.saved.devices, ipad()] });
      this.heard.devices(this.saved.devices);
    }
    return wait(added);
  }

  /** Removes a device for good. Removing this browser forgets its pairing as well: it can no
   *  longer reach the computers. */
  async remove(id: string) {
    if (!removable(this.saved.devices)) throw new LastDevice();
    const self = this.saved.devices.find((each) => each.id === id)!.self;
    this.#set({ devices: this.saved.devices.filter((each) => each.id !== id) });
    if (self) await this.#revoke();
    return wait(this.saved.devices);
  }

  async signOut(removeThis: boolean) {
    if (removeThis && !removable(this.saved.devices)) throw new LastDevice();
    this.#set({ in: false });
    if (removeThis) await this.remove(this.saved.devices.find((each) => each.self)!.id);
  }

  async #revoke() {
    this.#set({ in: false });
    await forget();
  }

  async restart() {
    this.#set({ in: true, devices: [thisBrowser()] });
    return wait(this.saved.devices);
  }

  /** A computer of the account added this browser by its own key (recovery): it is in. */
  async admitted() {
    this.#set({ exists: true, in: true, devices: this.#withThis() });
    return wait({ account: this.account, devices: this.saved.devices });
  }

  async link(provider: Provider) {
    this.#set({ logins: [...this.saved.logins, this.#login(provider)] });
    return wait(this.account);
  }

  async find(query: string) {
    return wait(people[query.toLowerCase()] ?? people[`@${query.toLowerCase()}`]);
  }

  async invite(g: string, person: Person) {
    const sent = { id: `inv-${Date.now()}`, g, person, expires: Date.now() + 7 * day };
    this.#set({ sent: [...this.saved.sent, sent] });
    return wait(sent);
  }

  async withdraw(id: string) {
    this.#set({ sent: this.saved.sent.filter((each) => each.id !== id) });
    return wait(undefined);
  }

  /** Accepting 王总's invitation opens the website group of the world, when it has one. */
  async accept(id: string) {
    this.#drop(id);
    return wait(this.world.home(ids.site) ? ids.site : undefined);
  }

  async ignore(id: string) {
    this.#drop(id);
    return wait(undefined);
  }

  #drop(id: string) {
    this.#set({ received: this.saved.received.filter((each) => each.id !== id) });
  }
}

function read(storage: Storage): Saved | undefined {
  try {
    return JSON.parse(storage.getItem(storageKey) ?? 'null') ?? undefined;
  } catch {
    return undefined;
  }
}

/** Removes this browser's pairing with its computers; its device key stays. */
function forget(): Promise<void> {
  return runTx<void>(
    () => indexedDB,
    'readwrite',
    undefined,
    (store) => ['owner', 'joined'].forEach((key) => store.delete(key)),
  );
}

let sim: AccountSim | undefined;

/** The account sim of the page, once installed; none on a server without accounts. */
export const accountSim = () => sim;

/** Installs the account world, unless the address asks for a server without accounts
 *  (`?demo&noaccounts`), which then stays in the address. */
export function installAccounts(world: World, params: URLSearchParams) {
  if (params.has('noaccounts')) {
    sim = undefined;
    history.replaceState(
      null,
      '',
      `${location.pathname}${location.search}&noaccounts${location.hash}`,
    );
    return;
  }
  sim = new AccountSim(world, localStorage, params.has('reset'));
  sim.provide();
}
