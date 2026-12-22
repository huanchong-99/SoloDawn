import { IDBFactory } from 'fake-indexeddb';
import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  onTestFinished,
  vi,
  type FakeTimersConfig,
} from 'vitest';
import { wire } from './acct-wire';
import { DeviceLog } from './devlog';
import { lost } from './groups.svelte';
import { Device, ed25519, encode, loadDevice, verifyEnvelope } from './identity';
import {
  accountLabel,
  accounts,
  browserName,
  capturePairHash,
  cliName,
  isLocal,
  PairingSession,
  promptFor,
  setAccount,
  signalUrlOf,
  takeLinkSecret,
} from './onboard.svelte';
import { loadOwner, saveOwner } from './owner';
import { mac, newSecret, parseSecret, room, shown, verifyPair } from './pairing';
import type { Listener, Options, Path } from './peer';
import { choose, textIn } from './prefs.svelte';
import type { Ctl, Devlog, HostInfo, Pair, Push, Welcome } from './proto';
import { wireVersion } from './version';

interface FakePeer {
  target: string;
  listener: Listener;
  onpath: (path: Path | undefined) => void;
  sent: Devlog[];
  handle: { unreached: () => void };
}

interface FakeHub {
  options: Options;
  sent: { url: string; frame: unknown }[];
  peers: FakePeer[];
  closed: number;
}

const hubs = vi.hoisted(() => [] as FakeHub[]);
const mockPushes = vi.hoisted(() => [] as ((push: Push) => void)[]);

/** Delivers a push to every mock node opened so far. A session that was destroyed ignores it
 *  (`#active` in `onboard.svelte.ts`), so only the live session of the running test reacts. A
 *  destroyed session still registers its handler when its start settles, which can be after the
 *  next test has emptied `mockPushes`; `mockPushes[0]` would then be that stale handler. */
const pushToMocks = (push: Push) => {
  for (const deliver of [...mockPushes]) deliver(push);
};

const makeCtl = (fn: (req: { t: string }) => Promise<unknown>): Ctl => ({
  request: vi.fn(fn) as unknown as Ctl['request'],
});

vi.mock('./peer', () => ({
  connect: (options: Options) => {
    const hub: FakeHub = { options, sent: [], peers: [], closed: 0 };
    hubs.push(hub);
    return {
      send: (url: string, frame: unknown) => hub.sent.push({ url, frame }),
      close: () => {
        hub.closed += 1;
      },
      peer: (
        target: string,
        listen: () => Listener,
        onpath: (path: Path | undefined) => void = () => {},
      ) => {
        const sent: Devlog[] = [];
        const handle = { send: (frame: Devlog) => sent.push(frame), unreached: () => {} };
        hub.peers.push({ target, listener: listen(), onpath, sent, handle });
        return handle;
      },
    };
  },
}));

vi.mock('./mock', async (actual) => {
  const real = await actual<typeof import('./mock')>();
  return {
    ...real,
    mockCtl: (onpush: (push: Push) => void) => {
      mockPushes.push(onpush);
      return real.mockCtl(onpush);
    },
  };
});

// The countdown is an interval that reads the date. Nothing else is faked: the fake IndexedDB
// schedules its work with timers, and a faked one never runs them.
const countdownClock: FakeTimersConfig = { toFake: ['setInterval', 'clearInterval', 'Date'] };

/** Waits until `check` stops throwing, a turn of the event loop at a time. The wait has no clock
 *  of its own: how long a cold import, a key or a database takes depends on the machine. It ends
 *  with its test, so a wait that is stuck for good ends at the test timeout, prints what `check`
 *  last said, and does not run into the next test. Unlike `vi.waitFor`, it does not move a faked
 *  clock by one poll's time. */
async function until(check: () => void) {
  let over = false;
  let done = false;
  let failure: unknown;
  onTestFinished(() => {
    over = true;
    if (!done) console.error(`until: the test ended while waiting: ${String(failure)}`);
  });
  while (!over) {
    try {
      check();
      done = true;
      return;
    } catch (error) {
      failure = error;
      await new Promise((resolve) => setTimeout(resolve));
    }
  }
  throw failure;
}

const newDevice = async () =>
  Device.of(crypto, await crypto.subtle.generateKey(ed25519, false, ['sign', 'verify']));
const makeId = () => encode(crypto.getRandomValues(new Uint8Array(16)));

async function signDeviceAdd(
  signer: Device,
  user: string,
  ver: number,
  dev: string,
  kind: 'node' | 'browser',
  name: string,
) {
  return signer.sign(
    JSON.stringify({
      t: 'device',
      n: makeId(),
      ts: Date.now(),
      user,
      ver,
      op: 'add',
      dev,
      kind,
      name,
    }),
  );
}

function welcomeOf(device: string, owner: boolean, name = 'MacBook'): Welcome {
  return {
    t: 'welcome',
    re: 1,
    ok: true,
    v: 1,
    device,
    name,
    version: 'v0.4.0',
    time: 1000,
    addrs: ['wss://rv.example/rv'],
    groups: [],
    owner,
  };
}

function hostInfoOf(device: string, agents: HostInfo['agents'], name = 'MacBook'): HostInfo {
  return {
    t: 'host.info',
    re: 2,
    ok: true,
    device,
    name,
    os: 'macOS 15',
    version: 'v0.4.0',
    exe: '/usr/local/bin/solodawn',
    open: 0,
    max_open: 4,
    offline: false,
    update: null,
    homes: [],
    relay: null,
    agents,
    settings: {
      retention_days: 90,
      idle_minutes: 15,
      default_level: 3,
      all_level3: false,
      approvers: [],
    },
  };
}

let idb: IDBFactory;

beforeEach(() => {
  hubs.length = 0;
  mockPushes.length = 0;
  idb = new IDBFactory();
  vi.stubGlobal('indexedDB', idb);
  location.hash = '';
  choose('lang', 'en');
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  location.hash = '';
  localStorage.clear();
});

describe('labels, URLs, prompts and #pair= capture', () => {
  it('maps known CLI and account identifiers and keeps unknown ones verbatim', () => {
    expect(accounts).toEqual(['personal', 'team', 'api_key']);
    expect(cliName('claude')).toBe('Claude Code');
    expect(cliName('codex')).toBe('Codex');
    expect(cliName('opencode')).toBe('OpenCode');
    expect(cliName('qwen')).toBe('Qwen Code');
    expect(cliName('dsh')).toBe('DSH');
    expect(cliName('custom')).toBe('custom');

    choose('lang', 'en');
    expect(accountLabel('personal')).toBe('Personal subscription');
    expect(accountLabel('team')).toBe('Team plan');
    expect(accountLabel('api_key')).toBe('API key');
    expect(accountLabel('enterprise')).toBe('enterprise');
    expect(accountLabel('api_key', 'opencode')).toBe('API key');
    expect(accountLabel('api_key', 'dsh')).toBe("DSH's own sign-in");

    choose('lang', 'zh-CN');
    expect(accountLabel('personal')).toBe('个人订阅');
    expect(accountLabel('team')).toBe('团队方案');
    expect(accountLabel('api_key')).toBe('API key');
    expect(accountLabel('api_key', 'dsh')).toBe('用 DSH 自己的登录');
  });

  it('emits --rendezvous matching the page origin and names the release of the build', () => {
    const code = '7K2M-9QXD-4F8T-WB3N';
    expect(signalUrlOf({ protocol: 'https:', host: 'solodawn.org' })).toBe('wss://solodawn.org/rv');
    expect(signalUrlOf({ protocol: 'http:', host: 'localhost:47800' })).toBe(
      'ws://localhost:47800/rv',
    );
    expect(signalUrlOf()).toBe(`ws://${location.host}/rv`);

    const enPrompt = promptFor('en', code, {
      origin: 'https://solodawn.org',
      protocol: 'https:',
      host: 'solodawn.org',
    });
    expect(enPrompt).toContain('https://solodawn.org/install.md');
    expect(enPrompt).toContain(
      '2. Download the node program of release dev for this system, and verify its SHA-256',
    );
    expect(enPrompt).toContain('3. Join with pairing code');
    expect(enPrompt).not.toContain('git config');
    expect(enPrompt).not.toContain('4. ');
    expect(enPrompt).toContain(code);
    expect(enPrompt).not.toMatch(/\{(install|code|rv|version)\}/);
    expect(enPrompt).toContain('--rendezvous wss://solodawn.org/rv');
    expect(enPrompt).not.toContain('pair-browser');

    vi.stubEnv('VITE_RELEASE', 'v3.0.0-rc.11');
    const zhPrompt = promptFor('zh-CN', code, {
      origin: 'http://192.0.2.10:47800',
      protocol: 'http:',
      host: '192.0.2.10:47800',
    });
    expect(zhPrompt).toContain('http://192.0.2.10:47800/install.md');
    expect(zhPrompt).toContain('2. 下载 v3.0.0-rc.11 版本里适合本机系统的节点程序');
    expect(zhPrompt).toContain('3. 用配对码');
    expect(zhPrompt).not.toContain('git config');
    expect(zhPrompt).not.toContain('4. ');
    expect(zhPrompt).toContain(code);
    expect(zhPrompt).toContain('--rendezvous ws://192.0.2.10:47800/rv');
    expect(zhPrompt).not.toContain('pair-browser');

    expect(promptFor('en', code)).toContain(`${location.origin}/install.md`);
  });

  it('tells the AI that the node is installed and running when a node serves the page to its own computer', () => {
    const code = '7K2M-9QXD-4F8T-WB3N';
    for (const host of ['localhost:47800', '127.0.0.1:47800', '[::1]:47800']) {
      const loc = { origin: `http://${host}`, protocol: 'http:', host };
      expect(isLocal(loc.origin)).toBe(true);
      const en = promptFor('en', code, loc);
      expect(en).toContain('already installed and running on this computer');
      expect(en).toContain(`2. Run: solodawn pair ${code}\n`);
      expect(en).not.toContain('--rendezvous');
      expect(en).toContain(
        'If the command says this computer already has an owner, run solodawn pair-browser instead and give me the link it prints to open in this browser.',
      );
      expect(en).toContain(`http://${host}/install.md`);
      expect(en).not.toContain('SHA-256');
      expect(en).not.toMatch(/\{(install|code|rv|version)\}/);
      const zh = promptFor('zh-CN', code, loc);
      expect(zh).toContain('已经装在这台电脑上并且正在运行');
      expect(zh).toContain(`2. 直接运行：solodawn pair ${code}\n`);
      expect(zh).not.toContain('--rendezvous');
      expect(zh).toContain(
        '如果命令提示这台电脑已经有主人，请改运行 solodawn pair-browser，把打印出来的链接发给我在这个浏览器里打开。',
      );
      expect(zh).toContain(`http://${host}/install.md`);
      expect(zh).not.toContain('SHA-256');
      expect(zh).not.toMatch(/\{(install|code|rv|version)\}/);
    }
    expect(isLocal('https://rv.example/#pair=7K2M-9QXD-4F8T-WB3N')).toBe(false);
    expect(isLocal('http://localhost.example:47800')).toBe(false);
  });

  it('marks where the Chinese headline of link pairing may break, as Chinese headlines break only at a mark', () => {
    // onboarding.css keeps a Chinese headline whole between its marks (word-break: keep-all).
    expect(textIn('zh-CN', 'pairing.browser.title')).toBe('正在把这个浏览器\u200b接入你的电脑');
  });

  it('captures only #pair=<secret> fragments and claims each secret once', () => {
    location.hash = '#/groups';
    capturePairHash();
    expect(location.hash).toBe('#/groups');
    expect(takeLinkSecret()).toBeUndefined();

    location.hash = '#pair=7K2M%2D9QXD-4F8T-WB3N';
    capturePairHash();
    expect(location.hash).toBe('#/onboarding');
    expect(takeLinkSecret()).toBe('7K2M-9QXD-4F8T-WB3N');
    expect(takeLinkSecret()).toBeUndefined();

    location.hash = '#pair=%E0%A4%A';
    expect(takeLinkSecret()).toBe('%E0%A4%A');
    expect(location.hash).toBe('#/onboarding');
    expect(takeLinkSecret()).toBeUndefined();
  });
});

