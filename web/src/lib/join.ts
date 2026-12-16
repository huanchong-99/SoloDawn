import * as v from 'valibot';
import type { DeviceLog } from './devlog';
import { newId, type Home, type Link } from './groups.svelte';
import { isDevice, utf8, type Device } from './identity';
import { mac, matchesHomeFp, parseInvitationCode, parseSecret, room, verifyPair } from './pairing';
import type { Heard, Listener, Path, Peer, Session } from './peer';
import {
  Id,
  type Ctl,
  type Devlog,
  type Envelope,
  type Groups,
  type Pair,
  type Welcome,
} from './proto';
import { wireVersion } from './version';

/** What a person was given to join a group. A link names the group and its home
 *  (contracts/step-2/people.md section 4); a code carries the secret and the home's 12-hex-digit
 *  fingerprint (4.1); an invitation by person names the group, home and signalling URL with no
 *  secret or room (4.2). */
export interface Invitation {
  secret?: string;
  g?: string;
  home?: string;
  fp?: string;
  url?: string;
}

export class JoinError extends Error {
  constructor(
    readonly step:
      | 'link'
      | 'onboarding'
      | 'room'
      | 'hello'
      | 'devlog'
      | 'join'
      | 'groups'
      | 'remember'
      | 'home.add',
    readonly code: string,
  ) {
    super(`${step}: ${code}`);
  }
}

/** A `#join=` link: its secret, group and home, read without contacting the home. */
export function readInvitation(hash: string): Required<Omit<Invitation, 'fp' | 'url'>> | undefined {
  if (!hash.startsWith('#join=')) return undefined;
  const fields = new URLSearchParams(hash.slice(1));
  const g = fields.get('g');
  const home = fields.get('home');
  if (!v.is(Id, g) || !isDevice(String(home))) throw new JoinError('link', 'invalid');
  try {
    return { secret: parseSecret(fields.get('join')!), g, home: home! };
  } catch {
    throw new JoinError('link', 'invalid');
  }
}

/** A code as a person typed it: white space is removed and the rest read as a 28-character
 *  invitation code (secret + home fingerprint, contracts/step-2/people.md 2.6); undefined for a
 *  text that is no code. */
export function readCode(text: string): (Invitation & { secret: string }) | undefined {
  try {
    return parseInvitationCode(text.replace(/\s/g, ''));
  } catch {}
}

interface JoinOptions {
  device: Device;
  log: DeviceLog;
  browserName: string;
  /** The signalling path of a link: this page's rendezvous. */
  url: string;
  /** Every signalling path this browser has, on each of which a code's room is joined. */
  urls: string[];
  session: Pick<Session, 'watchRoom' | 'send' | 'signedIn' | 'roomWait'>;
  dial(home: string, listen: () => Listener, onpath: (path: Path | undefined) => void): JoinPeer;
  signal: AbortSignal;
  /** Keeps the home that admitted this browser, with its name and the path it answered on. */
  remember(home: string, url: string, name: string): Promise<void>;
  link(home: string): Link;
  ownNodes(): Home[];
  onpath(path: Path | undefined): void;
}

type JoinPeer = Pick<Peer, 'close' | 'send'>;

export function presentLog(ctl: { send?(frame: Devlog): void }, log: DeviceLog) {
  const frame: Devlog = { t: 'devlog', user: log.user, entries: [] };
  for (const entry of log.entries) {
    frame.entries.push(entry);
    if (utf8(JSON.stringify(frame)).length <= 61_440) continue;
    frame.entries.pop();
    ctl.send!(frame);
    frame.entries = [entry];
  }
  ctl.send!(frame);
}

type GroupHome = Required<Pick<Invitation, 'g' | 'home'>>;
/** An invitation with what the attempt learns: for a code, the home and the path it answered on
 *  from its `pair` message, the group from `welcome.join`. */
type Found = Invitation & { url: string };

function homeNotice(node: Home, { g, home }: GroupHome, name: string, url: string) {
  return node.me.sign(
    JSON.stringify({
      t: 'home.add',
      n: newId(),
      ts: Date.now(),
      to: node.device,
      g,
      home,
      name,
      addrs: [url],
    }),
  );
}

async function sendNotice(node: Home, env: Envelope) {
  const answer = await node.ctl?.request({ t: 'cmd', env }).catch(() => undefined);
  if (!answer) return { node: node.device, error: new JoinError('home.add', 'lost') };
  if (answer.err) return { node: node.device, error: new JoinError('home.add', answer.err.code) };
}

