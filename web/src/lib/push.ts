// Browser Web Push capability checks, per-home VAPID key pair persistence in IndexedDB,
// per-home PushManager subscription lifecycle, and sending `push` commands to connected homes
// (planning/contracts/commands.md section 1.7; planning/contracts/storage.md section 5).
import type { Home } from './groups.svelte';
import { runTx } from './idbtx';
import { decode, encode, keep, type KeyStore } from './identity';
import { preference, prefs, type Lang, type Preference } from './prefs.svelte';
import type * as p from './proto';

/** The seven reminder event kinds of `commands.md` section 1.7 and `step-2/confirm.md` section 5,
 *  in wire-example order. */
export const reminderKinds = [
  'mention',
  'approval',
  'decision',
  'brief',
  'confirm',
  'done',
  'meeting',
] as const;
export type ReminderKind = (typeof reminderKinds)[number];

/** How this browser currently stands with Web Push notifications. */
export type PushState = 'allowed' | 'off' | 'denied' | 'ios' | 'unsupported';

export interface VapidKeys {
  pub: string;
  priv: string;
}

export interface BrowserPushSub {
  readonly endpoint: string;
  readonly options: { readonly applicationServerKey: ArrayBuffer | null };
  getKey(name: 'p256dh' | 'auth'): ArrayBuffer | null;
  unsubscribe(): Promise<boolean>;
}

export interface BrowserPushReg {
  readonly scope: string;
  readonly pushManager: {
    getSubscription(): Promise<BrowserPushSub | null>;
    subscribe(options: {
      userVisibleOnly: true;
      applicationServerKey: Uint8Array<ArrayBuffer>;
    }): Promise<BrowserPushSub>;
  };
  unregister(): Promise<boolean>;
}

export interface PushEnv extends KeyStore {
  navigator: {
    readonly userAgent: string;
    readonly maxTouchPoints?: number;
    readonly standalone?: boolean;
  };
  matchMedia(query: string): { readonly matches: boolean };
  serviceWorker?: {
    register(scriptURL: string, options?: { scope: string }): Promise<BrowserPushReg>;
    getRegistrations(): Promise<readonly BrowserPushReg[]>;
  };
  PushManager?: unknown;
  Notification?: {
    readonly permission: NotificationPermission;
    requestPermission(): Promise<NotificationPermission>;
  };
}

const ecdsaP256 = { name: 'ECDSA', namedCurve: 'P-256' } as const;
const legacyVapidKey = 'vapid';
const pushGroupsKey = 'push-groups';

const vapidKey = (device: string) => `vapid:${device}`;

/** Default browser environment used in production and integration tests. */
export function defaultPushEnv(): PushEnv {
  return {
    crypto,
    idb: () => indexedDB,
    navigator: navigator as PushEnv['navigator'],
    matchMedia: (query) => matchMedia(query),
    serviceWorker: navigator.serviceWorker as PushEnv['serviceWorker'],
    PushManager: (globalThis as { PushManager?: unknown }).PushManager,
    Notification: (globalThis as { Notification?: PushEnv['Notification'] }).Notification,
  };
}

/** True on iPhone, iPod, iPad, and iPadOS reporting a desktop Macintosh user agent with touch. */
export function isIosDevice(nav: { userAgent: string; maxTouchPoints?: number }): boolean {
  if (/iPad|iPhone|iPod/.test(nav.userAgent)) return true;
  return /Macintosh/.test(nav.userAgent) && (nav.maxTouchPoints ?? 0) > 1;
}

/** True when opened as an installed Home Screen / standalone web application. */
export function isStandaloneMode(env: Pick<PushEnv, 'navigator' | 'matchMedia'>): boolean {
  return (
    env.navigator.standalone === true ||
    ['(display-mode: standalone)', '(display-mode: minimal-ui)', '(display-mode: fullscreen)'].some(
      (query) => env.matchMedia(query).matches,
    )
  );
}

function hasPushApi(env: PushEnv): boolean {
  return Boolean(env.serviceWorker && env.PushManager && env.Notification);
}

function permissionState(permission: NotificationPermission, enabled: boolean): PushState {
  if (permission === 'denied') return 'denied';
  return enabled && permission === 'granted' ? 'allowed' : 'off';
}

/** Classifies whether Web Push can be used in `env`, or why it cannot yet. */
export function inspectPushState(env: PushEnv, enabled: boolean): PushState {
  if (isIosDevice(env.navigator) && !isStandaloneMode(env)) return 'ios';
  if (!hasPushApi(env)) return 'unsupported';
  return permissionState(env.Notification!.permission, enabled);
}

