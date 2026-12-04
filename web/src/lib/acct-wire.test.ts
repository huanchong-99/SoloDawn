// The wire of the account service: the login number, the three choices, the signed requests and
// their errors, and the account frames on whichever session lends the page's signalling path.
import { describe, expect, it, vi } from 'vitest';
import {
  acctApi,
  AcctFailure,
  choicesOf,
  encodeAvatar,
  isRowAvatar,
  loginNumber,
  providersOf,
  Wire,
} from './acct-wire';
import { Device, ed25519, verifyEnvelope } from './identity';
import type { Heard, Session } from './peer';
import type { Devlog, Envelope } from './proto';

const device = async () =>
  Device.of(crypto, await crypto.subtle.generateKey(ed25519, false, ['sign', 'verify']));
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } });
const url = 'wss://rv.example/rv';
const ready = (acct?: true) => ({ t: 'ready', ice: [], acct }) as unknown as Heard;
const session = () => {
  const send = vi.fn();
  return { send, session: { send } as unknown as Session };
};

describe('the login number', () => {
  it('is the number of the contract for its worked example', async () => {
    expect(
      await loginNumber(
        crypto,
        'WFMR02B3EruQAnjuP8MuJQ',
        '2H5NpJyzmrQLkNIOU13J0n5GenM0QQediRzuCMk98-o',
      ),
    ).toBe(21);
  });

  it('is two digits, from the first two bytes of the hash', async () => {
    // SHA-256 of these texts starts 0x64 0xbb and 0x49 0xfb: 10 + 25787 mod 90, 10 + 18939 mod 90.
    expect(await loginNumber(crypto, 'a', 'b')).toBe(57);
    expect(await loginNumber(crypto, 'a', 'c')).toBe(49);
  });
});

describe('the three choices', () => {
  it('holds the right number and two other different ones, in a drawn order', () => {
    // Draws 47 (the right one, skipped), 10, 10 again (skipped), 99; then swaps 2↔0 and 1↔1.
    const draws = [0.415, 0, 0.001, 0.999, 0.1, 0.6, 0.5];
    const random = () => draws.shift()!;
    expect(choicesOf(47, random)).toStrictEqual([99, 10, 47]);
    expect(draws).toStrictEqual([0.5]);
  });

  it('keeps the order when every swap draws the last place', () => {
    const draws = [0.2, 0.3, 0.99, 0.99, 0.5];
    expect(choicesOf(50, () => draws.shift()!)).toStrictEqual([50, 28, 37]);
    expect(draws).toStrictEqual([0.5]);
  });
});