describe('setAccount', () => {
  it('signs agent.set and returns the node answer or lost when disconnected', async () => {
    const signer = await newDevice();
    const target = await newDevice();
    expect(await setAccount(undefined, signer, target.id, 'claude', 'personal')).toStrictEqual({
      re: 0,
      err: { code: 'lost', msg: 'connection lost' },
    });

    const sent: unknown[] = [];
    const okCtl = {
      request: vi.fn(async (req: unknown) => {
        sent.push(req);
        return { re: 1, ok: true };
      }),
    } as unknown as Ctl;

    const before = Date.now();
    const res = await setAccount(okCtl, signer, target.id, 'codex', 'api_key');
    expect(res).toStrictEqual({ re: 1, ok: true });
    const frame = sent[0] as { t: string; env: { p: string; k: string; s: string } };
    expect(frame.t).toBe('cmd');
    expect(await verifyEnvelope(crypto, frame.env)).toBe(true);
    const payload = JSON.parse(frame.env.p) as Record<string, unknown>;
    expect(payload).toMatchObject({
      t: 'agent.set',
      to: target.id,
      agent: 'codex',
      account: 'api_key',
    });
    expect(typeof payload.n).toBe('string');
    expect(payload.ts as number).toBeGreaterThanOrEqual(before);

    const dropCtl = {
      request: () => Promise.reject(new Error('closed')),
    } as unknown as Ctl;
    expect(await setAccount(dropCtl, signer, target.id, 'codex', 'team')).toStrictEqual({
      re: 0,
      err: { code: 'lost', msg: 'connection lost' },
    });
  });
});