async function notify(nodes: Home[], envelopes: Envelope[]) {
  const results = await Promise.all(nodes.map((node, i) => sendNotice(node, envelopes[i])));
  return results.filter((result) => result !== undefined);
}

/** Tells one of the person's nodes the home of a group (contracts/step-2/people.md section 7,
 *  point 2). */
export async function addHome(node: Home, group: GroupHome, name: string, url: string) {
  await sendNotice(node, await homeNotice(node, group, name, url));
}

function abortPending(signal: AbortSignal, failed: (code: string) => void, wait = 600_000) {
  const abort = () => failed('cancelled');
  const timer = setTimeout(() => failed('timeout'), wait);
  signal.addEventListener('abort', abort);
  return () => {
    clearTimeout(timer);
    signal.removeEventListener('abort', abort);
  };
}

function checkCancel(signal: AbortSignal, step: JoinError['step']) {
  if (signal.aborted) throw new JoinError(step, 'cancelled');
}

/** How long, in ms, the other paths of a code have to connect once the room was full on one. */
const pathPatience = 10_000;

/** Joins the room on the link's one path, or a code's on every path, until the home's `pair`
 *  message comes on one of them. `full`: two other devices have the room on every path, or after
 *  `pathPatience` on every path that is signed in, so nothing can come. */
function joinRoom(
  found: Found,
  options: JoinOptions,
  id: string,
  self: Pair,
  dial: () => void,
  full: () => void,
) {
  const { session } = options;
  const urls = found.home ? [options.url] : options.urls;
  const taken = new Set<string>();
  let offered = false;
  let looking: ReturnType<typeof setInterval> | undefined;
  const stopWaiting = () => {
    offered = true;
    clearInterval(looking);
  };
  // A path may never connect: the address of a computer that is off, or `ws:` on an HTTPS page.
  const look = () => {
    const open = urls.filter((url) => session.signedIn(url));
    if (open.length && open.every((url) => taken.has(url))) full();
  };
  const receivePair = async (url: string, data: Pair) => {
    if (!(await invitationPair(found, data)) || offered) return;
    stopWaiting();
    Object.assign(found, { home: data.k, url });
    dial();
  };
  const isTaken = (url: string) => {
    if (taken.add(url).size === urls.length) full();
    else looking ??= setInterval(look, pathPatience);
  };
  const heard = (url: string, frame: RoomFrame) => {
    if (frame.t === 'full') isTaken(url);
    else if (frame.t === 'room') void receivePair(url, frame.data);
    else session.send(url, { t: 'room', room: id, data: self });
  };
  const watch = (url: string) =>
    session.watchRoom(url, id, (path, frame) => {
      if (offered || path !== url) return;
      // A path that opened again asks for a place again.
      if (frame.t === 'ready') taken.delete(url);
      if (inRoom(frame, id)) heard(url, frame);
    });
  const stops = urls.map(watch);
  return () => {
    stopWaiting();
    for (const stop of stops) stop();
  };
}

type RoomFrame = Extract<Heard, { t: 'joined' | 'full' | 'room' }>;

function inRoom(frame: Heard, id: string): frame is RoomFrame {
  return 'room' in frame && frame.room === id;
}

function homeMatches({ home, fp }: Invitation, k: string) {
  if (home) return home === k;
  return fp ? matchesHomeFp(crypto, k, fp) : true;
}

/** A link names its home; a code accepts only a node matching its home fingerprint that proves
 *  the secret. */
async function invitationPair(invitation: Invitation, data: Pair) {
  if (data.kind !== 'node' || !(await homeMatches(invitation, data.k))) return false;
  return verifyPair(crypto, invitation.secret!, data, 'a');
}

