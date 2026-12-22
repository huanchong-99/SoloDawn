// The account service of the page's rendezvous (planning/contracts/account.md): the real
// AccountServer behind the account screens. Every request is signed with this browser's device
// key (section 4); the person stays a signed device log that this browser keeps, and the service
// only follows it (sections 5 to 7).

import * as v from 'valibot';
import {
  acctApi,
  AcctFailure,
  choicesOf,
  encodeAvatar,
  isRowAvatar,
  loginNumber,
  type AcctApi,
  type Listener,
  type Wire,
} from './acct-wire';
import {
  InviteCancelled,
  InviteRefused,
  InviteUnavailable,
  phaseOf,
  type Account,
  type AccountDevice,
  type AccountServer,
  type Heard,
  type Known,
  type Login,
  type Pending,
  type Person,
  type Phase,
  type Provider,
  type SentInvite,
  type SignIn,
  type State,
} from './account';
import { appendEntries, DeviceLog } from './devlog';
import { newId, type Home, type Member } from './groups.svelte';
import { decode, encode, fingerprint, type Device } from './identity';
import { runTx } from './idbtx';
import type { Invitation } from './join';
import { loadOwner, saveOwner } from './owner';
import {
  AcctLoginAnswer,
  DeviceEntry,
  type AcctDevice,
  type AcctPerson,
  type AcctState,
  type Devlog,
  type Envelope,
  type HumanMemberRow,
  type Invited,
  type MemberAcct,
  type PersonInvite,
  type RVLogin,
  type RVLoginDone,
} from './proto';

/** A home as the account service reads its groups and sends commands to it. */
export interface AccountHome {
  readonly ctl?: unknown;
  readonly groups: readonly { readonly g: string; readonly members: readonly Member[] }[];
  command: Home['command'];
}

/** What the account service needs from the page. */
export interface Env {
  fetch: typeof globalThis.fetch;
  crypto: Crypto;
  idb: () => IDBFactory;
  device: Device;
  /** The page's own signalling path, as the account frames use it. */
  wire: Wire;
  /** Where a login request waits across a reload of the tab. */
  storage: () => Storage;
  random: () => number;
  /** This browser as it says of itself: its system, its browser and its time zone. */
  self: { device: string; browser: string; zone: string };
  /** The system of one of the owner's own computers, from its `host.info`. */
  os: (device: string) => string | undefined;
  /** Leaves the page for an address of the service. */
  go: (url: string) => void;
  reload: () => void;
  /** Backoff delays (ms) for retrying `acct.me` after uploading the local log on a live `/rv`. */
  retryDelays?: readonly number[];
  /** The homes this browser currently holds. */
  homes?: () => readonly AccountHome[];
  /** Joins a group from a received invitation over the page's active signalling session. */
  join?: (invitation: Invitation, name: string, signal: AbortSignal) => Promise<{ g: string }>;
  /** Encodes an avatar URL as a 64x64 JPEG data URI of at most 4,096 characters. */
  avatar?: (url: string) => Promise<string | undefined>;
  /** Where ignored invitation ids persist across reloads; defaults to `localStorage`. */
  ignoredStorage?: () => Storage;
  /** Maximum wait (ms) when accepting an invitation by person; defaults to 30 s. */
  joinWaitMs?: number;
}

/** What a sign-in found, with the phase it leads to when that is not its kind's. */
type Found = SignIn & { phase?: Phase; forked?: boolean };

const requestKey = 'solodawn.login';
export const signInReturnKey = 'solodawn.signin';
const ignoredKey = 'sd-ignored-invites';
const personJoinWait = 30_000;
const defaultRetryDelays = [200, 600, 1200];
const defaultIgnoredStorage = () => localStorage;
const IgnoredMap = v.record(v.string(), v.number());
const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));
const live = (request: AcctLoginAnswer) => request.deadline > Date.now();
const entryOf = (env: Envelope) => v.parse(DeviceEntry, JSON.parse(env.p));

const statePatch = (found: Found): Partial<State> => ({
  phase: found.phase || phaseOf(found.kind),
  account: found.account,
  devices: found.devices,
  bound: found.bound || [],
  pending: found.pending,
  forked: found.forked,
});

