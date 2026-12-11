import { mount } from 'svelte';
import App from '../App.svelte';
import Notice from '../Notice.svelte';
import { providersOf, wire } from './acct-wire';
import { accounts, type AccountServer, type Provider } from './account';
import { AccountService, signInReturnKey } from './account-server';
import { browserOf, systemOf } from './browserlabel';
import { homes } from './groups.svelte';
import { ed25519, loadDevice, StorageBlocked, type KeyStore } from './identity';
import { joinLive } from './net.svelte';
import { nodes } from './nodes.svelte';
import { browserName, hasLinkSecret, signalUrlOf } from './onboard.svelte';
import { connect, Retry, type Session } from './peer';
import { href, route } from './route.svelte';

type Css = Pick<typeof CSS, 'supports'>;

// Not empty: Safari's verify() returns false for every signature over an empty message.
const probe = new TextEncoder().encode('solodawn boot check');

/** C-9: the device key is a non-extractable Ed25519 key that IndexedDB keeps. IndexedDB stores a
 *  key as a structured clone, so a clone of the key must still sign: Firefox 129 to 135 makes the
 *  key but cannot read a clone of it back. False as well when the page has no WebCrypto. */
export async function canKeepEd25519Key(crypto: Crypto): Promise<boolean> {
  try {
    const { privateKey, publicKey } = await crypto.subtle.generateKey(ed25519, false, [
      'sign',
      'verify',
    ]);
    const signature = await crypto.subtle.sign(ed25519, structuredClone(privateKey), probe);
    return await crypto.subtle.verify(ed25519, publicKey, signature, probe);
  } catch {
    return false;
  }
}

/** Every colour in tokens.css is a light-dark() pair, and the build ships it as written. */
export const hasLightDark = (css: Css) => css.supports('color', 'light-dark(#000, #fff)');

/** What boot needs from the browser: its WebCrypto, CSS, storage and fetch. */
export interface Browser extends KeyStore {
  css: Css;
  fetch: typeof fetch;
}

/** Which notice replaces the application, if any: the browser is below the baseline
 *  (docs/decisions/implemented/architecture/2026-11-20-browser-baseline.md), or it blocks the
 *  storage that keeps the device key. Loading the device creates the key on first run. */
async function notice(browser: Browser): Promise<'upgrade' | 'storage' | undefined> {
  if (!((await canKeepEd25519Key(browser.crypto)) && hasLightDark(browser.css))) return 'upgrade';
  return loadDevice(browser).then(() => undefined, blocked);
}

const blocked = (error: unknown) => {
  if (error instanceof StorageBlocked) return 'storage' as const;
  throw error;
};

const unavailable = { providers: [] } as unknown as AccountServer;
let retryProbe: Retry | undefined;

function maybeLeaveOnboarding(target: 'groups' | 'settings'): boolean {
  if (
    accounts.state.phase !== 'in' ||
    !accounts.state.devices.some((d) => d.kind === 'node') ||
    location.hash !== href('onboarding') ||
    hasLinkSecret()
  ) {
    return false;
  }
  location.hash = href(target);
  route.page = target;
  route.params = {};
  return true;
}

async function attachAccounts(browser: Browser, providers: Provider[]) {
  const device = await loadDevice(browser);
  const ua = navigator.userAgent;
  const service = new AccountService(providers, {
    fetch: browser.fetch,
    crypto: browser.crypto,
    idb: browser.idb,
    device,
    wire,
    storage: () => sessionStorage,
    random: Math.random,
    self: {
      device: systemOf(ua),
      browser: browserOf(ua),
      zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    },
    os: (id) => nodes.osOf(id),
    go: (url) => location.assign(url),
    reload: () => location.reload(),
    homes: () => homes,
    join: joinLive,
  });
  const failed = new URLSearchParams(location.search).get('auth') === 'failed';
  const marker = sessionStorage.getItem(signInReturnKey);
  sessionStorage.removeItem(signInReturnKey);
  const returnTo = marker === 'settings' ? 'settings' : marker === 'groups' ? 'groups' : undefined;
  const heard = accounts.provide(service, await service.start(failed, returnTo === 'settings'));
  if (returnTo && !maybeLeaveOnboarding(returnTo)) {
    const onState = heard.state;
    heard.state = (patch) => {
      onState(patch);
      if (maybeLeaveOnboarding(returnTo)) heard.state = onState;
    };
  }
  service.heard = heard;
  wire.own((lend) => {
    const url = signalUrlOf();
    const loan = lend(url, () => session);
    const session: Session = connect({
      urls: [url],
      device,
      known: () => false,
      name: browserName,
      heard: loan.heard,
    });
    return () => {
      loan.detach();
      session.close();
    };
  });
}

async function probeAccounts(browser: Browser) {
  let providers: string[] | undefined;
  try {
    providers = await providersOf(browser.fetch);
  } catch {
    accounts.provide(unavailable, { phase: 'login', failed: true });
    return false;
  }
  if (!providers) accounts.clear();
  else await attachAccounts(browser, providers as Provider[]);
  return true;
}

/** Asks the page's rendezvous whether it has accounts (planning/contracts/account.md section 2)
 *  and, when it has, provides them to the screens. A 404 leaves the client as a self-hosted
 *  service has it; any other failure shows the failure line and retries with back-off. */
export async function connectAccounts(browser: Browser) {
  retryProbe?.stop();
  retryProbe = undefined;
  if (await probeAccounts(browser)) return;
  const retry = new Retry(() => void probeAccounts(browser).then((ok) => !ok && retry.after(0)));
  retryProbe = retry;
  retry.after(0);
}

/** Mounts the application, or a notice in its place. */
export async function boot(target: HTMLElement, browser: Browser) {
  const kind = await notice(browser);
  if (kind) return mount(Notice, { target, props: { kind } });
  if (!accounts.on) await connectAccounts(browser);
  return mount(App, { target });
}