describe('the requests', () => {
  it('asks for the providers, and reads a 404 as a service without accounts', async () => {
    const fetch = vi.fn(async () => json(200, { providers: ['github'] }));
    expect(await providersOf(fetch)).toStrictEqual(['github']);
    expect(fetch).toHaveBeenCalledExactlyOnceWith('/auth/providers', {
      method: 'GET',
      headers: { accept: 'application/json', 'content-type': 'application/json' },
      body: undefined,
    });
    expect(await providersOf(async () => new Response('404 page not found', { status: 404 }))).toBe(
      undefined,
    );
  });

  it('fails on any other error, with its status and code', async () => {
    const failing = providersOf(async () => json(500, { err: { code: 'internal', msg: 'x' } }));
    await expect(failing).rejects.toStrictEqual(new AcctFailure(500, 'internal'));
    await expect(failing).rejects.toThrow('account service: 500 internal');
    const bare = providersOf(async () => new Response('bad gateway', { status: 502 }));
    await expect(bare).rejects.toStrictEqual(new AcctFailure(502, ''));
    await expect(bare).rejects.toHaveProperty('code', '');
  });

  it('signs every account request with the device key, as its payload text', async () => {
    const me = await device();
    const bodies: { path: string; body: { env: Envelope; entries?: Envelope[] } }[] = [];
    const fetch = vi.fn(async (path: string | URL | Request, init?: RequestInit) => {
      bodies.push({ path: String(path), body: JSON.parse(String(init!.body)) });
      expect(init!.method).toBe('POST');
      return path === '/api/login'
        ? json(200, { id: 'WFMR02B3EruQAnjuP8MuJQ', deadline: 9 })
        : new Response(null, { status: 204 });
    });
    const api = acctApi(fetch, me);
    expect(await api.login({ device: 'tablet', browser: 'Firefox', zone: 'Asia/Bangkok' })).toEqual(
      { id: 'WFMR02B3EruQAnjuP8MuJQ', deadline: 9 },
    );
    expect(await api.deny('WFMR02B3EruQAnjuP8MuJQ')).toBe(undefined);
    await expect(api.me(undefined)).rejects.toThrow();
    const [login, deny, ask] = bodies;
    expect(login.path).toBe('/api/login');
    expect(await verifyEnvelope(crypto, login.body.env)).toBe(true);
    expect(login.body.env.k).toBe(me.id);
    const sent = JSON.parse(login.body.env.p);
    expect(Object.keys(sent)).toStrictEqual(['t', 'n', 'ts', 'device', 'browser', 'zone']);
    expect(sent).toMatchObject({ t: 'acct.login', device: 'tablet', zone: 'Asia/Bangkok' });
    expect(sent.n).toMatch(/^[\w-]{22}$/);
    expect(Math.abs(sent.ts - Date.now())).toBeLessThan(1000);
    expect(JSON.parse(deny.body.env.p)).toMatchObject({
      t: 'acct.deny',
      id: 'WFMR02B3EruQAnjuP8MuJQ',
    });
    expect(deny.path).toBe('/api/login/deny');
    expect(ask.path).toBe('/api/me');
    expect(Object.keys(JSON.parse(ask.body.env.p))).toStrictEqual(['t', 'n', 'ts']);
    expect(ask.body).not.toHaveProperty('entries');
  });
});

describe('the bind and logout bodies', () => {
  it('carries entries for a bind and nothing for a logout', async () => {
    const me = await device();
    const inits: RequestInit[] = [];
    const paths: string[] = [];
    const fetch = async (path: string | URL | Request, init?: RequestInit) => {
      paths.push(String(path));
      inits.push(init!);
      return new Response(null, { status: 204 });
    };
    const api = acctApi(fetch, me);
    const entries = [{ p: '{}', k: me.id, s: 's' }];
    await api.bind('acct', 'user', true, entries).catch(() => undefined);
    await api.logout();
    const bind = JSON.parse(String(inits[0].body));
    expect(bind.entries).toStrictEqual(entries);
    expect(JSON.parse(bind.env.p)).toMatchObject({
      t: 'acct.bind',
      account: 'acct',
      user: 'user',
      replace: true,
    });
    expect(paths).toStrictEqual(['/api/bind', '/auth/logout']);
    expect(inits[1]).toStrictEqual({
      method: 'POST',
      headers: { accept: 'application/json', 'content-type': 'application/json' },
      body: undefined,
    });
  });
});