const accountOf = (account: AcctState['account']): Account => ({
  name: account.name,
  avatar: account.avatar,
  logins: account.logins.map(({ provider, handle }) => ({
    provider: provider as Provider,
    handle,
  })),
});

/** The device key and the person this browser kept, deleted when it leaves its person. */
const forget = (idb: () => IDBFactory) =>
  runTx<void>(idb, 'readwrite', undefined, (store) => {
    store.delete('key');
    store.delete('owner');
    store.delete('joined');
  });

const parseLookup = (query: string): [Provider, string] | undefined => {
  if (query.indexOf('@') > 0) return ['google', query];
  const handle = query.startsWith('@') ? query.slice(1) : query;
  return handle ? ['github', handle] : undefined;
};

const loginOf = (provider: string, handle: string | undefined): Login => ({
  provider: provider as Provider,
  handle: provider === 'github' && handle ? `@${handle}` : (handle ?? ''),
});

const lookupAvatar = (url?: string) => (url?.startsWith('/api/avatar/') ? url : undefined);
const cleanHandle = (handle?: string) => (handle?.startsWith('@') ? handle.slice(1) : handle);

const acctOf = (provider: string, handle?: string, avatar?: string): MemberAcct => {
  const clean = provider === 'github' ? cleanHandle(handle) : undefined;
  return {
    provider: provider as MemberAcct['provider'],
    ...(clean ? { handle: clean } : {}),
    ...(avatar ? { avatar } : {}),
  };
};

const acctForRow = (want: MemberAcct, cur?: MemberAcct): MemberAcct =>
  !want.avatar && cur?.avatar ? { ...want, avatar: cur.avatar } : want;

const sameAcct = (a: MemberAcct | undefined, b: MemberAcct) =>
  Boolean(a && a.provider === b.provider && a.handle === b.handle && a.avatar === b.avatar);

const ownMember = (members: readonly Member[], user: string) =>
  members.find((m): m is HumanMemberRow => m.kind === 'human' && m.user === user);

function ownTargets(homes: readonly AccountHome[], user: string) {
  const targets: { home: AccountHome; g: string; mine: HumanMemberRow }[] = [];
  for (const home of homes) {
    if (!home.ctl) continue;
    for (const group of home.groups) {
      const mine = ownMember(group.members, user);
      if (mine) targets.push({ home, g: group.g, mine });
    }
  }
  return targets;
}

function readIgnored(storage: () => Storage, now: number): Record<string, number> {
  try {
    const parsed = v.parse(IgnoredMap, JSON.parse(storage().getItem(ignoredKey)!));
    const kept: Record<string, number> = {};
    for (const [id, exp] of Object.entries(parsed)) {
      if (exp > now) kept[id] = exp;
    }
    return kept;
  } catch {
    return {};
  }
}

function writeIgnored(storage: () => Storage, map: Record<string, number>) {
  try {
    storage().setItem(ignoredKey, JSON.stringify(map));
  } catch {
    // Unwritable storage; ignored ids stay in memory for this load.
  }
}

function joinRace(signal: AbortSignal | undefined, waitMs: number) {
  const ctrl = new AbortController();
  let timedOut = false;
  const onAbort = () => ctrl.abort();
  if (signal?.aborted) ctrl.abort();
  else signal?.addEventListener('abort', onAbort);
  const timer = setTimeout(() => {
    timedOut = true;
    ctrl.abort();
  }, waitMs);
  return {
    signal: ctrl.signal,
    timedOut: () => timedOut,
    stop() {
      clearTimeout(timer);
      signal?.removeEventListener('abort', onAbort);
    },
  };
}

function joinFailure(error: unknown, aborted: boolean, timedOut: boolean) {
  if (aborted) return new InviteCancelled();
  if (timedOut) return new InviteUnavailable();
  return error;
}

const clip = (text: string, max: number) => [...text].slice(0, max).join('');

const sentOf = (g: string, inv: PersonInvite): SentInvite => ({
  id: inv.id,
  g,
  user: inv.user,
  person: {
    name: inv.name,
    avatar: isRowAvatar(inv.acct.avatar) ? inv.acct.avatar : undefined,
    login: loginOf(inv.acct.provider, inv.acct.handle),
  },
  expires: inv.expires,
});

