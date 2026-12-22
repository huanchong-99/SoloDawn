// Reactive onboarding pairing session, `#pair=<secret>` link capture, `agent.set` host command,
// and shared CLI and account labels (planning/flows/pairing.md sections A, B and C;
// planning/contracts/envelope.md sections 2, 4 and 6; planning/contracts/datachannel.md sections 3
// and 7; planning/contracts/commands.md section 2).
import { wire } from './acct-wire';
import { browserLabel } from './browserlabel';
import { DeviceLog } from './devlog';
import { lost, newId } from './groups.svelte';
import { decode, fingerprint, loadDevice, StorageBlocked, type Device } from './identity';
import type { Source } from './net.svelte';
import { loadOwner, saveOwner, signalAddrs } from './owner';
import { mac, newSecret, parseSecret, room, shown, verifyPair } from './pairing';
import { connect, type Heard, type Path, type Peer, type Session } from './peer';
import { t, textIn, type Lang } from './prefs.svelte';
import type {
  CmdResult,
  Ctl,
  Devlog,
  Envelope,
  ErrorResponse,
  HostInfo,
  HostInfoPush,
  HostPermitRequest,
  Pair,
  Push,
  Welcome,
} from './proto';
import { hello } from './version';

const windowSeconds = 600;
const second = 1000;
/** How long role b waits after reaching the rendezvous for a node's `pair` frame
 *  (planning/flows/pairing.md section C step 2). */
const linkPatience = 10 * second;

/** This browser's device name in pairing and live sessions: which browser on which system. */
export const browserName = browserLabel(navigator.userAgent);

/** Account types declared with `agent.set` (`contracts/commands.md` section 2). */
export const accounts = ['personal', 'team', 'api_key'] as const;
export type AccountKind = (typeof accounts)[number];

const cliLabels: Record<string, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
  opencode: 'OpenCode',
  qwen: 'Qwen Code',
  dsh: 'DSH',
};

/** Display label of an AI CLI identifier. */
export const cliName = (agent: string) =>
  agent === 'external' ? t('external.agent') : (cliLabels[agent] ?? agent);

const accountKeys: Record<string, `pairing.acct.${AccountKind}`> = {
  personal: 'pairing.acct.personal',
  team: 'pairing.acct.team',
  api_key: 'pairing.acct.api_key',
};

/** Localized label of the account type `account` of `cli`, as given when unknown. DSH signs in in
 *  its own way, which `api_key` does not tell (planning/contracts/step-3/drivers.md section 8). */
export const accountLabel = (account: string, cli?: string) =>
  cli === 'dsh'
    ? t('pairing.acct.dsh')
    : account in accountKeys
      ? t(accountKeys[account])
      : account;

/** Signalling WebSocket URL of the page's own origin (`contracts/rendezvous.md` section 1). */
export const signalUrlOf = (loc: Pick<Location, 'protocol' | 'host'> = location) =>
  `${loc.protocol === 'https:' ? 'wss:' : 'ws:'}//${loc.host}/rv`;

const hasTurn = (ice: Extract<Heard, { t: 'ready' | 'ice' }>['ice']) =>
  ice.some(({ urls }) => urls.some((url) => url.startsWith('turn')));

/** The fingerprint of a device, from its id. */
export const fingerprintOf = (device: string) => fingerprint(crypto, decode(device)!);

const loopback = new Set(['localhost', '127.0.0.1', '[::1]']);

/** Whether an address names the computer it is opened on: only a browser on the computer that
 *  serves it reaches that computer by it (`contracts/rendezvous.md` section 1). */
export const isLocal = (address: string) => loopback.has(new URL(address).hostname);

/** Builds the onboarding prompt in `lang` with the page's install and signalling URLs. A page that
 *  a node serves to its own computer says that the node is installed and running there, and pairs
 *  without `--rendezvous` (`contracts/local.md` section 1). Any other page names the release to
 *  download: the release build's tag (`VITE_RELEASE`, set by the release workflow), else `dev`,
 *  as `solodawn version` says for a binary not built by it. */