describe('the account frames', () => {
  const listener = () => ({ ready: vi.fn(), hear: vi.fn(), invited: vi.fn() });

  it('go out only after a ready that says acct, on the lending path', () => {
    const wire = new Wire();
    const heard = listener();
    wire.listener = heard;
    const { send, session: lent } = session();
    const loan = wire.attach(url, () => lent);
    wire.acct('u');
    loan.heard(url, ready());
    wire.acct('u');
    expect(send).not.toHaveBeenCalled();
    expect(heard.ready).not.toHaveBeenCalled();
    loan.heard('wss://other.example/rv', ready(true));
    wire.acct('u');
    expect(send).not.toHaveBeenCalled();
    loan.heard(url, ready(true));
    expect(heard.ready).toHaveBeenCalledOnce();
    wire.acct('u');
    wire.acct(undefined);
    expect(send.mock.calls).toStrictEqual([
      [url, { t: 'acct', user: 'u' }],
      [url, { t: 'acct', user: undefined }],
    ]);
    loan.heard(url, { t: 'closed' });
    wire.acct('u');
    expect(send).toHaveBeenCalledTimes(2);
  });

  it('hands on devlog, login and login.done, and nothing else', () => {
    const wire = new Wire();
    const heard = listener();
    wire.listener = heard;
    const loan = wire.attach(url, () => session().session);
    const frames = [
      { t: 'devlog', user: 'u', entries: [] },
      { t: 'login', id: 'i' },
      { t: 'login.done', id: 'i', ok: true },
    ] as unknown as Heard[];
    for (const frame of [...frames, { t: 'presence' } as unknown as Heard]) loan.heard(url, frame);
    loan.heard('wss://other.example/rv', frames[0]);
    expect(heard.hear.mock.calls).toStrictEqual(frames.map((frame) => [frame]));
  });

  it('splits a log into frames of at most 16 KiB', () => {
    const wire = new Wire();
    wire.listener = listener();
    const { send, session: lent } = session();
    const loan = wire.attach(url, () => lent);
    loan.heard(url, ready(true));
    const env = (i: number) => ({ p: 'x'.repeat(5000), k: String(i), s: 's' });
    const entries = [0, 1, 2, 3, 4].map(env);
    wire.log('u', entries);
    wire.log('u', []);
    const frames = send.mock.calls.map(([, frame]) => frame as Devlog);
    expect(frames.map((f) => f.entries.map((e) => e.k))).toStrictEqual([
      ['0', '1', '2'],
      ['3', '4'],
    ]);
    expect(frames.every((f) => f.t === 'devlog' && f.user === 'u')).toBe(true);
    expect(new TextEncoder().encode(JSON.stringify(frames[0])).length).toBeLessThanOrEqual(16384);
  });

  it('sends an entry alone in a frame even when it is larger than one', () => {
    const wire = new Wire();
    wire.listener = listener();
    const { send, session: lent } = session();
    wire.attach(url, () => lent).heard(url, ready(true));
    const big = { p: 'x'.repeat(20000), k: 'k', s: 's' };
    wire.log('u', [big, big]);
    expect(send.mock.calls.map(([, f]) => (f as Devlog).entries.length)).toStrictEqual([1, 1]);
  });

  it('keeps entries together in a frame of exactly 16 KiB, and not one byte more', () => {
    const wire = new Wire();
    wire.listener = listener();
    const { send, session: lent } = session();
    wire.attach(url, () => lent).heard(url, ready(true));
    const first = { p: 'x', k: 'a', s: 's' };
    const empty = { t: 'devlog', user: 'u', entries: [first, { p: '', k: 'b', s: 's' }] };
    const fill = 16384 - JSON.stringify(empty).length;
    wire.log('u', [first, { p: 'x'.repeat(fill), k: 'b', s: 's' }]);
    wire.log('u', [first, { p: 'x'.repeat(fill + 1), k: 'b', s: 's' }]);
    expect(send.mock.calls.map(([, f]) => (f as Devlog).entries.length)).toStrictEqual([2, 1, 1]);
  });

  it('hands entries to the session that lent the path, while it lends it', async () => {
    const wire = new Wire();
    const apply = vi.fn(async () => true);
    const frame: Devlog = { t: 'devlog', user: 'u', entries: [] };
    const loan = wire.attach(url, () => session().session, apply);
    expect(await wire.apply(frame)).toBe(true);
    loan.detach();
    expect(wire.apply(frame)).toBe(undefined);
    expect(apply).toHaveBeenCalledOnce();
  });
});