describe('PairingSession mock, countdown and storage checks', () => {
  it('names the external agent in the reader’s language', () => {
    expect(cliName('external')).toBe('External AI');
  });
  it('loads mock state, reacts to host.info pushes, and declares accounts', async () => {
    const session = new PairingSession('mock');
    await until(() => expect(session.stage).toBe('accounts'));
    expect(session.role).toBe('a');
    expect(session.code).toMatch(/^([0-9A-HJKMNP-TV-Z]{4}-){3}[0-9A-HJKMNP-TV-Z]{4}$/);
    expect(session.enrolled).toBe(true);
    expect(session.browserFingerprint).toMatch(/^[0-9A-F]{4} [0-9A-F]{4} [0-9A-F]{4}$/);
    expect(session.node?.name).toBe('workstation');
    expect(session.path?.kind).toBe('direct');
    expect(session.path?.rtt).toBe(12);
    expect(session.node?.id).toBeTypeOf('string');
    expect(session.node?.fingerprint).toMatch(/^[0-9A-F]{4} [0-9A-F]{4} [0-9A-F]{4}$/);
    expect(session.agents?.map((a) => [a.agent, a.account])).toEqual([
      ['claude', 'personal'],
      ['codex', null],
    ]);

    const declaring = session.setAccount('codex', 'team');
    expect(session.busy).toBe(true);
    await declaring;
    expect(session.busy).toBe(false);
    expect(session.agents?.map((a) => [a.agent, a.account])).toEqual([
      ['claude', 'personal'],
      ['codex', 'team'],
    ]);
    expect(session.stage).toBe('ready');

    const pushInfo = {
      ...hostInfoOf(session.node!.id, [], 'renamed-mac'),
      re: undefined,
      ok: undefined,
    };
    pushToMocks(pushInfo as never);
    expect(session.node?.name).toBe('renamed-mac');
    expect(session.agents).toEqual([]);
    session.destroy();
  });

  it('starts a role b session with a full window, no code and nothing enrolled', () => {
    location.hash = `#pair=${shown(newSecret(crypto))}`;
    const session = new PairingSession('live');
    expect(session.role).toBe('b');
    expect(session.code).toBe('');
    expect(session.remaining).toBe(600);
    expect(session.stage).toBe('waiting');
    expect(session.browserFingerprint).toBe('');
    expect(session.enrolled).toBe(false);
    expect(session.busy).toBe(false);
    session.destroy();
  });

  it('finishes onboarding without declaring an account for an external agent', async () => {
    const session = new PairingSession('mock');
    try {
      await until(() => expect(session.stage).toBe('accounts'));
      const managed = session.agents!.find((agent) => agent.agent === 'claude')!;
      const info = hostInfoOf(session.node!.id, [
        managed,
        {
          agent: 'external',
          cli_version: '',
          account: null,
          login_ok: true,
          driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'none' },
          models: [],
          caps: {},
          groups: [],
        },
      ]);
      pushToMocks({ ...info, re: undefined, ok: undefined } as never);
      expect(session.stage).toBe('ready');
      expect(session.agents).toEqual([managed]);
    } finally {
      session.destroy();
    }
  });

  it('stops mock setup cleanly on destroy or blocked IndexedDB, and skips mock outside DEV', async () => {
    const early = new PairingSession('mock');
    early.destroy();
    await new Promise((r) => setTimeout(r, 20));
    expect(early.node).toBeUndefined();

    vi.stubGlobal('indexedDB', {
      open: () => {
        throw new DOMException('Blocked', 'SecurityError');
      },
    });
    const blockedMock = new PairingSession('mock');
    await new Promise((r) => setTimeout(r, 20));
    expect(blockedMock.node).toBeUndefined();
    blockedMock.destroy();

    vi.stubGlobal('indexedDB', idb);
    vi.stubEnv('DEV', false);
    const prod = new PairingSession('mock');
    await until(() => expect(hubs).toHaveLength(1));
    prod.destroy();
  });

  it('counts down by whole seconds, expires at 0, and clamps past-deadline jumps to 0', async () => {
    vi.useFakeTimers(countdownClock);
    vi.setSystemTime(1_000_000);
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    await vi.advanceTimersByTimeAsync(0);
    expect(session.remaining).toBe(600);
    expect(session.code).not.toBe('');

    vi.setSystemTime(1_000_000 + 598_500);
    await vi.advanceTimersByTimeAsync(1000);
    expect(session.remaining).toBe(1);
    expect(session.stage).toBe('waiting');

    vi.setSystemTime(1_000_000 + 605_000);
    await vi.advanceTimersByTimeAsync(1000);
    expect(session.remaining).toBe(0);
    expect(session.stage).toBe('expired');
    expect(session.code).toBe('');
    expect(hubs[0].closed).toBe(1);
  });

  it('ends a role b window with the expiry of the code’s creator and says why it failed', async () => {
    vi.useFakeTimers(countdownClock);
    vi.setSystemTime(1_000_000);
    const node = await newDevice();
    const link = newSecret(crypto);
    location.hash = `#pair=${shown(link)}`;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const roomId = await room(crypto, link);
    const url = hubs[0].options.urls[0];
    hubs[0].options.heard!(url, { t: 'joined', room: roomId });
    expect(hubs[0].sent[0].frame).toMatchObject({ data: { exp: 1_600_000 } });
    const nodeSelf = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    const data = { t: 'pair' as const, ...nodeSelf, mac: await mac(crypto, link, nodeSelf) };
    hubs[0].options.heard!(url, { t: 'room', room: roomId, data: { ...data, exp: 1_060_000 } });
    await until(() => expect(hubs[0].peers).toHaveLength(1));
    hubs[0].peers[0].handle.unreached();
    expect(session.stage).toBe('linking');
    expect(session.error).toStrictEqual({ step: 3, key: 'unreached' });
    await vi.advanceTimersByTimeAsync(59_000);
    expect(session.stage).toBe('linking');
    await vi.advanceTimersByTimeAsync(1000);
    expect(session.stage).toBe('expired');
    expect(session.error?.key).toBe('unreached');
    hubs[0].peers[0].handle.unreached();
    expect(hubs[0].closed).toBe(1);
  });

  it('forgets an unreached attempt once the node answers and ignores one after the end', async () => {
    const node = await newDevice();
    const link = newSecret(crypto);
    location.hash = `#pair=${shown(link)}`;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const nodeSelf = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    const data = { t: 'pair' as const, ...nodeSelf, mac: await mac(crypto, link, nodeSelf) };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: await room(crypto, link),
      data: { ...data, exp: Date.now() + 3_600_000 },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));
    hubs[0].peers[0].handle.unreached();
    const ctl = makeCtl(async () => hostInfoOf(node.id, []));
    hubs[0].peers[0].listener.online(ctl, welcomeOf(node.id, true));
    expect(session.error).toBeUndefined();
    session.destroy();
    hubs[0].peers[0].handle.unreached();
    expect(session.error).toBeUndefined();
  });

  it('keeps the full window of a role a code whatever expiry the node sends', async () => {
    vi.useFakeTimers(countdownClock);
    vi.setSystemTime(1_000_000);
    const node = await newDevice();
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const secret = parseSecret(session.code);
    const nodeSelf = { role: 'b' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    const data = { t: 'pair' as const, ...nodeSelf, mac: await mac(crypto, secret, nodeSelf) };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: await room(crypto, secret),
      data: { ...data, exp: 1_060_000 },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(session.stage).toBe('linking');
    expect(session.remaining).toBe(540);
    session.destroy();
  });

  it('does not claim that the node keeps trying a direct connection', () => {
    expect(textIn('en', 'pairing.status.relay_note')).not.toMatch(/keeps trying/);
    expect(textIn('zh-CN', 'pairing.status.relay_note')).not.toMatch(/继续尝试/);
  });

  it('lends its signalling path to the account frames until it ends', async () => {
    const listener = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.listener = listener;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const hub = hubs[0];
    const url = hub.options.urls[0];
    hub.options.heard!(url, { t: 'ready', ice: [], ttl: 3600, acct: true });
    expect(listener.ready).toHaveBeenCalledOnce();
    wire.acct('u');
    expect(hub.sent.at(-1)).toStrictEqual({ url, frame: { t: 'acct', user: 'u' } });
    session.destroy();
    const sent = hub.sent.length;
    wire.acct('v');
    expect(hub.sent).toHaveLength(sent);
    wire.listener = undefined;
  });

  it('tracks hasRelay from ready, ice and closed frames and resets on start', async () => {
    const stun = [{ urls: ['stun:rv.example:3478'] }];
    const turnUdp = [
      { urls: ['stun:rv.example:3478'] },
      {
        urls: ['stun:rv.example:3478', 'turn:rv.example:3478?transport=udp'],
        username: 'u',
        credential: 'p',
      },
    ];
    const turnTls = [
      { urls: ['turns:turn.rv.example:443?transport=tcp'], username: 'u', credential: 'p' },
    ];
    const session = new PairingSession('live');
    expect(session.hasRelay).toBe(false);
    await until(() => expect(hubs).toHaveLength(1));
    const hub = hubs[0];
    const url = hub.options.urls[0];
    const hear = hub.options.heard!;

    hear(url, { t: 'ready', ice: [], ttl: 3600 });
    expect(session.hasRelay).toBe(false);

    hear(url, { t: 'ready', ice: stun, ttl: 3600 });
    expect(session.hasRelay).toBe(false);

    hear(url, { t: 'closed' });
    expect(session.hasRelay).toBe(false);

    hear(url, { t: 'ready', ice: turnUdp, ttl: 3600 });
    expect(session.hasRelay).toBe(true);

    hear(url, { t: 'joined', room: 'r1' });
    expect(session.hasRelay).toBe(true);

    hear(url, { t: 'ice', ice: [], ttl: 3600 });
    expect(session.hasRelay).toBe(false);

    hear(url, { t: 'ice', ice: turnTls, ttl: 3600 });
    expect(session.hasRelay).toBe(true);

    hear(url, { t: 'closed' });
    expect(session.hasRelay).toBe(false);

    hear(url, { t: 'ice', ice: turnTls, ttl: 3600 });
    expect(session.hasRelay).toBe(true);
    await session.start();
    expect(session.hasRelay).toBe(false);
    session.destroy();
  });

  it('counts the mock window down and stops counting after destroy or a bad secret', () => {
    vi.useFakeTimers(countdownClock);
    vi.setSystemTime(1_000_000);
    const mock = new PairingSession('mock');
    vi.advanceTimersByTime(2000);
    expect(mock.remaining).toBe(598);
    mock.destroy();
    vi.advanceTimersByTime(5000);
    expect(mock.remaining).toBe(598);

    location.hash = '#pair=not-valid';
    const bad = new PairingSession('live');
    vi.advanceTimersByTime(601_000);
    expect(bad.stage).toBe('failed');
    bad.destroy();
  });

  it('distinguishes StorageBlocked from other loadOwner failures and bad #pair= secrets', async () => {
    location.hash = '#pair=not-valid';
    const bad = new PairingSession('live');
    expect(bad.role).toBe('b');
    expect(bad.stage).toBe('failed');
    expect(bad.error).toStrictEqual({ step: 1, key: 'bad_secret', code: undefined });
    bad.destroy();

    vi.stubGlobal('indexedDB', {
      open: () => {
        throw new DOMException('Blocked', 'SecurityError');
      },
    });
    const noStorage = new PairingSession('live');
    await until(() => expect(noStorage.stage).toBe('failed'));
    expect(noStorage.error).toStrictEqual({ step: 1, key: 'storage', code: undefined });
    noStorage.destroy();

    const newerIdb = new IDBFactory();
    await loadDevice({ crypto, idb: () => newerIdb });
    const realOpen = newerIdb.open.bind(newerIdb);
    let opens = 0;
    vi.spyOn(newerIdb, 'open').mockImplementation(((name: string, version?: number) => {
      opens += 1;
      return opens === 1 ? realOpen(name, version) : realOpen(name, 99);
    }) as typeof newerIdb.open);
    await new Promise<void>((resolve) => {
      const bump = realOpen('solodawn', 100);
      bump.onsuccess = () => {
        bump.result.close();
        resolve();
      };
    });
    opens = 0;
    vi.spyOn(newerIdb, 'open').mockImplementation(((name: string) =>
      opens++ === 0 ? realOpen(name) : realOpen(name, 1)) as typeof newerIdb.open);
    vi.stubGlobal('indexedDB', newerIdb);
    const otherErr = new PairingSession('live');
    await until(() => expect(otherErr.stage).toBe('failed'));
    expect(otherErr.error).toStrictEqual({ step: 1, key: 'lost', code: undefined });
    otherErr.destroy();
  });
});

/** A browser opened a node's `#pair=` link and dialled the node. */
async function followLink(node: Device, open = () => new PairingSession('live')) {
  const link = newSecret(crypto);
  location.hash = `#pair=${shown(link)}`;
  const s = open();
  const count = hubs.length + 1;
  await until(() => expect(hubs).toHaveLength(count));
  const hub = hubs.at(-1)!;
  const roomId = await room(crypto, link);
  const self = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
  hub.options.heard!(hub.options.urls[0], {
    t: 'room',
    room: roomId,
    data: { t: 'pair', ...self, mac: await mac(crypto, link, self) },
  });
  await until(() => expect(hub.peers).toHaveLength(1));
  return { session: s, peer: hub.peers[0] };
}

