import 'fake-indexeddb/auto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { expect, vi } from 'vitest';
import { accounts, type AccountServer } from '../src/lib/account';
import { appInstall, AppInstall, type InstallPrompt } from '../src/lib/appinstall.svelte';
import { all, closePage, one, openPage, texts } from './page';

const feature = await loadFeature('../features/web_install.feature');

const agents: Record<string, string> = {
  'a Chromium browser':
    'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36',
  'a Chrome browser':
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36',
  'Safari on a Mac':
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15',
  'an iPhone browser':
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1',
  'a Firefox browser': 'Mozilla/5.0 (X11; Linux x86_64; rv:136.0) Gecko/20100101 Firefox/136.0',
};

const read = (path: string) => readFileSync(join(process.cwd(), path));

/** The width and height a PNG file states in its header. */
function pngSize(path: string) {
  const bytes = read(`public/${path}`);
  expect(bytes.subarray(1, 4).toString()).toBe('PNG');
  return `${bytes.readUInt32BE(16)}x${bytes.readUInt32BE(20)}`;
}

/** This browser is `agent`; on iPhone, `standalone` says whether it runs from the Home Screen. */
function browserIs(agent: string, standalone?: boolean) {
  vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(agent);
  Object.defineProperty(navigator, 'standalone', { configurable: true, value: standalone });
}

/** The App card, found by its heading. */
const card = () => all('section.set').filter((s) => s.querySelector('h3')?.textContent === 'App');