export class AccountService implements AccountServer, Listener {
  heard?: Heard;
  #api: AcctApi;
  #account!: string;
  #accountData?: AcctState['account'];
  #user?: string;
  #kind?: AcctState['kind'];
  #asked = new Map<string, RVLogin>();
  #shown!: AccountDevice[];
  #serverDevices?: AcctDevice[];
  #leaving = false;
  /** Settles when the `devlog` frames heard so far are taken. */
  #taken = Promise.resolve();
  #retryDelays: readonly number[];
  #ignoredStore: () => Storage;
  #joinWait: number;
  #found = new WeakMap<Person, AcctPerson>();
  #sentGroup = new Map<string, string>();
  #received = new Map<string, { url: string; home: string; invite: Invited }>();
  #ignored = new Map<string, number>();
  #ownAcct?: Promise<MemberAcct>;
  #pushing = new Set<string>();
  #pushed = new Map<string, MemberAcct>();

  constructor(
    readonly providers: Provider[],
    private readonly env: Env,
    api = acctApi(env.fetch, env.device),
  ) {
    this.#api = api;
    this.#retryDelays = env.retryDelays || defaultRetryDelays;
    this.#ignoredStore = env.ignoredStorage || defaultIgnoredStorage;
    this.#joinWait = env.joinWaitMs || personJoinWait;
    env.wire.listener = this;
  }

