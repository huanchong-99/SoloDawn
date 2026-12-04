// The wire of a rendezvous with accounts: its HTTP requests, each signed with this browser's device
// key (planning/contracts/account.md sections 3, 4 and 6), and the account frames on the page's own
// signalling path (section 5 and planning/contracts/rendezvous.md sections 2.1 and 2.4).

import * as v from 'valibot';
import { encode, utf8, type Device } from './identity';
import type { Heard, Session } from './peer';
import {
  AcctError,
  AcctLoginAnswer,
  AcctPerson,
  AcctProviders,
  AcctState,
  Invited,
  type Devlog,
  type Envelope,
  type RVAcct,
  type RVLogin,
  type RVLoginDone,
} from './proto';

const fits = (text: string, max: number) => {
  const n = [...text].length;
  return n >= 1 && n <= max;
};

const isInvited = (payload: unknown): payload is Invited =>
  v.is(Invited, payload) && fits(payload.name, 64) && fits(payload.by, 40);

/** An answer of the service that is an error: its HTTP status and `err.code`. */
export class AcctFailure extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(`account service: ${status} ${code}`);
  }
}

/** The two-digit number of a login request (section 6), on the asking device and on the device
 *  that answers. */
export async function loginNumber(crypto: Crypto, id: string, k: string) {
  const text = utf8(`solodawn/login/1\n${id}\n${k}`);
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', text));
  return 10 + (((hash[0] << 8) | hash[1]) % 90);
}

/** The right number and two other different two-digit numbers, shuffled. */
export function choicesOf(right: number, random: () => number) {
  const all = [right];
  while (all.length < 3) {
    const n = 10 + Math.floor(random() * 90);
    if (!all.includes(n)) all.push(n);
  }
  for (let i = 2; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [all[i], all[j]] = [all[j], all[i]];
  }
  return all;
}