function open(found: Found, options: JoinOptions, roomOf?: { id: string; pair: Pair }) {
  const ready = Promise.withResolvers<{ ctl: Ctl; welcome: Welcome }>();
  const listed = Promise.withResolvers<Groups>();
  void listed.promise.catch(() => {});
  let step: JoinError['step'] = 'room';
  let start: Link | undefined;
  let peer: JoinPeer | undefined;
  const failed = (code: string) => {
    const error = new JoinError(step, code);
    ready.reject(error);
    listed.reject(error);
  };
  const dial = () => {
    step = 'hello';
    peer = options.dial(
      found.home!,
      () => {
        const link = start && options.link(found.home!);
        return {
          online: (ctl, welcome) => {
            if (!link) return ready.resolve({ ctl, welcome });
            presentLog(ctl, options.log);
            link.online(ctl, welcome);
          },
          offline: () => {
            const served = link ?? start;
            if (served) served.offline();
            else failed('lost');
          },
          refused: failed,
          push: (frame) => {
            if (start) return (link ?? start).push(frame);
            if (frame.t === 'groups' && frame.groups.some((group) => group.g === found.g)) {
              listed.resolve(frame);
            }
          },
        };
      },
      options.onpath,
    );
  };
  const stop = roomOf
    ? joinRoom(found, options, roomOf.id, roomOf.pair, dial, () => failed('full'))
    : (dial(), () => {});
  return {
    stop,
    get peer() {
      return peer!;
    },
    close() {
      peer?.close();
      peer = undefined;
    },
    ready: ready.promise,
    listed: listed.promise,
    failed,
    next: (value: JoinError['step']) => (step = value),
    error: (error: unknown) => (error instanceof JoinError ? error : new JoinError(step, 'lost')),
    serve(ctl: Ctl, welcome: Welcome, groups: Groups) {
      start = options.link(found.home!);
      start.online(ctl, welcome);
      start.push(groups);
    },
  };
}

async function roomFor(secret: string, k: string, name: string) {
  const fields = { role: 'b' as const, k, kind: 'browser' as const, name };
  const id = await room(crypto, secret);
  const pair: Pair = { t: 'pair', ...fields, mac: await mac(crypto, secret, fields) };
  return { id, pair };
}

/** Joins the group of a link, a code or an invitation by person; answers with the group and the
 *  outcome of telling the person's nodes its home. */
export async function joinGroup(invitation: Invitation, name: string, options: JoinOptions) {
  const { device, log, signal, browserName } = options;
  if (!log.valid(device.id)) throw new JoinError('onboarding', 'unpaired');
  const roomOf = invitation.secret
    ? await roomFor(invitation.secret, device.id, browserName)
    : undefined;
  checkCancel(signal, roomOf ? 'room' : 'hello');
  const found: Found = { ...invitation, url: invitation.url || options.url };
  const connection = open(found, options, roomOf);
  const stop = abortPending(
    signal,
    (code) => {
      connection.failed(code);
      connection.stop();
      connection.close();
    },
    options.session.roomWait,
  );
  try {
    return await finishJoin(connection, found, name, options, stop);
  } catch (error) {
    connection.close();
    throw connection.error(error);
  } finally {
    connection.stop();
    stop();
  }
}

async function finishJoin(
  connection: ReturnType<typeof open>,
  found: Found,
  name: string,
  options: JoinOptions,
  stop: () => void,
) {
  const { ctl, welcome } = await connection.ready;
  found.g ??= welcome.join;
  const listed = welcome.groups.some((group) => group.g === found.g);
  await admit(ctl, welcome, found, listed, name, options, connection.next);
  connection.next('remember');
  await options.remember(found.home!, found.url, welcome.name);
  checkCancel(options.signal, 'remember');
  connection.next('groups');
  const groups = listed
    ? { t: 'groups' as const, groups: welcome.groups }
    : await connection.listed;
  const group = groups.groups.find((group) => group.g === found.g)!.name;
  const nodes = options.ownNodes();
  connection.next('home.add');
  const envelopes = await Promise.all(
    nodes.map((node) => homeNotice(node, found as GroupHome, group, found.url)),
  );
  checkCancel(options.signal, 'home.add');
  const notices = notify(nodes, envelopes);
  stop();
  connection.serve(ctl, welcome, groups);
  return { g: found.g!, peer: connection.peer, notices };
}

async function admit(
  ctl: Ctl,
  welcome: Welcome,
  { g, secret }: Invitation,
  listed: boolean,
  name: string,
  { device, log }: JoinOptions,
  next: (step: JoinError['step']) => void,
) {
  if (welcome.v !== wireVersion) throw new JoinError('hello', 'version');
  next('devlog');
  presentLog(ctl, log);
  if (listed && !secret) return;
  next('join');
  const env = await device.sign(JSON.stringify({ t: 'join', n: newId(), ts: Date.now(), g, name }));
  const answer = await ctl.request({ t: 'cmd', env });
  if (answer.err) throw new JoinError('join', answer.err.code);
}
