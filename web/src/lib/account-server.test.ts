// The real account client against a fake account service that keeps the rules of
// planning/contracts/account.md: the sign-in kinds, binding, a new device confirmed by its number
// on a device of the person, refusal, removal and the two ways to sign out.
import { IDBFactory } from 'fake-indexeddb';
import { describe, expect, it, vi, type Mock } from 'vitest';
import { loginNumber, wire, Wire } from './acct-wire';
import { accounts, type AccountServer, type Heard } from './account';
import { AccountService } from './account-server';
import { DeviceLog, Refused } from './devlog';
import { Device, ed25519, encode, verifyEnvelope } from './identity';
import { runTx } from './idbtx';
import { loadOwner, saveJoined, saveOwner } from './owner';
import type { Heard as Frame, Session } from './peer';
import type { Devlog, Envelope, RVAcct } from './proto';

const connected = vi.hoisted(() => ({ close: vi.fn(), options: [] as unknown[] }));
vi.mock('./peer', () => ({
  connect: (options: unknown) => {
    connected.options.push(options);
    return { close: connected.close, send: vi.fn() };
  },
}));

const url = 'wss://rv.example/rv';
const accountId = 'mvIRMpsvyC5e_pBgYscwCA';
const requestId = 'WFMR02B3EruQAnjuP8MuJQ';
const minute = 60_000;

const newDevice = async () =>
  Device.of(crypto, await crypto.subtle.generateKey(ed25519, false, ['sign', 'verify']));
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });
const err = (status: number, code: string) => json(status, { err: { code, msg: code } });

function entry(by: Device, user: string, ver: number, op: string, dev: string, name?: string) {
  const named = op === 'add' ? { kind: name === 'workstation' ? 'node' : 'browser', name } : {};
  const n = encode(crypto.getRandomValues(new Uint8Array(16)));
  const p = { t: 'device', n, ts: Date.now(), user, ver, op, dev, ...named };
  return by.sign(JSON.stringify(p));
}

/** A person's log: entry 1 by `first`, then each device added by `first`. */
async function logOf(first: Device, ...more: [Device, string][]) {
  const log = new DeviceLog(crypto, first.id);
  await log.apply(await entry(first, first.id, 1, 'add', first.id, 'laptop · Chrome'));
  for (const [dev, name] of more) {
    await log.apply(await entry(first, first.id, log.entries.length + 1, 'add', dev.id, name));
  }
  return log;
}

class MemoryStorage {
  items = new Map<string, string>();
  getItem = (key: string) => this.items.get(key) ?? null;
  setItem = (key: string, value: string) => void this.items.set(key, String(value));
  removeItem = (key: string) => void this.items.delete(key);
}

interface Browser {
  device: Device;
  idb: IDBFactory;
  wire: Wire;
  service: AccountService;
  heard: { [K in keyof Required<Heard>]: ReturnType<typeof vi.fn> };
  hear: (url: string, frame: Frame) => void;
  sent: (RVAcct | Devlog)[];
  storage: MemoryStorage;
  reload: Mock<() => void>;
  go: Mock<(url: string) => void>;
  applied: Devlog[];
  session: boolean;
  user?: string;
}

const kinds: Record<string, string> = {
  '/api/me': 'acct.me',
  '/api/bind': 'acct.bind',
  '/api/login': 'acct.login',
  '/api/login/deny': 'acct.deny',
};

/** The account service of a rendezvous, for one account, by the contract. */
class FakeService {
  bound?: string;
  copy?: DeviceLog;
  /** People bound to another account. */
  elsewhere = new Set<string>();
  request?: { id: string; k: string; deadline: number };
  browsers: Browser[] = [];
  calls: string[] = [];
  /** Extra entries or devices injected into `state()` to test tampering resistance. */
  extraEntries: Envelope[] = [];
  extraDevices: { dev: string; online: boolean; seen: number }[] = [];
  /** Device ids omitted from `state().devices` to test that the server cannot hide devices. */
  omitDevices = new Set<string>();
  /** Optional delay (ms) before applying a `devlog` frame, to test WS-vs-HTTP ordering. */
  delayApplyMs = 0;

  async fetch(b: Browser, path: string, init: RequestInit) {
    this.calls.push(path);
    if (path === '/auth/logout') {
      b.session = false;
      return new Response(null, { status: 204 });
    }
    if (!b.session) return err(401, 'unauthorized');
    const body = JSON.parse(String(init.body)) as { env: Envelope; entries?: Envelope[] };
    if (!(await verifyEnvelope(crypto, body.env))) return err(403, 'forbidden');
    const p = JSON.parse(body.env.p);
    if (Math.abs(Date.now() - p.ts) > 2 * minute) return err(403, 'forbidden');
    if (p.t !== kinds[path]) return err(400, 'bad_request');
    if (path === '/api/me') return this.me(body.env.k, p.user);
    if (path === '/api/bind') return this.bind(body.env.k, p, body.entries!);
    if (path === '/api/login') return this.login(body.env.k, p);
    return this.deny(body.env.k, p.id);
  }

  me(k: string, user?: string) {
    if (!this.bound) {
      if (user && this.elsewhere.has(user)) return err(409, 'conflict');
      return this.state(user ? 'bind' : 'new');
    }
    if (this.copy!.valid(k)) return this.state('in');
    return this.state(user && user !== this.bound ? 'conflict' : 'pending');
  }

  state(kind: string) {
    const entries = [...(this.copy?.entries ?? []), ...this.extraEntries];
    const devices = [
      ...(this.copy?.validDevices() ?? [])
        .filter((dev) => !this.omitDevices.has(dev))
        .map((dev) => ({ dev, online: true, seen: 7 })),
      ...this.extraDevices,
    ];
    const account = {
      id: accountId,
      name: 'Lin Zhou',
      logins: [{ provider: 'google', handle: 'lin@example.com' }],
      avatar: `/api/avatar/${accountId}`,
    };
    return json(200, { kind, account, user: this.bound, entries, devices });
  }