export function promptFor(
  lang: Lang,
  code: string,
  loc: Pick<Location, 'origin' | 'protocol' | 'host'> = location,
): string {
  return textIn(lang, isLocal(loc.origin) ? 'pairing.prompt.text_local' : 'pairing.prompt.text_rv')
    .replace('{install}', `${loc.origin}/install.md`)
    .replace('{code}', code)
    .replace('{rv}', signalUrlOf(loc))
    .replace('{version}', import.meta.env.VITE_RELEASE ?? 'dev');
}

let pending: string | undefined;

function decodePart(raw: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

/** Captures a `#pair=<secret>` address fragment and rewrites it to `#/onboarding`. */
export function capturePairHash() {
  if (!location.hash.startsWith('#pair=')) return;
  pending = decodePart(location.hash.slice('#pair='.length));
  location.hash = '#/onboarding';
}

/** Whether a `#pair=<secret>` link is waiting to be taken. */
export const hasLinkSecret = () => pending !== undefined;

/** Claims the secret captured from a `#pair=<secret>` link, once. */
export function takeLinkSecret(): string | undefined {
  capturePairHash();
  const taken = pending;
  pending = undefined;
  return taken;
}

/** Sends a signed `agent.set` host command (`contracts/commands.md` section 2). */
export async function setAccount(
  ctl: Ctl | undefined,
  signer: { sign(p: string): Promise<Envelope> },
  to: string,
  agent: string,
  account: AccountKind,
): Promise<CmdResult | ErrorResponse> {
  const env = await signer.sign(
    JSON.stringify({ t: 'agent.set', n: newId(), ts: Date.now(), to, agent, account }),
  );
  return ctl ? ctl.request({ t: 'cmd', env }).catch(lost) : lost();
}

/** Opens the development mock node; kept at module scope so production builds tree-shake `mock.ts`. */
async function openMock(onpush: (push: Push) => void) {
  const { mockCtl } = await import('./mock');
  const device = await loadDevice({ crypto, idb: () => indexedDB }).catch(() => undefined);
  if (!device) return undefined;
  const ctl = mockCtl(onpush);
  const welcome = (await hello(ctl.request, browserName)) as Welcome;
  const nodeFp = await fingerprintOf(welcome.device);
  return { device, ctl, welcome, nodeFp };
}

export type Stage = 'waiting' | 'linking' | 'confirm' | 'accounts' | 'ready' | 'expired' | 'failed';
export type ErrorKey =
  | 'bad_secret'
  | 'in_use'
  | 'link_expired'
  | 'unadopted'
  | 'not_owner'
  | 'lost'
  | 'refused'
  | 'storage'
  | 'unreached';

export interface NodeSummary {
  id: string;
  name: string;
  fingerprint: string;
  version?: string;
  os?: string;
}

export interface FailureInfo {
  step: 1 | 2 | 3 | 4;
  key: ErrorKey;
  code?: string;
}

/** Drives one onboarding pairing session from secret creation (or `#pair=` link) to `agent.set`. */
export class PairingSession {
  role = $state<'a' | 'b'>()!;
  code = $state<string>()!;
  remaining = $state<number>()!;
  stage = $state<Stage>()!;
  browserFingerprint = $state('');
  node = $state<NodeSummary | undefined>();
  path = $state<Path | undefined>();
  enrolled = $state<boolean>()!;
  hasRelay = $state<boolean>()!;
  agents = $state<HostInfo['agents'] | undefined>();
  permissions = $state<HostInfo['permissions']>();
  busy = $state<boolean>()!;
  alreadyPaired = $state(false);
  error = $state<FailureInfo | undefined>();

  #source: Source;
  #secret!: string;
  #roomId!: string;
  #pairMsg: Pair | undefined;
  #device: Device | undefined;
  #ownerLog: DeviceLog | undefined;
  #candidateLog: DeviceLog | undefined;
  #pendingLog: DeviceLog | undefined;
  #pendingAddrs: string[] | undefined;
  #addrs: Record<string, string[]> = {};
  #session: Session | undefined;
  #detachAcct = () => {};
  #peer: Peer | undefined;
  #ctl: Ctl | undefined;
  #timer: ReturnType<typeof setInterval> | undefined;
  #roomTimer: ReturnType<typeof setTimeout> | undefined;
  #expiresAt = 0;
  #runId = Symbol();

  constructor(source: Source) {
    this.#source = source;
    void this.start();
  }

  /** Starts or restarts pairing with a fresh secret and a 10-minute window. */
  async start() {
    this.#stop();
    const run = this.#runId;
    this.#resetState();
    if (import.meta.env.DEV && this.#source === 'mock') {
      const secret = newSecret(crypto);
      this.#secret = secret;
      this.code = shown(secret);
      this.#startCountdown();
      const ready = await openMock((push) => void this.#onPush(run, push));
      if (!ready || !this.#active(run)) return;
      this.#applyMock(run, ready);
      return;
    }
    await this.#startLive(run);
  }

  /** Declares the account type of one CLI on the paired node (`contracts/commands.md` section 2). */
  async setAccount(agent: string, account: AccountKind) {
    if (!this.agents) return;
    this.busy = true;
    this.error = undefined;
    const answer = await setAccount(this.#ctl, this.#device!, this.node!.id, agent, account);
    this.busy = false;
    this.#applyAccountAnswer(this.#runId, agent, account, answer);
  }

  /** Asks the paired node to check permissions, open Settings, or gate a folder. */
  permit(body: Omit<HostPermitRequest, 't' | 'id'> = {}) {
    const ctl = this.#ctl;
    return ctl ? ctl.request({ t: 'host.permit', ...body }).catch(lost) : Promise.resolve(lost());
  }

  /** Confirms that the node met over a `#pair=` link is the person's computer and adopts its log. */
  async trustComputer() {
    const log = this.#pendingLog;
    if (this.stage !== 'confirm' || !log) return;
    this.#pendingLog = undefined;
    this.#addrs[this.node!.id] = this.#pendingAddrs!;
    this.#pendingAddrs = undefined;
    this.stage = 'linking';
    await this.#adoptLog(this.#runId, log);
  }

  /** Stops timers and closes any open signalling session. */
  destroy() {
    this.#stop();
  }

  #active(run: symbol) {
    return run === this.#runId;
  }

  #applyAccountAnswer(
    run: symbol,
    agent: string,
    account: AccountKind,
    answer: CmdResult | ErrorResponse,
  ) {
    if (answer.err) {
      if (answer.err.code === 'lost') this.#fail(run, 4, 'lost');
      else this.error = { step: 4, key: 'refused', code: answer.err.code };
      return;
    }
    this.agents = this.agents!.map((item) => (item.agent === agent ? { ...item, account } : item));
    this.#syncStage();
  }

  #resetState() {
    this.role = 'a';
    this.code = '';
    this.remaining = windowSeconds;
    this.stage = 'waiting';
    this.node = undefined;
    this.path = undefined;
    this.enrolled = false;
    this.hasRelay = false;
    this.agents = undefined;
    this.permissions = undefined;
    this.busy = false;
    this.alreadyPaired = false;
    this.error = undefined;
    this.#candidateLog = undefined;
    this.#pendingLog = undefined;
    this.#pendingAddrs = undefined;
  }

  #startCountdown() {
    this.#expiresAt = Date.now() + windowSeconds * second;
    this.#timer = setInterval(() => {
      const left = Math.max(0, Math.ceil((this.#expiresAt - Date.now()) / second));
      this.remaining = left;
      if (left === 0) this.#expire();
    }, second);
  }

  #expire() {
    this.#stop();
    this.stage = 'expired';
  }

  #endWindow() {
    this.#pairMsg = undefined;
    this.code = '';
    clearInterval(this.#timer);
    this.#timer = undefined;
    clearTimeout(this.#roomTimer);
    this.#roomTimer = undefined;
  }

  #stop() {
    this.#runId = Symbol();
    this.#endWindow();
    this.#pendingLog = undefined;
    this.#pendingAddrs = undefined;
    this.#session?.close();
    this.#session = undefined;
    this.#detachAcct();
    this.#peer = undefined;
    this.#ctl = undefined;
  }

  #fail(run: symbol, step: 1 | 2 | 3 | 4, key: ErrorKey, code?: string) {
    if (!this.#active(run)) return;
    this.#stop();
    this.error = { step, key, code };
    this.stage = 'failed';
  }

  #applyMock(run: symbol, ready: NonNullable<Awaited<ReturnType<typeof openMock>>>) {
    this.#device = ready.device;
    this.browserFingerprint = ready.device.fingerprint;
    this.#ctl = ready.ctl;
    this.node = {
      id: ready.welcome.device,
      name: ready.welcome.name,
      fingerprint: ready.nodeFp,
      version: ready.welcome.version,
    };
    this.path = { kind: 'direct', rtt: 12, since: Date.now() };
    this.enrolled = true;
    void this.#fetchHostInfo(run, ready.ctl);
  }

  async #startLive(run: symbol) {
    if (!this.#prepareSecret(run, takeLinkSecret())) return;
    this.#startCountdown();
    const loaded = await this.#loadAndSign(run);
    if (!loaded || !this.#active(run)) return;
    const url = signalUrlOf();
    const acct = wire.attach(url, () => this.#session!);
    this.#detachAcct = acct.detach;
    this.#session = connect({
      urls: [url],
      device: loaded,
      known: (id) => id === this.node?.id || Boolean(this.#ownerLog?.valid(id)),
      name: browserName,
      heard: (url, frame) => {
        acct.heard(url, frame);
        void this.#onHeard(run, url, frame);
      },
    });
  }

  /** No computer will answer in the room: the link ran out, or two other devices have the room.
   *  One that opened a link may belong to this browser's owner already. */
  #endWait(run: symbol, stage: 'expired' | 'failed', key: 'link_expired' | 'in_use') {
    if (!this.#active(run) || this.node) return;
    const paired = Boolean(this.#device && this.#ownerLog?.valid(this.#device.id));
    this.#stop();
    this.alreadyPaired = paired && this.role === 'b';
    this.error = { step: 1, key };
    this.stage = stage;
  }

  #prepareSecret(run: symbol, linkSecret: string | undefined): boolean {
    if (linkSecret === undefined) {
      this.#secret = newSecret(crypto);
      this.code = shown(this.#secret);
      return true;
    }
    this.role = 'b';
    try {
      this.#secret = parseSecret(linkSecret);
      return true;
    } catch {
      this.#fail(run, 1, 'bad_secret');
      return false;
    }
  }

  async #loadAndSign(run: symbol): Promise<Device | undefined> {
    try {
      const device = await loadDevice({ crypto, idb: () => indexedDB });
      const owner = await loadOwner(crypto, () => indexedDB);
      this.#device = device;
      this.#ownerLog = owner.log;
      this.#addrs = owner.addrs;
      this.browserFingerprint = device.fingerprint;
      this.#roomId = await room(crypto, this.#secret);
      const self = { role: this.role, k: device.id, kind: 'browser', name: browserName };
      const sum = await mac(crypto, this.#secret, self);
      this.#pairMsg = { t: 'pair', ...self, mac: sum, exp: this.#expiresAt };
      return device;
    } catch (err) {
      this.#fail(run, 1, err instanceof StorageBlocked ? 'storage' : 'lost');
      return undefined;
    }
  }

  #noteRelay(frame: Heard) {
    if (frame.t === 'ready' || frame.t === 'ice') this.hasRelay = hasTurn(frame.ice);
    else if (frame.t === 'closed') this.hasRelay = false;
  }

  async #onHeard(run: symbol, url: string, frame: Heard) {
    if (!this.#active(run)) return;
    this.#noteRelay(frame);
    switch (frame.t) {
      case 'ready':
        return this.#onReady(run, url);
      case 'joined':
        return this.#sendPair(url, frame.room);
      case 'full':
        return this.#onFull(run, frame.room);
      case 'room':
        return this.#receivePair(run, frame.room, frame.data);
    }
  }

  #onReady(run: symbol, url: string) {
    if (this.role === 'b') {
      this.#roomTimer ??= setTimeout(
        () => this.#endWait(run, 'expired', 'link_expired'),
        linkPatience,
      );
    }
    this.#joinRoom(url);
  }

  #onFull(run: symbol, roomId: string) {
    if (roomId === this.#roomId) this.#endWait(run, 'failed', 'in_use');
  }

  #joinRoom(url: string) {
    if (!this.node) this.#session!.send(url, { t: 'join', room: this.#roomId });
  }

  #sendPair(url: string, roomId: string) {
    if (roomId === this.#roomId) {
      this.#session!.send(url, { t: 'room', room: roomId, data: this.#pairMsg! });
    }
  }

  #isCandidatePair(roomId: string, data: Pair): boolean {
    return roomId === this.#roomId && !this.node && data.kind === 'node';
  }

  async #receivePair(run: symbol, roomId: string, data: Pair) {
    if (!this.#isCandidatePair(roomId, data)) return;
    const expected = this.role === 'a' ? 'b' : 'a';
    const valid = await verifyPair(crypto, this.#secret, data, expected);
    if (!valid || !this.#active(run)) return;
    this.#takeExpiry(data.exp);
    await this.#dialNode(run, data);
  }

  /** Role b ends its window with the code's creator (contracts/envelope.md section 6). */
  #takeExpiry(exp = Infinity) {
    if (this.role === 'b') this.#expiresAt = Math.min(this.#expiresAt, exp);
  }

  async #dialNode(run: symbol, data: Pair) {
    const nodeFp = await fingerprintOf(data.k);
    if (!this.#active(run) || this.node) return;
    this.node = { id: data.k, name: data.name, fingerprint: nodeFp };
    clearTimeout(this.#roomTimer);
    this.#roomTimer = undefined;
    this.stage = 'linking';
    this.#peer = this.#session!.peer(
      data.k,
      () => ({
        online: (ctl, welcome) => void this.#onOnline(run, ctl, welcome),
        push: (frame) => void this.#onPush(run, frame),
        offline: () => this.#onOffline(run),
        refused: (code) => this.#fail(run, 3, 'refused', code),
      }),
      (path) => {
        if (this.#active(run)) this.path = path;
      },
    );
    this.#peer.unreached = () => {
      if (this.#active(run)) this.error = { step: 3, key: 'unreached' };
    };
  }

  async #onOnline(run: symbol, ctl: Ctl, welcome: Welcome) {
    if (!this.#active(run)) return;
    this.#ctl = ctl;
    this.node = { ...this.node!, name: welcome.name, version: welcome.version };
    if (this.enrolled) {
      this.#addrs[this.node.id] = signalAddrs(welcome.addrs);
      return;
    }
    this.#pendingAddrs = signalAddrs(welcome.addrs);
    this.error = undefined;
    await this.#beginEnrolment(run, ctl, welcome);
  }

  async #beginEnrolment(run: symbol, ctl: Ctl, welcome: Welcome) {
    if (this.role === 'a') return this.#enrolNode(run, ctl, welcome);
    if (this.#ownerLog) {
      if (welcome.owner && this.#ownerLog.valid(this.node!.id)) {
        return this.#finishEnrolment(run, ctl, welcome);
      }
      return this.#fail(run, 3, 'unadopted');
    }
  }

  async #enrolNode(run: symbol, ctl: Ctl, welcome: Welcome) {
    const peer = this.#peer!;
    this.#addrs[this.node!.id] = signalAddrs(welcome.addrs);
    const log = await this.#ensureNodeInLog();
    peer.send({ t: 'devlog', user: log.user, entries: [...log.entries] });
    await this.#confirmOwner(run, ctl);
  }

  async #ensureNodeInLog(): Promise<DeviceLog> {
    const device = this.#device!;
    const target = this.node!;
    const log = this.#ownerLog ?? new DeviceLog(crypto, device.id);
    if (log.entries.length === 0) {
      await log.apply(await this.#signEntry(log.user, 1, device.id, 'browser', browserName));
    }
    if (!log.valid(target.id)) {
      const ver = log.entries.length + 1;
      await log.apply(await this.#signEntry(log.user, ver, target.id, 'node', target.name));
    }
    this.#ownerLog = log;
    await saveOwner(() => indexedDB, log, this.#addrs);
    return log;
  }

  #signEntry(user: string, ver: number, dev: string, kind: 'node' | 'browser', name: string) {
    return this.#device!.sign(
      JSON.stringify({
        t: 'device',
        n: newId(),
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

  async #confirmOwner(run: symbol, ctl: Ctl) {
    const answer = await hello(ctl.request.bind(ctl), browserName).catch(() => undefined);
    if (!answer) return this.#fail(run, 3, 'lost');
    if (answer.err) return this.#fail(run, 3, 'refused', answer.err.code);
    if (!answer.owner) return this.#fail(run, 3, 'not_owner');
    await this.#finishEnrolment(run, ctl, answer);
  }

  async #onPush(run: symbol, frame: Push) {
    if (!this.#active(run)) return;
    switch (frame.t) {
      case 'host.info':
        return this.#applyHostInfo(frame);
      case 'devlog':
        return this.#onDevlog(run, frame);
    }
  }

  #canAdopt(): boolean {
    return (
      !this.enrolled &&
      this.role === 'b' &&
      !this.#ownerLog &&
      !this.#pendingLog &&
      Boolean(this.#ctl)
    );
  }

  /** The entries of a frame take their places in the log before the next frame is heard, which may
   *  go on from them. While they were checked, a frame before this one may have completed the log,
   *  and the pairing may have ended. */
  async #onDevlog(run: symbol, frame: Devlog) {
    if (!this.#canAdopt()) return;
    const log = (this.#candidateLog ??= new DeviceLog(crypto, frame.user));
    const checked = Promise.all(frame.entries.map((env) => log.apply(env)));
    const accepted = await checked.catch(() => undefined);
    if (!this.#active(run) || !this.#canAdopt()) return;
    if (!accepted) return this.#fail(run, 3, 'unadopted');
    if (log.valid(this.#device!.id)) {
      this.#pendingLog = log;
      this.stage = 'confirm';
    }
  }

  async #adoptLog(run: symbol, log: DeviceLog) {
    this.#ownerLog = log;
    await saveOwner(() => indexedDB, log, this.#addrs);
    if (!this.#active(run)) return;
    await this.#confirmOwner(run, this.#ctl!);
  }

  async #finishEnrolment(run: symbol, ctl: Ctl, welcome: Welcome) {
    this.#addrs[this.node!.id] = signalAddrs(welcome.addrs);
    await saveOwner(() => indexedDB, this.#ownerLog!, this.#addrs);
    if (!this.#active(run)) return;
    this.enrolled = true;
    this.#endWindow();
    void navigator.storage?.persist?.().catch(() => undefined);
    await this.#fetchHostInfo(run, ctl);
  }

  async #fetchHostInfo(run: symbol, ctl: Ctl) {
    const info = await ctl.request({ t: 'host.info' }).catch(() => undefined);
    if (!info) return this.#fail(run, 4, 'lost');
    if (info.err) return this.#fail(run, 4, 'refused', info.err.code);
    if (this.#active(run)) this.#applyHostInfo(info);
  }

  #applyHostInfo(info: HostInfo | HostInfoPush) {
    this.node = { ...this.node!, name: info.name, os: info.os, version: info.version };
    this.agents = info.agents.filter((agent) => agent.agent !== 'external');
    this.permissions = info.permissions;
    this.#syncStage();
  }

  #syncStage() {
    const undeclared = this.agents!.some((item) => item.account === null);
    this.stage = undeclared ? 'accounts' : 'ready';
  }

  #onOffline(run: symbol) {
    if (this.#active(run) && !this.agents) this.#fail(run, 3, 'lost');
  }
}
