import 'fake-indexeddb/auto';
import { createECDH } from 'node:crypto';
import { IDBFactory } from 'fake-indexeddb';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { Home } from './groups.svelte';
import { runTx } from './idbtx';
import { decode, encode } from './identity';
import { goldens } from './mock';
import { preference, prefs } from './prefs.svelte';
import * as p from './proto';
import {
  defaultPushEnv,
  dropPushSubscription,
  ensurePushSubscription,
  inspectPushState,
  loadVapid,
  reminderKinds,
  Reminders,
  syncHomeGroups,
  type BrowserPushReg,
  type BrowserPushSub,
  type PushEnv,
} from './push';

const sampleGroup = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const secondGroup = 'DrtCn6htSBwmMPrFPbHJHA';
const p256dhBytes = Uint8Array.from({ length: 65 }, (_, i) => (i === 0 ? 4 : i + 1));
const authBytes = Uint8Array.from({ length: 16 }, (_, i) => i + 10);

function readIdbKey(idb: IDBFactory, name: string): Promise<unknown> {
  return runTx<unknown>(
    () => idb,
    'readonly',
    undefined,
    (store, set) => {
      const req = store.get(name);
      req.onsuccess = () => set(req.result);
    },
  );
}

function writeIdbKey(idb: IDBFactory, name: string, value: unknown): Promise<void> {
  return runTx<void>(
    () => idb,
    'readwrite',
    undefined,
    (store, set) => {
      store.put(value, name);
      set(undefined);
    },
  );
}

interface SubOverrides {
  endpoint?: string;
  p256dh?: ArrayBuffer | null;
  auth?: ArrayBuffer | null;
  onUnsubscribe?: () => void;
}

function makeSub(serverKey: ArrayBuffer | null, opts: SubOverrides = {}) {
  const keys = {
    p256dh: opts.p256dh === undefined ? p256dhBytes.slice().buffer : opts.p256dh,
    auth: opts.auth === undefined ? authBytes.slice().buffer : opts.auth,
  };
  let unsubscribed = 0;
  const sub: BrowserPushSub & { readonly unsubscribed: number } = {
    endpoint: opts.endpoint ?? 'https://push.example/send/sub-1',
    options: { applicationServerKey: serverKey },
    get unsubscribed() {
      return unsubscribed;
    },
    getKey: (name) => keys[name],
    unsubscribe: vi.fn(async () => {
      unsubscribed += 1;
      opts.onUnsubscribe?.();
      return true;
    }),
  };
  return sub;
}

interface FakeReg extends BrowserPushReg {
  readonly scope: string;
  readonly unregistered: number;
  readonly activeSub: BrowserPushSub | null;
  unregister(): Promise<boolean>;
}

interface EnvOptions {
  userAgent: string;
  maxTouchPoints?: number;
  standalone?: boolean;
  standaloneMedia: boolean;
  permission: NotificationPermission;
  requestResult: NotificationPermission;
  withSw: boolean;
  withPushManager: boolean;
  withNotification: boolean;
  existingSub: BrowserPushSub | null;
  createdSub?: (key: Uint8Array<ArrayBuffer>, scope: string) => BrowserPushSub;
  idb?: () => IDBFactory;
}

const defaultEnvOptions: EnvOptions = {
  userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)',
  standaloneMedia: false,
  permission: 'granted',
  requestResult: 'granted',
  withSw: true,
  withPushManager: true,
  withNotification: true,
  existingSub: null,
};

function makeEnv(opts: Partial<EnvOptions> = {}) {
  const cfg = { ...defaultEnvOptions, ...opts };
  const fallbackIdb = new IDBFactory();
  const idb = cfg.idb ?? (() => fallbackIdb);
  let currentPerm = cfg.permission;
  let subSeq = 0;
  const registered: { url: string; scope?: string }[] = [];
  const subscribeCalls: {
    scope: string;
    userVisibleOnly: true;
    applicationServerKey: Uint8Array<ArrayBuffer>;
  }[] = [];
  const regs = new Map<string, FakeReg>();

  const buildSub = (key: Uint8Array<ArrayBuffer>, scope: string) => {
    if (cfg.createdSub) return cfg.createdSub(key, scope);
    subSeq += 1;
    return makeSub(key.slice().buffer, {
      endpoint: `https://push.example/send/sub-${subSeq}`,
    });
  };

  function makePushReg(scope: string, initial: BrowserPushSub | null): FakeReg {
    let activeSub = initial;
    let unregistered = 0;
    return {
      scope,
      get unregistered() {
        return unregistered;
      },
      get activeSub() {
        return activeSub;
      },
      pushManager: {
        getSubscription: vi.fn(async () => activeSub),
        subscribe: vi.fn(async (call) => {
          subscribeCalls.push({ scope, ...call });
          activeSub = buildSub(call.applicationServerKey, scope);
          return activeSub;
        }),
      },
      unregister: vi.fn(async () => {
        unregistered += 1;
        return regs.delete(scope);
      }),
    };
  }

  function seedReg(scope: string, initial: BrowserPushSub | null): FakeReg {
    const full = new URL(scope, location.href).href;
    const reg = makePushReg(full, initial);
    regs.set(full, reg);
    return reg;
  }

  if (cfg.existingSub !== null) {
    seedReg('./', cfg.existingSub);
  }

  const requestPermission = vi.fn(async () => {
    currentPerm = cfg.requestResult;
    return currentPerm;
  });

  const sw: PushEnv['serviceWorker'] = {
    register: vi.fn(async (url: string, options?: { scope: string }) => {
      registered.push({ url, scope: options?.scope });
      const full = new URL(options?.scope ?? './', location.href).href;
      let reg = regs.get(full);
      if (!reg) {
        reg = makePushReg(full, cfg.existingSub);
        regs.set(full, reg);
      }
      return reg;
    }),
    getRegistrations: vi.fn(async () => [...regs.values()]),
  };

  const notif: PushEnv['Notification'] = {
    get permission() {
      return currentPerm;
    },
    requestPermission,
  };

  const env: PushEnv = {
    crypto,
    idb,
    navigator: {
      userAgent: cfg.userAgent,
      maxTouchPoints: cfg.maxTouchPoints,
      standalone: cfg.standalone,
    },
    matchMedia: vi.fn((query: string) => ({
      matches: query === '(display-mode: standalone)' && cfg.standaloneMedia,
    })),
    serviceWorker: cfg.withSw ? sw : undefined,
    PushManager: cfg.withPushManager ? class {} : undefined,
    Notification: cfg.withNotification ? notif : undefined,
  };

  return { env, idb, regs, seedReg, registered, subscribeCalls, requestPermission };
}

