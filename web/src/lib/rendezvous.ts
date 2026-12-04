import * as v from 'valibot';
import { openSignal, utf8, type Device, type Known } from './identity';
import {
  Devlog,
  Id,
  Invited,
  RVChallenge,
  RVFrom,
  RVICEAnswer,
  RVJoined,
  RVLogin,
  RVLoginDone,
  RVOffline,
  RVPresence,
  RVReady,
  RVRoom,
  type RVAcct,
  type RVAuth,
  type RVICERequest,
  type RVJoin,
  type RVTo,
  type RVWatch,
} from './proto';

const fits = (text: string, max: number) => {
  const n = [...text].length;
  return n >= 1 && n <= max;
};

/** True when `payload` is a well-formed `invited` signal within its text limits. */
export function isInvited(payload: unknown): payload is Invited {
  return v.is(Invited, payload) && fits(payload.name, 64) && fits(payload.by, 40);
}

type Outgoing = RVTo | RVWatch | RVJoin | RVRoom | RVICERequest | RVAcct | Devlog;
const incoming = v.variant('t', [
  RVFrom,
  RVOffline,
  RVPresence,
  RVJoined,
  RVRoom,
  RVICEAnswer,
  Devlog,
  RVLogin,
  RVLoginDone,
]);
type Incoming = v.InferOutput<typeof incoming> | RVReady | { t: 'closed'; replaced?: true };
type Receive = (url: string, frame: Incoming) => void;
type ICEServer = RVReady['ice'][number];

/** The largest frame, in UTF-8 bytes (contracts/rendezvous.md section 2). A `to` is forwarded
 *  as a `from`, whose type is 2 bytes longer and must fit too. */
const maxFrame = 16_384;
const maxTo = maxFrame - 2;
/** A path sends at most `burst` frames in any `period` milliseconds: below the 120 in 10
 *  seconds at which the server closes it, with a second to spare for jitter. */
const burst = 90;
const period = 11_000;

const closed = { t: 'closed' } as const;
/** A newer connection of this device signed in on the path's server, which closed this one with
 *  status 4000 (contracts/rendezvous.md section 2.1). */
const replaced = { t: 'closed', replaced: true } as const;

// An ICE URL as pion's stun.ParseURI takes it (internal/peer/path.go, usable): a host, an
// optional port, and for TURN at most the transport udp or tcp. Schemes are lower case.
// A port is 1 to 65535, on which Chromium insists; one written with leading zeros goes too.
const port =
  '(?:[1-9][0-9]{0,3}|[1-5][0-9]{4}|6[0-4][0-9]{3}|65[0-4][0-9]{2}|655[0-2][0-9]|6553[0-5])';
const hostPort = String.raw`(?:\[[0-9A-Fa-f:.]+\]|[^\s:/?#[\]@]+)` + `(?::${port})?`;
const stunURL = new RegExp(`^stuns?:${hostPort}$`);
const turnURL = new RegExp(`^turns?:${hostPort}(?:\\?transport=(?:udp|tcp))?$`);
const relayed = (url: string) => turnURL.test(url);
const parses = (url: string) => stunURL.test(url) || relayed(url);

/** Whether the browser can use an ICE entry: Go drops an entry with a URL pion cannot read, or a
 *  TURN URL without a username. A browser also throws on an empty URL list and on TURN without a
 *  credential (WebRTC, "validate an ICE server"), and Chromium on an empty username or
 *  credential, so those go too. */
function usable({ urls, username, credential }: ICEServer): boolean {
  if (urls.length === 0 || !urls.every(parses)) return false;
  return !urls.some(relayed) || (Boolean(username) && Boolean(credential));
}

/** A `ready` or `ice` answer with only its usable entries, or undefined for a ttl below 1, which
 *  Go refuses too. */
function credentials<F extends RVReady | RVICEAnswer>(frame: F): F | undefined {
  return frame.ttl < 1 ? undefined : { ...frame, ice: frame.ice.filter(usable) };
}

const report = (error: unknown) => reportError(error);

function read(data: string): unknown {
  try {
    return JSON.parse(data);
  } catch {
    // A frame that is no JSON is read as nothing, which no schema accepts.
  }
}

const SignalConn = v.object({ conn: Id });

/** One signalling path. Its frames, and then its `closed`, reach receive in the order they
 *  arrived; after close() nothing does. */
