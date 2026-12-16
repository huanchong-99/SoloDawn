// Accounts (rc.16 front-end preview): a Google or GitHub login finds a person's devices, and
// nothing more. Accounts are for convenience, keys are for authority: every browser and computer
// keeps its own key and a person is still a signed device list, so a new device that logs in
// waits until an already logged-in device confirms it by the number it shows. The server keeps
// only accounts and the account↔device list, never chats, code or groups. A server without
// accounts (self-hosted) provides no `AccountServer`: then nothing here shows, and the browser
// pairs by key as before. A rendezvous with accounts provides account-server.ts; the demo provides
// web/features/sim/rc16-account.ts.
import { createSubscriber } from 'svelte/reactivity';
import type { DeviceLog } from './devlog';

export type Provider = 'google' | 'github';
export const providers: Provider[] = ['google', 'github'];
export const providerName: Record<Provider, string> = { google: 'Google', github: 'GitHub' };

/** One way into an account: an e-mail address at Google, a user name at GitHub. */
export interface Login {
  provider: Provider;
  handle: string;
}

export interface Account {
  name: string;
  /** An image of the account, as a URL; none draws the initial. */
  avatar?: string;
  logins: Login[];
}

/** A device of the account, as the server lists it. */
export interface AccountDevice {
  id: string;
  kind: 'node' | 'browser';
  name: string;
  /** The system of a computer: macOS, Windows, Linux. */
  os?: string;
  online: boolean;
  /** When it was last online, in Unix milliseconds. */
  seen: number;
  fingerprint: string;
  /** Whether it is this browser. */
  self: boolean;
}

/** A new device logging in to the account, shown on the devices already in it. Its name and
 *  browser are what it says of itself. `choices` holds the number it shows and two others, in
 *  an order the server shuffles for each request: the right one has no fixed place. */
export interface LoginRequest {
  id: string;
  device: string;
  browser: string;
  place: string;
  at: number;
  fingerprint: string;
  choices: number[];
}

/** The number this new device shows, and when the wait for a confirmation ends. */
export interface Pending {
  code: number;
  deadline: number;
}

/** What the server knows of an account just logged in to. `new`: no account yet, one is made.
 *  `in`: this device is already in it. `bind`: an account without devices meets a browser that
 *  has them. `conflict`: the account holds other devices (`bound`) than this browser's. `pending`:
 *  this is a new device of an account with devices. */
export interface SignIn {
  kind: 'new' | 'in' | 'bind' | 'conflict' | 'pending';
  account: Account;
  devices: AccountDevice[];
  bound?: AccountDevice[];
  pending?: Pending;
}

/** Someone found by their login, to be invited. */
export interface Person {
  name: string;
  avatar?: string;
  login: Login;
}

export interface SentInvite {
  id: string;
  g: string;
  user?: string;
  person: Person;
  expires: number;
}

export interface ReceivedInvite {
  id: string;
  g?: string;
  from: string;
  group: string;
  expires: number;
}

