import { IDBFactory } from 'fake-indexeddb';
import { mount, unmount } from 'svelte';
import App from '../App.svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { accounts, type AccountServer } from './account';
import { signInReturnKey } from './account-server';
import { wire } from './acct-wire';
import { boot, canKeepEd25519Key, hasLightDark, type Browser } from './boot';
import { DeviceLog } from './devlog';
import { encode, loadDevice } from './identity';
import { capturePairHash, takeLinkSecret } from './onboard.svelte';
import { saveOwner } from './owner';
import { route } from './route.svelte';

type Call = (...args: unknown[]) => Promise<unknown>;

/** A WebCrypto whose three calls succeed unless a test replaces one. */
function fakeCrypto(replace: { generateKey?: Call; sign?: Call; verify?: Call } = {}) {
  const keys = { privateKey: { type: 'private' }, publicKey: { type: 'public' } };
  const signature = new Uint8Array([7, 7]).buffer;
  const subtle = {
    generateKey: vi.fn<Call>(() => Promise.resolve(keys)),
    sign: vi.fn<Call>(() => Promise.resolve(signature)),
    verify: vi.fn<Call>(() => Promise.resolve(true)),
  };
  Object.assign(subtle, replace);
  return { crypto: { subtle } as unknown as Crypto, subtle, keys, signature };
}

const notSupported = () => Promise.reject(new DOMException('Ed25519', 'NotSupportedError'));
const withLightDark = { supports: () => true };
const withoutLightDark = { supports: () => false };

afterEach(() => {
  vi.restoreAllMocks();
});

describe('canKeepEd25519Key', () => {
  it('makes a non-extractable Ed25519 key, signs with a clone of it and verifies', async () => {
    const { crypto, subtle, keys, signature } = fakeCrypto();
    expect(await canKeepEd25519Key(crypto)).toBe(true);
    expect(subtle.generateKey).toHaveBeenCalledExactlyOnceWith({ name: 'Ed25519' }, false, [
      'sign',
      'verify',
    ]);
    const [algorithm, key, message] = subtle.sign.mock.calls[0];
    expect(subtle.sign).toHaveBeenCalledOnce();
    expect(algorithm).toStrictEqual({ name: 'Ed25519' });
    expect(key).toStrictEqual(keys.privateKey);
    expect(key).not.toBe(keys.privateKey);
    expect(new TextDecoder().decode(message as Uint8Array)).toBe('solodawn boot check');
    expect(subtle.verify).toHaveBeenCalledExactlyOnceWith(
      { name: 'Ed25519' },
      keys.publicKey,
      signature,
      message,
    );
  });

  it('holds for the WebCrypto of the test runtime', async () => {
    expect(await canKeepEd25519Key(globalThis.crypto)).toBe(true);
  });

  it('is false when WebCrypto rejects the algorithm', async () => {
    const { crypto, subtle } = fakeCrypto({ generateKey: notSupported });
    expect(await canKeepEd25519Key(crypto)).toBe(false);
    expect(subtle.sign).not.toHaveBeenCalled();
  });

  it('is false when the key cannot be cloned, as in Firefox 129 to 135', async () => {
    vi.spyOn(globalThis, 'structuredClone').mockImplementation(() => {
      throw new DOMException('CryptoKey', 'DataCloneError');
    });
    const { crypto, subtle } = fakeCrypto();
    expect(await canKeepEd25519Key(crypto)).toBe(false);
    expect(subtle.sign).not.toHaveBeenCalled();
  });

  it('is false when the clone cannot sign', async () => {
    const { crypto, subtle } = fakeCrypto({
      sign: () => Promise.reject(new DOMException('key', 'InvalidAccessError')),
    });
    expect(await canKeepEd25519Key(crypto)).toBe(false);
    expect(subtle.verify).not.toHaveBeenCalled();
  });

  it('is false when the signature does not verify', async () => {
    const { crypto } = fakeCrypto({ verify: () => Promise.resolve(false) });
    expect(await canKeepEd25519Key(crypto)).toBe(false);
  });

  it('is false when verifying fails', async () => {
    const { crypto } = fakeCrypto({ verify: notSupported });
    expect(await canKeepEd25519Key(crypto)).toBe(false);
  });

  it('is false when the page has no WebCrypto', async () => {
    expect(await canKeepEd25519Key({} as Crypto)).toBe(false);
  });
});