describeFeature(feature, ({ Background, Scenario, ScenarioOutline, AfterEachScenario }) => {
  // Each scenario has the state of a page of its own: its prompt, and whether it installed.
  let page = new AppInstall();
  let shown = 0;

  /** The browser hands this page a prompt; `accept` answers its dialog, and the browser then
   *  installs the app. */
  let accept = () => {};
  function offer(mode: EventTarget) {
    const win = new EventTarget();
    page.listen(win, mode);
    let answer!: (choice: { outcome: 'accepted' }) => void;
    const ev = new Event('beforeinstallprompt', { cancelable: true });
    win.dispatchEvent(
      Object.assign(ev, {
        prompt: async () => {
          shown += 1;
        },
        userChoice: new Promise((resolve) => (answer = resolve)),
      }) as InstallPrompt,
    );
    accept = () => {
      answer({ outcome: 'accepted' });
      win.dispatchEvent(new Event('appinstalled'));
    };
  }

  function noCard() {
    expect(texts('h3')).toContain('Notifications');
    expect(card()).toEqual([]);
    expect(all('[data-way]')).toEqual([]);
  }

  AfterEachScenario(async () => {
    await closePage();
    accounts.clear();
    delete (navigator as { standalone?: unknown }).standalone;
  });

  Background(({ Given }) => {
    Given('a browser set to English', () => {
      page = new AppInstall();
      shown = 0;
      vi.spyOn(appInstall, 'way').mockImplementation((env) => page.way(env));
      vi.spyOn(appInstall, 'install').mockImplementation(() => page.install());
    });
  });

  Scenario('The manifest names the app, its scope and its icons', ({ When, Then, And }) => {
    let manifest: {
      id?: string;
      start_url: string;
      scope: string;
      display: string;
      name: string;
      short_name: string;
      icons: { src: string; sizes: string; type: string; purpose?: string }[];
    };
    let head: Document;
    When('the manifest and the page head are read', () => {
      manifest = JSON.parse(read('public/manifest.webmanifest').toString());
      head = new DOMParser().parseFromString(read('index.html').toString(), 'text/html');
    });
    Then(
      'the manifest has start URL and scope "./", omits id so subpaths get distinct app ids, and has display "standalone" and name "SoloDawn"',
      () => {
        expect(manifest.id).toBeUndefined();
        expect([manifest.start_url, manifest.scope]).toEqual(['./', './']);
        const appA = new URL(manifest.start_url, 'https://example.com/team-a/manifest.webmanifest');
        const appB = new URL(manifest.start_url, 'https://example.com/team-b/manifest.webmanifest');
        expect(appA.href).toBe('https://example.com/team-a/');
        expect(appB.href).toBe('https://example.com/team-b/');
        expect(appA.href).not.toBe(appB.href);
        expect(manifest.display).toBe('standalone');
        expect([manifest.name, manifest.short_name]).toEqual(['SoloDawn', 'SoloDawn']);
      },
    );
    And(
      'its icons are the SVG, PNGs of 192 and 512 pixels, and a maskable PNG of 512 pixels, each file of its size',
      () => {
        expect(manifest.icons.map((i) => [i.src, i.sizes, i.type, i.purpose ?? 'any'])).toEqual([
          ['icon.svg', 'any', 'image/svg+xml', 'any'],
          ['icons/icon-192.png', '192x192', 'image/png', 'any'],
          ['icons/icon-512.png', '512x512', 'image/png', 'any'],
          ['icons/maskable-512.png', '512x512', 'image/png', 'maskable'],
        ]);
        for (const icon of manifest.icons.slice(1)) expect(pngSize(icon.src)).toBe(icon.sizes);
      },
    );
    And(
      'the page head links an Apple touch icon of 180 pixels and names the app "SoloDawn"',
      () => {
        const touch = head.querySelector('link[rel="apple-touch-icon"]')!.getAttribute('href')!;
        expect(pngSize(touch.slice(1))).toBe('180x180');
        expect(
          head.querySelector('meta[name="apple-mobile-web-app-title"]')!.getAttribute('content'),
        ).toBe('SoloDawn');
      },
    );
  });

  Scenario("Chromium's install prompt is shown from Settings", ({ Given, When, Then, And }) => {
    let outcome = Promise.resolve();
    Given('a Chromium browser that has offered to install the app', () => {
      browserIs(agents['a Chromium browser']);
      offer(new EventTarget());
    });
    When('the person opens the client at "#/settings"', () => openPage('#/settings'));
    Then('the App card reads "Install SoloDawn" with an "Install" button', () => {
      expect(card()).toHaveLength(1);
      expect(texts('[data-way] b')).toEqual(['Install SoloDawn']);
      expect(texts('[data-way] button')).toEqual(['Install']);
    });
    When('the person presses "Install" and accepts the browser\'s dialog', () => {
      const button = one<HTMLButtonElement>('[data-way] button');
      button.click();
      flushSync();
      // The dialog is open: the card stays, and the button cannot ask twice.
      expect(button.disabled).toBe(true);
      expect(texts('[data-way] b')).toEqual(['Install SoloDawn']);
      accept();
      outcome = vi.waitFor(() => {
        flushSync();
        expect(texts('[data-way] b')).toEqual(['Installed']);
      });
    });
    Then("the browser's dialog was shown once", () => expect(shown).toBe(1));
    And('the App card reads "Installed"', async () => {
      await outcome;
      expect(one('[data-way]').dataset.way).toBe('installed');
      expect(all('[data-way] button')).toEqual([]);
      expect(all('[data-way] .done')).toHaveLength(1);
    });
  });

  Scenario(
    'A failed install prompt falls back to the browser menu',
    ({ Given, When, And, Then }) => {
      Given('a Chromium browser whose install prompt rejects', () => {
        browserIs(agents['a Chromium browser']);
        const win = new EventTarget();
        page.listen(win, new EventTarget());
        const ev = new Event('beforeinstallprompt', { cancelable: true });
        win.dispatchEvent(
          Object.assign(ev, {
            prompt: async () => {
              throw new Error('prompt failed');
            },
            userChoice: Promise.resolve({ outcome: 'dismissed' as const }),
          }) as InstallPrompt,
        );
      });
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      And('the person presses "Install"', () => {
        one<HTMLButtonElement>('[data-way] button').click();
      });
      Then('the App card reads "Install from the browser" with no button', async () => {
        await vi.waitFor(() => {
          flushSync();
          expect(one('[data-way]').dataset.way).toBe('menu');
        });
        expect(texts('[data-way] b')).toEqual(['Install from the browser']);
        expect(all('[data-way] button')).toEqual([]);
      });
    },
  );

  ScenarioOutline(
    'Without a prompt, the App card says how this browser installs it',
    ({ Given, When, Then, And }, variables) => {
      Given('<browser> that has not offered to install the app', () =>
        browserIs(agents[variables.browser]),
      );
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      Then('the App card reads "<title>" and "<steps>" with no button', () => {
        expect(card()).toHaveLength(1);
        expect(texts('[data-way] b')).toEqual([variables.title]);
        expect(one('[data-way] .set-row p').textContent).toContain(variables.steps);
        expect(all('[data-way] button')).toEqual([]);
      });
      And('the App card\'s note is "<note>"', () => {
        const note = all('[data-way] .note');
        if (variables.note === 'none') expect(note).toEqual([]);
        else expect(note[0].textContent).toContain(variables.note);
      });
    },
  );

  Scenario(
    'With accounts, the note says to sign in from the installed app',
    ({ Given, And, When, Then }) => {
      Given('an iPhone browser that has not offered to install the app', () =>
        browserIs(agents['an iPhone browser'], false),
      );
      And('the service has accounts', () => {
        accounts.provide({ providers: ['google'] } as unknown as AccountServer, {});
      });
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      Then(
        'the App card\'s note is "sign in when asked and confirm it as a new device from one you already use."',
        () => {
          expect(texts('[data-way] .note')).toEqual([
            'The app keeps its own storage and device key, apart from Safari. It may carry your login cookie, so sign in when asked and confirm it as a new device from one you already use.',
          ]);
        },
      );
    },
  );

  Scenario('The installed app shows no App card', ({ Given, When, Then }) => {
    Given('an iPhone Home Screen app', () => browserIs(agents['an iPhone browser'], true));
    When('the person opens the client at "#/settings"', () => openPage('#/settings'));
    Then('there is no App card', noCard);
  });

  Scenario(
    "The App card goes when the page moves into the app's window",
    ({ Given, When, And, Then }) => {
      const mode = new EventTarget();
      Given('a Chromium browser that has offered to install the app', () => {
        browserIs(agents['a Chromium browser']);
        offer(mode);
      });
      When('the person opens the client at "#/settings"', () => {
        openPage('#/settings');
        expect(card()).toHaveLength(1);
      });
      And("the page moves into the app's window, in the standalone display mode", () => {
        vi.mocked(window.matchMedia).mockImplementation(
          (query) =>
            ({ matches: query === '(display-mode: standalone)' }) as unknown as MediaQueryList,
        );
        mode.dispatchEvent(new Event('change'));
        flushSync();
      });
      Then('there is no App card', noCard);
    },
  );
});