  async bind(
    k: string,
    p: { account: string; user: string; replace: boolean },
    entries: Envelope[],
  ) {
    if (p.account !== accountId) return err(403, 'forbidden');
    const log = await DeviceLog.replay(crypto, p.user, entries);
    if (!log.valid(k)) return err(403, 'forbidden');
    if (this.elsewhere.has(p.user)) return err(409, 'conflict');
    if (this.bound === p.user) {
      for (const env of entries) await this.copy!.apply(env).catch(() => undefined);
      if (this.copy!.entries.length !== entries.length) return err(409, 'conflict');
      return this.state('in');
    }
    if (this.bound && !p.replace) return err(409, 'conflict');
    this.bound = p.user;
    this.copy = log;
    return this.state('in');
  }

  login(k: string, { device, browser, zone }: { device: string; browser: string; zone: string }) {
    this.request = { id: requestId, k, deadline: Date.now() + 10 * minute };
    const said = { device, browser, zone };
    const frame = { t: 'login', id: requestId, user: this.bound, k, at: Date.now(), ...said };
    for (const b of this.browsers) if (b.user === this.bound) b.hear(url, frame as Frame);
    return json(200, { id: requestId, deadline: this.request.deadline });
  }

  deny(k: string, id: string) {
    if (id !== this.request?.id) return err(404, 'not_found');
    if (!this.copy!.valid(k)) return err(403, 'forbidden');
    this.done(false);
    return new Response(null, { status: 204 });
  }

  done(ok: boolean) {
    const asking = this.browsers.find((b) => b.device.id === this.request!.k);
    asking?.hear(url, { t: 'login.done', id: this.request!.id, ok } as Frame);
    this.request = undefined;
  }

  /** A frame a browser sends on its signalling path (never echoed back to the sender, matching devlog.go). */
  async receive(b: Browser, frame: RVAcct | Devlog) {
    if (frame.t === 'acct') return void (b.user = frame.user);
    if (frame.user !== this.bound) return;
    if (this.delayApplyMs) await new Promise((r) => setTimeout(r, this.delayApplyMs));
    const accepted: Envelope[] = [];
    for (const env of frame.entries) {
      const before = this.copy!.entries.length;
      await this.copy!.apply(env).catch(() => undefined);
      if (this.copy!.entries.length > before) accepted.push(env);
    }
    if (accepted.length) {
      const broadcast: Devlog = { t: 'devlog', user: this.bound, entries: accepted };
      for (const peer of this.browsers) {
        if (peer !== b && peer.user === this.bound) peer.hear(url, broadcast as Frame);
      }
    }
    if (this.request && this.copy!.valid(this.request.k)) this.done(true);
  }
}

const ready = { t: 'ready', ice: [], acct: true } as unknown as Frame;

async function browser(
  fake: FakeService,
  device?: Device,
  retryDelays: readonly number[] | null = [1, 1, 1],
) {
  const idb = new IDBFactory();
  const wire = new Wire();
  const b = {
    device: device ?? (await newDevice()),
    idb,
    wire,
    sent: [],
    applied: [],
    storage: new MemoryStorage(),
    reload: vi.fn(),
    go: vi.fn(),
    session: true,
    heard: { request: vi.fn(), settled: vi.fn(), devices: vi.fn(), state: vi.fn() },
  } as unknown as Browser;
  const lent = {
    send: (_: string, frame: RVAcct | Devlog) => {
      b.sent.push(frame);
      void fake.receive(b, frame);
    },
  } as unknown as Session;
  b.hear = wire.attach(
    url,
    () => lent,
    (frame) => b.applied.push(frame),
  ).heard;
  b.service = new AccountService(['google', 'github'], {
    fetch: (path, init) => fake.fetch(b, String(path), init!),
    crypto,
    idb: () => idb,
    device: b.device,
    wire,
    storage: () => b.storage as unknown as Storage,
    random: Math.random,
    self: { device: 'tablet', browser: 'Firefox', zone: 'Asia/Bangkok' },
    os: (id) => (id === node.id ? 'Linux' : undefined),
    go: b.go,
    reload: b.reload,
    retryDelays: retryDelays ?? undefined,
  });
  b.service.heard = b.heard as unknown as Heard;
  fake.browsers.push(b);
  return b;
}

let node: Device;

/** A person with this browser and one computer, bound to the account, signed in and connected. */
async function person() {
  node = await newDevice();
  const fake = new FakeService();
  const a = await browser(fake);
  const log = await logOf(a.device, [node, 'workstation']);
  await saveOwner(() => a.idb, log, { [node.id]: ['ws://192.168.1.5:7777/rv'] });
  fake.bound = log.user;
  fake.copy = await DeviceLog.replay(crypto, log.user, log.entries);
  const start = await a.service.start(false);
  a.hear(url, ready);
  await vi.waitFor(() => expect(a.user).toBe(log.user));
  return { fake, a, log, start };
}

/** A record of the store the browser keeps its key and its person in. */
const kept = (idb: IDBFactory, name: string) =>
  runTx<unknown>(
    () => idb,
    'readonly',
    undefined,
    (store, set) => {
      const get = store.get(name);
      get.onsuccess = () => set(get.result);
    },
  );
const keep = (idb: IDBFactory, name: string, value: unknown) =>
  runTx<void>(
    () => idb,
    'readwrite',
    undefined,
    (store) => void store.put(value, name),
  );

const ownerOf = async (b: Browser) => (await loadOwner(crypto, () => b.idb)).log;
const devlogs = (b: Browser) => b.sent.filter((f): f is Devlog => f.t === 'devlog');