/** What a server with accounts answers. Every call is the person's own. */
export interface AccountServer {
  /** The providers that are on; all of them when it does not say. */
  readonly providers?: Provider[];
  /** Leaves for the provider's own page; without it the login goes through `consent`. */
  authorize?(provider: Provider): void;
  /** After the person agreed at the provider. `paired`: this browser already has devices. */
  signIn(provider: Provider, paired: boolean): Promise<SignIn>;
  /** Binds the account to this browser's devices; `replace` drops those it held. */
  bind(replace: boolean): Promise<AccountDevice[]>;
  /** A new number for the waiting device, with a new deadline. */
  resend(): Promise<Pending>;
  /** This device's answer to a login request: the number picked, or none for "not me". Whether
   *  the device was added. */
  answer(request: string, code: number | undefined): Promise<boolean>;
  /** Revokes a device: it can no longer reach the person's computers. */
  remove(device: string): Promise<AccountDevice[]>;
  /** Logs out; `removeThis` also revokes this device. */
  signOut(removeThis: boolean): Promise<void>;
  /** Every device of the account is lost: the account starts again with this browser alone. */
  restart(): Promise<AccountDevice[]>;
  /** Adds another login to the account. */
  link(provider: Provider): Promise<Account>;
  /** This browser was added by a computer of the account with the computer's own key (the
   *  pairing link of `solodawn pair-browser`, the way back when no device is at hand): the
   *  account and its devices as they now stand, this browser among them. */
  admitted(): Promise<{ account: Account; devices: AccountDevice[] }>;
  find(query: string): Promise<Person | undefined>;
  invite(g: string, person: Person): Promise<SentInvite>;
  list?(g: string): Promise<SentInvite[]>;
  withdraw(id: string): Promise<void>;
  /** Accepts an invitation under a name; the group, once joined. */
  accept(id: string, name: string, signal?: AbortSignal): Promise<string | undefined>;
  ignore(id: string): Promise<void>;
  /** The account of a person in a group, read from their member row. */
  known?(id: string): Known | undefined;
  /** Sends this person's account to their own member rows when missing or changed. */
  sync?(homes: readonly unknown[]): void;
  /** Rebuilds the shown device list from a verified owner log when it changes locally. */
  refreshDevices?(log: DeviceLog): Promise<void> | void;
}

/** What the server tells the client without being asked. */
export interface Heard {
  request(request: LoginRequest): void;
  /** The waiting device was confirmed or refused on another device. */
  settled(outcome: 'confirmed' | 'denied'): void;
  devices(devices: AccountDevice[]): void;
  /** A later `/rv` ready or copy update resolved the sign-in state. */
  state(patch: Partial<State>): void;
  received(invite: ReceivedInvite): void;
}

/** Where this browser stands with its account. `login` to `consent` (the provider's page) and
 *  then, by what the server knows: `welcome`, `bind`, `conflict` (with `rebind` to confirm it
 *  again) or `waiting`, which ends `confirmed`, `denied` or `timeout`; from these, `recovery` and
 *  `restart` when no other device is at hand. `in`: logged in, and this device may act. */
export type Phase =
  | 'login'
  | 'consent'
  | 'welcome'
  | 'bind'
  | 'conflict'
  | 'rebind'
  | 'waiting'
  | 'confirmed'
  | 'denied'
  | 'timeout'
  | 'recovery'
  | 'restart'
  | 'in';

export interface State {
  phase: Phase;
  provider?: Provider;
  account?: Account;
  devices: AccountDevice[];
  bound: AccountDevice[];
  pending?: Pending;
  request?: LoginRequest;
  /** Where `recovery` goes back to. */
  back?: Phase;
  /** What became of the request this device answered. */
  answered?: 'added' | 'refused';
  sent: SentInvite[];
  received: ReceivedInvite[];
  /** The last sign-in failed: the login page says so. */
  failed?: boolean;
  /** Linking another login from Settings failed: the account card says so once. */
  linkFailed?: boolean;
  /** This browser's log forked from the account's copy: a rebind cannot help. */
  forked?: boolean;
}

const blank = (): State => ({ phase: 'login', devices: [], bound: [], sent: [], received: [] });

const phases: Record<SignIn['kind'], Phase> = {
  new: 'welcome',
  in: 'in',
  bind: 'bind',
  conflict: 'conflict',
  pending: 'waiting',
};

/** The phase a sign-in leads to. */
export const phaseOf = (kind: SignIn['kind']): Phase => phases[kind];

/** Whether a page is held back until this browser is logged in: every page but onboarding, where
 *  the login is, and an invitation link. */
export const gated = (on: boolean, phase: Phase, page: string) =>
  on && phase !== 'in' && page !== 'onboarding' && page !== 'join';

/** Whether a device may be removed: never the last one. */
export const removable = (devices: AccountDevice[]) => devices.length > 1;