describe('the handover of the path', () => {
  it('opens nothing of its own until this tab holds the lock, then opens and closes with the lock', () => {
    const wire = new Wire();
    const close = vi.fn();
    const open = vi.fn(() => close);
    wire.own(open);
    expect(open).not.toHaveBeenCalled();
    const release = wire.claim();
    expect(open).toHaveBeenCalledOnce();
    expect(close).not.toHaveBeenCalled();
    const second = wire.claim();
    expect(open).toHaveBeenCalledOnce();
    release();
    expect(close).not.toHaveBeenCalled();
    second();
    expect(close).toHaveBeenCalledOnce();
  });

  it('hears the service on its own session, as a signed-in browser without computers', () => {
    const wire = new Wire();
    const heard = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.listener = heard;
    wire.claim();
    const { send, session: own } = session();
    let hear!: (url: string, frame: Heard) => void;
    wire.own((lend) => {
      hear = lend(url, () => own).heard;
      return () => {};
    });
    expect(wire.ready).toBe(false);
    hear(url, ready(true));
    expect(wire.ready).toBe(true);
    wire.acct('u');
    const login = { t: 'login', id: 'i' } as unknown as Heard;
    hear(url, login);
    expect(heard.ready).toHaveBeenCalledOnce();
    expect(heard.hear).toHaveBeenCalledExactlyOnceWith(login);
    expect(send).toHaveBeenCalledExactlyOnceWith(url, { t: 'acct', user: 'u' });
    hear(url, { t: 'closed' });
    expect(wire.ready).toBe(false);
  });

  it('closes its own session when a session lends the path, and opens it again after if still claimed', () => {
    const wire = new Wire();
    const heard = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.listener = heard;
    const release = wire.claim();
    const closes: ReturnType<typeof vi.fn>[] = [];
    const hears: ((url: string, frame: Heard) => void)[] = [];
    wire.own((lend) => {
      hears.push(lend(url, () => session().session).heard);
      const close = vi.fn();
      closes.push(close);
      return close;
    });
    const { send, session: net } = session();
    const loan = wire.attach(url, () => net);
    expect(closes.map((c) => c.mock.calls.length)).toStrictEqual([1]);
    hears[0](url, ready(true));
    expect(heard.ready).not.toHaveBeenCalled();
    loan.heard(url, ready(true));
    wire.acct('u');
    expect(send).toHaveBeenCalledOnce();
    loan.detach();
    expect(closes.map((c) => c.mock.calls.length)).toStrictEqual([1, 0]);
    loan.heard(url, ready(true));
    expect(heard.ready).toHaveBeenCalledOnce();
    hears[1](url, ready(true));
    expect(heard.ready).toHaveBeenCalledTimes(2);
    // Losing the tab lock closes the own session, and a later detach does not reopen one.
    const nextLoan = wire.attach(url, () => net);
    expect(closes.map((c) => c.mock.calls.length)).toStrictEqual([1, 1]);
    release();
    nextLoan.detach();
    expect(closes).toHaveLength(2);
  });

  it('leaves a later loan alone when an earlier one ends', () => {
    const wire = new Wire();
    wire.listener = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.claim();
    const open = vi.fn(() => () => {});
    wire.own(open);
    const first = wire.attach(url, () => session().session);
    const { send, session: second } = session();
    const loan = wire.attach(url, () => second);
    first.detach();
    expect(open).toHaveBeenCalledOnce();
    loan.heard(url, ready(true));
    wire.acct('u');
    expect(send).toHaveBeenCalledOnce();
  });

  it('opens nothing of its own while a session lends the path', () => {
    const wire = new Wire();
    wire.claim();
    wire.attach(url, () => session().session);
    const open = vi.fn(() => () => {});
    wire.own(open);
    expect(open).not.toHaveBeenCalled();
  });

  it('has nothing to open again when the account opened none', () => {
    const wire = new Wire();
    wire.claim();
    const loan = wire.attach(url, () => session().session);
    expect(() => loan.detach()).not.toThrow();
  });

  it('does not throw when no listener is attached, and replays ready when one attaches later', () => {
    const wire = new Wire();
    const { send, session: lent } = session();
    const loan = wire.attach(url, () => lent);
    expect(wire.listener).toBeUndefined();
    expect(() => loan.heard(url, ready(true))).not.toThrow();
    expect(() => loan.heard(url, { t: 'devlog', user: 'u', entries: [] })).not.toThrow();
    expect(() =>
      loan.heard(url, {
        t: 'from',
        k: 'home-1',
        env: {
          k: 'home-1',
          p: JSON.stringify({
            t: 'invited',
            n: '0123456789abcdefghijkA',
            ts: 1,
            g: '0123456789abcdefghijkQ',
            to: 'dev-1',
            id: '0123456789abcdefghijkg',
            name: 'Website',
            by: 'Lin',
            expires: 99,
          }),
          s: 'sig',
        },
      }),
    ).not.toThrow();
    const late = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.listener = late;
    expect(wire.listener).toBe(late);
    expect(late.ready).toHaveBeenCalledOnce();
    // Over-limit or empty invited name/by are ignored; boundary lengths (1..64 and 1..40) pass.
    const sendInvited = (name: string, by: string) =>
      loan.heard(url, {
        t: 'from',
        k: 'home-1',
        env: {
          k: 'home-1',
          p: JSON.stringify({
            t: 'invited',
            n: '0123456789abcdefghijkA',
            ts: 1,
            g: '0123456789abcdefghijkQ',
            to: 'dev-1',
            id: '0123456789abcdefghijkg',
            name,
            by,
            expires: 99,
          }),
          s: 'sig',
        },
      });
    sendInvited('', 'Lin');
    sendInvited('A'.repeat(65), 'Lin');
    sendInvited('Site', '');
    sendInvited('Site', 'B'.repeat(41));
    expect(late.invited).not.toHaveBeenCalled();
    sendInvited('A', 'B');
    sendInvited('名'.repeat(64), '人'.repeat(40));
    expect(late.invited).toHaveBeenCalledTimes(2);
    wire.acct('u');
    expect(send).toHaveBeenCalledWith(url, { t: 'acct', user: 'u' });
    // Detaching listener when ready does not throw, and attaching when closed does not fire ready.
    wire.listener = undefined;
    loan.heard(url, { t: 'closed' });
    const afterClose = { ready: vi.fn(), hear: vi.fn(), invited: vi.fn() };
    wire.listener = afterClose;
    expect(afterClose.ready).not.toHaveBeenCalled();
  });

  it('forwards valid invited frames from any signalling path and ignores other from frames', () => {
    const wire = new Wire();
    const invited = vi.fn();
    wire.listener = { ready: vi.fn(), hear: vi.fn(), invited };
    const loan = wire.attach(url, () => session().session);
    const otherUrl = 'wss://other.example/rv';
    const payload = {
      t: 'invited',
      n: 'CCCCCCCCCCCCCCCCCCCCCA',
      ts: 1000,
      g: 'AAAAAAAAAAAAAAAAAAAAAA',
      to: 'dev-b',
      id: 'BBBBBBBBBBBBBBBBBBBBBA',
      name: 'Website',
      by: 'Lin',
      expires: 9999,
    };
    loan.heard(otherUrl, {
      t: 'from',
      k: 'home-k',
      env: { k: 'home-k', p: JSON.stringify(payload), s: 'sig' },
    } as unknown as Heard);
    expect(invited).toHaveBeenCalledExactlyOnceWith(otherUrl, 'home-k', payload);
    loan.heard(url, {
      t: 'from',
      k: 'home-k',
      env: { k: 'home-k', p: JSON.stringify({ t: 'offer', conn: 'c1' }), s: 'sig' },
    } as unknown as Heard);
    expect(invited).toHaveBeenCalledOnce();
    loan.detach();
    loan.heard(otherUrl, {
      t: 'from',
      k: 'home-k',
      env: { k: 'home-k', p: JSON.stringify(payload), s: 'sig' },
    } as unknown as Heard);
    expect(invited).toHaveBeenCalledOnce();
  });
});