/** Loads the P-256 VAPID key pair for `device` from IndexedDB, creating it once if absent. */
export async function loadVapid({ crypto, idb }: KeyStore, device: string): Promise<VapidKeys> {
  const pair = await crypto.subtle.generateKey(ecdsaP256, true, ['sign', 'verify']);
  const pub = encode(new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey)));
  const jwk = await crypto.subtle.exportKey('jwk', pair.privateKey);
  return keep(idb, vapidKey(device), { pub, priv: jwk.d! });
}

function sameBytes(actual: ArrayBuffer | null, expected: Uint8Array): boolean {
  if (!actual || actual.byteLength !== expected.length) return false;
  const view = new Uint8Array(actual);
  return view.every((byte, i) => byte === expected[i]);
}

function readSubscription(sub: BrowserPushSub): p.PushOn['sub'] {
  return {
    endpoint: sub.endpoint,
    p256dh: encode(new Uint8Array(sub.getKey('p256dh')!)),
    auth: encode(new Uint8Array(sub.getKey('auth')!)),
  };
}

/** Registers `./sw.js` at `./push/<device>/` and returns that home's subscription and VAPID keys. */
export async function ensurePushSubscription(
  env: PushEnv,
  lang: Lang,
  device: string,
): Promise<{ sub: p.PushOn['sub']; vapid: VapidKeys }> {
  const encoded = encodeURIComponent(device);
  const reg = await env.serviceWorker!.register(
    `./sw.js?lang=${encodeURIComponent(lang)}&home=${encoded}`,
    { scope: `./push/${encoded}/` },
  );
  const vapid = await loadVapid(env, device);
  const serverKey = decode(vapid.pub)!;
  let sub = await reg.pushManager.getSubscription();
  if (sub && !sameBytes(sub.options.applicationServerKey, serverKey)) {
    await sub.unsubscribe();
    sub = null;
  }
  if (!sub) {
    sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: serverKey,
    });
  }
  return { sub: readSubscription(sub), vapid };
}

function buildHomeGroups(
  homes: readonly Home[],
  prev: Record<string, string[]>,
): Record<string, string[]> {
  const next: Record<string, string[]> = { ...prev };
  for (const home of homes) {
    if (home.groups.length > 0) next[home.device] = home.groups.map((grp) => grp.g);
    else if (home.ctl) delete next[home.device];
  }
  return next;
}

/** Writes `push-groups` (`{ <device>: [g, ...] }`) into IndexedDB when it changes. */
export function syncHomeGroups(
  idb: () => IDBFactory,
  homes: readonly Home[],
): Promise<Record<string, string[]>> {
  return runTx(idb, 'readwrite', undefined, (store, set) => {
    const req = store.get(pushGroupsKey);
    req.onsuccess = () => {
      const prev = (req.result ?? {}) as Record<string, string[]>;
      const next = buildHomeGroups(homes, prev);
      if (JSON.stringify(prev) !== JSON.stringify(next)) store.put(next, pushGroupsKey);
      set(next);
    };
  });
}

function scopeDevice(full: string, root: string): string | undefined {
  const prefix = `${root}push/`;
  if (!full.startsWith(prefix) || !full.endsWith('/')) return undefined;
  const rest = full.slice(prefix.length, -1);
  return rest ? decodeURIComponent(rest) : undefined;
}

async function dropReg(reg: BrowserPushReg): Promise<void> {
  const sub = await reg.pushManager.getSubscription();
  await sub?.unsubscribe();
  await reg.unregister();
}

async function deleteStoredKeys(idb: () => IDBFactory, names: Iterable<string>): Promise<void> {
  const present = await runTx<string[]>(idb, 'readonly', undefined, (store, set) => {
    const found: string[] = [];
    set(found);
    for (const name of names) {
      const req = store.get(name);
      req.onsuccess = () => {
        if (req.result !== undefined) found.push(name);
      };
    }
  });
  if (!present.length) return;
  await runTx<void>(idb, 'readwrite', undefined, (store) => {
    for (const name of present) store.delete(name);
  });
}

function keepsDevice(homes: readonly Home[], device: string): boolean {
  const home = homes.find((item) => item.device === device);
  return !home || !home.ctl || home.groups.length > 0;
}