describe('hasLightDark', () => {
  it('asks CSS whether a colour can be a light-dark() pair', () => {
    const supports = vi.fn(() => true);
    expect(hasLightDark({ supports })).toBe(true);
    expect(supports).toHaveBeenCalledExactlyOnceWith('color', 'light-dark(#000, #fff)');
  });

  it('is false when CSS says no', () => {
    expect(hasLightDark(withoutLightDark)).toBe(false);
  });
});

describe('boot', () => {
  let app: Record<string, never>;
  afterEach(() => {
    unmount(app);
    accounts.clear();
    sessionStorage.clear();
    takeLinkSecret();
    history.replaceState(null, '', '/');
  });

  /** A browser with the test runtime's WebCrypto and a fresh, empty IndexedDB. */
  const browser = (replace: Partial<Browser> = {}): Browser => ({
    crypto,
    css: withLightDark,
    idb: () => new IDBFactory(),
    fetch: async () => new Response('404 page not found', { status: 404 }),
    ...replace,
  });
  const notice = () => document.querySelector('h1')!.textContent;

  it('mounts the application once the device key is kept', async () => {
    const idb = new IDBFactory();
    const fetch = vi.fn(async () => new Response('404 page not found', { status: 404 }));
    app = await boot(document.body, browser({ idb: () => idb, fetch }));
    // A rendezvous without accounts: nothing of them shows, as on a self-hosted service.
    expect(fetch).toHaveBeenCalledOnce();
    expect(fetch.mock.calls[0]).toStrictEqual([
      '/auth/providers',
      expect.objectContaining({ method: 'GET' }),
    ]);
    expect(accounts.on).toBe(false);
    expect(document.querySelector('nav')).not.toBeNull();
    expect(notice()).toBe('Chats');
    expect((await idb.databases()).map((d) => d.name)).toStrictEqual(['solodawn']);
  });

  it('mounts the upgrade notice when the key cannot be kept', async () => {
    const idb = new IDBFactory();
    app = await boot(
      document.body,
      browser({ crypto: fakeCrypto({ generateKey: notSupported }).crypto, idb: () => idb }),
    );
    expect(document.querySelector('nav')).toBeNull();
    expect(notice()).toBe('This browser needs an update');
    expect(await idb.databases()).toStrictEqual([]);
  });

  it('mounts the upgrade notice when CSS has no light-dark()', async () => {
    app = await boot(document.body, browser({ css: withoutLightDark }));
    expect(document.querySelector('nav')).toBeNull();
    expect(notice()).toBe('This browser needs an update');
  });

  it('mounts the storage notice when the browser blocks site storage', async () => {
    const idb = () => {
      throw new DOMException('The operation is insecure.', 'SecurityError');
    };
    app = await boot(document.body, browser({ idb }));
    expect(document.querySelector('nav')).toBeNull();
    expect(notice()).toBe('Site storage is blocked');
  });

  it('fails when loading the device fails for another reason', async () => {
    // The stand-in WebCrypto passes the browser check but cannot export the public key.
    await expect(boot(document.body, browser({ crypto: fakeCrypto().crypto }))).rejects.toThrow(
      TypeError,
    );
    app = mount(App, { target: document.body });
  });

  it('asks nothing of the rendezvous when the accounts are provided already', async () => {
    // As the demo world of a development server provides them before boot.
    accounts.provide({} as AccountServer, { phase: 'in' });
    const fetch = vi.fn(async () => new Response(null, { status: 404 }));
    app = await boot(document.body, browser({ fetch }));
    expect(fetch).not.toHaveBeenCalled();
    expect(accounts.on).toBe(true);
  });

  it('mounts with the failure text and retries when /auth/providers fails with 5xx or a network error', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      let attempt = 0;
      const fetch = vi.fn(async (input: RequestInfo | URL) => {
        if (String(input) === '/auth/providers') {
          attempt += 1;
          if (attempt === 1) return new Response('bad gateway', { status: 502 });
          if (attempt === 2) throw new TypeError('network down');
          return new Response(JSON.stringify({ providers: ['github'] }), {
            status: 200,
            headers: { 'content-type': 'application/json' },
          });
        }
        return new Response(null, { status: 401 });
      });
      app = await boot(document.body, browser({ fetch }));
      expect(accounts.on).toBe(true);
      expect(accounts.providers).toStrictEqual([]);
      expect(accounts.state).toMatchObject({ phase: 'login', failed: true });
      await vi.advanceTimersByTimeAsync(1000);
      expect(attempt).toBe(2);
      expect(accounts.state.failed).toBe(true);
      await vi.advanceTimersByTimeAsync(2000);
      await vi.waitFor(() => expect(accounts.providers).toStrictEqual(['github']));
      expect(accounts.state).toMatchObject({ phase: 'login', failed: false });
    } finally {
      vi.useRealTimers();
    }
  });

  it('returns to self-hosted when a retried /auth/providers probe answers 404', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      let attempt = 0;
      const fetch = vi.fn(async () => {
        attempt += 1;
        return attempt === 1
          ? new Response('server error', { status: 500 })
          : new Response('not found', { status: 404 });
      });
      app = await boot(document.body, browser({ fetch }));
      expect(accounts.on).toBe(true);
      expect(accounts.state.failed).toBe(true);
      await vi.advanceTimersByTimeAsync(1000);
      await vi.waitFor(() => expect(accounts.on).toBe(false));
    } finally {
      vi.useRealTimers();
    }
  });

  async function pairedFixture(withNode = true) {
    const idb = new IDBFactory();
    const device = await loadDevice({ crypto, idb: () => idb });
    const log = new DeviceLog(crypto, device.id);
    const makeEntry = (ver: number, dev: string, kind: 'browser' | 'node', name: string) =>
      device.sign(
        JSON.stringify({
          t: 'device',
          n: encode(crypto.getRandomValues(new Uint8Array(16))),
          ts: Date.now(),
          user: device.id,
          ver,
          op: 'add',
          dev,
          kind,
          name,
        }),
      );
    await log.apply(await makeEntry(1, device.id, 'browser', 'laptop · Chrome'));
    const devices = [{ dev: device.id, online: true, seen: Date.now() }];
    if (withNode) {
      const node = await loadDevice({ crypto, idb: () => new IDBFactory() });
      await log.apply(await makeEntry(2, node.id, 'node', 'workstation'));
      devices.push({ dev: node.id, online: true, seen: Date.now() });
    }
    await saveOwner(() => idb, log, {});
    const account = {
      id: 'mvIRMpsvyC5e_pBgYscwCA',
      name: 'Alex',
      logins: [{ provider: 'google', handle: 'alex@example.com' }],
    };
    const makeFetch = (kindForCall: (call: number) => 'in' | 'pending' | 'bind' = () => 'in') => {
      let meCalls = 0;
      return vi.fn(async (input: RequestInfo | URL) => {
        if (String(input) === '/auth/providers') {
          return new Response(JSON.stringify({ providers: ['google'] }), {
            status: 200,
            headers: { 'content-type': 'application/json' },
          });
        }
        if (String(input) === '/api/me') {
          meCalls += 1;
          const kind = kindForCall(meCalls);
          return new Response(
            JSON.stringify({
              kind,
              user: kind === 'bind' ? undefined : device.id,
              entries: kind === 'in' ? log.entries : log.entries.slice(0, 1),
              account,
              devices: kind === 'in' ? devices : devices.slice(0, 1),
            }),
            { status: 200, headers: { 'content-type': 'application/json' } },
          );
        }
        return new Response(null, { status: 404 });
      });
    };
    return { idb, device, log, makeFetch };
  }

  it('sends a paired, signed-in browser from #/onboarding straight to #/groups when the sign-in marker is set and clears it', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = { stale: '1' };
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(sessionStorage.getItem(signInReturnKey)).toBeNull();
    expect(location.hash).toBe('#/groups');
    expect(route.page).toBe('groups');
    expect(route.params).toStrictEqual({});
    expect(document.querySelector('nav')).not.toBeNull();
    expect(document.querySelector('.onboarding')).toBeNull();
  });

  it('returns a paired, signed-in browser from #/onboarding to #/settings after linking another provider', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'settings');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(sessionStorage.getItem(signInReturnKey)).toBeNull();
    expect(location.hash).toBe('#/settings');
    expect(route.page).toBe('settings');
    expect(document.querySelector('.onboarding')).toBeNull();
  });

  it('does not redirect a paired, signed-in browser that reloads #/onboarding without the sign-in marker', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = {};

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(location.hash).toBe('#/onboarding');
    expect(route.page).toBe('onboarding');
    expect(document.querySelector('.onboarding')).not.toBeNull();
  });

  it('does not redirect a paired, signed-in browser on another page even if the sign-in marker is present', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/settings';
    route.page = 'settings';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(sessionStorage.getItem(signInReturnKey)).toBeNull();
    expect(location.hash).toBe('#/settings');
    expect(route.page).toBe('settings');
  });

  it('keeps a waiting #pair= link instead of redirecting a signed-in browser', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#pair=pair-secret-123';
    capturePairHash();
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(location.hash).toBe('#/onboarding');
    expect(route.page).toBe('onboarding');
    expect(document.querySelector('.browser-card')).not.toBeNull();
  });

  it('keeps an unpaired signed-in browser on #/onboarding so it can pair its first computer', async () => {
    const { idb, makeFetch } = await pairedFixture(false);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(location.hash).toBe('#/onboarding');
    expect(route.page).toBe('onboarding');
    expect(document.querySelector('.onboarding')).not.toBeNull();
  });

  it('keeps a paired browser on #/onboarding when the account phase is bind rather than in', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch(() => 'bind') }));
    expect(accounts.state.phase).toBe('bind');
    expect(accounts.state.devices.some((d) => d.kind === 'node')).toBe(true);
    expect(location.hash).toBe('#/onboarding');
    expect(route.page).toBe('onboarding');
  });

  it('redirects once to #/groups when a sign-in callback starts pending and becomes in after log upload', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    location.hash = '#/onboarding';
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    const fetch = makeFetch((call) => (call === 1 ? 'pending' : 'in'));
    app = await boot(document.body, browser({ idb: () => idb, fetch }));
    expect(accounts.state.phase).toBe('login');
    expect(location.hash).toBe('#/onboarding');

    const send = vi.fn();
    const loan = wire.lend('wss://rv.test/rv', () => ({ send, close: vi.fn() }) as never);
    try {
      loan.heard('wss://rv.test/rv', { t: 'ready', ice: [], ttl: 3600, acct: true });
      await vi.waitFor(() => {
        expect(accounts.state.phase).toBe('in');
        expect(location.hash).toBe('#/groups');
        expect(route.page).toBe('groups');
      });
      // One-time: navigating back to #/onboarding later must not redirect again on a state update.
      location.hash = '#/onboarding';
      route.page = 'onboarding';
      route.params = {};
      (wire.listener as unknown as { heard: { state: (p: { phase: 'in' }) => void } }).heard.state({
        phase: 'in',
      });
      expect(location.hash).toBe('#/onboarding');
      expect(route.page).toBe('onboarding');
    } finally {
      loan.detach();
    }
  });

  it('returns to #/settings and shows the link failure after a failed link callback', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    history.replaceState(null, '', '/?auth=failed#/onboarding');
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'settings');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(sessionStorage.getItem(signInReturnKey)).toBeNull();
    expect(location.hash).toBe('#/settings');
    expect(route.page).toBe('settings');
    await vi.waitFor(() => {
      const alert = document.querySelector('.account-card .fail [role=alert]');
      expect(alert?.textContent?.trim()).toBe('Linking failed. Try again.');
    });
    expect(accounts.state.linkFailed).toBe(false);
  });

  it('carries a Settings link failure through pending log upload without showing a login failure on onboarding', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    history.replaceState(null, '', '/?auth=failed#/onboarding');
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'settings');

    const fetch = makeFetch((call) => (call === 1 ? 'pending' : 'in'));
    app = await boot(document.body, browser({ idb: () => idb, fetch }));
    expect(accounts.state.phase).toBe('login');
    expect(accounts.state.failed).toBeFalsy();
    expect(location.hash).toBe('#/onboarding');

    const send = vi.fn();
    const loan = wire.lend('wss://rv.test/rv', () => ({ send, close: vi.fn() }) as never);
    try {
      loan.heard('wss://rv.test/rv', { t: 'ready', ice: [], ttl: 3600, acct: true });
      await vi.waitFor(() => {
        expect(accounts.state.phase).toBe('in');
        expect(location.hash).toBe('#/settings');
        expect(route.page).toBe('settings');
        const alert = document.querySelector('.account-card .fail [role=alert]');
        expect(alert?.textContent?.trim()).toBe('Linking failed. Try again.');
      });
    } finally {
      loan.detach();
    }
  });

  it('does not set linkFailed when auth=failed returns with the groups sign-in marker', async () => {
    const { idb, makeFetch } = await pairedFixture(true);
    history.replaceState(null, '', '/?auth=failed#/onboarding');
    route.page = 'onboarding';
    route.params = {};
    sessionStorage.setItem(signInReturnKey, 'groups');

    app = await boot(document.body, browser({ idb: () => idb, fetch: makeFetch() }));
    expect(accounts.state.phase).toBe('in');
    expect(location.hash).toBe('#/groups');
    expect(route.page).toBe('groups');
    expect(accounts.state.linkFailed).toBe(false);
  });
});