describe('PairingSession live role a and role b flows', () => {
  it('enrols a first node and then a second node, filtering room messages and known keys', async () => {
    let persistCalls = 0;
    Object.defineProperty(navigator, 'storage', {
      configurable: true,
      value: {
        persist: async () => {
          persistCalls += 1;
          throw new Error('ignored');
        },
      },
    });

    const node1 = await newDevice();
    const node2 = await newDevice();
    const stranger = await newDevice();

    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const hub = hubs[0];
    expect(hub.options.urls).toStrictEqual([`ws://${location.host}/rv`]);
    expect(hub.options.name).toBe(browserName);
    expect(hub.options.known(stranger.id)).toBe(false);

    const secret = parseSecret(session.code);
    const roomId = await room(crypto, secret);
    const url = hub.options.urls[0];

    hub.options.heard!(url, { t: 'presence', k: node1.id, on: true });
    hub.options.heard!(url, { t: 'ready', ice: [], ttl: 60 });
    expect(hub.sent).toStrictEqual([{ url, frame: { t: 'join', room: roomId } }]);

    hub.options.heard!(url, { t: 'joined', room: 'other-room' });
    expect(hub.sent).toHaveLength(1);

    hub.options.heard!(url, { t: 'joined', room: roomId });
    expect(hub.sent).toHaveLength(2);
    const ourPair = (hub.sent[1].frame as { data: Pair }).data;
    expect(hub.sent[1].frame).toMatchObject({ t: 'room', room: roomId, data: { t: 'pair' } });
    expect(await verifyPair(crypto, secret, ourPair, 'a')).toBe(true);

    // Ignore wrong room, non-node kind, wrong role, and forged mac; dial only once on race.
    const validSelf = { role: 'b' as const, k: node1.id, kind: 'node' as const, name: 'mac-1' };
    const validPair: Pair = { t: 'pair', ...validSelf, mac: await mac(crypto, secret, validSelf) };
    const wrongRole = { role: 'a' as const, k: node1.id, kind: 'node' as const, name: 'mac-1' };
    hub.options.heard!(url, { t: 'room', room: 'other', data: validPair });
    hub.options.heard!(url, { t: 'room', room: roomId, data: ourPair });
    hub.options.heard!(url, {
      t: 'room',
      room: roomId,
      data: { t: 'pair', ...wrongRole, mac: await mac(crypto, secret, wrongRole) },
    });
    hub.options.heard!(url, { t: 'room', room: roomId, data: { ...validPair, mac: 'bad' } });
    const asBrowser = { ...validSelf, kind: 'browser' as const };
    hub.options.heard!(url, {
      t: 'room',
      room: roomId,
      data: { t: 'pair', ...asBrowser, mac: await mac(crypto, secret, asBrowser) },
    });
    await new Promise((r) => setTimeout(r, 15));
    expect(hub.peers).toHaveLength(0);

    // The twin and the first pair both ask for the fingerprint before either is dialled; given
    // together, both are dialled or told apart in the same turn, with nothing to arrive later.
    const digest = crypto.subtle.digest.bind(crypto.subtle);
    const turns: (() => void)[] = [];
    const held = vi.spyOn(crypto.subtle, 'digest').mockImplementation(async (...args) => {
      const hash = await digest(...args);
      return new Promise((resolve) => turns.push(() => resolve(hash)));
    });
    hub.options.heard!(url, { t: 'room', room: roomId, data: validPair });
    hub.options.heard!(url, { t: 'room', room: roomId, data: validPair });
    await until(() => expect(turns).toHaveLength(2));
    held.mockRestore();
    for (const turn of turns) turn();
    await until(() => expect(hub.peers.length).toBeGreaterThan(0));
    expect(hub.peers).toHaveLength(1);
    expect(session.stage).toBe('linking');
    expect(session.node?.id).toBe(node1.id);
    expect(hub.options.known(node1.id)).toBe(true);

    // Once paired, further ready frames do not join another room.
    hub.options.heard!(url, { t: 'ready', ice: [], ttl: 60 });
    expect(hub.sent).toHaveLength(2);
    // Nor does a room that is full now end the pairing.
    hub.options.heard!(url, { t: 'full', room: roomId });
    expect([session.stage, session.error]).toEqual(['linking', undefined]);

    const peer = hub.peers[0];
    peer.onpath({ kind: 'relay', rtt: 45, since: 1 });
    expect(session.path?.kind).toBe('relay');

    const requests: unknown[] = [];
    const ctl = makeCtl(async (req) => {
      requests.push(req);
      if (req.t === 'hello') return welcomeOf(node1.id, true, 'Mac One');
      return hostInfoOf(node1.id, [
        {
          agent: 'claude',
          cli_version: '1.0',
          account: null,
          login_ok: true,
          driver: { accounts: ['api_key'], takeover: 'none' },
          models: [],
          caps: {},
          groups: [],
        },
        {
          agent: 'codex',
          cli_version: '1.0',
          account: 'api_key',
          login_ok: true,
          driver: { accounts: ['api_key'], takeover: 'none' },
          models: [],
          caps: {},
          groups: [],
        },
      ]);
    });

    peer.listener.online(ctl, welcomeOf(node1.id, false, 'Mac One'));
    await until(() => expect(session.stage).toBe('accounts'));
    expect(peer.sent).toHaveLength(1);
    expect(peer.sent[0].t).toBe('devlog');
    expect(peer.sent[0].entries).toHaveLength(2);
    expect(persistCalls).toBe(1);
    expect(session.code).toBe('');
    expect(session.enrolled).toBe(true);

    const hello = { t: 'hello', kind: 'browser', name: browserName, addrs: [] };
    expect(requests[0]).toEqual({ ...hello, v: wireVersion });
    expect(requests[1]).not.toMatchObject({ t: 'hello' });

    // Late signalling frames after enrolment are ignored; non-onboarding pushes and devlog in role a are ignored.
    hub.options.heard!(url, { t: 'ready', ice: [], ttl: 60 });
    peer.listener.push({ t: 'groups', groups: [] });
    peer.listener.push({ t: 'devlog', user: node1.id, entries: [] });
    peer.listener.online(ctl, welcomeOf(node1.id, true, 'Mac One v2'));
    await until(() => expect(session.node?.name).toBe('Mac One v2'));
    await loadOwner(crypto, () => idb);
    expect(peer.sent).toHaveLength(1);
    expect(requests).toHaveLength(2);
    peer.listener.offline();
    expect(session.stage).toBe('accounts');

    // Step-4 refusal keeps connection alive; retry clears error; lost connection fails session.
    let nextCmd: unknown = { re: 3, err: { code: 'bad_request', msg: 'bad' } };
    const cmdCtl = makeCtl(async () => nextCmd);
    peer.listener.online(cmdCtl, welcomeOf(node1.id, true, 'Mac One v2'));
    await session.setAccount('claude', 'personal');
    expect(session.error).toStrictEqual({ step: 4, key: 'refused', code: 'bad_request' });
    expect(session.stage).toBe('accounts');

    nextCmd = { re: 4, ok: true };
    await session.setAccount('claude', 'personal');
    expect(session.error).toBeUndefined();
    expect(session.stage).toBe('ready');

    const failCtl = makeCtl(() => Promise.reject(new Error('gone')));
    peer.listener.online(failCtl, welcomeOf(node1.id, true, 'Mac One v2'));
    await session.setAccount('claude', 'team');
    expect(session.stage).toBe('failed');
    expect(session.error).toStrictEqual({ step: 4, key: 'lost', code: undefined });

    // Pairing a second computer appends entry 3 to the stored owner log; re-pairing node2 adds nothing.
    await session.start();
    await until(() => expect(hubs).toHaveLength(2));
    const hub2 = hubs[1];
    expect(hub2.options.known(node1.id)).toBe(true);
    expect(hub2.options.known(node2.id)).toBe(false);

    const secret2 = parseSecret(session.code);
    const room2 = await room(crypto, secret2);
    const self2 = { role: 'b' as const, k: node2.id, kind: 'node' as const, name: 'mac-2' };
    hub2.options.heard!(url, {
      t: 'room',
      room: room2,
      data: { t: 'pair', ...self2, mac: await mac(crypto, secret2, self2) },
    });
    await until(() => expect(hub2.peers).toHaveLength(1));
    const ctl2 = makeCtl(async (req) =>
      req.t === 'hello' ? welcomeOf(node2.id, true, 'Mac Two') : hostInfoOf(node2.id, []),
    );
    hub2.peers[0].listener.online(ctl2, welcomeOf(node2.id, false, 'Mac Two'));
    await until(() => expect(session.stage).toBe('ready'));
    expect(hub2.peers[0].sent[0].entries).toHaveLength(3);

    // Re-pairing an already valid node sends the 3-entry log unchanged.
    await session.start();
    expect(hub2.closed).toBe(1);
    await until(() => expect(hubs).toHaveLength(3));
    const secret3 = parseSecret(session.code);
    const room3 = await room(crypto, secret3);
    hubs[2].options.heard!(url, {
      t: 'room',
      room: room3,
      data: { t: 'pair', ...self2, mac: await mac(crypto, secret3, self2) },
    });
    await until(() => expect(hubs[2].peers).toHaveLength(1));
    hubs[2].peers[0].listener.online(ctl2, welcomeOf(node2.id, false, 'Mac Two'));
    await until(() => expect(session.stage).toBe('ready'));
    expect(hubs[2].peers[0].sent[0].entries).toHaveLength(3);
    session.destroy();
  });

  it('adopts a device log in role b once log.valid(me) holds, and handles welcome.owner shortcuts', async () => {
    const owner = await newDevice();
    const node = await newDevice();
    const link1 = newSecret(crypto);
    location.hash = `#pair=${shown(link1)}`;

    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    expect(session.role).toBe('b');
    expect(session.code).toBe('');
    const browserDev = await loadDevice({ crypto, idb: () => idb });
    const room1 = await room(crypto, link1);
    const nodeSelf = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: room1,
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link1, nodeSelf) },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));

    const ctl = makeCtl(async (req) =>
      req.t === 'hello' ? welcomeOf(node.id, true) : hostInfoOf(node.id, []),
    );
    const peer = hubs[0].peers[0];
    peer.listener.online(ctl, welcomeOf(node.id, false));

    // Frame 1 omits this browser; frame 2 adds it, signed by another owner device.
    const e1 = await signDeviceAdd(owner, owner.id, 1, owner.id, 'browser', 'main');
    const e2 = await signDeviceAdd(owner, owner.id, 2, node.id, 'node', 'desk');
    const e3 = await signDeviceAdd(owner, owner.id, 3, browserDev.id, 'browser', 'Browser');
    peer.listener.push({ t: 'devlog', user: owner.id, entries: [e1, e2] });
    peer.listener.push({ t: 'devlog', user: owner.id, entries: [e3] });
    await until(() => expect(session.stage).toBe('confirm'));
    expect((await loadOwner(crypto, () => idb)).log).toBeUndefined();
    // Extra devlog frames while awaiting confirmation are ignored.
    const applyWhileConfirm = vi.spyOn(DeviceLog.prototype, 'apply');
    peer.listener.push({ t: 'devlog', user: owner.id, entries: [e3] });
    expect(applyWhileConfirm).not.toHaveBeenCalled();
    applyWhileConfirm.mockRestore();

    await session.trustComputer();
    await until(() => expect(session.stage).toBe('ready'));
    // trustComputer outside 'confirm' is a no-op.
    await session.trustComputer();
    const stored = await loadOwner(crypto, () => idb);
    expect(stored.log?.valid(browserDev.id)).toBe(true);

    // Role b when welcome.owner is false and browser already holds an ownerLog fails unadopted.
    const link2 = newSecret(crypto);
    location.hash = `#pair=${shown(link2)}`;
    await session.start();
    await until(() => expect(hubs).toHaveLength(2));
    const room2 = await room(crypto, link2);
    hubs[1].options.heard!(hubs[1].options.urls[0], {
      t: 'room',
      room: room2,
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link2, nodeSelf) },
    });
    await until(() => expect(hubs[1].peers).toHaveLength(1));
    hubs[1].peers[0].listener.online(ctl, welcomeOf(node.id, false));
    await until(() => expect(session.stage).toBe('failed'));
    expect(session.error).toStrictEqual({ step: 3, key: 'unadopted', code: undefined });

    // Already-owned browser whose ownerLog includes node finishes on welcome.owner === true,
    // even without navigator.storage, and ignores subsequent devlog/online/stale callbacks.
    Object.defineProperty(navigator, 'storage', { configurable: true, value: undefined });
    const link3 = newSecret(crypto);
    location.hash = `#pair=${shown(link3)}`;
    const quick = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(3));
    const room3 = await room(crypto, link3);
    hubs[2].options.heard!(hubs[2].options.urls[0], {
      t: 'room',
      room: room3,
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link3, nodeSelf) },
    });
    await until(() => expect(hubs[2].peers).toHaveLength(1));
    hubs[2].peers[0].listener.online(ctl, welcomeOf(node.id, true));
    await until(() => expect(quick.stage).toBe('ready'));
    const entry = { p: '{}', k: 'x', s: 'y' };
    const apply = vi.spyOn(DeviceLog.prototype, 'apply');
    hubs[2].peers[0].listener.push({ t: 'devlog', user: node.id, entries: [entry] });
    expect(apply).not.toHaveBeenCalled();
    const asked = vi.mocked(ctl.request).mock.calls.length;
    hubs[2].peers[0].listener.online(ctl, welcomeOf(node.id, true, 'again'));
    expect(ctl.request).toHaveBeenCalledTimes(asked);
    expect(quick.node?.name).toBe('again');
    quick.destroy();
    // Stale callbacks after destroy leave state untouched.
    hubs[2].peers[0].listener.push(hostInfoOf(node.id, [], 'pushed') as never);
    hubs[2].peers[0].onpath({ kind: 'direct', rtt: 5, since: 2 });
    hubs[2].peers[0].listener.online(ctl, welcomeOf(node.id, true, 'stale'));
    hubs[2].peers[0].listener.push({ t: 'groups', groups: [] });
    hubs[2].peers[0].listener.offline();
    hubs[2].peers[0].listener.refused!('forbidden');
    expect(quick.stage).toBe('ready');
    expect(quick.node?.name).toBe('again');
    expect(quick.path).toBeUndefined();
    session.destroy();
  });

  describe('a device log that comes in several frames', () => {
    const { subtle } = crypto;
    const broken = { p: '{}', k: 'x', s: 'y' };

    /** A browser at the end of a link, connected to the node, and the log that adds both. */
    async function linked() {
      const [owner, node] = [await newDevice(), await newDevice()];
      const { session, peer } = await followLink(node);
      const me = await loadDevice({ crypto, idb: () => idb });
      const log = [
        await signDeviceAdd(owner, owner.id, 1, owner.id, 'browser', 'main'),
        await signDeviceAdd(owner, owner.id, 2, node.id, 'node', 'desk'),
        await signDeviceAdd(owner, owner.id, 3, me.id, 'browser', 'Browser'),
      ];
      const ctl = makeCtl(async (req) =>
        req.t === 'hello' ? welcomeOf(node.id, true) : hostInfoOf(node.id, []),
      );
      peer.listener.online(ctl, welcomeOf(node.id, false));
      const push = (...entries: Devlog['entries']) =>
        peer.listener.push({ t: 'devlog', user: owner.id, entries });
      return { session, peer, log, push };
    }

    /** Holds the check of each signature until it is let go. `rest` lets go of all, and is over
     *  when what waited for them has run. */
    function checks() {
      const verify = subtle.verify.bind(subtle);
      const held: (() => void)[] = [];
      const spy = vi.spyOn(subtle, 'verify').mockImplementation(async (...args) => {
        const ok = await verify(...args);
        if (args[0] !== 'HMAC') await new Promise<void>((go) => held.push(go));
        return ok;
      });
      const next = async () => {
        await until(() => expect(held).not.toHaveLength(0));
        held.shift()!();
      };
      const rest = async (count: number) => {
        for (let i = 0; i < count; i++) await next();
        spy.mockRestore();
        await new Promise((resolve) => setTimeout(resolve));
      };
      return { next, rest };
    }

    it('is not adopted before the frame that adds this browser', async () => {
      const { session, log, push } = await linked();
      const { rest } = checks();
      push(log[0], log[1]);
      await rest(2);
      expect([session.stage, session.enrolled]).toEqual(['linking', false]);
      push(log[2]);
      await until(() => expect(session.stage).toBe('confirm'));
      session.destroy();
    });

    it('fails for one refused entry, whatever is right around it', async () => {
      const { session, log, push } = await linked();
      push(log[0], broken, log[2]);
      push(log[1], broken);
      await until(() => expect(session.stage).toBe('failed'));
      expect(session.error).toStrictEqual({ step: 3, key: 'unadopted', code: undefined });
    });

    it('asks once, and what is still on its way then changes nothing', async () => {
      const { session, log, push } = await linked();
      const { next, rest } = checks();
      push(...log);
      push(...log);
      push(broken);
      for (let i = 0; i < 3; i++) await next();
      await until(() => expect(session.stage).toBe('confirm'));
      await session.trustComputer();
      await until(() => expect(session.stage).toBe('ready'));
      await rest(3);
      expect([session.stage, session.error]).toEqual(['ready', undefined]);
      session.destroy();
    });

    it('does not bring back a pairing that ended while it was checked', async () => {
      const lost = await linked();
      const first = checks();
      lost.push(...lost.log);
      lost.peer.listener.offline();
      await first.rest(3);
      expect(lost.session.stage).toBe('failed');
      expect(lost.session.error).toStrictEqual({ step: 3, key: 'lost', code: undefined });

      const left = await linked();
      const second = checks();
      left.push(...left.log);
      left.session.destroy();
      await second.rest(3);
      expect(left.session.stage).toBe('linking');
    });

    it('does not take the log of one link for that of the next', async () => {
      const { session, log, push } = await linked();
      const { rest } = checks();
      push(...log);
      const next = await newDevice();
      const { peer } = await followLink(next, () => {
        void session.start();
        return session;
      });
      peer.listener.online(
        makeCtl(async () => ({})),
        welcomeOf(next.id, false),
      );
      await rest(3);
      expect([session.stage, session.node?.id]).toEqual(['linking', next.id]);
      session.destroy();
    });
  });

  it('reports peer refusals, bad devlogs, confirmOwner failures, offline drops and host.info errors', async () => {
    const node = await newDevice();

    const dialRoleB = () => {
      idb = new IDBFactory();
      vi.stubGlobal('indexedDB', idb);
      return followLink(node);
    };

    // 1. setAccount before agents or node are known is a no-op; peer refusal fails step 3.
    {
      const { session } = await dialRoleB();
      await session.setAccount('claude', 'personal');
      expect(session.stage).toBe('linking');
      session.destroy();
    }
    {
      const idle = new PairingSession('live');
      await idle.setAccount('claude', 'personal');
      expect(idle.stage).toBe('waiting');
      idle.destroy();
    }
    // Destroy mid-flight during live startup, dial, enrol, finishEnrolment and fetchHostInfo.
    {
      const opened = hubs.length;
      const cancelledStart = new PairingSession('live');
      cancelledStart.destroy();
      await new Promise((r) => setTimeout(r, 15));
      expect(cancelledStart.stage).toBe('waiting');
      expect(hubs).toHaveLength(opened);
    }
    {
      Object.defineProperty(navigator, 'storage', { configurable: true, value: {} });
      const s = new PairingSession('live');
      const count = hubs.length + 1;
      await until(() => expect(hubs).toHaveLength(count));
      const hub = hubs.at(-1)!;
      const secret = parseSecret(s.code);
      const roomId = await room(crypto, secret);
      const self = { role: 'b' as const, k: node.id, kind: 'node' as const, name: 'desk' };
      const pair: Pair = { t: 'pair', ...self, mac: await mac(crypto, secret, self) };
      hub.options.heard!(hub.options.urls[0], { t: 'room', room: roomId, data: pair });
      s.destroy();
      await new Promise((r) => setTimeout(r, 15));
      expect(hub.peers).toHaveLength(0);
    }
    {
      idb = new IDBFactory();
      vi.stubGlobal('indexedDB', idb);
      const browserDev = await loadDevice({ crypto, idb: () => idb });
      const log = new DeviceLog(crypto, browserDev.id);
      await log.apply(
        await signDeviceAdd(browserDev, browserDev.id, 1, browserDev.id, 'browser', 'Web'),
      );
      await log.apply(await signDeviceAdd(browserDev, browserDev.id, 2, node.id, 'node', 'desk'));
      await saveOwner(() => idb, log, {});
      const link = newSecret(crypto);
      location.hash = `#pair=${shown(link)}`;
      const session = new PairingSession('live');
      const count = hubs.length + 1;
      await until(() => expect(hubs).toHaveLength(count));
      const hub = hubs.at(-1)!;
      const self = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
      hub.options.heard!(hub.options.urls[0], {
        t: 'room',
        room: await room(crypto, link),
        data: { t: 'pair', ...self, mac: await mac(crypto, link, self) },
      });
      await until(() => expect(hub.peers).toHaveLength(1));
      const peer = hub.peers[0];
      const gate = Promise.withResolvers<unknown>();
      const slowCtl = makeCtl(() => gate.promise);
      peer.listener.online(slowCtl, welcomeOf(node.id, true));
      await new Promise((r) => setTimeout(r, 10));
      session.destroy();
      gate.resolve(hostInfoOf(node.id, []));
      await new Promise((r) => setTimeout(r, 10));
      expect(session.agents).toBeUndefined();
    }
    {
      const s = new PairingSession('live');
      const count = hubs.length + 1;
      await until(() => expect(hubs).toHaveLength(count));
      const hub = hubs.at(-1)!;
      const secret = parseSecret(s.code);
      const roomId = await room(crypto, secret);
      const self = { role: 'b' as const, k: node.id, kind: 'node' as const, name: 'desk' };
      hub.options.heard!(hub.options.urls[0], {
        t: 'room',
        room: roomId,
        data: { t: 'pair', ...self, mac: await mac(crypto, secret, self) },
      });
      await until(() => expect(hub.peers).toHaveLength(1));
      const enrolCtl = makeCtl(async (req) => {
        if (req.t === 'hello') {
          queueMicrotask(() => s.destroy());
          return welcomeOf(node.id, true);
        }
        return hostInfoOf(node.id, []);
      });
      hub.peers[0].listener.online(enrolCtl, welcomeOf(node.id, false));
      await new Promise((r) => setTimeout(r, 15));
      expect(s.enrolled).toBe(false);
    }
    {
      const { session, peer } = await dialRoleB();
      peer.listener.refused!('forbidden');
      expect(session.error).toStrictEqual({ step: 3, key: 'refused', code: 'forbidden' });
      session.destroy();
    }

    // 2. Offline before agents loaded
    {
      const { session, peer } = await dialRoleB();
      peer.listener.offline();
      expect(session.error).toStrictEqual({ step: 3, key: 'lost', code: undefined });
      session.destroy();
    }

    // 3. Invalid devlog entry
    {
      const { session, peer } = await dialRoleB();
      const ctl = makeCtl(async () => ({}));
      peer.listener.online(ctl, welcomeOf(node.id, false));
      peer.listener.push({ t: 'devlog', user: node.id, entries: [{ p: '{}', k: 'x', s: 'y' }] });
      await until(() => expect(session.stage).toBe('failed'));
      expect(session.error).toStrictEqual({ step: 3, key: 'unadopted', code: undefined });
      session.destroy();
    }

    // 4. confirmOwner: lost, refused, not_owner; and host.info: lost, refused
    for (const [label, helloRes, infoRes, expected] of [
      ['hello lost', null, null, { step: 3, key: 'lost', code: undefined }],
      [
        'hello refused',
        { re: 1, err: { code: 'forbidden', msg: 'no' } },
        null,
        { step: 3, key: 'refused', code: 'forbidden' },
      ],
      [
        'not owner',
        welcomeOf(node.id, false),
        null,
        { step: 3, key: 'not_owner', code: undefined },
      ],
      ['host.info lost', welcomeOf(node.id, true), null, { step: 4, key: 'lost', code: undefined }],
      [
        'host.info refused',
        welcomeOf(node.id, true),
        { re: 2, err: { code: 'internal', msg: 'boom' } },
        { step: 4, key: 'refused', code: 'internal' },
      ],
    ] as const) {
      idb = new IDBFactory();
      vi.stubGlobal('indexedDB', idb);
      const s = new PairingSession('live');
      const count = hubs.length + 1;
      await until(() => expect(hubs).toHaveLength(count));
      const hub = hubs.at(-1)!;
      const secret = parseSecret(s.code);
      const roomId = await room(crypto, secret);
      const self = { role: 'b' as const, k: node.id, kind: 'node' as const, name: 'desk' };
      hub.options.heard!(hub.options.urls[0], {
        t: 'room',
        room: roomId,
        data: { t: 'pair', ...self, mac: await mac(crypto, secret, self) },
      });
      await until(() => expect(hub.peers).toHaveLength(1));
      const ctl = makeCtl(async (req) => {
        const res = req.t === 'hello' ? helloRes : infoRes;
        if (!res) throw new Error('dropped');
        return res;
      });
      hub.peers[0].listener.online(ctl, welcomeOf(node.id, false));
      await until(() => expect(s.stage, label).toBe('failed'));
      expect(s.error, label).toStrictEqual(expected);
      expect(hub.closed, label).toBe(1);
      s.destroy();
    }
  });

  it('adopts a pushed device log only while a role b browser has no owner log and is not enrolled', async () => {
    const node = await newDevice();
    const owner = await newDevice();
    const entry = await signDeviceAdd(owner, owner.id, 1, owner.id, 'browser', 'main');
    const apply = vi.spyOn(DeviceLog.prototype, 'apply');
    const pushLog = (peer: FakePeer) => {
      const before = apply.mock.calls.length;
      peer.listener.push({ t: 'devlog', user: owner.id, entries: [entry] });
      expect(apply).toHaveBeenCalledTimes(before);
    };
    const ctl = makeCtl(async (req) =>
      req.t === 'hello' ? welcomeOf(node.id, true) : hostInfoOf(node.id, []),
    );

    async function dial(link?: string) {
      if (link) location.hash = `#pair=${shown(link)}`;
      const session = new PairingSession('live');
      const count = hubs.length + 1;
      await until(() => expect(hubs).toHaveLength(count));
      const hub = hubs[count - 1];
      const secret = link ?? parseSecret(session.code);
      const self = {
        role: link ? ('a' as const) : ('b' as const),
        k: node.id,
        kind: 'node' as const,
        name: 'desk',
      };
      hub.options.heard!(hub.options.urls[0], {
        t: 'room',
        room: await room(crypto, secret),
        data: { t: 'pair', ...self, mac: await mac(crypto, secret, self) },
      });
      await until(() => expect(hub.peers).toHaveLength(1));
      return { session, peer: hub.peers[0] };
    }

    const early = await dial(newSecret(crypto));
    pushLog(early.peer);
    early.session.destroy();

    const first = await dial();
    first.peer.listener.online(ctl, welcomeOf(node.id, false));
    pushLog(first.peer);
    await until(() => expect(first.session.stage).toBe('ready'));
    first.session.destroy();

    const second = await dial(newSecret(crypto));
    second.peer.listener.online(ctl, { ...welcomeOf(node.id, true), addrs: ['wss://other/rv'] });
    pushLog(second.peer);
    await until(() => expect(second.session.stage).toBe('ready'));
    expect((await loadOwner(crypto, () => idb)).addrs[node.id]).toEqual(['wss://other/rv']);
    second.session.destroy();
  });

  it('tracks permissions from host.info/pushes and sends host.permit on the active connection', async () => {
    const session = new PairingSession('live');
    expect(session.permissions).toBeUndefined();
    expect(await session.permit()).toStrictEqual(lost());

    const node = await newDevice();
    await until(() => expect(hubs).toHaveLength(1));
    const hub = hubs[0];
    const secret = parseSecret(session.code);
    const self = { role: 'b' as const, k: node.id, kind: 'node' as const, name: 'mac' };
    hub.options.heard!(hub.options.urls[0], {
      t: 'room',
      room: await room(crypto, secret),
      data: { t: 'pair', ...self, mac: await mac(crypto, secret, self) },
    });
    await until(() => expect(hub.peers).toHaveLength(1));

    const requests: unknown[] = [];
    let failPermit = false;
    const initialPerms = { local_network: false, incoming: true, full_disk: false };
    const ctl = makeCtl(async (req) => {
      requests.push(req);
      if (req.t === 'hello') return welcomeOf(node.id, true, 'mac');
      if (req.t === 'host.permit') {
        if (failPermit) throw new Error('dropped');
        return { re: 3, ok: true };
      }
      return { ...hostInfoOf(node.id, []), permissions: initialPerms };
    });

    const peer = hub.peers[0];
    peer.listener.online(ctl, welcomeOf(node.id, false, 'mac'));
    await until(() => expect(session.stage).toBe('ready'));
    expect(session.permissions).toEqual(initialPerms);

    expect(await session.permit()).toStrictEqual({ re: 3, ok: true });
    expect(await session.permit({ open: 'incoming' })).toStrictEqual({ re: 3, ok: true });
    expect(requests.slice(-2)).toEqual([
      { t: 'host.permit' },
      { t: 'host.permit', open: 'incoming' },
    ]);

    failPermit = true;
    expect(await session.permit()).toStrictEqual(lost());

    const updatedPerms = { local_network: true, incoming: true, full_disk: true };
    peer.listener.push({ ...hostInfoOf(node.id, []), permissions: updatedPerms });
    expect(session.permissions).toEqual(updatedPerms);

    const restart = session.start();
    expect(session.permissions).toBeUndefined();
    session.destroy();
    await restart;
  });

  it('starts the 10s role b link timer only after ready, and never expires role a', async () => {
    const link1 = newSecret(crypto);
    location.hash = `#pair=${shown(link1)}`;
    const s1 = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    expect(s1.stage).toBe('waiting');
    expect(s1.alreadyPaired).toBe(false);

    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    // Before the signalling server answers `ready`, a slow connect does not expire the link.
    await vi.advanceTimersByTimeAsync(30_000);
    expect(s1.stage).toBe('waiting');
    expect(s1.error).toBeUndefined();

    // Once `ready` arrives, the 10s timer starts.
    hubs[0].options.heard!(hubs[0].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    await vi.advanceTimersByTimeAsync(9_999);
    expect(s1.stage).toBe('waiting');
    await vi.advanceTimersByTimeAsync(1);
    expect(s1.stage).toBe('expired');
    expect(s1.error).toStrictEqual({ step: 1, key: 'link_expired' });
    expect(s1.alreadyPaired).toBe(false);
    expect(hubs[0].closed).toBe(1);

    // Role a does not start the 10s role-b room wait timer even after `ready`.
    vi.useRealTimers();
    await s1.start();
    await until(() => expect(hubs).toHaveLength(2));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    hubs[1].options.heard!(hubs[1].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    await vi.advanceTimersByTimeAsync(15_000);
    expect(s1.stage).toBe('waiting');
    s1.destroy();
  });

  it('ends the wait at once when two others have the pairing room', async () => {
    const secret = newSecret(crypto);
    const id = await room(crypto, secret);
    const full = { t: 'full' as const, room: id };
    location.hash = `#pair=${shown(secret)}`;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const heard = hubs[0].options.heard!;
    const at = hubs[0].options.urls[0];
    heard(at, { ...full, room: '0'.repeat(32) });
    expect(session.stage).toBe('waiting');
    heard(at, full);
    expect(session.stage).toBe('failed');
    expect(session.error).toStrictEqual({ step: 1, key: 'in_use' });
    expect(session.alreadyPaired).toBe(false);
    expect(hubs[0].closed).toBe(1);
    session.destroy();
  });

  it('sets alreadyPaired on link expiry when this browser is in the owner log, and false otherwise', async () => {
    // 0. Fresh instance starts with alreadyPaired === false before start() resets state.
    class IdlePairingSession extends PairingSession {
      override async start() {}
    }
    expect(new IdlePairingSession('mock').alreadyPaired).toBe(false);

    // 1. Fresh browser without an owner log -> alreadyPaired === false.
    location.hash = `#pair=${shown(newSecret(crypto))}`;
    const unpaired = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    hubs[0].options.heard!(hubs[0].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    expect(vi.getTimerCount()).toBe(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(unpaired.stage).toBe('expired');
    expect(unpaired.alreadyPaired).toBe(false);
    unpaired.destroy();

    // 2. Paired browser valid in the owner log -> alreadyPaired === true, reset on restart.
    vi.useRealTimers();
    const browserDev = await loadDevice({ crypto, idb: () => idb });
    const log = new DeviceLog(crypto, browserDev.id);
    await log.apply(
      await signDeviceAdd(browserDev, browserDev.id, 1, browserDev.id, 'browser', 'Browser'),
    );
    await saveOwner(() => idb, log, {});
    location.hash = `#pair=${shown(newSecret(crypto))}`;
    const paired = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(2));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    hubs[1].options.heard!(hubs[1].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    await vi.advanceTimersByTimeAsync(10_000);
    expect(paired.stage).toBe('expired');
    expect(paired.error).toStrictEqual({ step: 1, key: 'link_expired' });
    expect(paired.alreadyPaired).toBe(true);

    vi.useRealTimers();
    await paired.start();
    expect(paired.alreadyPaired).toBe(false);
    paired.destroy();

    // 3. The same browser whose link is in use: already paired as well; with a code of its own,
    // for another computer, it is not.
    const secret = newSecret(crypto);
    location.hash = `#pair=${shown(secret)}`;
    const late = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(4));
    const full = { t: 'full' as const, room: await room(crypto, secret) };
    hubs[3].options.heard!(hubs[3].options.urls[0], full);
    expect([late.stage, late.alreadyPaired]).toEqual(['failed', true]);
    await late.start();
    await until(() => expect(hubs).toHaveLength(5));
    const own = { t: 'full' as const, room: await room(crypto, parseSecret(late.code)!) };
    hubs[4].options.heard!(hubs[4].options.urls[0], own);
    expect([late.role, late.stage, late.alreadyPaired]).toEqual(['a', 'failed', false]);
    late.destroy();
  });

  it('clears the role b room wait timer and ignores stale frames after destroy', async () => {
    location.hash = `#pair=${shown(newSecret(crypto))}`;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    hubs[0].options.heard!(hubs[0].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    expect(vi.getTimerCount()).toBe(1);
    session.destroy();
    expect(vi.getTimerCount()).toBe(0);

    // A frame delivered to the old run after destroy must not mutate hasRelay or re-arm timers.
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'ready',
      ice: [{ urls: ['turn:relay.example:3478'] }],
      ttl: 60,
    });
    expect(session.hasRelay).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('clears the role b room wait timer once a valid pair frame arrives', async () => {
    const node = await newDevice();
    const link = newSecret(crypto);
    const roomId = await room(crypto, link);
    const self = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    const pairMac = await mac(crypto, link, self);

    location.hash = `#pair=${shown(link)}`;
    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));

    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    hubs[0].options.heard!(hubs[0].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    expect(vi.getTimerCount()).toBe(1);
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: roomId,
      data: { t: 'pair', ...self, mac: pairMac },
    });
    while (hubs[0].peers.length < 1) {
      await new Promise<void>((r) => {
        const c = new MessageChannel();
        c.port1.onmessage = () => r();
        c.port2.postMessage(null);
      });
    }
    expect(session.stage).toBe('linking');
    expect(vi.getTimerCount()).toBe(0);
    // Even if a late ready frame arms the timer while session.node is set, expiry is a no-op.
    hubs[0].options.heard!(hubs[0].options.urls[0], { t: 'ready', ice: [], ttl: 60 });
    expect(vi.getTimerCount()).toBe(1);
    await vi.advanceTimersByTimeAsync(15_000);
    expect(session.stage).toBe('linking');
    expect(session.error).toBeUndefined();
    session.destroy();
  });

  it('requires explicit confirmation before adopting a #pair= devlog on an unowned browser (M3)', async () => {
    const owner = await newDevice();
    const node = await newDevice();
    const link = newSecret(crypto);
    location.hash = `#pair=${shown(link)}`;

    const session = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const browserDev = await loadDevice({ crypto, idb: () => idb });
    const roomId = await room(crypto, link);
    const nodeSelf = { role: 'a' as const, k: node.id, kind: 'node' as const, name: 'desk' };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: roomId,
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link, nodeSelf) },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));

    const ctl = makeCtl(async (req) =>
      req.t === 'hello'
        ? welcomeOf(node.id, true, 'Desk Mac')
        : hostInfoOf(node.id, [], 'Desk Mac'),
    );
    const peer = hubs[0].peers[0];
    peer.listener.online(ctl, welcomeOf(node.id, false, 'Desk Mac'));

    const e1 = await signDeviceAdd(owner, owner.id, 1, owner.id, 'browser', 'main');
    const e2 = await signDeviceAdd(owner, owner.id, 2, node.id, 'node', 'Desk Mac');
    const e3 = await signDeviceAdd(node, owner.id, 3, browserDev.id, 'browser', 'Browser');
    peer.listener.push({ t: 'devlog', user: owner.id, entries: [e1, e2, e3] });

    await until(() => expect(session.stage).toBe('confirm'));
    expect(session.node?.name).toBe('Desk Mac');
    expect(session.node?.fingerprint).toBe(node.fingerprint);
    expect((await loadOwner(crypto, () => idb)).log).toBeUndefined();
    expect(session.enrolled).toBe(false);

    await session.trustComputer();
    await until(() => expect(session.stage).toBe('ready'));
    const stored = await loadOwner(crypto, () => idb);
    expect(stored.log?.user).toBe(owner.id);
    expect(stored.log?.valid(browserDev.id)).toBe(true);
    session.destroy();

    // Destroying mid-trustComputer while saveOwner is in flight skips confirmOwner.
    idb = new IDBFactory();
    vi.stubGlobal('indexedDB', idb);
    const link2 = newSecret(crypto);
    location.hash = `#pair=${shown(link2)}`;
    const cancelled = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(2));
    const browser2 = await loadDevice({ crypto, idb: () => idb });
    hubs[1].options.heard!(hubs[1].options.urls[0], {
      t: 'room',
      room: await room(crypto, link2),
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link2, nodeSelf) },
    });
    await until(() => expect(hubs[1].peers).toHaveLength(1));
    const quietCtl = makeCtl(async () => welcomeOf(node.id, true, 'Desk Mac'));
    hubs[1].peers[0].listener.online(quietCtl, welcomeOf(node.id, false, 'Desk Mac'));
    const e3b = await signDeviceAdd(node, owner.id, 3, browser2.id, 'browser', 'Browser');
    hubs[1].peers[0].listener.push({ t: 'devlog', user: owner.id, entries: [e1, e2, e3b] });
    await until(() => expect(cancelled.stage).toBe('confirm'));
    const trusting = cancelled.trustComputer();
    expect(cancelled.stage).toBe('linking');
    cancelled.destroy();
    await trusting;
    expect(quietCtl.request).not.toHaveBeenCalled();

    // When a host.info push moves stage away from 'confirm' while #pendingLog is still set,
    // trustComputer() must do nothing and must not adopt the unconfirmed log.
    idb = new IDBFactory();
    vi.stubGlobal('indexedDB', idb);
    const link3 = newSecret(crypto);
    location.hash = `#pair=${shown(link3)}`;
    const shifted = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(3));
    const browser3 = await loadDevice({ crypto, idb: () => idb });
    hubs[2].options.heard!(hubs[2].options.urls[0], {
      t: 'room',
      room: await room(crypto, link3),
      data: { t: 'pair', ...nodeSelf, mac: await mac(crypto, link3, nodeSelf) },
    });
    await until(() => expect(hubs[2].peers).toHaveLength(1));
    const shiftedCtl = makeCtl(async () => welcomeOf(node.id, true, 'Desk Mac'));
    hubs[2].peers[0].listener.online(shiftedCtl, welcomeOf(node.id, false, 'Desk Mac'));
    const e3c = await signDeviceAdd(node, owner.id, 3, browser3.id, 'browser', 'Browser');
    hubs[2].peers[0].listener.push({ t: 'devlog', user: owner.id, entries: [e1, e2, e3c] });
    await until(() => expect(shifted.stage).toBe('confirm'));
    hubs[2].peers[0].listener.push({
      ...hostInfoOf(node.id, [], 'Desk Mac'),
      t: 'host.info',
    });
    await until(() => expect(shifted.stage).toBe('ready'));
    await shifted.trustComputer();
    expect(shifted.stage).toBe('ready');
    expect(shiftedCtl.request).not.toHaveBeenCalled();
    expect((await loadOwner(crypto, () => idb)).log).toBeUndefined();
    shifted.destroy();
  });

  it('refuses a lying welcome.owner=true in role b on unowned and already-owned browsers (M3)', async () => {
    const ownNode = await newDevice();
    const attacker = await newDevice();
    const ctl = makeCtl(async () => hostInfoOf(attacker.id, [], 'Evil'));

    // 1. Unowned browser: welcome.owner=true must NOT bypass confirmation or mark enrolled.
    const link1 = newSecret(crypto);
    location.hash = `#pair=${shown(link1)}`;
    const unowned = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const evilSelf = { role: 'a' as const, k: attacker.id, kind: 'node' as const, name: 'Evil' };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: await room(crypto, link1),
      data: { t: 'pair', ...evilSelf, mac: await mac(crypto, link1, evilSelf) },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));
    hubs[0].peers[0].listener.online(ctl, welcomeOf(attacker.id, true, 'Evil'));
    await new Promise((r) => setTimeout(r, 15));
    expect(unowned.enrolled).toBe(false);
    expect(unowned.stage).toBe('linking');
    expect((await loadOwner(crypto, () => idb)).log).toBeUndefined();
    unowned.destroy();

    // 2. Already-owned browser: lying node claiming welcome.owner=true (even spoofing ownNode's
    // welcome.device) must fail 'unadopted' and must NOT overwrite stored addrs.
    const browserDev = await loadDevice({ crypto, idb: () => idb });
    const log = new DeviceLog(crypto, browserDev.id);
    await log.apply(
      await signDeviceAdd(browserDev, browserDev.id, 1, browserDev.id, 'browser', 'Web'),
    );
    await log.apply(
      await signDeviceAdd(browserDev, browserDev.id, 2, ownNode.id, 'node', 'My Mac'),
    );
    await saveOwner(() => idb, log, { [ownNode.id]: ['wss://good.example/rv'] });

    const link2 = newSecret(crypto);
    location.hash = `#pair=${shown(link2)}`;
    const owned = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(2));
    hubs[1].options.heard!(hubs[1].options.urls[0], {
      t: 'room',
      room: await room(crypto, link2),
      data: { t: 'pair', ...evilSelf, mac: await mac(crypto, link2, evilSelf) },
    });
    await until(() => expect(hubs[1].peers).toHaveLength(1));
    hubs[1].peers[0].listener.online(ctl, {
      ...welcomeOf(ownNode.id, true, 'Evil'),
      addrs: ['wss://evil.example/rv'],
    });
    await until(() => expect(owned.stage).toBe('failed'));
    expect(owned.error).toStrictEqual({ step: 3, key: 'unadopted', code: undefined });
    const stored = await loadOwner(crypto, () => idb);
    expect(stored.addrs).toEqual({ [ownNode.id]: ['wss://good.example/rv'] });
    owned.destroy();
  });

  it('saves ws: (including LAN) and wss: welcome.addrs during role a and role b onboarding (L1)', async () => {
    const mixed = [
      'wss://rv.example/rv',
      'ws://192.0.2.10:47800/rv',
      'ws://192.168.1.10:47800/rv',
      'ws://127.0.0.1:47800/rv',
      'https://rv.example/rv',
      'http://localhost:47800/rv',
      'not a url',
    ];
    const accepted = [
      'wss://rv.example/rv',
      'ws://192.0.2.10:47800/rv',
      'ws://192.168.1.10:47800/rv',
      'ws://127.0.0.1:47800/rv',
    ];

    // Role a: initial online (#enrolNode) and confirmOwner (#finishEnrolment).
    const nodeA = await newDevice();
    const roleA = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(1));
    const secretA = parseSecret(roleA.code);
    const selfA = { role: 'b' as const, k: nodeA.id, kind: 'node' as const, name: 'Mac A' };
    hubs[0].options.heard!(hubs[0].options.urls[0], {
      t: 'room',
      room: await room(crypto, secretA),
      data: { t: 'pair', ...selfA, mac: await mac(crypto, secretA, selfA) },
    });
    await until(() => expect(hubs[0].peers).toHaveLength(1));
    const ctlA = makeCtl(async (req) =>
      req.t === 'hello'
        ? { ...welcomeOf(nodeA.id, true, 'Mac A'), addrs: mixed }
        : hostInfoOf(nodeA.id, [], 'Mac A'),
    );
    hubs[0].peers[0].listener.online(ctlA, {
      ...welcomeOf(nodeA.id, false, 'Mac A'),
      addrs: mixed,
    });
    await until(() => expect(roleA.stage).toBe('ready'));
    expect((await loadOwner(crypto, () => idb)).addrs[nodeA.id]).toEqual(accepted);
    roleA.destroy();

    // Role b: #pendingAddrs persisted on trustComputer() and updated on #finishEnrolment.
    idb = new IDBFactory();
    vi.stubGlobal('indexedDB', idb);
    const owner = await newDevice();
    const nodeB = await newDevice();
    const link = newSecret(crypto);
    location.hash = `#pair=${shown(link)}`;
    const roleB = new PairingSession('live');
    await until(() => expect(hubs).toHaveLength(2));
    const browserB = await loadDevice({ crypto, idb: () => idb });
    const selfB = { role: 'a' as const, k: nodeB.id, kind: 'node' as const, name: 'Mac B' };
    hubs[1].options.heard!(hubs[1].options.urls[0], {
      t: 'room',
      room: await room(crypto, link),
      data: { t: 'pair', ...selfB, mac: await mac(crypto, link, selfB) },
    });
    await until(() => expect(hubs[1].peers).toHaveLength(1));
    const helloGate = Promise.withResolvers<Welcome>();
    const ctlB = makeCtl(async (req) =>
      req.t === 'hello' ? helloGate.promise : hostInfoOf(nodeB.id, [], 'Mac B'),
    );
    hubs[1].peers[0].listener.online(ctlB, {
      ...welcomeOf(nodeB.id, false, 'Mac B'),
      addrs: mixed,
    });
    const e1 = await signDeviceAdd(owner, owner.id, 1, owner.id, 'browser', 'main');
    const e2 = await signDeviceAdd(owner, owner.id, 2, nodeB.id, 'node', 'Mac B');
    const e3 = await signDeviceAdd(nodeB, owner.id, 3, browserB.id, 'browser', 'Browser');
    hubs[1].peers[0].listener.push({ t: 'devlog', user: owner.id, entries: [e1, e2, e3] });
    await until(() => expect(roleB.stage).toBe('confirm'));

    const adopting = roleB.trustComputer();
    await until(() => expect(ctlB.request).toHaveBeenCalledTimes(1));
    expect((await loadOwner(crypto, () => idb)).addrs[nodeB.id]).toEqual(accepted);

    helloGate.resolve({ ...welcomeOf(nodeB.id, true, 'Mac B'), addrs: mixed });
    await adopting;
    await until(() => expect(roleB.stage).toBe('ready'));
    expect((await loadOwner(crypto, () => idb)).addrs[nodeB.id]).toEqual(accepted);
    roleB.destroy();
  });
});