function path(url: string, device: Device, known: Known, receive: Receive) {
  let silent = false;
  let delivered = Promise.resolve();
  // A from waits for its checks; the frames after it wait for it. What throws is reported and
  // stops nothing: a check that throws (known, for a from) drops its frame at once, and a
  // receive that throws leaves the frames after it to come.
  const deliver = (frame: Incoming | undefined | Promise<Incoming | undefined>) => {
    const checked = Promise.resolve(frame).catch(report);
    delivered = delivered
      .then(async () => {
        const f = await checked;
        if (f && !silent) receive(url, f);
      })
      .catch(report);
  };

  let socket: WebSocket;
  try {
    socket = new WebSocket(url);
  } catch {
    // The browser refuses the URL: ws:// from an HTTPS page, or no URL at all.
    deliver(closed);
    return {
      send() {},
      close() {
        silent = true;
      },
    };
  }

  let ready = false;
  let ended = false;
  const queue: string[] = []; // waits for ready, then for the pace
  // When each of the last `burst` frames went out, oldest at `next`, as Go's pacer keeps them.
  const sent = new Float64Array(burst).fill(-Infinity);
  let next = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  function transmit(text: string) {
    sent[next] = performance.now();
    next = (next + 1) % burst;
    socket.send(text);
  }

  // How long the next frame waits until the frame `burst` places back is `period` old.
  // performance.now() is monotonic: a wall clock set back would hold frames for that long.
  const delay = () => sent[next] + period - performance.now();

  function drain() {
    while (ready && queue.length > 0) {
      const wait = delay();
      if (wait > 0) return schedule(wait);
      transmit(queue.shift()!);
    }
  }

  // One timer at a time drains the queue when the next place is free.
  function schedule(wait: number) {
    timer ??= setTimeout(() => {
      timer = undefined;
      drain();
    }, wait);
  }

  // A timer still due finds the queue empty.
  function end() {
    ended = true;
    queue.length = 0;
  }

  socket.onmessage = async ({ data }) => {
    const challenge = v.safeParse(RVChallenge, read(data));
    if (!challenge.success) return socket.close();
    const s = await device.signChallenge(challenge.output.nonce);
    socket.onmessage = onReady;
    transmit(JSON.stringify({ t: 'auth', k: device.id, s } satisfies RVAuth));
  };

  function onReady({ data }: MessageEvent) {
    const frame = v.safeParse(RVReady, read(data));
    const usable = frame.success ? credentials(frame.output) : undefined;
    if (usable === undefined) return socket.close();
    socket.onmessage = message;
    ready = true;
    drain();
    deliver(usable);
  }

  function message({ data }: MessageEvent) {
    const result = v.safeParse(incoming, read(data));
    if (result.success) deliver(accept(result.output));
  }

  function accept(frame: v.InferOutput<typeof incoming>) {
    if (frame.t === 'from') return accepts(frame).then((ok) => (ok ? frame : undefined));
    return frame.t === 'ice' ? credentials(frame) : frame;
  }

  // The relay's sender must be the signer. `invited` is read from any signer and has no conn
  // (contracts/envelope.md section 3, contracts/rendezvous.md section 2.3); every other `from`
  // needs a known signer and a conn.
  const accepts = async ({ k, env }: RVFrom) => {
    if (k !== env.k) return false;
    const opened = await openSignal(crypto, env, device.id, () => true, Date.now());
    if (!('header' in opened)) return false;
    const payload = JSON.parse(env.p);
    if (opened.header.t === 'invited') return isInvited(payload);
    return known(env.k) && v.is(SignalConn, payload);
  };

  socket.onclose = ({ code }) => {
    end();
    deliver(code === 4000 ? replaced : closed);
  };

  return {
    send(text: string) {
      if (ended) return;
      queue.push(text);
      drain();
    },
    close() {
      silent = true;
      end();
      socket.close();
    },
  };
}

/** Signs in on each signalling URL (rendezvous and local node; contracts/rendezvous.md 2) and
 *  sends every frame on each of them, at most 90 frames in 11 seconds per path. receive gets
 *  each path's frames with its URL, in the order they arrived, and `closed` when the path ends,
 *  including a URL the browser refuses to open; `replaced` is set on it when a newer connection of
 *  this device took the path's place on its server. A `from` reaches it only when its `k` is the
 *  envelope's signer, its envelope passes the receiver's checks for a signal and its `conn` is
 *  a random id. `ready` and `ice` carry only the ICE entries the browser can use; a `ready` with
 *  a ttl below 1 closes its path, and such an `ice` is dropped. Room data still needs the
 *  pairing mac check. A path does not reopen: the caller closes the client, after which it
 *  delivers nothing, and makes a new one. */
export function rendezvous(
  urls: readonly string[],
  device: Device,
  known: Known,
  receive: Receive,
) {
  const paths = Array.from(new Set(urls), (url) => path(url, device, known, receive));
  return {
    /** Throws a RangeError for a frame the server would close the path for: more than 16 KiB,
     *  or a `to` of more than 16 KiB less 2 bytes. */
    send(frame: Outgoing) {
      const text = JSON.stringify(frame);
      const limit = frame.t === 'to' ? maxTo : maxFrame;
      if (utf8(text).length > limit) throw new RangeError('signalling frame exceeds 16 KiB');
      for (const path of paths) path.send(text);
    },
    close() {
      for (const path of paths) path.close();
    },
  };
}
