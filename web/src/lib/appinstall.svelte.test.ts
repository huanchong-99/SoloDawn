import { flushSync } from 'svelte';
import { describe, expect, it, vi } from 'vitest';
import {
  apartNote,
  AppInstall,
  browserEnv,
  installWay,
  type InstallEnv,
  type InstallPrompt,
} from './appinstall.svelte';

// The user agents of the browsers the install entry tells apart, as they send them.
const ua = {
  chromeMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36',
  chromeWindows:
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36',
  edge: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36 Edg/137.0.0.0',
  chromiumLinux:
    'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chromium/137.0.0.0 Safari/537.36',
  chromeAndroid:
    'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Mobile Safari/537.36',
  firefoxAndroid: 'Mozilla/5.0 (Android 15; Mobile; rv:136.0) Gecko/136.0 Firefox/136.0',
  safariMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15',
  safariIphone:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1',
  chromeIphone:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/137.0.0.0 Mobile/15E148 Safari/604.1',
  firefoxMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:136.0) Gecko/20100101 Firefox/136.0',
  firefoxLinux: 'Mozilla/5.0 (X11; Linux x86_64; rv:136.0) Gecko/20100101 Firefox/136.0',
  // A Mac's Safari that does not say its version, as no released one does.
  webkitMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Safari/605.1.15',
  // Safari's version string on a system that is not a Mac.
  safariElsewhere:
    'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15',
};

function env(
  userAgent: string,
  options: { touch?: number; standalone?: boolean; media?: boolean | string } = {},
): InstallEnv {
  const mode = options.media === true ? 'standalone' : options.media;
  return {
    navigator: { userAgent, maxTouchPoints: options.touch ?? 0, standalone: options.standalone },
    matchMedia: (query) => ({
      matches: typeof mode === 'string' && query === `(display-mode: ${mode})`,
    }),
  };
}

const none = { prompt: false, installed: false };

describe('installWay', () => {
  it('is undefined in the installed app, by the display mode or by iOS standalone', () => {
    expect(installWay(env(ua.chromeMac, { media: true }), none)).toBeUndefined();
    expect(installWay(env(ua.firefoxMac, { media: 'minimal-ui' }), none)).toBeUndefined();
    expect(installWay(env(ua.chromeMac, { media: 'fullscreen' }), none)).toBeUndefined();
    expect(installWay(env(ua.safariIphone, { standalone: true }), none)).toBeUndefined();
    expect(installWay(env(ua.chromeMac, { media: true }), { prompt: true, installed: true })).toBe(
      undefined,
    );
  });

  it('says installed after the page installed it, before a prompt it still holds', () => {
    expect(installWay(env(ua.chromeAndroid), { prompt: true, installed: true })).toBe('installed');
    expect(installWay(env(ua.firefoxMac), { prompt: false, installed: true })).toBe('installed');
  });

  it('offers the button whenever the browser handed the page a prompt', () => {
    for (const agent of [ua.chromeMac, ua.edge, ua.chromeAndroid, ua.firefoxLinux])
      expect(installWay(env(agent), { prompt: true, installed: false })).toBe('prompt');
  });

  it('sends iPhone and iPad, whichever browser, to the Share menu', () => {
    expect(installWay(env(ua.safariIphone), none)).toBe('ios');
    expect(installWay(env(ua.chromeIphone), none)).toBe('ios');
    // iPadOS asks for the desktop site as a Mac with touch.
    expect(installWay(env(ua.safariMac, { touch: 5 }), none)).toBe('ios');
  });

  it('sends Chromium and Android browsers without a prompt to their address bar or menu', () => {
    for (const agent of [ua.chromeMac, ua.chromeWindows, ua.edge, ua.chromiumLinux])
      expect(installWay(env(agent), none)).toBe('menu');
    expect(installWay(env(ua.chromeAndroid), none)).toBe('menu');
    expect(installWay(env(ua.firefoxAndroid), none)).toBe('menu');
  });

  it('sends Safari on a Mac to File, Add to Dock', () => {
    expect(installWay(env(ua.safariMac), none)).toBe('safari');
    expect(installWay(env(ua.safariMac, { touch: 1 }), none)).toBe('safari');
  });

  it('says that no other browser offers it', () => {
    expect(installWay(env(ua.firefoxMac), none)).toBe('none');
    expect(installWay(env(ua.firefoxLinux), none)).toBe('none');
    expect(installWay(env(ua.webkitMac), none)).toBe('none');
    expect(installWay(env(ua.safariElsewhere), none)).toBe('none');
  });
});

describe('apartNote', () => {
  it('notes the separate storage of an app installed from Safari, by what can bring it in', () => {
    expect(apartNote('ios', true)).toBe('install.apart.account');
    expect(apartNote('safari', true)).toBe('install.apart.account');
    expect(apartNote('ios', false)).toBe('install.apart.key');
    expect(apartNote('safari', false)).toBe('install.apart.key');
  });

  it('has nothing to note where the app shares the browser storage', () => {
    for (const way of ['prompt', 'installed', 'menu', 'none', undefined] as const) {
      expect(apartNote(way, true)).toBeUndefined();
      expect(apartNote(way, false)).toBeUndefined();
    }
  });
});

it('reads the browser itself', () => {
  const spy = vi.spyOn(window, 'matchMedia');
  const browser = browserEnv();
  expect(browser.navigator).toBe(navigator);
  browser.matchMedia('(display-mode: standalone)');
  expect(spy).toHaveBeenCalledWith('(display-mode: standalone)');
  spy.mockRestore();
});