async function prunePushState(
  env: PushEnv,
  shouldDrop: (device: string) => boolean,
  dropRoot: boolean,
  clearGroups: boolean,
): Promise<void> {
  const root = new URL('./', location.href).href;
  const obsolete = new Set<string>();
  if (dropRoot) obsolete.add(legacyVapidKey);
  if (clearGroups) obsolete.add(pushGroupsKey);
  for (const reg of await env.serviceWorker!.getRegistrations()) {
    const full = new URL(reg.scope, root).href;
    const device = scopeDevice(full, root);
    if (full === root && dropRoot) await dropReg(reg);
    else if (device && shouldDrop(device)) {
      await dropReg(reg);
      obsolete.add(vapidKey(device));
    }
  }
  await deleteStoredKeys(env.idb, obsolete);
}

/** Unsubscribes and unregisters all per-home and legacy root push registrations and clears their
 *  stored VAPID keys and group map. */
export async function dropPushSubscription(env: PushEnv): Promise<void> {
  if (!env.serviceWorker) return;
  await prunePushState(env, () => true, true, true);
}

function connectedGroupHomes(homes: readonly Home[]) {
  return homes.filter((home) => home.ctl !== undefined && home.groups.length > 0);
}

async function subscribeHomes(
  active: readonly Home[],
  env: PushEnv,
  lang: Lang,
): Promise<Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>> {
  const subs = new Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>();
  for (const home of active) {
    subs.set(home, await ensurePushSubscription(env, lang, home.device));
  }
  return subs;
}

async function requestPushPermission(env: PushEnv): Promise<'granted' | 'denied' | 'dismissed'> {
  if (env.Notification!.permission === 'granted') return 'granted';
  const perm = await env.Notification!.requestPermission();
  return perm === 'granted' ? 'granted' : perm === 'denied' ? 'denied' : 'dismissed';
}

/** Manages browser reminder preferences and synchronises per-home `push` commands across homes. */
export class Reminders {
  readonly #enabled: Preference<'off' | 'on'>;
  readonly #kinds: Record<ReminderKind, Preference<'on' | 'off'>>;
  #sent = new WeakMap<Home, { ctl: p.Ctl; spec: string }>();
  // Enabling, syncing and disabling run one at a time. A sync still subscribing when reminders
  // are turned off would register its scope again and send `on` after `off`, and two syncs at
  // once would both send the same `on`.
  #turn: Promise<unknown> = Promise.resolve();