/** Thrown when an invitation by person gets no answer in time (withdrawn or home offline). */
export class InviteUnavailable extends Error {
  constructor() {
    super('invitation unavailable');
  }
}

/** Thrown when a home refuses a command about an invitation, with the home's code, or when the
 *  invitation is out of date (`expired`). */
export class InviteRefused extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

/** Thrown when the person cancels accepting an invitation while it is waiting. */
export class InviteCancelled extends Error {
  constructor() {
    super('invitation cancelled');
  }
}

/** Removing the last device of an account is refused here too, not only by a disabled button:
 *  the list may shrink while a confirmation is open. */
export class LastDevice extends Error {
  constructor() {
    super('the last device of an account cannot be removed');
  }
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

/** Whole days left before `expires`, at least one while it is ahead. */
export const daysLeft = (expires: number, now: number) => Math.ceil((expires - now) / day);

/** Seconds left before `deadline`, never below zero. */
export const secondsLeft = (deadline: number, now: number) =>
  Math.max(0, Math.ceil((deadline - now) / 1000));

/** How long ago a device was last seen, in the language: "2 hours ago", "3 days ago". */
export function seenAgo(seen: number, now: number, lang: string) {
  const ago = now - seen;
  const format = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
  if (ago >= day) return format.format(-Math.floor(ago / day), 'day');
  if (ago >= hour) return format.format(-Math.floor(ago / hour), 'hour');
  return format.format(-Math.floor(ago / minute), 'minute');
}

/** The label of a login: "Google" with its address, "GitHub @name". */
export const loginLabel = ({ provider, handle }: Login) =>
  provider === 'google' ? `Google · ${handle}` : `GitHub ${handle}`;

/** The short label of a person's account beside their avatar: "Google", "GitHub @kai-dev". */
export const shortLabel = ({ provider, handle }: Login) =>
  provider === 'google' ? 'Google' : `GitHub ${handle}`;

/** The account of a person in a group, by user or member id, as `Avatar` draws it. */
export interface Known {
  avatar?: string;
  login: Login;
}

/** The account state of this browser, read reactively. */
export class Accounts {
  #server: AccountServer | undefined;
  #state = blank();
  #known = new Map<string, Known>();
  #update = () => {};
  #subscribe = createSubscriber((update) => {
    this.#update = update;
  });

  /** Whether the server has accounts. */
  get on() {
    this.#subscribe();
    return Boolean(this.#server);
  }

  get providers() {
    this.#subscribe();
    return this.#server?.providers ?? providers;
  }

  get state(): Readonly<State> {
    this.#subscribe();
    return this.#state;
  }

  /** The account of a person in a group, if they have one. */
  known(id: string) {
    this.#subscribe();
    return this.#server?.known?.(id) ?? this.#known.get(id);
  }

  /** A server with accounts, what it said of this browser at start, and the accounts of the
   *  people it knows. Returns what the server tells unasked. */
  provide(server: AccountServer, start: Partial<State>, known: Record<string, Known> = {}): Heard {
    this.#server = server;
    this.#known = new Map(Object.entries(known));
    this.#reset({ ...blank(), ...start });
    return {
      request: (request) => this.#set({ request, answered: undefined }),
      settled: (outcome) => {
        if (this.#state.phase === 'waiting') this.#set({ phase: outcome });
      },
      devices: (devices) => this.#set({ devices }),
      state: (patch) => this.#set(patch),
      received: (invite) => this.#set({ received: [...this.#state.received, invite] }),
    };
  }

  /** Returns to the self-hosted state (no account service). */
  clear() {
    this.#server = undefined;
    this.#known = new Map();
    this.#reset();
  }

  #set(patch: Partial<State>) {
    this.#reset({ ...this.#state, ...patch });
  }

  #reset(state = blank()) {
    this.#state = state;
    this.#update();
  }

  get #api() {
    return this.#server!;
  }

  /** Moves between screens that ask the server nothing. */
  go(phase: Phase) {
    const { phase: from, back } = this.#state;
    this.#set({ phase, back: phase === 'recovery' && from !== 'restart' ? from : back });
  }

  choose(provider: Provider) {
    if (this.#api.authorize) this.#api.authorize(provider);
    else this.#set({ phase: 'consent', provider });
  }

  async agree(paired: boolean) {
    const found = await this.#api.signIn(this.#state.provider!, paired);
    this.#set({
      phase: phaseOf(found.kind),
      account: found.account,
      devices: found.devices,
      bound: found.bound ?? [],
      pending: found.pending,
    });
  }

  async bind(replace: boolean) {
    this.#set({ devices: await this.#api.bind(replace), bound: [], phase: 'in' });
  }

  async resend() {
    this.#set({ pending: await this.#api.resend(), phase: 'waiting' });
  }

  /** The wait for a confirmation ended with none. */
  timeout() {
    if (this.#state.phase === 'waiting') this.#set({ phase: 'timeout' });
  }

  async restart() {
    this.#set({ devices: await this.#api.restart(), phase: 'welcome' });
  }

  async answer(code: number | undefined) {
    const added = await this.#api.answer(this.#state.request!.id, code);
    this.#set({ answered: added ? 'added' : 'refused' });
  }

  dismiss() {
    this.#set({ request: undefined, answered: undefined });
  }

  async remove(device: string) {
    if (!removable(this.#state.devices)) throw new LastDevice();
    const self = this.#state.devices.find((each) => each.id === device)?.self;
    const devices = await this.#api.remove(device);
    if (self) this.#reset();
    else this.#set({ devices });
  }

  async signOut(removeThis: boolean) {
    if (removeThis && !removable(this.#state.devices)) throw new LastDevice();
    await this.#api.signOut(removeThis);
    this.#reset();
  }

  /** This browser was added by a computer's key: it is in, without a confirmation by number. */
  async admitted() {
    const { account, devices } = await this.#api.admitted();
    this.#set({ phase: 'in', account, devices, pending: undefined, bound: [] });
  }

  async link(provider: Provider) {
    this.#set({ account: await this.#api.link(provider) });
  }

  /** Consumes a one-time link failure from Settings, if one is waiting. */
  takeLinkFailed() {
    if (!this.state.linkFailed) return false;
    this.#set({ linkFailed: false });
    return true;
  }

  find(query: string) {
    return this.#api.find(query.trim());
  }

  async invite(g: string, person: Person) {
    const sent = await this.#api.invite(g, person);
    const same = (each: SentInvite) =>
      each.g === g &&
      (sent.user
        ? each.user === sent.user
        : each.person.login.provider === person.login.provider &&
          each.person.login.handle === person.login.handle);
    this.#set({ sent: [...this.#state.sent.filter((each) => !same(each)), sent] });
  }

  async list(g: string) {
    if (!this.#api.list) return;
    const listed = await this.#api.list(g);
    this.#set({ sent: [...this.#state.sent.filter((each) => each.g !== g), ...listed] });
  }

  async withdraw(id: string) {
    await this.#api.withdraw(id);
    this.#set({ sent: this.#state.sent.filter((each) => each.id !== id) });
  }

  async accept(id: string, name: string, signal?: AbortSignal) {
    const g = await this.#api.accept(id, name, signal);
    this.#drop(id);
    return g;
  }

  async ignore(id: string) {
    await this.#api.ignore(id);
    this.#drop(id);
  }

  sync(homes: readonly unknown[]) {
    if (this.state.phase === 'in') this.#api.sync?.(homes);
  }

  /** Rebuilds the shown device list from the verified owner log after any local log change. */
  refreshDevices(log: DeviceLog) {
    void this.#server?.refreshDevices?.(log);
  }

  #drop(id: string) {
    this.#set({ received: this.#state.received.filter((each) => each.id !== id) });
  }
}

export const accounts = new Accounts();