  get #me() {
    return this.env.device.id;
  }

  /** What the screens start from: a sign-in when a session is live (carrying `linkFailed` when
   *  a link from Settings failed), else the login page, with a failure line when sign-in failed. */
  async start(failed: boolean, linkFailed = false): Promise<Partial<State>> {
    try {
      return { ...statePatch(await this.#find()), linkFailed: failed && linkFailed };
    } catch (e) {
      return { failed: failed || !(e instanceof AcctFailure && e.status === 401) };
    }
  }

  authorize(provider: Provider) {
    this.env.storage().setItem(signInReturnKey, 'groups');
    this.env.go(`/auth/${provider}/start`);
  }

  signIn() {
    return this.#find();
  }

  async #find(): Promise<Found> {
    const { log } = await loadOwner(this.env.crypto, this.env.idb);
    let state = await this.#api.me(log?.user);
    this.#account = state.account.id;
    this.#accountData = state.account;
    this.#ownAcct = undefined;
    this.#user = state.user;
    this.#kind = state.kind;
    if (state.kind === 'pending' && log) {
      const next = await this.#uploadAndRetry(log, state);
      if (!next) {
        return { kind: state.kind, account: accountOf(state.account), devices: [], phase: 'login' };
      }
      state = next;
      this.#kind = state.kind;
    }
    return this.#resolve(state, log);
  }

  async #uploadAndRetry(log: DeviceLog, state: AcctState) {
    if (!(await this.#absorb(log, state.entries))) return undefined;
    if (!this.env.wire.ready) return undefined;
    this.env.wire.log(log.user, log.entries);
    for (const ms of this.#retryDelays) {
      await wait(ms);
      state = await this.#api.me(log.user);
      if (state.kind !== 'pending') return state;
    }
    return state;
  }

  async #resolve(state: AcctState, log: DeviceLog | undefined): Promise<Found> {
    const base = { kind: state.kind, account: accountOf(state.account) };
    if (state.kind === 'new') return { ...base, devices: await this.#start(false) };
    if (state.kind === 'bind') return { ...base, devices: await this.#listedFor(log!) };
    if (state.kind === 'in') return this.#in(base, state, log);
    if (log) return this.#conflict(base, state, log);
    return this.#waiting(base, state);
  }

  async #conflict(base: Omit<SignIn, 'devices'>, state: AcctState, log: DeviceLog): Promise<Found> {
    this.#kind = undefined;
    const bound = await this.#verified(state.user!, state.entries, state.devices);
    const forked = state.kind === 'pending';
    return {
      ...base,
      kind: 'conflict',
      devices: await this.#listedFor(log),
      bound,
      forked,
    };
  }

  async #in(
    base: Omit<SignIn, 'devices'>,
    state: AcctState,
    log: DeviceLog | undefined,
  ): Promise<Found> {
    const verified = log
      ? (await this.#absorb(log, state.entries))
        ? log
        : undefined
      : await this.#adopt(state);
    if (!verified) return { ...base, devices: [], phase: 'timeout' };
    return { ...base, devices: await this.#listedFor(verified, state.devices) };
  }

  /** Adoption by account (contracts/envelope.md section 6). */
  async #adopt(state: AcctState) {
    const request = this.#request();
    if (!request || !live(request)) return undefined;
    const log = await DeviceLog.replay(this.env.crypto, state.user!, state.entries);
    if (!log.validDevices().some((by) => log.adopts(this.#me, by))) return undefined;
    await saveOwner(this.env.idb, log, {});
    this.#user = log.user;
    this.#remember(undefined);
    this.#announce(log);
    return log;
  }

  async #waiting(base: Omit<SignIn, 'devices'>, state: AcctState): Promise<Found> {
    const devices = await this.#verified(state.user!, state.entries, state.devices);
    const request = this.#request();
    if (!request) return { ...base, devices, pending: await this.resend() };
    const pending = await this.#pending(request);
    return { ...base, devices, pending, phase: live(request) ? undefined : 'timeout' };
  }

  async #pending({ id, deadline }: AcctLoginAnswer): Promise<Pending> {
    return { code: await loginNumber(this.env.crypto, id, this.#me), deadline };
  }

  async resend() {
    const request = await this.#api.login(this.env.self);
    this.#remember(request);
    return this.#pending(request);
  }

  #request() {
    let kept: unknown;
    try {
      kept = JSON.parse(this.env.storage().getItem(requestKey)!);
    } catch {
      // A tab that cannot keep a request, or kept no JSON, has none.
    }
    const request = v.safeParse(AcctLoginAnswer, kept);
    return request.success ? request.output : undefined;
  }

  #remember(request: AcctLoginAnswer | undefined) {
    try {
      if (request) this.env.storage().setItem(requestKey, JSON.stringify(request));
      else this.env.storage().removeItem(requestKey);
    } catch {
      // Without storage a reload of the tab ends the wait.
    }
  }

  async bind(replace: boolean) {
    const { log } = await loadOwner(this.env.crypto, this.env.idb);
    return this.#bind(log!, replace);
  }

  async #bind(log: DeviceLog, replace: boolean) {
    const state = await this.#api.bind(this.#account, log.user, replace, log.entries);
    this.#accountData = state.account;
    this.#ownAcct = undefined;
    this.#user = log.user;
    this.#kind = state.kind;
    return this.#listedFor(log, state.devices);
  }

  /** A browser that belongs to nobody writes entry 1 of a new log for itself and binds the
   *  account to it; one that has a log binds the account to that. */
  async #start(replace: boolean) {
    const owner = await loadOwner(this.env.crypto, this.env.idb);
    const log = owner.log || new DeviceLog(this.env.crypto, this.#me);
    if (!owner.log) {
      const name = `${this.env.self.device} · ${this.env.self.browser}`;
      await log.apply(await this.#sign(log, 'add', this.#me, { kind: 'browser', name }));
      await saveOwner(this.env.idb, log, {});
      this.#announce(log);
    }
    return this.#bind(log, replace);
  }

  restart() {
    return this.#start(true);
  }

  async answer(request: string, code: number | undefined) {
    const asked = this.#asked.get(request)!;
    if (code !== (await loginNumber(this.env.crypto, asked.id, asked.k))) {
      await this.#api.deny(request);
      return false;
    }
    const name = `${asked.device} · ${asked.browser}`;
    await this.#append('add', asked.k, { kind: 'browser', name });
    return true;
  }

  async remove(device: string) {
    if (device === this.#me) {
      await this.signOut(true);
      return [];
    }
    await this.#append('revoke', device, {});
    return this.#shown;
  }

  async signOut(removeThis: boolean) {
    if (removeThis) {
      this.#leaving = true;
      try {
        await this.#append('revoke', this.#me, {});
        await this.#api.logout();
      } catch (e) {
        this.#leaving = false;
        throw e;
      }
      this.#kind = undefined;
      await forget(this.env.idb);
      this.env.reload();
      return;
    }
    await this.#api.logout();
    this.#kind = undefined;
    this.#user = undefined;
    this.#accountData = undefined;
    this.#ownAcct = undefined;
    this.#received.clear();
    this.#sentGroup.clear();
    this.#pushed.clear();
  }

  link(provider: Provider): Promise<Account> {
    this.env.storage().setItem(signInReturnKey, 'settings');
    this.env.go(`/auth/${provider}/start?link=1`);
    return new Promise(() => {});
  }

  async admitted() {
    const found = await this.#find();
    if (found.kind !== 'in') throw new Error(`account: ${found.kind}, not in`);
    return { account: found.account, devices: found.devices };
  }

  async find(query: string): Promise<Person | undefined> {
    const parsed = parseLookup(query);
    if (!parsed) return undefined;
    const found = await this.#api.lookup(parsed[0], parsed[1]);
    if (!found) return undefined;
    const person: Person = {
      name: found.name,
      avatar: lookupAvatar(found.avatar),
      login: loginOf(found.provider, found.handle ?? parsed[1]),
    };
    this.#found.set(person, found);
    return person;
  }

  async invite(g: string, person: Person): Promise<SentInvite> {
    const home = this.#homeOf(g)!;
    const found = this.#found.get(person)!;
    const avatarUrl = lookupAvatar(found.avatar);
    const avatar = avatarUrl ? await this.#encodeAvatar(avatarUrl) : undefined;
    const acct = acctOf(found.provider, found.handle, avatar);
    const id = newId();
    const answer = await home.command(
      {
        t: 'invite',
        g,
        op: 'person',
        user: found.user,
        devs: found.devs.slice(0, 16),
        name: [...found.name].slice(0, 64).join(''),
        acct,
      },
      id,
    );
    if (answer.err) throw new InviteRefused(answer.err.code);
    this.#sentGroup.set(id, g);
    return { id, g, user: found.user, person: { ...person, avatar }, expires: answer.expires! };
  }

  async list(g: string): Promise<SentInvite[]> {
    const home = this.#homeOf(g);
    if (!home) return [];
    const answer = await home.command({ t: 'invite', g, op: 'list' });
    if (answer.err) throw new InviteRefused(answer.err.code);
    const list = (answer.invites ?? []).map((inv) => sentOf(g, inv));
    for (const inv of list) this.#sentGroup.set(inv.id, g);
    return list;
  }

  async withdraw(id: string) {
    const g = this.#sentGroup.get(id);
    const home = g ? this.#homeOf(g) : undefined;
    if (!home) return;
    const answer = await home.command({ t: 'invite', g: g!, op: 'off', id });
    if (answer.err) throw new InviteRefused(answer.err.code);
    this.#sentGroup.delete(id);
  }

  async accept(id: string, name: string, signal?: AbortSignal) {
    const entry = this.#received.get(id);
    if (!entry || entry.invite.expires <= Date.now()) throw new InviteRefused('expired');
    const race = joinRace(signal, this.#joinWait);
    try {
      const inv: Invitation = { g: entry.invite.g, home: entry.home, url: entry.url };
      const { g } = await this.env.join!(inv, name, race.signal);
      this.#received.delete(id);
      return g;
    } catch (error) {
      throw joinFailure(error, Boolean(signal?.aborted), race.timedOut());
    } finally {
      race.stop();
    }
  }

  async ignore(id: string) {
    const expires = this.#received.get(id)?.invite.expires ?? Date.now() + 7 * 86_400_000;
    const next = { ...this.#ignoredMap(), [id]: expires };
    this.#ignored.set(id, expires);
    writeIgnored(this.#ignoredStore, next);
    this.#received.delete(id);
  }

  #ignoredMap() {
    const now = Date.now();
    const kept = readIgnored(this.#ignoredStore, now);
    for (const [id, exp] of this.#ignored) {
      if (exp > now) kept[id] = exp;
    }
    return kept;
  }

  #wantsInvite(invite: Invited) {
    return this.#kind === 'in' && invite.to === this.#me && invite.expires > Date.now();
  }

  invited(url: string, home: string, invite: Invited) {
    if (!this.#wantsInvite(invite) || this.#received.has(invite.id)) return;
    if (invite.id in this.#ignoredMap() || this.#homeOf(invite.g)) return;
    this.#received.set(invite.id, { url, home, invite });
    this.heard!.received({
      id: invite.id,
      g: invite.g,
      from: clip(invite.by, 40),
      group: clip(invite.name, 80),
      expires: invite.expires,
    });
  }

  known(id: string): Known | undefined {
    for (const home of this.#homes()) {
      for (const group of home.groups) {
        const person = group.members.find(
          (m): m is HumanMemberRow => m.kind === 'human' && m.user === id && Boolean(m.acct),
        );
        if (person?.acct) {
          return {
            avatar: isRowAvatar(person.acct.avatar) ? person.acct.avatar : undefined,
            login: loginOf(person.acct.provider, person.acct.handle),
          };
        }
      }
    }
    return undefined;
  }

  sync(homes: readonly unknown[]) {
    if (this.#kind !== 'in' || !this.#user) return;
    const targets = ownTargets(homes as readonly AccountHome[], this.#user);
    if (targets.length) void this.#syncOwn(targets);
  }

  async #syncOwn(targets: { home: AccountHome; g: string; mine: HumanMemberRow }[]) {
    const want = await this.#myAcct();
    for (const { home, g, mine } of targets) {
      const key = `${g}:${mine.id}`;
      const next = acctForRow(want, mine.acct);
      if (this.#skipSync(key, mine.acct, next)) continue;
      this.#pushSync(home, g, mine.id, key, next);
    }
  }

  #skipSync(key: string, cur: MemberAcct | undefined, next: MemberAcct) {
    return this.#pushing.has(key) || sameAcct(cur, next) || sameAcct(this.#pushed.get(key), next);
  }

  #pushSync(home: AccountHome, g: string, id: string, key: string, acct: MemberAcct) {
    this.#pushing.add(key);
    void home
      .command({ t: 'member', g, op: 'set', id, acct })
      .then((answer) => {
        if (!answer.err) this.#pushed.set(key, acct);
      })
      .finally(() => this.#pushing.delete(key));
  }

  #myAcct() {
    this.#ownAcct ??= (async () => {
      const { logins, avatar: url } = this.#accountData!;
      const avatar = url ? await this.#encodeAvatar(url) : undefined;
      return acctOf(logins[0].provider, logins[0].handle, avatar);
    })();
    return this.#ownAcct;
  }

  #homes() {
    return this.env.homes!();
  }

  #homeOf(g: string) {
    return this.#homes().find((home) => home.groups.some((group) => group.g === g));
  }

  #encodeAvatar(url: string) {
    return (this.env.avatar ?? ((at: string) => encodeAvatar(this.env.fetch, at)))(url);
  }

  ready() {
    void loadOwner(this.env.crypto, this.env.idb).then(({ log }) => {
      this.#announce(log);
      if (this.#kind !== 'pending') return;
      if (log) void this.#reconcileLog();
      else void this.#settle();
    });
  }

  hear(frame: Devlog | RVLogin | RVLoginDone) {
    if (frame.t === 'login') void this.#ask(frame);
    else if (frame.t === 'devlog') this.#take(frame);
    else if (frame.id === this.#request()?.id) void this.#done(frame);
  }

  async #ask(frame: RVLogin) {
    if (this.#kind !== 'in') return;
    const { log } = await loadOwner(this.env.crypto, this.env.idb);
    if (frame.user !== log!.user) return;
    const number = await loginNumber(this.env.crypto, frame.id, frame.k);
    this.#asked.set(frame.id, frame);
    this.heard!.request({
      id: frame.id,
      device: frame.device,
      browser: frame.browser,
      place: frame.zone,
      at: frame.at,
      fingerprint: await fingerprint(this.env.crypto, decode(frame.k)!),
      choices: choicesOf(number, this.env.random),
    });
  }

  async #done(frame: RVLoginDone) {
    if (frame.ok) return this.#settle();
    this.#remember(undefined);
    this.heard!.settled('denied');
  }

  async #settle() {
    const state = await this.#api.me(undefined);
    if (state.kind !== 'in') return;
    this.#account = state.account.id;
    this.#kind = state.kind;
    const log = await this.#adopt(state);
    if (!log) return;
    this.heard!.devices(await this.#listedFor(log, state.devices));
    this.heard!.settled('confirmed');
  }

  async #reconcileLog() {
    this.heard!.state(statePatch(await this.#find()));
  }

  /** One frame after the other: each reads the stored log and writes it back, and the next frame
   *  may go on from it. */
  #take(frame: Devlog) {
    const take = () => this.#devlog(frame);
    this.#taken = this.#taken.then(take, take);
  }

  async #devlog(frame: Devlog) {
    if (this.#leaving) return;
    const { log } = await loadOwner(this.env.crypto, this.env.idb);
    if (frame.user !== log?.user) return;
    if (!(await this.#absorb(log, frame.entries))) return;
    // This one asks the service, and no frame waits for its answer.
    if (this.#kind === 'pending') void this.#reconcileLog();
    else await this.refreshDevices(log);
  }

  /** Rebuilds the shown device list from a verified owner log and notifies subscribers. */
  async refreshDevices(log: DeviceLog) {
    if (log.user !== this.#user || !this.heard) return;
    this.heard.devices(await this.#listedFor(log));
  }

  /** Applies entries to the owner's log and passes on the ones it accepts; leaves the person
   *  when they revoke this browser, whether or not this call changed the log. */
  async #absorb(log: DeviceLog, entries: Envelope[]) {
    if (await appendEntries(log, entries)) await this.#keep(log, entries);
    if (log.valid(this.#me)) return true;
    await forget(this.env.idb);
    this.env.reload();
    return false;
  }

  async #keep(log: DeviceLog, entries: Envelope[]) {
    const { addrs } = await loadOwner(this.env.crypto, this.env.idb);
    await saveOwner(this.env.idb, log, addrs);
    await this.env.wire.apply({ t: 'devlog', user: log.user, entries });
  }

  /** Signs an entry of the owner's log and sends it as every entry travels: to the nodes and
   *  homes of the open session, and to the service. */
  async #append(op: 'add' | 'revoke', dev: string, named: { kind?: string; name?: string }) {
    const { log } = await loadOwner(this.env.crypto, this.env.idb);
    const env = await this.#sign(log!, op, dev, named);
    await log!.apply(env);
    await this.#keep(log!, [env]);
    this.env.wire.log(log!.user, [env]);
    await this.refreshDevices(log!);
  }

  #sign(log: DeviceLog, op: string, dev: string, named: { kind?: string; name?: string }) {
    const n = encode(this.env.crypto.getRandomValues(new Uint8Array(16)));
    const ver = log.entries.length + 1;
    const user = log.user;
    return this.env.device.sign(
      JSON.stringify({ t: 'device', n, ts: Date.now(), user, ver, op, dev, ...named }),
    );
  }

  #announce(log: DeviceLog | undefined) {
    this.env.wire.acct(log?.user);
    if (log) this.env.wire.log(log.user, log.entries);
  }

  #listedFor(log: DeviceLog, devices?: AcctDevice[]) {
    if (devices) this.#serverDevices = devices;
    const byId = new Map(this.#serverDevices?.map((d) => [d.dev, d]));
    return this.#listed(
      log.entries,
      log.validDevices().map((dev) => byId.get(dev) || { dev, online: dev === this.#me }),
    );
  }

  async #verified(user: string, entries: Envelope[], devices: AcctDevice[]) {
    return this.#listedFor(await DeviceLog.replay(this.env.crypto, user, entries), devices);
  }

  /** Devices as the screens show them: kind and name from a verified log, the system for the
   *  owner's own computers only. */
  async #listed(entries: Envelope[], devices: AcctDevice[]) {
    const added = new Map(entries.map(entryOf).map((e) => [e.dev, e]));
    this.#shown = await Promise.all(
      devices.map(async ({ dev, online, seen }) => ({
        id: dev,
        kind: added.get(dev)!.kind as AccountDevice['kind'],
        name: added.get(dev)!.name!,
        os: this.env.os(dev),
        online,
        seen: seen || 0,
        fingerprint: await fingerprint(this.env.crypto, decode(dev)!),
        self: dev === this.#me,
      })),
    );
    return this.#shown;
  }
}