describe('signing in', () => {
  it('is in for a device of the bound person, with its devices as the service lists them', async () => {
    const { a, log, start, fake } = await person();
    expect(start).toMatchObject({ phase: 'in', bound: [], pending: undefined, forked: undefined });
    expect(start.account).toStrictEqual({
      name: 'Lin Zhou',
      avatar: `/api/avatar/${accountId}`,
      logins: [{ provider: 'google', handle: 'lin@example.com' }],
    });
    const [browserDev, nodeDev] = [a.device, node].sort((x, y) => (x.id < y.id ? -1 : 1));
    expect(start.devices!.map((d) => d.id)).toStrictEqual([browserDev.id, nodeDev.id]);
    const mine = start.devices!.find((d) => d.self)!;
    expect(mine).toStrictEqual({
      id: a.device.id,
      kind: 'browser',
      name: 'laptop · Chrome',
      os: undefined,
      online: true,
      seen: 7,
      fingerprint: a.device.fingerprint,
      self: true,
    });
    expect(start.devices!.find((d) => !d.self)).toMatchObject({
      kind: 'node',
      name: 'workstation',
      os: 'Linux',
      self: false,
    });
    expect(a.sent[0]).toStrictEqual({ t: 'acct', user: log.user });
    expect(devlogs(a)[0].entries).toStrictEqual(log.entries);
    expect(fake.calls).toStrictEqual(['/api/me']);
  });

  it('asks nothing when the path is ready before any sign-in', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    b.hear(url, ready);
    await vi.waitFor(() => expect(b.sent).toStrictEqual([{ t: 'acct', user: undefined }]));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(fake.calls).toStrictEqual([]);
  });

  it('starts a new person for an account bound to nobody: entry 1, then the bind', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    const start = await b.service.start(false);
    expect(start.phase).toBe('welcome');
    const log = (await ownerOf(b))!;
    expect(log.user).toBe(b.device.id);
    expect(JSON.parse(log.entries[0].p)).toMatchObject({
      op: 'add',
      dev: b.device.id,
      kind: 'browser',
      name: 'tablet · Firefox',
      ver: 1,
    });
    expect(fake.bound).toBe(b.device.id);
    expect(start.devices!.map((d) => [d.id, d.self])).toStrictEqual([[b.device.id, true]]);
  });

  it('offers to bind an account without devices to the devices this browser has', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    node = await newDevice();
    await saveOwner(() => b.idb, await logOf(b.device, [node, 'workstation']), {});
    const start = await b.service.start(false);
    expect(start.phase).toBe('bind');
    expect(fake.bound).toBe(undefined);
    expect(start.devices!.map((d) => [d.name, d.online, d.seen])).toEqual(
      expect.arrayContaining([
        ['laptop · Chrome', true, 0],
        ['workstation', false, 0],
      ]),
    );
    const devices = await b.service.bind(false);
    expect(fake.bound).toBe(b.device.id);
    expect(devices.map((d) => d.seen)).toStrictEqual([7, 7]);
  });

  it('keeps the two sets of a conflict apart, and moves the account by replace', async () => {
    const { fake, a } = await person();
    const b = await browser(fake);
    const own = await logOf(b.device);
    await saveOwner(() => b.idb, own, {});
    const start = await b.service.start(false);
    expect(start).toMatchObject({ phase: 'conflict', forked: false });
    expect(start.bound!.map((d) => d.id).sort()).toStrictEqual([a.device.id, node.id].sort());
    expect(start.bound!.find((d) => d.id === a.device.id)!.self).toBe(false);
    expect(start.devices!.map((d) => d.id)).toStrictEqual([b.device.id]);
    await expect(b.service.bind(false)).rejects.toThrow('account service: 409 conflict');
    const moved = await b.service.bind(true);
    expect(fake.bound).toBe(b.device.id);
    expect(moved.map((d) => d.id)).toStrictEqual([b.device.id]);
    expect(moved[0].os).toBe(undefined);
  });

  it('refuses a bind for a person bound to another account', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    await saveOwner(() => b.idb, await logOf(b.device), {});
    await b.service.start(false);
    fake.elsewhere.add(b.device.id);
    await expect(b.service.bind(false)).rejects.toThrow('account service: 409 conflict');
  });

  it('goes back to the login with a failure line on a 409 conflict', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    await saveOwner(() => b.idb, await logOf(b.device), {});
    fake.elsewhere.add(b.device.id);
    expect(await b.service.start(false)).toStrictEqual({ failed: true });
  });

  it('shows the plain login without a session, and the failure after a refused callback', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    b.session = false;
    expect(await b.service.start(false)).toStrictEqual({ failed: false });
    expect(await b.service.start(true)).toStrictEqual({ failed: true });
  });

  it('waits for /rv at real startup without claiming a fork, uploads the log, and settles to in', async () => {
    const { fake, a, log } = await person();
    const c = await browser(fake, undefined, [10, 20, 40]);
    // Real startup order: start() runs BEFORE /rv is ready.
    await log.apply(await entry(a.device, log.user, 3, 'add', c.device.id, 'tablet · Firefox'));
    await saveOwner(() => c.idb, log, {});
    fake.calls = [];
    const start = await c.service.start(false);
    // No premature second /api/me and no false forked conflict while /rv is not ready.
    expect(fake.calls).toStrictEqual(['/api/me']);
    expect(start).toMatchObject({ phase: 'login', devices: [] });
    expect(start.forked).toBeUndefined();
    // Now /rv connects: ready() sends acct + devlog and settles to in (no echo sent back to uploader).
    fake.delayApplyMs = 5;
    c.hear(url, ready);
    await vi.waitFor(() =>
      expect(c.heard.state).toHaveBeenCalledWith(expect.objectContaining({ phase: 'in' })),
    );
    expect(fake.copy!.valid(c.device.id)).toBe(true);
  });

  it('retries acct.me with the default backoff after uploading on a live /rv path', async () => {
    const { fake, a, log } = await person();
    const c = await browser(fake, undefined, null);
    const e3 = await entry(a.device, log.user, 3, 'add', c.device.id, 'tablet · Firefox');
    await log.apply(e3);
    await saveOwner(() => c.idb, log, {});
    // Intercept server receive so we apply e3 only after the first retry (200 ms) has failed.
    const realReceive = fake.receive.bind(fake);
    fake.receive = async (b, frame) => {
      if (frame.t === 'acct') return realReceive(b, frame);
    };
    c.hear(url, ready);
    await vi.waitFor(() => expect(c.sent).toHaveLength(2));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      fake.calls = [];
      const pending = c.service.start(false);
      // Let IDB loadOwner + first /api/me + #absorb finish so the 200 ms backoff timer is scheduled.
      for (let i = 0; i < 6 && vi.getTimerCount() === 0; i++) await ownerOf(c);
      expect(vi.getTimerCount()).toBe(1);
      expect(devlogs(c)).toHaveLength(2);
      expect(fake.calls).toStrictEqual(['/api/me']);
      // First retry (200 ms): server still has not applied e3 -> still pending.
      await vi.advanceTimersByTimeAsync(200);
      for (let i = 0; i < 6 && fake.calls.length < 2; i++) await ownerOf(c);
      expect(fake.calls).toStrictEqual(['/api/me', '/api/me']);
      // Now server applies e3 (no echo sent back to c), second retry (600 ms) succeeds -> in.
      await fake.copy!.apply(e3);
      for (let i = 0; i < 6 && vi.getTimerCount() === 0; i++) await ownerOf(c);
      await vi.advanceTimersByTimeAsync(600);
      const start = await pending;
      expect(start.phase).toBe('in');
      expect(fake.calls).toStrictEqual(['/api/me', '/api/me', '/api/me']);
    } finally {
      vi.useRealTimers();
    }
  });

  it('settles when a devlog update from another device arrives while pending', async () => {
    const { fake, a, log } = await person();
    const c = await browser(fake);
    const e3 = await entry(a.device, log.user, 3, 'add', c.device.id, 'tablet · Firefox');
    await log.apply(e3);
    await saveOwner(() => c.idb, log, {});
    // start() before /rv is ready leaves c pending without claiming a fork.
    expect((await c.service.start(false)).phase).toBe('login');
    // Server gets e3 via another device and delivers it on /rv.
    await fake.copy!.apply(e3);
    c.hear(url, { t: 'devlog', user: log.user, entries: [e3] } as Frame);
    await vi.waitFor(() =>
      expect(c.heard.state).toHaveBeenCalledWith(expect.objectContaining({ phase: 'in' })),
    );
  });

  it('shows the conflict without a rebind when the log forked, and does not pull back on later ready', async () => {
    const { fake, a, log } = await person();
    const c = await browser(fake);
    // This browser's log adds it at version 3; the service's copy holds another entry there.
    const mine = await DeviceLog.replay(crypto, log.user, log.entries);
    await mine.apply(await entry(a.device, log.user, 3, 'add', c.device.id, 'tablet · Firefox'));
    await fake.copy!.apply(await entry(a.device, log.user, 3, 'add', (await newDevice()).id, 'x'));
    await saveOwner(() => c.idb, mine, {});
    // Real order: start() before /rv does not claim a fork yet; ready uploads, retries, and reports conflict.
    fake.calls = [];
    const first = await c.service.start(false);
    expect(first).toMatchObject({ phase: 'login', devices: [] });
    c.hear(url, ready);
    await vi.waitFor(() =>
      expect(c.heard.state).toHaveBeenCalledWith(
        expect.objectContaining({ phase: 'conflict', forked: true }),
      ),
    );
    const patch = c.heard.state.mock.calls[0][0];
    expect(patch.bound).toHaveLength(3);
    expect(patch.devices).toHaveLength(3);
    expect(fake.calls).toStrictEqual(['/api/me', '/api/me', '/api/me', '/api/me', '/api/me']);
    // After the user presses Cancel (back to login), a subsequent ready must NOT pull them back to conflict.
    c.heard.state.mockClear();
    fake.calls = [];
    c.hear(url, ready);
    await new Promise((r) => setTimeout(r, 25));
    expect(c.heard.state).not.toHaveBeenCalled();
    expect(fake.calls).toStrictEqual([]);
  });

  it('builds My devices from verified local log entries, ignoring tampered entries and resisting server omissions', async () => {
    const { fake, a } = await person();
    const evil = await newDevice();
    const forged = await entry(evil, a.device.id, 99, 'add', node.id, 'old lost phone');
    fake.extraEntries = [forged];
    fake.extraDevices = [{ dev: evil.id, online: true, seen: 9 }];
    // Server omits the computer from state.devices: it must still appear from log.validDevices().
    fake.omitDevices.add(node.id);
    const start = await a.service.start(false);
    expect(start.phase).toBe('in');
    expect(start.devices!.map((d) => [d.id, d.name, d.online, d.seen]).sort()).toStrictEqual(
      [
        [a.device.id, 'laptop · Chrome', true, 7],
        [node.id, 'workstation', false, 0],
      ].sort(),
    );
  });

  it('stops a revoked browser when acct.me returns pending with the revoke entry (case A) without waiting phase', async () => {
    const { fake, a, log } = await person();
    const b2 = await browser(fake);
    await log.apply(await entry(a.device, log.user, 3, 'add', b2.device.id, 'tablet · Firefox'));
    await saveOwner(() => b2.idb, log, {});
    // B1 revokes B2 while B2 is closed; server copy has the revoke.
    await fake.copy!.apply(log.entries[2]);
    await fake.copy!.apply(await entry(a.device, log.user, 4, 'revoke', b2.device.id));
    // Even with a live /rv path, #absorb returning false stops before uploading or retrying.
    b2.hear(url, ready);
    await vi.waitFor(() => expect(b2.sent.length).toBeGreaterThan(0));
    fake.calls = [];
    const start = await b2.service.start(false);
    expect(start).toMatchObject({ phase: 'login', devices: [] });
    expect(fake.calls).toStrictEqual(['/api/me']);
    expect(b2.reload).toHaveBeenCalledOnce();
    expect(await ownerOf(b2)).toBeUndefined();
  });

  it('stops a revoked browser even if the revoke was already applied locally by net (case B)', async () => {
    const { fake, a, log } = await person();
    const b2 = await browser(fake);
    await log.apply(await entry(a.device, log.user, 3, 'add', b2.device.id, 'tablet · Firefox'));
    const rev = await entry(a.device, log.user, 4, 'revoke', b2.device.id);
    await log.apply(rev);
    // Simulate net's onDevlog already writing the revoke to IndexedDB before service devlog arrives.
    await saveOwner(() => b2.idb, log, {});
    b2.hear(url, ready);
    await vi.waitFor(() => expect(b2.sent.length).toBeGreaterThan(0));
    b2.hear(url, { t: 'devlog', user: log.user, entries: [rev] } as Frame);
    await vi.waitFor(() => expect(b2.reload).toHaveBeenCalledOnce());
    expect(await ownerOf(b2)).toBeUndefined();
  });
});