async function call(fetch: typeof globalThis.fetch, method: string, path: string, body?: unknown) {
  const answer = await fetch(path, {
    method,
    headers: { accept: 'application/json', 'content-type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (answer.status === 204) return undefined;
  if (answer.ok) return answer.json();
  const err = v.safeParse(AcctError, await answer.json().catch(() => undefined));
  throw new AcctFailure(answer.status, err.success ? err.output.err.code : '');
}

/** The sign-in providers of the page's rendezvous, or undefined when it has no accounts (a 404). */
export async function providersOf(fetch: typeof globalThis.fetch) {
  try {
    return v.parse(AcctProviders, await call(fetch, 'GET', '/auth/providers')).providers;
  } catch (e) {
    if (e instanceof AcctFailure && e.status === 404) return undefined;
    throw e;
  }
}

/** Whether a row avatar is a PNG or JPEG data URI within the 4,096-character limit (rows.md 2). */
export const isRowAvatar = (value: string | undefined): value is string =>
  typeof value === 'string' &&
  value.length <= 4096 &&
  (value.startsWith('data:image/png;base64,') || value.startsWith('data:image/jpeg;base64,'));

const avatarQualities = [0.85, 0.7, 0.55, 0.4, 0.25, 0.1];

/** Fetches an avatar image and encodes it as a 64x64 JPEG data URI of at most 4,096 characters
 *  (account.md 8); returns undefined if it cannot be fetched or fits at no quality. */
export async function encodeAvatar(
  fetch: typeof globalThis.fetch,
  url: string,
): Promise<string | undefined> {
  try {
    const answer = await fetch(url);
    if (!answer.ok) return undefined;
    const bitmap = await createImageBitmap(await answer.blob());
    try {
      const canvas = document.createElement('canvas');
      canvas.width = 64;
      canvas.height = 64;
      const ctx = canvas.getContext('2d')!;
      ctx.drawImage(bitmap, 0, 0, 64, 64);
      for (const q of avatarQualities) {
        const uri = canvas.toDataURL('image/jpeg', q);
        if (isRowAvatar(uri)) return uri;
      }
    } finally {
      bitmap.close();
    }
  } catch {
    // Unavailable or undecodable avatar; proceed without one.
  }
  return undefined;
}

/** The requests of the account service for one device. */
export function acctApi(fetch: typeof globalThis.fetch, device: Device) {
  const signed = async (path: string, t: string, fields: object, entries?: Envelope[]) => {
    const n = encode(crypto.getRandomValues(new Uint8Array(16)));
    const env = await device.sign(JSON.stringify({ t, n, ts: Date.now(), ...fields }));
    return call(fetch, 'POST', path, entries ? { env, entries } : { env });
  };
  return {
    me: async (user: string | undefined) =>
      v.parse(AcctState, await signed('/api/me', 'acct.me', { user })),
    bind: async (account: string, user: string, replace: boolean, entries: Envelope[]) =>
      v.parse(
        AcctState,
        await signed('/api/bind', 'acct.bind', { account, user, replace }, entries),
      ),
    login: async (fields: { device: string; browser: string; zone: string }) =>
      v.parse(AcctLoginAnswer, await signed('/api/login', 'acct.login', fields)),
    deny: (id: string) => signed('/api/login/deny', 'acct.deny', { id }),
    logout: () => call(fetch, 'POST', '/auth/logout'),
    lookup: async (provider: string, handle: string) => {
      try {
        return v.parse(AcctPerson, await call(fetch, 'POST', '/api/lookup', { provider, handle }));
      } catch (e) {
        if (e instanceof AcctFailure && e.status === 404) return undefined;
        throw e;
      }
    },
  };
}
export type AcctApi = ReturnType<typeof acctApi>;

/** What the account service says on the page's signalling path. */
export interface Listener {
  /** The path is ready and its service has accounts. */
  ready(): void;
  hear(frame: Devlog | RVLogin | RVLoginDone): void;
  invited(url: string, home: string, invite: Invited): void;
}

const frameLimit = 16 * 1024;

const accountFrame = (frame: Heard): frame is Devlog | RVLogin | RVLoginDone =>
  frame.t === 'devlog' || frame.t === 'login' || frame.t === 'login.done';

/** The page's own signalling path of whichever session is open, as the account frames use it.
 *  While no session lends it, the account opens one of its own only in the tab that holds the
 *  single-tab lock: a second connection of the device to the same server would replace the first. */
export class Wire {
  #listener?: Listener;
  #send?: (frame: RVAcct | Devlog) => void;
  #apply?: (frame: Devlog) => unknown;
  #token?: object;
  #own?: () => () => void;
  #closeOwn?: () => void;
  #claim?: object;

  get listener() {
    return this.#listener;
  }

  set listener(next: Listener | undefined) {
    this.#listener = next;
    if (next && this.#send) next.ready();
  }

  /** Whether a signalling path with accounts is ready to send frames now. */
  get ready() {
    return Boolean(this.#send);
  }

  /** Claims the single-tab lock so the account may open an own `/rv` connection while no session
   *  lends a path. Calling the returned function releases the claim and closes any own session. */
  claim() {
    const id = {};
    this.#claim = id;
    if (!this.#token && !this.#closeOwn) this.#closeOwn = this.#own?.();
    return () => {
      if (this.#claim !== id) return;
      this.#claim = undefined;
      this.#closeOwn?.();
      this.#closeOwn = undefined;
    };
  }

  /** Lends the account frames a session's path to `url`. `apply` takes entries the account service
   *  adds to the owner's log, as any accepted entry is taken. Returns what the session hears on
   *  its paths, and what ends the loan. */
  attach(url: string, session: () => Session, apply?: (frame: Devlog) => unknown) {
    this.#closeOwn?.();
    this.#closeOwn = undefined;
    const loan = this.#lend(url, session, apply);
    const detach = () => {
      if (loan.detach() && this.#claim) this.#closeOwn = this.#own?.();
    };
    return { heard: loan.heard, detach };
  }

  /** How the account opens a session of its own; opened now when this tab holds the lock and no
   *  session lends a path. */
  own(open: (lend: Wire['lend']) => () => void) {
    this.#own = () => open(this.lend);
    if (this.#claim && !this.#token) this.#closeOwn = this.#own();
  }

  /** The loan of the account's own session. */
  lend = (url: string, session: () => Session) => this.#lend(url, session);

  #lend(url: string, session: () => Session, apply?: (frame: Devlog) => unknown) {
    const token = {};
    const heard = (from: string, frame: Heard) => {
      if (this.#token !== token) return;
      if (frame.t === 'from') this.#from(from, frame.k, frame.env.p);
      else if (from === url) this.#hear(url, session, frame);
    };
    this.#token = token;
    this.#send = undefined;
    this.#apply = apply;
    const detach = () => {
      const mine = this.#token === token;
      if (mine) this.#token = this.#send = this.#apply = undefined;
      return mine;
    };
    return { heard, detach };
  }

  #from(url: string, home: string, raw: string) {
    const payload = JSON.parse(raw);
    if (isInvited(payload)) this.#listener?.invited(url, home, payload);
  }

  #hear(url: string, session: () => Session, frame: Heard) {
    if (frame.t === 'ready') this.#ready(url, session, Boolean(frame.acct));
    else if (frame.t === 'closed') this.#send = undefined;
    else if (accountFrame(frame)) this.#listener?.hear(frame);
  }

  #ready(url: string, session: () => Session, acct: boolean) {
    this.#send = acct ? (f) => session().send(url, f) : undefined;
    if (acct) this.#listener?.ready();
  }
  /** Names the owner to the service (section 5). */
  acct(user: string | undefined) {
    this.#send?.({ t: 'acct', user });
  }

  /** Gives the service entries of the owner's log, in frames of at most 16 KiB. */
  log(user: string, entries: Envelope[]) {
    const frames: Devlog[] = [];
    let frame: Devlog = { t: 'devlog', user, entries: [] };
    for (const env of entries) {
      const next = { ...frame, entries: [...frame.entries, env] };
      if (frame.entries.length && utf8(JSON.stringify(next)).length > frameLimit) {
        frames.push(frame);
        frame = { t: 'devlog', user, entries: [env] };
      } else frame = next;
    }
    if (frame.entries.length) frames.push(frame);
    for (const each of frames) this.#send?.(each);
  }

  /** Hands entries to the open session, which keeps them and passes them on to its peers. */
  apply(frame: Devlog) {
    return this.#apply?.(frame);
  }
}

export const wire = new Wire();