describe('lookup and avatars', () => {
  it('calls POST /api/lookup unsigned, maps 404 to undefined, and rethrows other errors', async () => {
    const dev = await device();
    const person = {
      user: 'u-kai',
      devs: ['dev-1'],
      name: 'Kai',
      provider: 'github',
      handle: 'kai-dev',
      avatar: '/api/avatar/a1',
    };
    const fetch = vi
      .fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(json(200, person))
      .mockResolvedValueOnce(json(404, { err: { code: 'not_found', msg: 'not found' } }))
      .mockResolvedValueOnce(
        json(401, { err: { code: 'unauthenticated', msg: 'unauthenticated' } }),
      );
    const api = acctApi(fetch, dev);
    expect(await api.lookup('github', 'kai-dev')).toStrictEqual(person);
    expect(fetch).toHaveBeenNthCalledWith(1, '/api/lookup', {
      method: 'POST',
      headers: { accept: 'application/json', 'content-type': 'application/json' },
      body: JSON.stringify({ provider: 'github', handle: 'kai-dev' }),
    });
    expect(await api.lookup('github', 'nobody')).toBeUndefined();
    await expect(api.lookup('google', 'a@b.c')).rejects.toMatchObject({
      status: 401,
      code: 'unauthenticated',
    });
  });

  it('validates row avatar data URIs strictly (PNG/JPEG and <= 4096 chars)', () => {
    const png = `data:image/png;base64,${'a'.repeat(4096 - 'data:image/png;base64,'.length)}`;
    const jpeg = 'data:image/jpeg;base64,abc';
    expect(isRowAvatar(png)).toBe(true);
    expect(isRowAvatar(jpeg)).toBe(true);
    expect(isRowAvatar(`${png}a`)).toBe(false);
    expect(isRowAvatar('data:image/svg+xml;base64,abc')).toBe(false);
    expect(isRowAvatar('https://evil.example/a.png')).toBe(false);
    expect(isRowAvatar(undefined)).toBe(false);
  });

  it('encodes an avatar at 64x64 JPEG stepping down quality until <= 4096 chars', async () => {
    const close = vi.fn();
    const drawImage = vi.fn();
    const qualities: number[] = [];
    const toDataURL = vi.fn((type: string, q: number) => {
      expect(type).toBe('image/jpeg');
      qualities.push(q);
      return q > 0.6 ? `data:image/jpeg;base64,${'x'.repeat(5000)}` : 'data:image/jpeg;base64,ok';
    });
    vi.stubGlobal(
      'createImageBitmap',
      vi.fn(async () => ({ close })),
    );
    const getContext = vi.fn(() => ({ drawImage }));
    const create = vi.spyOn(document, 'createElement').mockReturnValue({
      width: 0,
      height: 0,
      getContext,
      toDataURL,
    } as unknown as HTMLCanvasElement);
    try {
      const fetch = vi.fn(async () => new Response(new Blob(['img'])));
      expect(await encodeAvatar(fetch, '/api/avatar/1')).toBe('data:image/jpeg;base64,ok');
      expect(create).toHaveBeenCalledWith('canvas');
      expect(getContext).toHaveBeenCalledWith('2d');
      expect(qualities).toStrictEqual([0.85, 0.7, 0.55]);
      expect(drawImage).toHaveBeenCalledWith({ close }, 0, 0, 64, 64);
      expect(close).toHaveBeenCalledOnce();

      // Non-ok response returns undefined.
      expect(
        await encodeAvatar(
          vi.fn(async () => new Response(null, { status: 404 })),
          '/api/avatar/missing',
        ),
      ).toBeUndefined();

      // Fits at no quality returns undefined.
      toDataURL.mockReturnValue(`data:image/jpeg;base64,${'x'.repeat(5000)}`);
      expect(await encodeAvatar(fetch, '/api/avatar/huge')).toBeUndefined();

      // Missing 2d context returns undefined.
      create.mockReturnValue({
        width: 0,
        height: 0,
        getContext: () => null,
      } as unknown as HTMLCanvasElement);
      expect(await encodeAvatar(fetch, '/api/avatar/noctx')).toBeUndefined();

      // Fetch rejection returns undefined.
      expect(
        await encodeAvatar(
          vi.fn(() => Promise.reject(new Error('net'))),
          '/api/avatar/err',
        ),
      ).toBeUndefined();
    } finally {
      create.mockRestore();
      vi.unstubAllGlobals();
    }
  });
});