/** A new browser of the person, waiting for a confirmation, and the person signed in on `a`. */
async function waiting() {
  const signedIn = await person();
  const b = await browser(signedIn.fake);
  b.hear(url, ready);
  await vi.waitFor(() => expect(b.sent).toHaveLength(1));
  const start = await b.service.start(false);
  await vi.waitFor(() => expect(signedIn.a.heard.request).toHaveBeenCalled());
  return { ...signedIn, b, waited: start };
}

describe('a new device confirmed by its number', () => {
  it('waits with the number of its request and verified computers, and keeps the request for a reload', async () => {
    const { a, b, waited } = await waiting();
    const deadline = JSON.parse(b.storage.getItem('solodawn.login')!).deadline;
    expect(waited).toMatchObject({ phase: 'waiting', bound: [] });
    expect(waited.devices!.map((d) => [d.id, d.kind, d.name]).sort()).toStrictEqual(
      [
        [a.device.id, 'browser', 'laptop · Chrome'],
        [node.id, 'node', 'workstation'],
      ].sort(),
    );
    expect(waited.pending).toStrictEqual({
      code: await loginNumber(crypto, requestId, b.device.id),
      deadline,
    });
    expect(b.storage.getItem('solodawn.login')).toBe(JSON.stringify({ id: requestId, deadline }));
    const again = await b.service.start(false);
    expect(again).toMatchObject({ phase: 'waiting', pending: waited.pending });
    expect(again.devices!.map((d) => d.id).sort()).toStrictEqual([a.device.id, node.id].sort());
  });

  it('does not auto-resend after a deny or timeout when /rv reconnects', async () => {
    const { fake, a, b } = await waiting();
    await a.service.answer(requestId, undefined);
    await vi.waitFor(() => expect(b.heard.settled).toHaveBeenCalledExactlyOnceWith('denied'));
    fake.calls = [];
    // Reconnect / handover triggers ready(); must NOT send a new /api/login on its own.
    b.hear(url, ready);
    await new Promise((r) => setTimeout(r, 20));
    expect(fake.calls).not.toContain('/api/login');
    // Only the person's own resend() starts a new request.
    await b.service.resend();
    expect(fake.calls).toContain('/api/login');
    // While still pending on /rv reconnect, #settle() does nothing when acct.me is not in,
    // even if the server's entries already contain this device.
    const addB = await entry(a.device, fake.bound!, 3, 'add', b.device.id, 'tablet · Firefox');
    await fake.copy!.apply(addB);
    const realMe = fake.me.bind(fake);
    fake.me = () => fake.state('pending');
    b.heard.devices.mockClear();
    b.heard.settled.mockClear();
    fake.calls = [];
    b.hear(url, ready);
    await vi.waitFor(() => expect(fake.calls).toContain('/api/me'));
    await new Promise((r) => setTimeout(r, 15));
    expect(b.heard.devices).not.toHaveBeenCalled();
    expect(b.heard.settled).not.toHaveBeenCalled();
    // If acct.me returns in while the tab has no live request, #settle() does not adopt or throw.
    fake.me = realMe;
    b.storage.removeItem('solodawn.login');
    b.hear(url, ready);
    await vi.waitFor(() => expect(fake.calls).toStrictEqual(['/api/me', '/api/me']));
    await new Promise((r) => setTimeout(r, 15));
    expect(b.heard.devices).not.toHaveBeenCalled();
    expect(b.heard.settled).not.toHaveBeenCalled();
  });

  it('is shown on a signed-in device of the person, with three numbers, the right one among them', async () => {
    const { a, b } = await waiting();
    const code = await loginNumber(crypto, requestId, b.device.id);
    expect(a.heard.request).toHaveBeenCalledOnce();
    const request = a.heard.request.mock.calls[0][0];
    expect(request).toMatchObject({
      id: requestId,
      device: 'tablet',
      browser: 'Firefox',
      place: 'Asia/Bangkok',
      fingerprint: b.device.fingerprint,
    });
    expect(request.at).toBeTypeOf('number');
    expect(request.choices).toHaveLength(3);
    expect(request.choices).toContain(code);
    expect(new Set(request.choices).size).toBe(3);
  });

  it('adds the device on the right number, which then adopts the person', async () => {
    const { a, b, log } = await waiting();
    const code = await loginNumber(crypto, requestId, b.device.id);
    expect(await a.service.answer(requestId, code)).toBe(true);
    const added = devlogs(a).at(-1)!;
    expect(JSON.parse(added.entries[0].p)).toMatchObject({
      t: 'device',
      user: log.user,
      ver: 3,
      op: 'add',
      dev: b.device.id,
      kind: 'browser',
      name: 'tablet · Firefox',
    });
    expect((await ownerOf(a))!.valid(b.device.id)).toBe(true);
    await vi.waitFor(() => expect(b.heard.settled).toHaveBeenCalledExactlyOnceWith('confirmed'));
    expect(b.heard.devices.mock.calls[0][0].map((d: { id: string }) => d.id)).toContain(
      b.device.id,
    );
    expect((await ownerOf(b))!.user).toBe(log.user);
    expect(b.storage.getItem('solodawn.login')).toBe(null);
    expect(b.sent.at(-2)).toStrictEqual({ t: 'acct', user: log.user });
  });

  it('refuses on another number or "not me", and the waiting device hears it', async () => {
    const { a, b, fake } = await waiting();
    const code = await loginNumber(crypto, requestId, b.device.id);
    expect(await a.service.answer(requestId, code === 10 ? 11 : 10)).toBe(false);
    expect(fake.calls.at(-1)).toBe('/api/login/deny');
    await vi.waitFor(() => expect(b.heard.settled).toHaveBeenCalledExactlyOnceWith('denied'));
    expect(b.storage.getItem('solodawn.login')).toBe(null);
    expect((await ownerOf(a))!.valid(b.device.id)).toBe(false);
    await b.service.resend();
    expect(await a.service.answer(requestId, undefined)).toBe(false);
    expect(fake.calls.at(-1)).toBe('/api/login/deny');
    await vi.waitFor(() => expect(b.heard.settled).toHaveBeenCalledTimes(2));
  });

  it('drops a login frame for another person', async () => {
    const { a } = await person();
    const other = { t: 'login', id: requestId, user: (await newDevice()).id, k: node.id };
    a.hear(url, { ...other, device: 'd', browser: 'b', zone: 'z', at: 1 } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(a.heard.request).not.toHaveBeenCalled();
  });

  it('shows no card on a browser whose last sign-in was not in', async () => {
    const { a, fake, log } = await person();
    await a.service.signOut(false);
    const frame = { t: 'login', id: requestId, user: log.user, k: node.id };
    a.hear(url, { ...frame, device: 'd', browser: 'b', zone: 'z', at: 1 } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(a.heard.request).not.toHaveBeenCalled();
    expect(fake.calls.at(-1)).toBe('/auth/logout');
  });

  it('ignores the end of a request that is not its own', async () => {
    const { b } = await waiting();
    b.hear(url, { t: 'login.done', id: 'AAAAAAAAAAAAAAAAAAAAAA', ok: false } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(b.heard.settled).not.toHaveBeenCalled();
  });

  it('asks again when its connection comes back while it waits', async () => {
    const { a, b, fake } = await waiting();
    const code = await loginNumber(crypto, requestId, b.device.id);
    // The confirmation lands while this browser is away: no login.done reaches it.
    fake.browsers = fake.browsers.filter((each) => each !== b);
    await a.service.answer(requestId, code);
    await vi.waitFor(() => expect(fake.request).toBe(undefined));
    b.hear(url, ready);
    await vi.waitFor(() => expect(b.heard.settled).toHaveBeenCalledExactlyOnceWith('confirmed'));
  });

  it('has timed out after a reload past its deadline, and starts again on request', async () => {
    const { b } = await waiting();
    b.storage.setItem('solodawn.login', JSON.stringify({ id: requestId, deadline: Date.now() }));
    const start = await b.service.start(false);
    expect(start.phase).toBe('timeout');
    const pending = await b.service.resend();
    expect(pending.deadline).toBeGreaterThan(Date.now());
  });

  it('has timed out at its deadline exactly', async () => {
    const { b } = await waiting();
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      b.storage.setItem('solodawn.login', JSON.stringify({ id: requestId, deadline: Date.now() }));
      expect((await b.service.start(false)).phase).toBe('timeout');
      b.storage.setItem(
        'solodawn.login',
        JSON.stringify({ id: requestId, deadline: Date.now() + 1 }),
      );
      expect((await b.service.start(false)).phase).toBe('waiting');
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not adopt the person at its deadline exactly', async () => {
    const { a, b, fake } = await waiting();
    fake.browsers = fake.browsers.filter((each) => each !== b);
    await a.service.answer(requestId, await loginNumber(crypto, requestId, b.device.id));
    await vi.waitFor(() => expect(fake.request).toBe(undefined));
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      b.storage.setItem('solodawn.login', JSON.stringify({ id: requestId, deadline: Date.now() }));
      expect(await b.service.start(false)).toMatchObject({ phase: 'timeout', devices: [] });
      expect(await ownerOf(b)).toBe(undefined);
      b.storage.setItem(
        'solodawn.login',
        JSON.stringify({ id: requestId, deadline: Date.now() + 1 }),
      );
      expect((await b.service.start(false)).phase).toBe('in');
    } finally {
      vi.useRealTimers();
    }
  });

  it('waits on while its connection comes back before the answer', async () => {
    const { b, fake } = await waiting();
    fake.calls = [];
    b.hear(url, ready);
    await vi.waitFor(() => expect(fake.calls).toStrictEqual(['/api/me']));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(b.heard.settled).not.toHaveBeenCalled();
    expect(b.heard.devices).not.toHaveBeenCalled();
  });

  it('does not adopt a log in which no valid device added it', async () => {
    const { a, b, fake, log } = await waiting();
    const code = await loginNumber(crypto, requestId, b.device.id);
    fake.browsers = fake.browsers.filter((each) => each !== b);
    await a.service.answer(requestId, code);
    await vi.waitFor(() => expect(fake.request).toBe(undefined));
    // The browser that added it is revoked since; this browser itself is still in the log.
    await fake.copy!.apply(await entry(node, log.user, 4, 'revoke', a.device.id));
    expect(fake.copy!.valid(b.device.id)).toBe(true);
    expect((await b.service.start(false)).phase).toBe('timeout');
    expect(await ownerOf(b)).toBe(undefined);
  });

  it('does not adopt the person once its deadline has passed', async () => {
    const { a, b } = await waiting();
    b.storage.setItem('solodawn.login', JSON.stringify({ id: requestId, deadline: Date.now() }));
    b.hear(url, { t: 'login.done', id: requestId, ok: true } as Frame);
    await a.service.answer(requestId, await loginNumber(crypto, requestId, b.device.id));
    expect(await b.service.start(false)).toMatchObject({ phase: 'timeout', devices: [] });
    expect(await ownerOf(b)).toBe(undefined);
    expect(b.heard.settled).not.toHaveBeenCalled();
  });

  it('asks for a new request when the tab kept none, or cannot keep one', async () => {
    const { b, fake } = await waiting();
    b.storage.removeItem('solodawn.login');
    fake.calls = [];
    expect((await b.service.start(false)).phase).toBe('waiting');
    expect(fake.calls).toStrictEqual(['/api/me', '/api/login']);
    const blocked = () => {
      throw new Error('blocked');
    };
    b.storage.getItem = blocked;
    b.storage.setItem = blocked;
    b.storage.removeItem = blocked;
    fake.calls = [];
    expect((await b.service.start(false)).phase).toBe('waiting');
    expect(fake.calls).toStrictEqual(['/api/me', '/api/login']);
    b.hear(url, { t: 'login.done', id: requestId, ok: false } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(b.heard.settled).not.toHaveBeenCalled();
  });

  it('reads a kept request that is not one as none', async () => {
    const { b, fake } = await waiting();
    b.storage.setItem('solodawn.login', '{"id":"short"}');
    fake.calls = [];
    await b.service.start(false);
    expect(fake.calls).toStrictEqual(['/api/me', '/api/login']);
  });
});

describe('the device log the service passes on', () => {
  it('is applied to the owner log, and dropped for another person', async () => {
    const { a, log } = await person();
    const phone = await newDevice();
    const add = await entry(a.device, log.user, 3, 'add', phone.id, 'phone · Safari');
    a.hear(url, { t: 'devlog', user: node.id, entries: [add] } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect((await ownerOf(a))!.valid(phone.id)).toBe(false);
    a.hear(url, { t: 'devlog', user: log.user, entries: log.entries } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(a.applied).toStrictEqual([]);
    a.hear(url, { t: 'devlog', user: log.user, entries: [add] } as Frame);
    await vi.waitFor(async () => expect((await ownerOf(a))!.valid(phone.id)).toBe(true));
    expect(a.applied).toStrictEqual([{ t: 'devlog', user: log.user, entries: [add] }]);
    expect((await loadOwner(crypto, () => a.idb)).addrs).toStrictEqual({
      [node.id]: ['ws://192.168.1.5:7777/rv'],
    });
    expect(a.heard.state).not.toHaveBeenCalled();
  });

  it('starts no log for a browser that keeps none', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    const first = await newDevice();
    const log = await logOf(first);
    b.hear(url, { t: 'devlog', user: log.user, entries: log.entries } as Frame);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(await ownerOf(b)).toBe(undefined);
  });

  it('leaves the person when it revokes this browser', async () => {
    const { a, log } = await person();
    const nodeLog = await DeviceLog.replay(crypto, log.user, log.entries);
    const revoke = await entry(a.device, log.user, 3, 'revoke', a.device.id);
    await nodeLog.apply(revoke);
    a.hear(url, { t: 'devlog', user: log.user, entries: [revoke] } as Frame);
    await vi.waitFor(() => expect(a.reload).toHaveBeenCalledOnce());
    expect(await ownerOf(a)).toBe(undefined);
  });
});

describe('removing a device and signing out', () => {
  it('revokes another device and sends the revoke to the service', async () => {
    const { a, fake, log } = await person();
    const devices = await a.service.remove(node.id);
    expect(devices.map((d) => d.id)).toStrictEqual([a.device.id]);
    expect(JSON.parse(devlogs(a).at(-1)!.entries[0].p)).toMatchObject({
      op: 'revoke',
      dev: node.id,
      ver: 3,
      user: log.user,
    });
    expect(JSON.parse(devlogs(a).at(-1)!.entries[0].p)).not.toHaveProperty('kind');
    expect((await ownerOf(a))!.valid(node.id)).toBe(false);
    expect(a.applied).toStrictEqual([
      { t: 'devlog', user: log.user, entries: devlogs(a).at(-1)!.entries },
    ]);
    await vi.waitFor(() => expect(fake.copy!.valid(node.id)).toBe(false));
  });

  it('never revokes the last valid device', async () => {
    const { a } = await person();
    await a.service.remove(node.id);
    await expect(a.service.signOut(true)).rejects.toStrictEqual(new Refused('last'));
    await expect(a.service.remove(a.device.id)).rejects.toStrictEqual(new Refused('last'));
    expect((await ownerOf(a))!.valid(a.device.id)).toBe(true);
    expect(a.session).toBe(true);
    expect(a.reload).not.toHaveBeenCalled();
  });

  it('signs out of the account only, keeping its key and its place in the log', async () => {
    const { a, fake } = await person();
    await a.service.signOut(false);
    expect(a.session).toBe(false);
    expect((await ownerOf(a))!.valid(a.device.id)).toBe(true);
    expect(fake.copy!.valid(a.device.id)).toBe(true);
    expect(a.reload).not.toHaveBeenCalled();
  });

  it('signs out and removes this device: revoke, then logout, then the key goes', async () => {
    const { a, fake } = await person();
    const order: string[] = [];
    a.reload.mockImplementation(() => order.push('reload'));
    fake.calls = [];
    await saveJoined(() => a.idb, { [node.id]: { url, name: 'workstation' } });
    await keep(a.idb, 'key', 'a key');
    expect(await a.service.remove(a.device.id)).toStrictEqual([]);
    expect(fake.calls).toStrictEqual(['/auth/logout']);
    await vi.waitFor(() => expect(fake.copy!.valid(a.device.id)).toBe(false));
    expect(JSON.parse(devlogs(a).at(-1)!.entries[0].p)).toMatchObject({
      op: 'revoke',
      dev: a.device.id,
    });
    expect(await ownerOf(a)).toBe(undefined);
    expect(await kept(a.idb, 'key')).toBe(undefined);
    expect(await kept(a.idb, 'joined')).toBe(undefined);
    expect(await kept(a.idb, 'owner')).toBe(undefined);
    expect(order).toStrictEqual(['reload']);
  });

  it('ignores devlog during signOut(true) so reload fires once, and resets the guard if logout fails', async () => {
    const { a, fake, log } = await person();
    const realFetch = fake.fetch.bind(fake);
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    fake.fetch = async (b, path, init) => {
      if (path === '/auth/logout') await gate;
      return realFetch(b, path, init);
    };
    const leaving = a.service.signOut(true);
    await vi.waitFor(() => expect(devlogs(a).length).toBeGreaterThan(1));
    const revoke = devlogs(a).at(-1)!.entries[0];
    // Deliver the revoke frame while signOut(true) is still waiting on /auth/logout: must not double-reload.
    a.hear(url, { t: 'devlog', user: log.user, entries: [revoke] } as Frame);
    await new Promise((r) => setTimeout(r, 15));
    expect(a.reload).not.toHaveBeenCalled();
    release();
    await leaving;
    expect(a.reload).toHaveBeenCalledOnce();

    // If /auth/logout fails during signOut(true), #leaving resets so a later devlog is still processed.
    const { a: a2, fake: fake2, log: log2 } = await person();
    const realFetch2 = fake2.fetch.bind(fake2);
    fake2.fetch = async (b, path, init) => {
      if (path === '/auth/logout') return err(500, 'unavailable');
      return realFetch2(b, path, init);
    };
    await expect(a2.service.signOut(true)).rejects.toThrow('account service: 500 unavailable');
    const revoke2 = devlogs(a2).at(-1)!.entries[0];
    a2.hear(url, { t: 'devlog', user: log2.user, entries: [revoke2] } as Frame);
    await vi.waitFor(() => expect(a2.reload).toHaveBeenCalledOnce());
  });
});

describe('the other ways in', () => {
  it('is admitted after a computer added this browser by its own key', async () => {
    const { fake, log } = await person();
    const b = await browser(fake);
    await expect(b.service.admitted()).rejects.toThrow('account: pending, not in');
    const mine = await DeviceLog.replay(crypto, log.user, log.entries);
    const add = await entry(node, log.user, 3, 'add', b.device.id, 'tablet · Firefox');
    await mine.apply(add);
    await fake.copy!.apply(add);
    await saveOwner(() => b.idb, mine, {});
    expect((await b.service.signIn()).kind).toBe('in');
    const { account, devices } = await b.service.admitted();
    expect(account.name).toBe('Lin Zhou');
    expect(devices.find((d) => d.self)!.id).toBe(b.device.id);
  });

  it('leaves for the provider to sign in or to link a login', async () => {
    const fake = new FakeService();
    const b = await browser(fake);
    b.service.authorize('github');
    void b.service.link('google');
    expect(b.go.mock.calls).toStrictEqual([['/auth/github/start'], ['/auth/google/start?link=1']]);
    expect(b.service.providers).toStrictEqual(['google', 'github']);
  });

  it('starts again with this browser alone when every device is lost', async () => {
    const { fake, b } = await waiting();
    const devices = await b.service.restart();
    expect(fake.bound).toBe(b.device.id);
    expect(devices.map((d) => [d.id, d.name])).toStrictEqual([[b.device.id, 'tablet · Firefox']]);
    expect(b.sent.at(-2)).toStrictEqual({ t: 'acct', user: b.device.id });
  });

  it('reuses the existing local owner log when restarting from a device that already has one', async () => {
    const { fake } = await person();
    const b = await browser(fake);
    const own = await logOf(b.device);
    await saveOwner(() => b.idb, own, {});
    await b.service.start(false);
    const devices = await b.service.restart();
    expect(fake.bound).toBe(own.user);
    expect(devices.map((d) => [d.id, d.name])).toStrictEqual([[b.device.id, 'laptop · Chrome']]);
  });

  it('has no invitations by account yet', async () => {
    const fake = new FakeService();
    const service: AccountServer = (await browser(fake)).service;
    const later = 'account: inviting by account is not here yet';
    await expect(service.find('kai')).rejects.toThrow(later);
    await expect(
      service.invite('g', { name: 'k', login: { provider: 'github', handle: 'k' } }),
    ).rejects.toThrow(later);
    await expect(service.withdraw('i')).rejects.toThrow(later);
    await expect(service.accept('i', 'n')).rejects.toThrow(later);
    await expect(service.ignore('i')).rejects.toThrow(later);
  });
});

describe('a rendezvous with accounts at boot', () => {
  it('provides them, at the login without a session, on a path of its own until a session lends one', async () => {
    const { connectAccounts } = await import('./boot');
    history.replaceState(null, '', '/?auth=failed#/onboarding');
    const fetch = vi.fn(async (path: string | URL | Request) =>
      path === '/auth/providers' ? json(200, { providers: ['github'] }) : err(401, 'unauthorized'),
    );
    await connectAccounts({ crypto, css: CSS, idb: () => new IDBFactory(), fetch });
    expect(fetch.mock.calls.map(([path]) => path)).toStrictEqual(['/auth/providers', '/api/me']);
    expect(accounts.on).toBe(true);
    expect(accounts.providers).toStrictEqual(['github']);
    expect(accounts.state).toMatchObject({ phase: 'login', failed: true });
    // Before this tab holds the tab lock, wire opens no own connection.
    expect(connected.options).toHaveLength(0);
    const release = wire.claim();
    expect(connected.options).toHaveLength(1);
    const own = connected.options[0] as { urls: string[]; known: (id: string) => boolean };
    expect(own.urls).toStrictEqual([`ws://${location.host}/rv`]);
    expect(own.known(node.id)).toBe(false);
    const loan = wire.attach(url, () => ({}) as Session);
    expect(connected.close).toHaveBeenCalledOnce();
    loan.detach();
    expect(connected.options).toHaveLength(2);
    release();
    history.replaceState(null, '', '/');
  });
});