let deviceSeq = 0;

function makeHomeRig(
  groups: string[] = [sampleGroup],
  online = true,
  device = `dev-${(deviceSeq += 1)}`,
) {
  const sign = async (payload: string) => ({ p: payload, k: 'browser-dev', s: 'sig' });
  const home = new Home({ user: 'user-1', sign });
  home.device = device;
  const sent: Record<string, unknown>[] = [];
  let refuseCode: string | undefined;
  let currentGroups = [...groups];
  let link = home.connect();

  const makeCtl = (): p.Ctl =>
    ({
      request: async (req: { t: string; g?: string; env?: p.Envelope }) => {
        if (req.t === 'cmd' && req.env) {
          sent.push(JSON.parse(req.env.p) as Record<string, unknown>);
          return refuseCode
            ? { re: 1, err: { code: refuseCode, msg: 'refused' } }
            : { re: 1, ok: true };
        }
        if (req.t === 'sync' && req.g && !currentGroups.includes(req.g)) {
          return { re: 1, err: { code: 'not_found', msg: 'gone' } };
        }
        return { t: 'synced', re: 1, ok: true, g: currentGroups[0] ?? sampleGroup, seq: 0 };
      },
    }) as p.Ctl;

  const welcome = (): p.Welcome => ({
    ...p.decode(p.Welcome, goldens.welcome),
    device,
    groups: currentGroups.map((g, idx) => ({ g, name: `Group ${idx + 1}`, seq: 0 })),
  });

  let ctl = makeCtl();
  if (online) link.online(ctl, welcome());

  return {
    home,
    device,
    sent,
    setRefuse(code: string | undefined) {
      refuseCode = code;
    },
    setGroups(next: string[]) {
      currentGroups = [...next];
      if (home.ctl) {
        link.push({
          t: 'groups',
          groups: currentGroups.map((g, idx) => ({ g, name: `Group ${idx + 1}`, seq: 0 })),
        });
      }
    },
    drop: () => link.offline(),
    reconnect() {
      link = home.connect();
      ctl = makeCtl();
      link.online(ctl, welcome());
    },
    resume() {
      link = home.connect();
      link.online(ctl, welcome());
    },
  };
}

describe('reminderKinds and defaultPushEnv', () => {
  it('lists the seven reminder event kinds and reads browser globals lazily', () => {
    expect(reminderKinds).toEqual([
      'mention',
      'approval',
      'decision',
      'brief',
      'confirm',
      'done',
      'meeting',
    ]);
    const env = defaultPushEnv();
    expect(env.crypto).toBe(crypto);
    expect(env.idb()).toBe(indexedDB);
    expect(env.navigator).toBe(navigator);
    expect(typeof env.matchMedia('(display-mode: standalone)').matches).toBe('boolean');
  });
});