/** A prompt as Chromium hands it, answered with `outcome`. */
function prompt(outcome: 'accepted' | 'dismissed') {
  const ev = new Event('beforeinstallprompt', { cancelable: true }) as InstallPrompt & {
    shown: number;
  };
  Object.assign(ev, {
    shown: 0,
    prompt: async () => {
      ev.shown += 1;
    },
    userChoice: Promise.resolve({ outcome }),
  });
  return ev;
}

function rig(agent = ua.chromeMac) {
  const win = new EventTarget();
  const mode = new EventTarget();
  let standalone = false;
  const here: InstallEnv = {
    navigator: { userAgent: agent, maxTouchPoints: 0 },
    matchMedia: () => ({ matches: standalone }),
  };
  const app = new AppInstall();
  const unlisten = app.listen(win, mode);
  // Read the way the way a component does, so that a change of state is seen.
  let way: ReturnType<AppInstall['way']>;
  const stop = $effect.root(() => {
    $effect(() => {
      way = app.way(here);
    });
  });
  flushSync();
  return {
    app,
    win,
    unlisten,
    get way() {
      flushSync();
      return way;
    },
    enterApp() {
      standalone = true;
      mode.dispatchEvent(new Event('change'));
    },
    stop,
  };
}

describe('AppInstall', () => {
  it('holds the prompt, keeping the browser banner away, and shows it on request', async () => {
    const r = rig();
    expect(r.way).toBe('menu');
    const ev = prompt('accepted');
    r.win.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    expect(r.way).toBe('prompt');
    expect(await r.app.install()).toBe(true);
    expect(ev.shown).toBe(1);
    // Shown once: it is let go after the answer.
    expect(r.way).toBe('menu');
    r.win.dispatchEvent(new Event('appinstalled'));
    expect(r.way).toBe('installed');
    r.stop();
  });

  it('keeps the prompt while the dialog is open, so the card does not change under it', async () => {
    const r = rig();
    const ev = prompt('accepted');
    let answer!: (choice: { outcome: 'accepted' | 'dismissed' }) => void;
    Object.assign(ev, { userChoice: new Promise((resolve) => (answer = resolve)) });
    r.win.dispatchEvent(ev);
    const done = r.app.install();
    await Promise.resolve();
    expect(ev.shown).toBe(1);
    expect(r.way).toBe('prompt');
    answer({ outcome: 'dismissed' });
    expect(await done).toBe(false);
    expect(r.way).toBe('menu');
    r.stop();
  });

  it('lets a refused prompt go, so the browser menu remains', async () => {
    const r = rig();
    const ev = prompt('dismissed');
    r.win.dispatchEvent(ev);
    expect(await r.app.install()).toBe(false);
    expect(ev.shown).toBe(1);
    expect(r.way).toBe('menu');
    expect(await r.app.install()).toBe(false);
    expect(ev.shown).toBe(1);
    r.stop();
  });

  it('drops a held prompt once the app is installed from the browser menu', async () => {
    const r = rig();
    const ev = prompt('accepted');
    r.win.dispatchEvent(ev);
    r.win.dispatchEvent(new Event('appinstalled'));
    expect(r.way).toBe('installed');
    expect(await r.app.install()).toBe(false);
    expect(ev.shown).toBe(0);
    r.stop();
  });

  it('reads the way again when the page moves into the app window', () => {
    const r = rig();
    r.win.dispatchEvent(prompt('accepted'));
    expect(r.way).toBe('prompt');
    r.enterApp();
    expect(r.way).toBeUndefined();
    r.stop();
  });

  it('has no prompt before the browser hands one over', async () => {
    const r = rig(ua.safariMac);
    expect(r.way).toBe('safari');
    expect(await r.app.install()).toBe(false);
    r.stop();
  });

  it('clears the spent prompt and falls back to menu when prompt() rejects', async () => {
    const r = rig();
    const ev = prompt('accepted');
    ev.prompt = async () => {
      ev.shown += 1;
      throw new Error('prompt failed');
    };
    r.win.dispatchEvent(ev);
    expect(r.way).toBe('prompt');
    await expect(r.app.install()).rejects.toThrow('prompt failed');
    expect(ev.shown).toBe(1);
    expect(r.way).toBe('menu');
    expect(await r.app.install()).toBe(false);
    expect(ev.shown).toBe(1);
    r.stop();
  });

  it('clears the spent prompt and falls back to menu when userChoice rejects', async () => {
    const r = rig();
    const ev = prompt('accepted');
    const rejected = Promise.reject(new Error('choice failed'));
    rejected.catch(() => {});
    Object.assign(ev, { userChoice: rejected });
    r.win.dispatchEvent(ev);
    await expect(r.app.install()).rejects.toThrow('choice failed');
    expect(ev.shown).toBe(1);
    expect(r.way).toBe('menu');
    expect(await r.app.install()).toBe(false);
    expect(ev.shown).toBe(1);
    r.stop();
  });

  it('shows the install prompt again if a new beforeinstallprompt arrives after appinstalled', async () => {
    const r = rig();
    r.win.dispatchEvent(new Event('appinstalled'));
    expect(r.way).toBe('installed');
    const ev = prompt('accepted');
    r.win.dispatchEvent(ev);
    expect(r.way).toBe('prompt');
    expect(await r.app.install()).toBe(true);
    expect(ev.shown).toBe(1);
    r.stop();
  });

  it('removes all listeners when the cleanup returned by listen() is called', () => {
    const r = rig();
    r.unlisten();
    const ev = prompt('accepted');
    r.win.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(false);
    expect(r.way).toBe('menu');
    r.win.dispatchEvent(new Event('appinstalled'));
    expect(r.way).toBe('menu');
    r.enterApp();
    expect(r.way).toBe('menu');
    r.stop();
  });
});
