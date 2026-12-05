// The install entry of Settings (web/README.md, "Installed app"): how this browser installs the
// client as an app of its own, with its own window and icon. Chromium hands the page a
// `beforeinstallprompt` event, which a button can show later; Safari on macOS and every browser
// on iPhone and iPad install from their own menus, so the card says where. Running as the
// installed app, the card is not shown.
import { isIosDevice, isStandaloneMode, type PushEnv } from './push';

/** How the client is installed here: by this page's button (`prompt`), already from this page
 *  (`installed`), from the Share menu of iPhone and iPad (`ios`), from Safari's File menu on a Mac
 *  (`safari`), from the address bar or menu of the browser (`menu`), or not at all (`none`). */
export type InstallWay = 'prompt' | 'installed' | 'ios' | 'safari' | 'menu' | 'none';

/** What the install entry reads of the browser. */
export type InstallEnv = Pick<PushEnv, 'navigator' | 'matchMedia'>;

/** Chromium's `beforeinstallprompt` event, kept until the person asks to install. */
export interface InstallPrompt extends Event {
  prompt(): Promise<unknown>;
  readonly userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

// Chrome, Edge, and the other browsers built on Chromium name it in their user agent.
const chromium = /Chrome\/|Chromium\/|Edg\//;
// Safari names its own version; Chrome on a Mac does not.
const safari = /Version\/\S+ Safari\//;

/** How this browser installs the client, or undefined when the page already runs as the
 *  installed app. A held prompt comes first; then the platform's own way. */
export function installWay(
  env: InstallEnv,
  held: { prompt: boolean; installed: boolean },
): InstallWay | undefined {
  if (isStandaloneMode(env)) return undefined;
  if (held.installed) return 'installed';
  if (held.prompt) return 'prompt';
  const ua = env.navigator.userAgent;
  if (isIosDevice(env.navigator)) return 'ios';
  if (/Android/.test(ua) || chromium.test(ua)) return 'menu';
  return /Macintosh/.test(ua) && safari.test(ua) ? 'safari' : 'none';
}

/** The note under the steps: an app installed from Safari keeps its own storage, so it starts as
 *  a new browser, which an account can bring in when this service has accounts. */
export function apartNote(way: InstallWay | undefined, accounts: boolean) {
  if (way !== 'ios' && way !== 'safari') return undefined;
  return accounts ? ('install.apart.account' as const) : ('install.apart.key' as const);
}

/** The browser's own answers. */
export const browserEnv = (): InstallEnv => ({
  navigator,
  matchMedia: (query) => matchMedia(query),
});

interface Target {
  addEventListener(type: string, listener: (ev: Event) => void): void;
  removeEventListener(type: string, listener: (ev: Event) => void): void;
}

/** The install state of this page: the held prompt, and whether the app was installed from it. */
export class AppInstall {
  #prompt = $state<InstallPrompt>();
  #installed = $state(false);
  // Replaced on each display-mode change event so that `way` is read again when this page moves
  // into the app's window.
  #mode = $state({});

  /** Listens from the start of the page: Chromium fires `beforeinstallprompt` once, when the
   *  page qualifies, whichever page is open. Holding it keeps Chromium's own small banner away;
   *  the entry of Settings and the browser's address bar and menu still offer the install.
   *  Returns a cleanup function that removes the listeners. */
  listen(win: Target, mode: Target) {
    const onPrompt = (ev: Event) => {
      ev.preventDefault();
      this.#installed = false;
      this.#prompt = ev as InstallPrompt;
    };
    const onInstalled = () => {
      this.#prompt = undefined;
      this.#installed = true;
    };
    const onMode = () => {
      this.#mode = {};
    };
    win.addEventListener('beforeinstallprompt', onPrompt);
    win.addEventListener('appinstalled', onInstalled);
    mode.addEventListener('change', onMode);
    return () => {
      win.removeEventListener('beforeinstallprompt', onPrompt);
      win.removeEventListener('appinstalled', onInstalled);
      mode.removeEventListener('change', onMode);
    };
  }

  way(env: InstallEnv) {
    void this.#mode;
    return installWay(env, { prompt: this.#prompt !== undefined, installed: this.#installed });
  }

  /** Shows the browser's install dialog; true when the person accepted. The prompt stays held
   *  while the dialog is open, so the card does not change under it; it shows only once, so any
   *  answer or failure lets it go, and the address bar and the menu remain. */
  async install() {
    const held = this.#prompt;
    if (!held) return false;
    try {
      await held.prompt();
      const { outcome } = await held.userChoice;
      return outcome === 'accepted';
    } finally {
      this.#prompt = undefined;
    }
  }
}

export const appInstall = new AppInstall();