describe('inspectPushState', () => {
  it('treats iPhone, iPad, iPod, and touch-capable Macintosh outside standalone mode as ios', () => {
    const state = (userAgent: string, maxTouchPoints?: number) =>
      inspectPushState(makeEnv({ userAgent, maxTouchPoints, standalone: false }).env, true);
    expect(state('Mozilla/5.0 (iPhone; CPU iPhone OS 17_5)')).toBe('ios');
    expect(state('Mozilla/5.0 (iPad; CPU OS 17_5)')).toBe('ios');
    expect(state('Mozilla/5.0 (iPod touch; CPU iPhone OS 17_5)')).toBe('ios');
    expect(state('Mozilla/5.0 (Macintosh)', 2)).toBe('ios');
    expect(state('Mozilla/5.0 (Macintosh)', 1)).toBe('allowed');
    expect(state('Mozilla/5.0 (Macintosh)')).toBe('allowed');
    expect(state('Mozilla/5.0 (Linux; Android 15)', 5)).toBe('allowed');
  });

  it('reads standalone mode from navigator.standalone or installed display-mode media queries', () => {
    const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5)';
    const mediaOnly = makeEnv({ userAgent: iphone, standalone: false, standaloneMedia: true });
    expect(inspectPushState(mediaOnly.env, true)).toBe('allowed');
    expect(mediaOnly.env.matchMedia).toHaveBeenCalledWith('(display-mode: standalone)');
    for (const mode of ['minimal-ui', 'fullscreen']) {
      const rig = makeEnv({ userAgent: iphone, standalone: false });
      rig.env.matchMedia = vi.fn((query: string) => ({
        matches: query === `(display-mode: ${mode})`,
      }));
      expect(inspectPushState(rig.env, true)).toBe('allowed');
      expect(rig.env.matchMedia).toHaveBeenCalledWith(`(display-mode: ${mode})`);
    }
    expect(inspectPushState(makeEnv({ userAgent: iphone, standalone: true }).env, true)).toBe(
      'allowed',
    );
  });

  it('classifies ios, unsupported, denied, off, and allowed across all boundaries', () => {
    const iosTab = makeEnv({
      userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5)',
      standalone: false,
      withSw: false,
      withPushManager: false,
      withNotification: false,
    });
    expect(inspectPushState(iosTab.env, true)).toBe('ios');

    const iosStandalone = makeEnv({
      userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5)',
      standalone: true,
      permission: 'granted',
    });
    expect(inspectPushState(iosStandalone.env, true)).toBe('allowed');

    expect(inspectPushState(makeEnv({ withSw: false }).env, true)).toBe('unsupported');
    expect(inspectPushState(makeEnv({ withPushManager: false }).env, true)).toBe('unsupported');
    expect(inspectPushState(makeEnv({ withNotification: false }).env, true)).toBe('unsupported');
    expect(inspectPushState(makeEnv({ permission: 'denied' }).env, true)).toBe('denied');
    expect(inspectPushState(makeEnv({ permission: 'denied' }).env, false)).toBe('denied');
    expect(inspectPushState(makeEnv({ permission: 'default' }).env, true)).toBe('off');
    expect(inspectPushState(makeEnv({ permission: 'granted' }).env, false)).toBe('off');
    expect(inspectPushState(makeEnv({ permission: 'granted' }).env, true)).toBe('allowed');
  });
});

describe('loadVapid', () => {
  it('generates one P-256 VAPID pair per home device under vapid:<device> compatible with Go ecdh', async () => {
    const idb = new IDBFactory();
    const first = await loadVapid({ crypto, idb: () => idb }, 'dev-a');
    const pub = decode(first.pub)!;
    const priv = decode(first.priv)!;
    expect(pub.length).toBe(65);
    expect(pub[0]).toBe(4);
    expect(priv.length).toBe(32);

    const ecdh = createECDH('prime256v1');
    ecdh.setPrivateKey(Buffer.from(priv));
    expect(new Uint8Array(ecdh.getPublicKey())).toEqual(pub);

    expect(await readIdbKey(idb, 'vapid:dev-a')).toEqual(first);
    expect(await loadVapid({ crypto, idb: () => idb }, 'dev-a')).toEqual(first);

    const second = await loadVapid({ crypto, idb: () => idb }, 'dev-b');
    expect(await readIdbKey(idb, 'vapid:dev-b')).toEqual(second);
    expect(second.pub).not.toBe(first.pub);
    expect(second.priv).not.toBe(first.priv);
  });

  it('surfaces IndexedDB open and transaction abort failures', async () => {
    const openErr = new Error('open failed');
    const failingOpen = {
      open() {
        const req = { error: openErr, onerror: null as null | (() => void), onsuccess: null };
        queueMicrotask(() => req.onerror?.());
        return req;
      },
    } as unknown as IDBFactory;
    await expect(loadVapid({ crypto, idb: () => failingOpen }, 'dev-a')).rejects.toBe(openErr);

    const abortErr = new Error('tx aborted');
    let closed = false;
    const failingTx = {
      open() {
        const tx = {
          error: abortErr,
          oncomplete: null,
          onabort: null as null | (() => void),
          objectStore: () => ({
            get: () => ({ result: undefined, onsuccess: null }),
            add: () => {},
          }),
        };
        const db = {
          close: () => {
            closed = true;
          },
          transaction: (_store: string, _mode: string, opts: { durability?: string }) => {
            expect(opts).toEqual({ durability: 'strict' });
            queueMicrotask(() => tx.onabort?.());
            return tx;
          },
        };
        const req = {
          result: db,
          onerror: null,
          onupgradeneeded: null,
          onsuccess: null as null | (() => void),
        };
        queueMicrotask(() => req.onsuccess?.());
        return req;
      },
    } as unknown as IDBFactory;
    await expect(loadVapid({ crypto, idb: () => failingTx }, 'dev-a')).rejects.toBe(abortErr);
    expect(closed).toBe(true);
  });
});