  #inTurn<T>(work: () => Promise<T>): Promise<T> {
    const done = this.#turn.then(work);
    this.#turn = done.catch(() => {});
    return done;
  }

  constructor() {
    this.#enabled = preference('reminder', ['off', 'on'] as const, 'off');
    this.#kinds = {
      mention: preference('reminder-mention', ['on', 'off'] as const, 'on'),
      approval: preference('reminder-approval', ['on', 'off'] as const, 'on'),
      decision: preference('reminder-decision', ['on', 'off'] as const, 'on'),
      brief: preference('reminder-brief', ['on', 'off'] as const, 'on'),
      confirm: preference('reminder-confirm', ['on', 'off'] as const, 'on'),
      done: preference('reminder-done', ['on', 'off'] as const, 'on'),
      meeting: preference('reminder-meeting', ['on', 'off'] as const, 'on'),
    };
  }

  /** Whether the person chose to turn browser reminders on. */
  get enabled(): boolean {
    return this.#enabled.value === 'on';
  }

  /** Whether `kind` is selected under "Notify me when". */
  hasKind(kind: ReminderKind): boolean {
    return this.#kinds[kind].value === 'on';
  }

  /** The enabled reminder event kinds in wire order. */
  get activeKinds(): ReminderKind[] {
    return reminderKinds.filter((kind) => this.hasKind(kind));
  }

  /** Current capability and permission state for `env`. */
  state(env: PushEnv = defaultPushEnv()): PushState {
    return inspectPushState(env, this.enabled);
  }

  /** Requests permission if needed, subscribes per home, enables reminders, and syncs homes. The
   *  permission is asked at once, while the click that asks still counts as the person's. */
  async enable(
    homes: readonly Home[],
    env: PushEnv = defaultPushEnv(),
  ): Promise<{ ok: true } | { code: string }> {
    if (inspectPushState(env, false) !== 'off') return { code: 'unsupported' };
    const perm = await requestPushPermission(env);
    if (perm !== 'granted') return { code: perm };
    return this.#inTurn(() => this.#enable(homes, env));
  }

  async #enable(homes: readonly Home[], env: PushEnv): Promise<{ ok: true } | { code: string }> {
    const active = connectedGroupHomes(homes);
    let subs: Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>;
    try {
      subs = await subscribeHomes(active, env, prefs.lang);
      await syncHomeGroups(env.idb, homes);
    } catch {
      await dropPushSubscription(env).catch(() => {});
      return { code: 'subscribe_failed' };
    }
    this.#enabled.value = 'on';
    return this.#finishSync(homes, active, subs, env);
  }

  /** Disables reminders, unsubscribes all scopes in this browser, and sends `{ off: true }`. */
  disable(
    homes: readonly Home[],
    env: PushEnv = defaultPushEnv(),
  ): Promise<{ ok: true } | { code: string }> {
    return this.#inTurn(() => this.#disable(homes, env));
  }

  async #disable(homes: readonly Home[], env: PushEnv): Promise<{ ok: true } | { code: string }> {
    this.#enabled.value = 'off';
    this.#sent = new WeakMap();
    await dropPushSubscription(env).catch(() => {});
    let failed: string | undefined;
    for (const home of connectedGroupHomes(homes)) {
      const answer = await home.command({ t: 'push', g: home.groups[0].g, off: true });
      if (answer.err) failed ??= answer.err.code;
    }
    return failed ? { code: failed } : { ok: true };
  }

  /** Updates one reminder event kind and re-sends `push` to connected homes while enabled. */
  async setKind(
    kind: ReminderKind,
    checked: boolean,
    homes: readonly Home[],
    env: PushEnv = defaultPushEnv(),
  ): Promise<{ ok: true } | { code: string }> {
    this.#kinds[kind].value = checked ? 'on' : 'off';
    return this.sync(homes, env);
  }

  /** Ensures every connected home with a group holds its own subscription, VAPID key, and `on`,
   *  prunes homes with no remaining groups, and migrates any legacy root subscription. */
  sync(
    homes: readonly Home[],
    env: PushEnv = defaultPushEnv(),
    lang: Lang = prefs.lang,
  ): Promise<{ ok: true } | { code: string }> {
    return this.#inTurn(() => this.#sync(homes, env, lang));
  }

  async #sync(
    homes: readonly Home[],
    env: PushEnv,
    lang: Lang,
  ): Promise<{ ok: true } | { code: string }> {
    if (inspectPushState(env, this.enabled) !== 'allowed') return { ok: true };
    const active = connectedGroupHomes(homes);
    let subs: Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>;
    try {
      subs = await subscribeHomes(active, env, lang);
      await syncHomeGroups(env.idb, homes);
    } catch {
      return { code: 'subscribe_failed' };
    }
    return this.#finishSync(homes, active, subs, env);
  }

  async #finishSync(
    homes: readonly Home[],
    active: readonly Home[],
    subs: Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>,
    env: PushEnv,
  ): Promise<{ ok: true } | { code: string }> {
    const result = await this.#pushOnAll(active, subs, this.activeKinds);
    const dropRoot = 'ok' in result && homes.some((home) => Boolean(home.ctl));
    await prunePushState(env, (device) => !keepsDevice(homes, device), dropRoot, false);
    return result;
  }

  async #pushOnAll(
    active: readonly Home[],
    subs: Map<Home, { sub: p.PushOn['sub']; vapid: VapidKeys }>,
    on: ReminderKind[],
  ): Promise<{ ok: true } | { code: string }> {
    let failed: string | undefined;
    for (const home of active) {
      const { sub, vapid } = subs.get(home)!;
      const err = await this.#pushHome(home, sub, vapid, on);
      failed ??= err;
    }
    return failed ? { code: failed } : { ok: true };
  }

  async #pushHome(
    home: Home,
    sub: p.PushOn['sub'],
    vapid: VapidKeys,
    on: ReminderKind[],
  ): Promise<string | undefined> {
    const ctl = home.ctl!;
    const spec = JSON.stringify({ sub, vapid, on });
    const last = this.#sent.get(home);
    if (last?.ctl === ctl && last.spec === spec) return undefined;
    const answer = await home.command({ t: 'push', g: home.groups[0].g, sub, vapid, on });
    if (answer.err) return answer.err.code;
    if (home.ctl === ctl) this.#sent.set(home, { ctl, spec });
    return undefined;
  }
}

export const reminders = new Reminders();