describe('syncHomeGroups', () => {
  it('writes push-groups only when it changes, preserves offline homes, and drops empty online homes', async () => {
    const idb = new IDBFactory();
    const putSpy = vi.spyOn(IDBObjectStore.prototype, 'put');
    try {
      const homeA = makeHomeRig([sampleGroup], true, 'dev-a');
      const homeB = makeHomeRig([secondGroup], true, 'dev-b');

      expect(await syncHomeGroups(() => idb, [homeA.home, homeB.home])).toEqual({
        'dev-a': [sampleGroup],
        'dev-b': [secondGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(1);

      // Same map in reversed home order does not rewrite IndexedDB.
      expect(await syncHomeGroups(() => idb, [homeB.home, homeA.home])).toEqual({
        'dev-b': [secondGroup],
        'dev-a': [sampleGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(1);

      // Offline home with no in-memory groups preserves its stored list; unknown prototype names are ignored.
      const offlineB = makeHomeRig([], false, 'dev-b');
      const protoHome = makeHomeRig([], false, 'toString');
      expect(await syncHomeGroups(() => idb, [homeA.home, offlineB.home, protoHome.home])).toEqual({
        'dev-a': [sampleGroup],
        'dev-b': [secondGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(1);

      // Online home with zero groups removes its entry and rewrites once.
      const emptyB = makeHomeRig([], true, 'dev-b');
      expect(await syncHomeGroups(() => idb, [homeA.home, emptyB.home])).toEqual({
        'dev-a': [sampleGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(2);
      expect(await readIdbKey(idb, 'push-groups')).toEqual({ 'dev-a': [sampleGroup] });

      // Changing the groups of an existing key (same key count) rewrites IndexedDB.
      const updatedA = makeHomeRig([sampleGroup, secondGroup], true, 'dev-a');
      expect(await syncHomeGroups(() => idb, [updatedA.home])).toEqual({
        'dev-a': [sampleGroup, secondGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(3);
      expect(await readIdbKey(idb, 'push-groups')).toEqual({
        'dev-a': [sampleGroup, secondGroup],
      });

      // Empty homes list (e.g. second tab right after "Use here") keeps prev untouched without rewriting.
      expect(await syncHomeGroups(() => idb, [])).toEqual({
        'dev-a': [sampleGroup, secondGroup],
      });
      expect(putSpy).toHaveBeenCalledTimes(3);
    } finally {
      putSpy.mockRestore();
    }
  });
});

describe('ensurePushSubscription and dropPushSubscription', () => {
  it('registers sw.js with lang and home at ./push/<device>/, subscribes with per-home VAPID key, and reuses matching subscription', async () => {
    const rig = makeEnv();
    const first = await ensurePushSubscription(rig.env, 'zh-CN', 'dev/1');
    expect(rig.registered).toEqual([
      { url: './sw.js?lang=zh-CN&home=dev%2F1', scope: './push/dev%2F1/' },
    ]);
    expect(rig.subscribeCalls).toHaveLength(1);
    expect(rig.subscribeCalls[0].userVisibleOnly).toBe(true);
    expect(encode(rig.subscribeCalls[0].applicationServerKey)).toBe(first.vapid.pub);
    expect(first.sub).toEqual({
      endpoint: 'https://push.example/send/sub-1',
      p256dh: encode(p256dhBytes),
      auth: encode(authBytes),
    });

    const second = await ensurePushSubscription(rig.env, 'en', 'dev/1');
    expect(rig.registered).toEqual([
      { url: './sw.js?lang=zh-CN&home=dev%2F1', scope: './push/dev%2F1/' },
      { url: './sw.js?lang=en&home=dev%2F1', scope: './push/dev%2F1/' },
    ]);
    expect(rig.subscribeCalls).toHaveLength(1);
    expect(second).toEqual(first);

    const other = await ensurePushSubscription(rig.env, 'en', 'dev-2');
    expect(rig.registered[2]).toEqual({
      url: './sw.js?lang=en&home=dev-2',
      scope: './push/dev-2/',
    });
    expect(other.sub.endpoint).not.toBe(first.sub.endpoint);
    expect(other.vapid.pub).not.toBe(first.vapid.pub);
  });

  it('replaces an existing subscription when applicationServerKey is null, shorter, or differs', async () => {
    const idb = new IDBFactory();
    const vapid = await loadVapid({ crypto, idb: () => idb }, 'dev-1');
    const validKey = decode(vapid.pub)!;
    const wrongKey = validKey.slice();
    wrongKey[64] ^= 0xff;

    for (const badKey of [null, validKey.slice(0, 10).buffer, wrongKey.buffer]) {
      const stale = makeSub(badKey, { endpoint: 'https://push.example/stale' });
      const rig = makeEnv({ idb: () => idb });
      rig.seedReg('./push/dev-1/', stale);
      const fresh = await ensurePushSubscription(rig.env, 'en', 'dev-1');
      expect(stale.unsubscribed).toBe(1);
      expect(rig.subscribeCalls).toHaveLength(1);
      expect(fresh.sub.endpoint).toBe('https://push.example/send/sub-1');
    }
  });

  it('drops all per-home and legacy root registrations and stored keys, leaving unrelated scopes alone', async () => {
    await expect(dropPushSubscription(makeEnv({ withSw: false }).env)).resolves.toBeUndefined();
    await expect(dropPushSubscription(makeEnv().env)).resolves.toBeUndefined();

    const rig = makeEnv();
    const origPath = `${location.pathname}${location.search}${location.hash}`;
    history.replaceState(null, '', '/sub/index.html?x=1#/settings');
    try {
      const rootSub = makeSub(new ArrayBuffer(65), { endpoint: 'https://push.example/root' });
      const homeSub = makeSub(new ArrayBuffer(65), { endpoint: 'https://push.example/home' });
      const otherSub = makeSub(new ArrayBuffer(65), { endpoint: 'https://push.example/other' });
      const rootReg = rig.seedReg('./', rootSub);
      const homeReg = rig.seedReg('./push/dev-1/', homeSub);
      const emptyHomeReg = rig.seedReg('./push/dev-empty/', null);
      const unrelatedReg = rig.seedReg('./other-long-scope/', otherSub);
      const noSlashReg = rig.seedReg('./push/no-slash', null);
      const blankPushReg = rig.seedReg('./push/', null);
      await writeIdbKey(rig.idb(), 'vapid', { pub: 'p', priv: 'k' });
      await writeIdbKey(rig.idb(), 'vapid:dev-1', { pub: 'p1', priv: 'k1' });
      await writeIdbKey(rig.idb(), 'vapid:dev-empty', { pub: 'p2', priv: 'k2' });
      await writeIdbKey(rig.idb(), 'push-groups', { 'dev-1': [sampleGroup] });

      await dropPushSubscription(rig.env);

      expect(rootSub.unsubscribed).toBe(1);
      expect(rootReg.unregistered).toBe(1);
      expect(homeSub.unsubscribed).toBe(1);
      expect(homeReg.unregistered).toBe(1);
      expect(emptyHomeReg.unregistered).toBe(1);
      expect(otherSub.unsubscribed).toBe(0);
      expect(unrelatedReg.unregistered).toBe(0);
      expect(noSlashReg.unregistered).toBe(0);
      expect(blankPushReg.unregistered).toBe(0);
      expect(await readIdbKey(rig.idb(), 'vapid')).toBeUndefined();
      expect(await readIdbKey(rig.idb(), 'vapid:dev-1')).toBeUndefined();
      expect(await readIdbKey(rig.idb(), 'vapid:dev-empty')).toBeUndefined();
      expect(await readIdbKey(rig.idb(), 'push-groups')).toBeUndefined();
    } finally {
      history.replaceState(null, '', origPath);
    }
  });
});

describe('Reminders', () => {
  // `preference()` keeps one in-memory value per name for the whole module (`prefs.svelte.ts:70-91`),
  // so `localStorage.clear()` does not return the reminder choices to their defaults: what an
  // earlier test turned on would still be on. Put each back to the default it is made with.
  beforeEach(() => {
    localStorage.clear();
    prefs.lang = 'en';
    preference('reminder', ['off', 'on'] as const, 'off').value = 'off';
    for (const kind of reminderKinds)
      preference(`reminder-${kind}`, ['on', 'off'] as const, 'on').value = 'on';
    localStorage.clear();
  });

  it('subscribes per home with distinct sub and vapid, syncs push-groups, deduplicates, reconnects, and disables', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'default', requestResult: 'granted' });
    const homeA = makeHomeRig([sampleGroup, secondGroup]);
    const homeB = makeHomeRig([secondGroup]);
    const offlineHome = makeHomeRig([sampleGroup], false);
    const emptyHome = makeHomeRig([], true);

    expect(store.enabled).toBe(false);
    expect(store.activeKinds).toEqual([...reminderKinds]);
    expect(p.decode(p.PushOn, goldens['push-on']).on).toEqual([
      'mention',
      'approval',
      'decision',
      'brief',
      'confirm',
      'done',
    ]);
    expect(store.state(rig.env)).toBe('off');
    expect(await store.sync([homeA.home], rig.env)).toEqual({ ok: true });
    expect(homeA.sent).toEqual([]);

    expect(
      await store.enable([homeA.home, homeB.home, offlineHome.home, emptyHome.home], rig.env),
    ).toEqual({
      ok: true,
    });
    expect(localStorage.getItem('sd-reminder')).toBe('on');
    expect(rig.requestPermission).toHaveBeenCalledTimes(1);
    expect(store.enabled).toBe(true);
    expect(store.state(rig.env)).toBe('allowed');
    expect(homeA.sent).toHaveLength(1);
    expect(homeB.sent).toHaveLength(1);
    expect(offlineHome.sent).toEqual([]);
    expect(emptyHome.sent).toEqual([]);

    const pushedA = p.decode(p.PushOn, JSON.stringify(homeA.sent[0]));
    const pushedB = p.decode(p.PushOn, JSON.stringify(homeB.sent[0]));
    expect(pushedA.g).toBe(sampleGroup);
    expect(pushedA.on).toEqual([
      'mention',
      'approval',
      'decision',
      'brief',
      'confirm',
      'done',
      'meeting',
    ]);
    expect(pushedB.sub.endpoint).not.toBe(pushedA.sub.endpoint);
    expect(pushedB.vapid.pub).not.toBe(pushedA.vapid.pub);
    expect(pushedB.vapid.priv).not.toBe(pushedA.vapid.priv);
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({
      [homeA.device]: [sampleGroup, secondGroup],
      [homeB.device]: [secondGroup],
    });

    await store.sync([homeA.home, homeB.home], rig.env, 'en');
    expect(homeA.sent).toHaveLength(1);
    expect(homeB.sent).toHaveLength(1);

    homeA.reconnect();
    await store.sync([homeA.home, homeB.home], rig.env, 'en');
    expect(homeA.sent).toHaveLength(2);
    expect(homeB.sent).toHaveLength(1);

    expect(
      await store.disable([homeA.home, homeB.home, offlineHome.home, emptyHome.home], rig.env),
    ).toEqual({
      ok: true,
    });
    expect(localStorage.getItem('sd-reminder')).toBe('off');
    expect(store.enabled).toBe(false);
    expect(rig.regs.size).toBe(0);
    expect(homeA.sent).toHaveLength(3);
    expect(homeB.sent).toHaveLength(2);
    expect(p.decode(p.PushOff, JSON.stringify(homeA.sent[2]))).toMatchObject({
      t: 'push',
      g: sampleGroup,
      off: true,
    });
  });

  it('prunes a home scope only when connected with no groups, keeping offline or absent homes', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const unrelatedSub = makeSub(new ArrayBuffer(65), { endpoint: 'https://push.example/other' });
    const unrelatedReg = rig.seedReg('./other/', unrelatedSub);
    const homeA = makeHomeRig([sampleGroup]);
    const homeB = makeHomeRig([secondGroup]);

    expect(await store.enable([homeA.home, homeB.home], rig.env)).toEqual({ ok: true });
    const regB = rig.regs.get(new URL(`./push/${homeB.device}/`, location.href).href)!;
    const subB = regB.activeSub as BrowserPushSub & { readonly unsubscribed: number };

    // Going offline mid-session keeps homeB's subscription, VAPID key, and push-groups entry.
    homeB.drop();
    expect(await store.sync([homeA.home, homeB.home], rig.env)).toEqual({ ok: true });
    expect(subB.unsubscribed).toBe(0);
    expect(regB.unregistered).toBe(0);
    expect(await readIdbKey(rig.idb(), `vapid:${homeB.device}`)).toBeDefined();
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({
      [homeA.device]: [sampleGroup],
      [homeB.device]: [secondGroup],
    });

    // Reloading while homeB is still offline (ctl === undefined, groups === []) also keeps homeB.
    const reloadedOfflineB = makeHomeRig([], false, homeB.device);
    expect(await store.sync([homeA.home, reloadedOfflineB.home], rig.env)).toEqual({ ok: true });
    expect(subB.unsubscribed).toBe(0);
    expect(regB.unregistered).toBe(0);
    expect(await readIdbKey(rig.idb(), `vapid:${homeB.device}`)).toBeDefined();
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({
      [homeA.device]: [sampleGroup],
      [homeB.device]: [secondGroup],
    });

    // Coming online with zero groups (left the last group on homeB) prunes homeB only.
    homeB.reconnect();
    homeB.setGroups([]);
    await vi.waitFor(() => expect(homeB.home.groups).toHaveLength(0));
    expect(await store.sync([homeA.home, homeB.home], rig.env)).toEqual({ ok: true });
    expect(subB.unsubscribed).toBe(1);
    expect(regB.unregistered).toBe(1);
    expect(await readIdbKey(rig.idb(), `vapid:${homeB.device}`)).toBeUndefined();
    expect(await readIdbKey(rig.idb(), `vapid:${homeA.device}`)).toBeDefined();
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({
      [homeA.device]: [sampleGroup],
    });
    expect(unrelatedReg.unregistered).toBe(0);

    // An empty homes list (e.g. second tab right after "Use here") keeps stored scopes and push-groups.
    const regA = rig.regs.get(new URL(`./push/${homeA.device}/`, location.href).href)!;
    const subA = regA.activeSub as BrowserPushSub & { readonly unsubscribed: number };
    expect(await store.sync([], rig.env)).toEqual({ ok: true });
    expect(subA.unsubscribed).toBe(0);
    expect(regA.unregistered).toBe(0);
    expect(await readIdbKey(rig.idb(), `vapid:${homeA.device}`)).toBeDefined();
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({
      [homeA.device]: [sampleGroup],
    });

    // Leaving the last group on connected homeA prunes homeA too.
    homeA.setGroups([]);
    await vi.waitFor(() => expect(homeA.home.groups).toHaveLength(0));
    expect(await store.sync([homeA.home], rig.env)).toEqual({ ok: true });
    expect(subA.unsubscribed).toBe(1);
    expect(regA.unregistered).toBe(1);
    expect(await readIdbKey(rig.idb(), `vapid:${homeA.device}`)).toBeUndefined();
    expect(await readIdbKey(rig.idb(), 'push-groups')).toEqual({});
    expect(unrelatedReg.unregistered).toBe(0);
  });

  it('migrates legacy root subscription by subscribing per home first, then unsubscribing root and deleting vapid', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const order: string[] = [];
    const rootSub = makeSub(new ArrayBuffer(65), {
      endpoint: 'https://push.example/legacy-root',
      onUnsubscribe: () => order.push('root:unsub'),
    });
    const rootReg = rig.seedReg('./', rootSub);
    await writeIdbKey(rig.idb(), 'vapid', { pub: 'old-pub', priv: 'old-priv' });

    const home = makeHomeRig([sampleGroup]);
    const offlineHome = makeHomeRig([secondGroup], false);
    const origCommand = home.home.command.bind(home.home);
    home.home.command = async (fields, n) => {
      order.push(`push:${home.device}`);
      return origCommand(fields, n);
    };

    // Simulate reminders already enabled before upgrade.
    preference('reminder', ['off', 'on'] as const, 'off').value = 'on';
    const deleteSpy = vi.spyOn(IDBObjectStore.prototype, 'delete');
    const txSpy = vi.spyOn(IDBDatabase.prototype, 'transaction');
    try {
      // Empty homes, offline-only homes, or a refused push keep the legacy root subscription alive.
      expect(await store.sync([], rig.env)).toEqual({ ok: true });
      expect(await store.sync([offlineHome.home], rig.env)).toEqual({ ok: true });
      home.setRefuse('forbidden');
      expect(await store.sync([home.home, offlineHome.home], rig.env)).toEqual({
        code: 'forbidden',
      });
      expect(rootSub.unsubscribed).toBe(0);
      expect(rootReg.unregistered).toBe(0);
      expect(await readIdbKey(rig.idb(), 'vapid')).toBeDefined();
      expect(rig.regs.has(new URL('./', location.href).href)).toBe(true);

      home.setRefuse(undefined);
      order.length = 0;
      deleteSpy.mockClear();
      expect(await store.sync([home.home, offlineHome.home], rig.env)).toEqual({ ok: true });

      expect(order).toEqual([`push:${home.device}`, 'root:unsub']);
      expect(rootSub.unsubscribed).toBe(1);
      expect(rootReg.unregistered).toBe(1);
      expect(deleteSpy).toHaveBeenCalledTimes(1);
      expect(deleteSpy).toHaveBeenCalledWith('vapid');
      expect(await readIdbKey(rig.idb(), 'vapid')).toBeUndefined();
      expect(await readIdbKey(rig.idb(), `vapid:${home.device}`)).toBeDefined();
      expect(rig.regs.has(new URL('./', location.href).href)).toBe(false);
      expect(rig.regs.has(new URL(`./push/${home.device}/`, location.href).href)).toBe(true);

      // A subsequent sync with nothing obsolete does not open a readwrite delete transaction.
      deleteSpy.mockClear();
      txSpy.mockClear();
      expect(await store.sync([home.home, offlineHome.home], rig.env)).toEqual({ ok: true });
      expect(deleteSpy).not.toHaveBeenCalled();
      const rwModes = txSpy.mock.calls.filter(([, mode]) => mode === 'readwrite');
      // Only loadVapid (`keep`) and `syncHomeGroups` open readwrite; `deleteStoredKeys` skips it.
      expect(rwModes).toHaveLength(2);
    } finally {
      deleteSpy.mockRestore();
      txSpy.mockRestore();
    }
  });

  it('handles unsupported, dismissed, denied, and failed subscription attempts cleanly', async () => {
    const store = new Reminders();
    const blocked = makeEnv({ permission: 'denied' });
    expect(await store.enable([], blocked.env)).toEqual({ code: 'unsupported' });
    expect(blocked.requestPermission).not.toHaveBeenCalled();

    expect(
      await store.enable([], makeEnv({ permission: 'default', requestResult: 'default' }).env),
    ).toEqual({ code: 'dismissed' });
    expect(store.enabled).toBe(false);

    expect(
      await store.enable([], makeEnv({ permission: 'default', requestResult: 'denied' }).env),
    ).toEqual({ code: 'denied' });
    expect(store.enabled).toBe(false);

    const homeA = makeHomeRig([sampleGroup]);
    const homeB = makeHomeRig([secondGroup]);
    let calls = 0;
    const broken = makeEnv({
      permission: 'granted',
      createdSub: (key) => {
        calls += 1;
        if (calls === 2) throw new DOMException('push service unavailable', 'AbortError');
        return makeSub(key.slice().buffer, { endpoint: 'https://push.example/partial' });
      },
    });
    expect(await store.enable([homeA.home, homeB.home], broken.env)).toEqual({
      code: 'subscribe_failed',
    });
    expect(store.enabled).toBe(false);
    expect(broken.regs.size).toBe(0);
    expect(await readIdbKey(broken.idb(), `vapid:${homeA.device}`)).toBeUndefined();

    // Enabling with no connected homes yet succeeds and subscribes once a home connects.
    const idle = makeEnv({ permission: 'granted' });
    expect(await store.enable([], idle.env)).toEqual({ ok: true });
    expect(store.enabled).toBe(true);
    expect(await store.sync([homeA.home], idle.env)).toEqual({ ok: true });
    expect(homeA.sent).toHaveLength(1);
  });

  it('updates individual event kinds and re-syncs only while allowed', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const home = makeHomeRig([sampleGroup]);

    expect(await store.setKind('done', false, [home.home], rig.env)).toEqual({ ok: true });
    expect(localStorage.getItem('sd-reminder-done')).toBe('off');
    expect(store.hasKind('done')).toBe(false);
    expect(home.sent).toEqual([]);

    await store.enable([home.home], rig.env);
    expect(rig.requestPermission).not.toHaveBeenCalled();
    expect((home.sent[0] as { on: string[] }).on).toEqual([
      'mention',
      'approval',
      'decision',
      'brief',
      'confirm',
      'meeting',
    ]);

    expect(await store.setKind('confirm', false, [home.home], rig.env)).toEqual({ ok: true });
    expect(localStorage.getItem('sd-reminder-confirm')).toBe('off');
    expect(store.hasKind('confirm')).toBe(false);
    expect(store.activeKinds).toEqual(['mention', 'approval', 'decision', 'brief', 'meeting']);
    expect(home.sent).toHaveLength(2);

    expect(await store.setKind('done', true, [home.home], rig.env)).toEqual({ ok: true });
    expect(home.sent).toHaveLength(3);
    expect((home.sent[2] as { on: string[] }).on).toEqual([
      'mention',
      'approval',
      'decision',
      'brief',
      'done',
      'meeting',
    ]);
  });

  it('reports the first home error on enable, sync, and disable, and retries failed homes', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const bad1 = makeHomeRig([sampleGroup]);
    const bad2 = makeHomeRig([sampleGroup]);
    const good = makeHomeRig([sampleGroup]);
    bad1.setRefuse('forbidden');
    bad2.setRefuse('stale');

    expect(await store.enable([bad1.home, bad2.home, good.home], rig.env)).toEqual({
      code: 'forbidden',
    });
    bad1.setRefuse(undefined);
    bad2.setRefuse(undefined);
    expect(await store.sync([bad1.home, bad2.home, good.home], rig.env)).toEqual({ ok: true });
    expect(bad1.sent).toHaveLength(2);
    expect(bad2.sent).toHaveLength(2);
    expect(good.sent).toHaveLength(1);

    rig.env.serviceWorker!.register = vi.fn(async () => {
      throw new Error('sw broken');
    });
    expect(await store.sync([good.home], rig.env)).toEqual({ code: 'subscribe_failed' });

    rig.env.serviceWorker!.getRegistrations = vi.fn(async () => {
      throw new Error('unsub broken');
    });
    bad1.setRefuse('conflict');
    bad2.setRefuse('stale');
    expect(await store.disable([bad1.home, bad2.home], rig.env)).toEqual({ code: 'conflict' });
  });

  it('skips homes that are connected to no node, and keeps each choice under its own name', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const home = makeHomeRig([sampleGroup]);
    await store.enable([home.home], rig.env);
    home.drop();
    expect(await store.sync([home.home], rig.env)).toEqual({ ok: true });
    expect(await store.disable([home.home], rig.env)).toEqual({ ok: true });
    expect(home.sent).toHaveLength(1);

    for (const kind of reminderKinds) {
      await store.setKind(kind, false, [], rig.env);
      expect(localStorage.getItem(`sd-reminder-${kind}`)).toBe('off');
      await store.setKind(kind, true, [], rig.env);
    }
    expect(() => preference('reminder', ['off', 'on'] as const, 'off')).not.toThrow();
  });

  it('does not cache a sent subscription if disconnected while command is in flight', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const home = makeHomeRig([sampleGroup]);
    const origCommand = home.home.command.bind(home.home);
    let drop = true;
    home.home.command = async (fields, n) => {
      const answer = await origCommand(fields, n);
      if (drop) home.drop();
      return answer;
    };

    await store.enable([home.home], rig.env);
    drop = false;
    home.resume();
    await store.sync([home.home], rig.env);
    expect(home.sent).toHaveLength(2);
  });

  it('runs a sync begun before disable to its end first, and one begun after it not at all', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const home = makeHomeRig([sampleGroup]);
    await store.enable([home.home], rig.env);

    const changed = store.setKind('done', false, [home.home], rig.env);
    const again = store.sync([home.home], rig.env);
    const off = store.disable([home.home], rig.env);
    const late = store.sync([home.home], rig.env);
    expect(await Promise.all([changed, again, off, late])).toEqual([
      { ok: true },
      { ok: true },
      { ok: true },
      { ok: true },
    ]);
    expect(home.sent.map((cmd) => (cmd.off ? 'off' : (cmd.on as string[]).length))).toEqual([
      7,
      6,
      'off',
    ]);
    expect(rig.regs.size).toBe(0);
    expect(await readIdbKey(rig.idb(), `vapid:${home.device}`)).toBeUndefined();
  });

  it('runs the next turn after one that failed', async () => {
    const store = new Reminders();
    const rig = makeEnv({ permission: 'granted' });
    const home = makeHomeRig([sampleGroup]);
    await store.enable([home.home], rig.env);
    const getRegs = rig.env.serviceWorker!.getRegistrations as ReturnType<typeof vi.fn>;
    getRegs.mockRejectedValueOnce(new Error('registrations unavailable'));

    await expect(store.setKind('done', false, [home.home], rig.env)).rejects.toThrow(
      'registrations unavailable',
    );
    expect(await store.disable([home.home], rig.env)).toEqual({ ok: true });
    expect(home.sent.map((cmd) => (cmd.off ? 'off' : (cmd.on as string[]).length))).toEqual([
      7,
      6,
      'off',
    ]);
  });
});
