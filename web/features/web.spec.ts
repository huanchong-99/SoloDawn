import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { IDBFactory } from 'fake-indexeddb';
import { expect, vi } from 'vitest';
import { DeviceLog, Refused } from '../src/lib/devlog';
import { Device, ed25519, loadDevice, openCommand, type KeyStore } from '../src/lib/identity';
import { mac, newSecret, parseSecret, room, shown, verifyPair } from '../src/lib/pairing';
import { examples, goldens, mockCtl, schemaOf } from '../src/lib/mock';
import * as motion from './motion';
import * as proto from '../src/lib/proto';

const feature = await loadFeature('../features/web.feature');

const noEd25519 = {
  subtle: { generateKey: () => Promise.reject(new DOMException('Ed25519', 'NotSupportedError')) },
} as unknown as Crypto;

let browserCrypto: Crypto;
let browserCss: Pick<typeof CSS, 'supports'>;
let browserIdb: () => IDBFactory;
let svelte: typeof import('svelte');
let app: Record<string, never> | undefined;

/** Loads the client the way a page load does: every module fresh (Svelte's runtime too), then boot. */
async function open(hash = '') {
  if (app) await svelte.unmount(app);
  vi.resetModules();
  location.hash = hash;
  svelte = await import('svelte');
  const { boot } = await import('../src/lib/boot');
  app = await boot(document.body, {
    crypto: browserCrypto,
    css: browserCss,
    idb: browserIdb,
    fetch: async () => new Response('404 page not found', { status: 404 }),
  });
  svelte.flushSync();
}

/** The test runtime's WebCrypto has Ed25519, happy-dom's CSS.supports answers yes, and site
 *  storage is an empty IndexedDB that lasts the scenario. */
function supported() {
  const idb = new IDBFactory();
  browserCrypto = crypto;
  browserCss = CSS;
  browserIdb = () => idb;
}

/** This browser's device, as the client keeps it. */
const thisDevice = () => loadDevice({ crypto, idb: browserIdb });

const newDevice = async () =>
  Device.of(crypto, await crypto.subtle.generateKey(ed25519, false, ['sign', 'verify']));

const entry = (by: Device, user: Device, ver: number, op: string, dev: Device) =>
  by.sign(
    `{"t":"device","n":"n${ver}","ts":1,"user":"${user.id}","ver":${ver},"op":"${op}","dev":"${dev.id}"` +
      (op === 'add' ? ',"kind":"browser","name":"tablet"}' : '}'),
  );

const texts = (selector: string) =>
  [...document.querySelectorAll(selector)].map((e) => e.textContent!.trim());

function choose(label: string) {
  const option = [...document.querySelectorAll('label')].find(
    (l) => l.textContent!.trim() === label,
  )!;
  option.querySelector('input')!.click();
  svelte.flushSync();
}

/** A colour as the browser computes it. */
const rgb = (hex: string) =>
  `rgb(${[1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16)).join(', ')})`;

function go(hash: string) {
  location.hash = hash;
  dispatchEvent(new HashChangeEvent('hashchange', { newURL: location.href }));
  svelte.flushSync();
}

function press(label: string) {
  const button = [...document.querySelectorAll('button')].find((b) =>
    (b.getAttribute('aria-label') ?? b.textContent!).includes(label),
  )!;
  button.focus();
  button.click();
  svelte.flushSync();
}

function expectMainFocus(title: string) {
  const main = document.querySelector('main')!;
  expect(document.activeElement).toBe(main);
  expect(document.getElementById(main.getAttribute('aria-labelledby')!)!.textContent).toBe(title);
}

describeFeature(feature, ({ Background, Scenario, ScenarioOutline, AfterEachScenario }) => {
  AfterEachScenario(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  Background(({ Given }) => {
    Given('a browser set to Chinese and a light system theme', () => {
      vi.spyOn(navigator, 'language', 'get').mockReturnValue('zh-CN');
      vi.spyOn(window, 'matchMedia').mockReturnValue({
        matches: false,
        addEventListener() {},
        removeEventListener() {},
      } as unknown as MediaQueryList);
    });
  });

  Scenario('The shell opens on the chats page', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    When('the person opens the client', () => open());
    Then('the navigation reads "群聊", "电脑和 AI", "设置"', () => {
      expect(texts('nav a[href^="#/"] span')).toEqual(['群聊', '电脑和 AI', '设置']);
    });
    And('the current page is "群聊"', () => {
      expect(texts('h1')).toEqual(['群聊']);
      expect(texts('nav a[aria-current="page"]')).toEqual(['群聊']);
    });
  });

  Scenario('The address fragment selects the page', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person opens the client', () => open());
    When('the address fragment becomes "#/nodes"', () => go('#/nodes'));
    Then('the current page is "我的电脑和 AI"', () => {
      expect(texts('h1')).toEqual(['我的电脑和 AI']);
      expect(document.title).toBe('我的电脑和 AI · SoloDawn');
      expect(texts('nav a[aria-current="page"]')).toEqual(['电脑和 AI']);
    });
    And('focus is on the main landmark named "我的电脑和 AI"', () =>
      expectMainFocus('我的电脑和 AI'),
    );
  });

  Scenario('The skip button moves focus into the current page', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person opens the client', () => open());
    When('the person activates the skip button', () => {
      document.querySelector<HTMLButtonElement>('button.skip')!.click();
    });
    Then('focus is on the main landmark named "群聊"', () => expectMainFocus('群聊'));
  });

  Scenario('An unknown address opens the chats page', ({ Given, When, Then }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    When('the person opens the client at "#/nowhere"', () => open('#/nowhere'));
    Then('the current page is "群聊"', () => {
      expect(texts('h1')).toEqual(['群聊']);
    });
  });

  Scenario(
    'The language choice changes the interface texts and is remembered',
    ({ Given, When, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto', supported);
      And('the person opens the client at "#/settings"', () => open('#/settings'));
      When('the person chooses the language "English"', () => choose('English'));
      Then('the navigation reads "Chats", "Computers", "Settings"', () => {
        expect(texts('nav a[href^="#/"] span')).toEqual(['Chats', 'Computers', 'Settings']);
      });
      And('the page is marked as "en"', () => {
        expect(document.documentElement.lang).toBe('en');
      });
      And(
        'the navigation reads "Chats", "Computers", "Settings" after the client is opened again',
        async () => {
          await open();
          expect(texts('nav a[href^="#/"] span')).toEqual(['Chats', 'Computers', 'Settings']);
        },
      );
    },
  );

  Scenario(
    'Each language option is marked with the language it is written in',
    ({ Given, When, Then, And }) => {
      // A screen reader speaks a radio's name in the language of the radio (WCAG 2.2 SC 3.1.2).
      const marks = () =>
        ['English', '简体中文'].map((name) =>
          [...document.querySelectorAll<HTMLInputElement>('input[name=lang]')]
            .find((i) => i.labels![0].textContent!.trim() === name)!
            .closest('[lang]')!
            .getAttribute('lang'),
        );
      Given('the browser supports Ed25519 in WebCrypto', supported);
      And('the person opens the client at "#/settings"', () => open('#/settings'));
      Then('the option "English" is marked as "en" and the option "简体中文" as "zh-CN"', () => {
        expect(marks()).toEqual(['en', 'zh-CN']);
      });
      When('the person chooses the language "English"', () => choose('English'));
      Then('both options are still marked so in the English interface', () => {
        expect(marks()).toEqual(['en', 'zh-CN']);
      });
    },
  );

  Scenario('The theme choice is applied and remembered', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person opens the client at "#/settings"', () => open('#/settings'));
    When('the person chooses the theme "深色"', () => choose('深色'));
    Then('the page uses the "dark" theme', () => {
      expect(document.documentElement.dataset.theme).toBe('dark');
    });
    And('the page uses the "dark" theme after the client is opened again', async () => {
      delete document.documentElement.dataset.theme;
      await open();
      expect(document.documentElement.dataset.theme).toBe('dark');
    });
  });

  const swatches = () => [...document.querySelectorAll<HTMLInputElement>('input[name=accent]')];
  const accentNote = () => swatches()[0].closest('.set-row')!.querySelector('p')!.textContent;

  Scenario('The theme colour choice is applied and remembered', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person opens the client at "#/settings"', () => open('#/settings'));
    Then(
      'the theme colours are radios named "黎明", "雨后", "深潭", "浅湾", "林荫", "远山", "朝霞", "余晖", "晨曦", "夜幕", "晨曦" is checked, and the settings say "默认：浅色用晨曦，深色用黎明"',
      () => {
        expect(swatches().map((radio) => radio.labels![0].textContent!.trim())).toEqual([
          '黎明',
          '雨后',
          '深潭',
          '浅湾',
          '林荫',
          '远山',
          '朝霞',
          '余晖',
          '晨曦',
          '夜幕',
        ]);
        expect(swatches().filter((radio) => radio.checked)).toEqual([swatches()[8]]);
        expect(document.documentElement.dataset.accent).toBe('firstlight');
        expect(accentNote()).toBe('默认：浅色用晨曦，深色用黎明');
      },
    );
    When('the person chooses the theme colour "黎明"', () => choose('黎明'));
    Then('the page uses the "daybreak" theme colour and the settings name "黎明" as chosen', () => {
      expect(document.documentElement.dataset.accent).toBe('daybreak');
      expect(swatches()[0].checked).toBe(true);
      expect(swatches()[0].closest('.set-row')!.querySelector('p')!.textContent).toBe('黎明');
    });
    And('the page uses the "daybreak" theme colour after the client is opened again', async () => {
      delete document.documentElement.dataset.accent;
      await open();
      expect(document.documentElement.dataset.accent).toBe('daybreak');
    });
  });

  Scenario(
    'With no theme colour chosen the dark theme shows daybreak, and a chosen colour holds in both themes',
    ({ Given, When, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto', supported);
      And('the person opens the client at "#/settings"', () => open('#/settings'));
      When('the person chooses the theme "深色"', () => choose('深色'));
      Then(
        'the page uses the "daybreak" theme colour, "黎明" is checked, and the settings still say "默认：浅色用晨曦，深色用黎明"',
        () => {
          expect(document.documentElement.dataset.accent).toBe('daybreak');
          expect(swatches().filter((radio) => radio.checked)).toEqual([swatches()[0]]);
          expect(accentNote()).toBe('默认：浅色用晨曦，深色用黎明');
        },
      );
      When('the person chooses the theme colour "晨曦"', () => choose('晨曦'));
      Then(
        'the page uses the "firstlight" theme colour and the settings name "晨曦" as chosen',
        () => {
          expect(document.documentElement.dataset.accent).toBe('firstlight');
          expect(swatches()[8].checked).toBe(true);
          expect(accentNote()).toBe('晨曦');
        },
      );
      When('the person chooses the theme "浅色"', () => choose('浅色'));
      Then('the page still uses the "firstlight" theme colour, and "晨曦" is checked', () => {
        expect(document.documentElement.dataset.accent).toBe('firstlight');
        expect(swatches()[8].checked).toBe(true);
        expect(localStorage.getItem('sd-accent')).toBe('firstlight');
      });
    },
  );

  ScenarioOutline(
    "The default theme colour becomes the person's choice on its checked swatch",
    ({ Given, When, Then, And }, variables) => {
      Given('the browser supports Ed25519 in WebCrypto', supported);
      And('the person opens the client at "#/settings"', () => open('#/settings'));
      When('the person picks the checked swatch "晨曦" by <way>', () => {
        const swatch = swatches()[8];
        expect(swatch.checked).toBe(true);
        // A key other than Space or Enter picks nothing.
        swatch.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true }));
        expect(localStorage.getItem('sd-accent')).toBeNull();
        const way: string = variables.way;
        if (way === 'a click') swatch.click();
        else {
          const key = way.includes('Space') ? ' ' : 'Enter';
          swatch.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
        }
        svelte.flushSync();
      });
      Then('the settings name "晨曦" as chosen and this browser remembers "firstlight"', () => {
        expect(accentNote()).toBe('晨曦');
        expect(localStorage.getItem('sd-accent')).toBe('firstlight');
      });
      When('the person chooses the theme "深色"', () => choose('深色'));
      Then('the page still uses the "firstlight" theme colour, and "晨曦" is checked', () => {
        expect(document.documentElement.dataset.accent).toBe('firstlight');
        expect(swatches()[8].checked).toBe(true);
      });
    },
  );

  Scenario(
    'A theme colour repaints the page at once when the system asks for reduced motion',
    ({ Given, When, Then, And }) => {
      let moved: Awaited<ReturnType<typeof motion.accentByArrow>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the browser has view transitions', motion.viewTransitions);
      And('the system asks for reduced motion', motion.reduce);
      And('the person opens the client at "#/settings"', () => motion.open('#/settings'));
      When(
        'the person moves the theme colour from "黎明" to "夜幕" with the left arrow key',
        async () => {
          moved = await motion.accentByArrow('黎明');
        },
      );
      Then('the accent is "#434a57" and the page has not cross-faded', async () => {
        expect(moved).toEqual({ chosen: '夜幕', crossFades: 0, animations: 0 });
        expect(await motion.colours('sky')).toEqual([rgb('#434a57')]);
      });
      When('the person chooses the theme colour "晨曦"', () => motion.choose('晨曦'));
      Then('the accent is "#985800" and the waiting signal is "#d94aa3"', async () => {
        expect(await motion.colours('sky', 'dawn')).toEqual([rgb('#985800'), rgb('#d94aa3')]);
      });
    },
  );

  Scenario('The top bar switches theme and language', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person opens the client', () => open());
    When('the person presses "切换深色 / 浅色"', () => press('切换深色 / 浅色'));
    Then('the focused theme button announces "主题: 深色"', () => {
      expect(document.activeElement?.getAttribute('aria-label')).toBe('切换深色 / 浅色');
      expect(texts('[role=status]')).toEqual(['主题: 深色']);
    });
    When('the person presses "Switch language / 切换语言"', () =>
      press('Switch language / 切换语言'),
    );
    Then('the page uses the "dark" theme', () => {
      expect(document.documentElement.dataset.theme).toBe('dark');
    });
    And('the page is marked as "en"', () => {
      expect(document.documentElement.lang).toBe('en');
    });
    And('the focused language button announces "Language: English"', () => {
      expect(document.activeElement?.textContent).toBe('中 Switch language / 切换语言');
      expect(texts('[role=status]')).toEqual(['Language: English']);
      expect(document.title).toBe('Chats · SoloDawn');
    });
  });

  Scenario(
    'The language button is named by its visible text, each part in its own language',
    ({ Given, Then, And }) => {
      let button: Awaited<ReturnType<typeof motion.languageButton>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the person opens the client', async () => {
        await motion.open();
        button = await motion.languageButton();
      });
      Then('the language button is named "EN Switch language / 切换语言"', () => {
        expect(button.snapshot).toBe('- button "EN Switch language / 切换语言"');
      });
      And('its parts are "EN" in "en", "Switch language" in "en" and "切换语言" in "zh-CN"', () => {
        expect(button.parts).toEqual([
          ['EN', 'en'],
          ['Switch language', 'en'],
          ['切换语言', 'zh-CN'],
        ]);
      });
    },
  );

  Scenario(
    'Under forced colours the chosen options and the current page are marked in system colours',
    ({ Given, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the system forces its colours', motion.forceColors);
      And('the person opens the client at "#/settings"', () => motion.open('#/settings'));
      Then(
        'the chosen theme, the chosen language and the current page have the system highlight',
        async () => {
          expect(await motion.highlighted()).toEqual([
            [true, false, false],
            [true, false],
            [false, false, true],
          ]);
        },
      );
      And('the current page keeps it under the pointer', async () => {
        expect(await motion.coveredUnderPointer()).toBe(false);
      });
    },
  );

  Scenario(
    'The mark of the current page moves to the entry that is opened',
    ({ Given, When, Then, And }) => {
      let direction: number[];
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the person opens the client', () => motion.open());
      When('the address fragment becomes "#/settings"', async () => {
        direction = await motion.arrival('#/settings');
      });
      Then('the mark of the current page is on entry 3 of the navigation', () =>
        motion.expectMark('nav .tabs', 'a', 2),
      );
      And('the page arrives from the side of the later entries', () => {
        expect(direction).toEqual([0, 1]);
      });
    },
  );

  Scenario(
    'A page opened from a later one arrives from the other side',
    ({ Given, When, Then, And }) => {
      let direction: number[];
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the person opens the client at "#/settings"', () => motion.open('#/settings'));
      When('the address fragment becomes "#/nodes"', async () => {
        direction = await motion.arrival('#/nodes');
      });
      Then('the mark of the current page is on entry 2 of the navigation', () =>
        motion.expectMark('nav .tabs', 'a', 1),
      );
      And('the page arrives from the side of the earlier entries', () => {
        expect(direction).toEqual([0, -1]);
      });
    },
  );

  Scenario('The mark of the chosen option moves with the choice', ({ Given, When, Then, And }) => {
    Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
    And('the person opens the client at "#/settings"', () => motion.open('#/settings'));
    When('the person chooses the theme "深色"', () => motion.choose('深色'));
    And('the person chooses the language "English"', () => motion.choose('English'));
    Then('the mark of the theme is on option 3', () =>
      motion.expectMark('fieldset:has([name=theme])', 'label', 2),
    );
    And('the mark of the language is on option 2', () =>
      motion.expectMark('fieldset:has([name=lang])', 'label', 1),
    );
  });

  Scenario('Keyboard focus is seen the moment it lands', ({ Given, When, Then, And }) => {
    let cues: Awaited<ReturnType<typeof motion.focusCues>>;
    Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
    And('the person opens the client at "#/settings"', () => motion.open('#/settings'));
    When('the person presses the Tab key 8 times', async () => {
      cues = await motion.focusCues(8);
    });
    Then('the button "跳到主要内容" was inside the page, outlined, when focus landed on it', () => {
      expect(cues[0]).toEqual({ part: '跳到主要内容', top: 8, ring: 'solid' });
    });
    And('each of the 7 parts after it had its whole ring when focus landed on it', () => {
      expect(cues.slice(1).map((cue) => [cue.part, cue.ring])).toEqual([
        ['SoloDawn', '1'],
        ['群聊', '1'],
        ['电脑和 AI', '1'],
        ['设置', '1'],
        ['切换深色 / 浅色', '1'],
        ['EN Switch language / 切换语言', '1'],
        ['', 'solid'],
      ]);
    });
  });

  Scenario(
    'The logo turns to the pointer and a press sinks a button',
    ({ Given, When, Then, And }) => {
      let parts: Awaited<ReturnType<typeof motion.underPointer>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the person opens the client', () => motion.open());
      When(
        'the person points at the logo and then holds a button of the top bar down',
        async () => {
          parts = await motion.underPointer();
        },
      );
      Then('the logo is turned, and the button is smaller over its press layer', () => {
        expect(parts).toEqual({
          logo: 'matrix(1.04968, -0.147523, 0.147523, 1.04968, 0, 0)',
          button: 'matrix(0.96, 0, 0, 0.96, 0, 0)',
          layer: '1',
        });
      });
    },
  );

  Scenario(
    'Nothing turns or sinks under the pointer when the system asks for reduced motion',
    ({ Given, When, Then, And }) => {
      let parts: Awaited<ReturnType<typeof motion.underPointer>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the system asks for reduced motion', motion.reduce);
      And('the person opens the client', () => motion.open());
      When(
        'the person points at the logo and then holds a button of the top bar down',
        async () => {
          parts = await motion.underPointer();
        },
      );
      Then('the logo and the button are as they were, the button over its press layer', () => {
        expect(parts).toEqual({ logo: 'none', button: 'none', layer: '1' });
      });
    },
  );

  Scenario('No part of an arriving page waits unseen', ({ Given, When, Then, And }) => {
    let parts: Awaited<ReturnType<typeof motion.waitingParts>>;
    Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
    And('the person opens the client', () => motion.open());
    When('the address fragment becomes "#/settings"', async () => {
      parts = await motion.waitingParts('#/settings');
    });
    Then(
      'one frame later the later parts of the page have not moved from where they arrive',
      () => {
        expect(parts.map((part) => part.travel)).toEqual([
          '8.63',
          '12.00',
          '12.00',
          '12.00',
          '12.00',
        ]);
      },
    );
    And('every part has faded in as far as the others', () => {
      expect(parts.map((part) => part.opacity)).toEqual(['0.42', '0.42', '0.42', '0.42', '0.42']);
    });
    And('every part is seen in full when no animation runs', () => {
      expect(parts.map((part) => part.still)).toEqual(['1', '1', '1', '1', '1']);
    });
  });

  Scenario(
    'The page cross-fades to a new theme in a browser with view transitions',
    ({ Given, When, Then, And }) => {
      let themes: (string | undefined)[];
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the browser has view transitions', motion.viewTransitions);
      And('the person opens the client', () => motion.open());
      When('the person presses "切换深色 / 浅色"', async () => {
        themes = await motion.crossFade();
      });
      Then('the page uses the "auto" theme until the cross-fade has its first picture', () => {
        expect(themes[0]).toBe('auto');
      });
      And('the page uses the "dark" theme in the cross-fade', () => {
        expect(themes[1]).toBe('dark');
      });
    },
  );

  Scenario('A press during the cross-fade reaches the page', ({ Given, When, Then, And }) => {
    let result: Awaited<ReturnType<typeof motion.pressDuringCrossFade>>;
    Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
    And('the browser has view transitions', motion.viewTransitions);
    And('the person opens the client', () => motion.open());
    When('the person presses "切换深色 / 浅色" and again while the page cross-fades', async () => {
      result = await motion.pressDuringCrossFade();
    });
    Then('the second press came while the picture of the old page was up', () => {
      expect(result.pictures).toEqual(['::view-transition-old(root)']);
    });
    And('the page uses the "light" theme', () => {
      expect(result.theme).toBe('light');
    });
  });

  Scenario(
    'A cross-fade under way ends when the system starts to ask for reduced motion',
    ({ Given, When, Then, And }) => {
      let result: Awaited<ReturnType<typeof motion.reduceDuringCrossFade>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the browser has view transitions', motion.viewTransitions);
      And('the person opens the client', () => motion.open());
      When(
        'the person presses "切换深色 / 浅色" and the system asks for reduced motion while the page cross-fades',
        async () => {
          result = await motion.reduceDuringCrossFade();
        },
      );
      Then('the picture of the old page is gone', () => {
        expect(result.before).toEqual(['::view-transition-old(root)']);
        expect(result.after).toEqual([]);
      });
      And('the page uses the "dark" theme', () => {
        expect(result.theme).toBe('dark');
      });
    },
  );

  Scenario(
    'A browser without view transitions can read the rule for reduced motion',
    ({ Given, When, Then }) => {
      let rules: string[];
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      When('the person opens the client', async () => {
        await motion.open();
        rules = await motion.reducedMotionRules();
      });
      Then('the rule that stills every part names no picture of a cross-fade', () => {
        expect(rules).toEqual([
          '*, ::before, ::after',
          '::view-transition-group(*)',
          '::view-transition-old(*)',
          '::view-transition-new(*)',
          expect.stringMatching(/^\.spin\.on\.svelte-[\w-]+ svg$/),
        ]);
      });
    },
  );

  Scenario(
    'The theme changes at once when the system asks for reduced motion',
    ({ Given, When, Then, And }) => {
      let result: Awaited<ReturnType<typeof motion.reducedThemeChange>>;
      Given('the browser supports Ed25519 in WebCrypto', motion.newPage);
      And('the browser has view transitions', motion.viewTransitions);
      And('the system asks for reduced motion', motion.reduce);
      And('the person opens the client', () => motion.open());
      When('the person presses "切换深色 / 浅色"', async () => {
        result = await motion.reducedThemeChange();
      });
      Then('the page uses the "dark" theme', () => {
        expect(result.theme).toBe('dark');
      });
      And('the page has not cross-faded', () => {
        expect(result.transitions).toBe(0);
        expect(result.animations).toBe(0);
      });
    },
  );

  Scenario(
    'The client opens when the browser blocks site storage',
    ({ Given, When, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto', supported);
      And('the browser blocks site storage', () => {
        vi.spyOn(globalThis, 'localStorage', 'get').mockImplementation(() => {
          throw new DOMException('The operation is insecure.', 'SecurityError');
        });
      });
      When('the person opens the client', () => open());
      Then('the current page is "群聊"', () => {
        expect(texts('h1')).toEqual(['群聊']);
      });
      And('the page uses the "auto" theme', () => {
        expect(document.documentElement.dataset.theme).toBe('auto');
      });
    },
  );

  Scenario('A browser without Ed25519 gets the upgrade notice', ({ Given, When, Then, And }) => {
    Given('the browser lacks Ed25519 in WebCrypto', () => {
      supported();
      browserCrypto = noEd25519;
    });
    When('the person opens the client', () => open());
    Then('the upgrade notice "这个浏览器需要升级" is shown', () => {
      expect(texts('h1')).toEqual(['这个浏览器需要升级']);
    });
    And('the application is not shown', () => {
      expect(document.querySelector('nav')).toBeNull();
    });
  });

  Scenario(
    'A browser that cannot keep its Ed25519 key gets the upgrade notice',
    ({ Given, When, Then, And }) => {
      // Firefox 129 to 135: the key is made and stored, but a structured clone of it (what
      // IndexedDB reads back) fails.
      Given('the browser makes Ed25519 keys but cannot clone them for storage', () => {
        supported();
        vi.spyOn(globalThis, 'structuredClone').mockImplementation(() => {
          throw new DOMException('CryptoKey', 'DataCloneError');
        });
      });
      When('the person opens the client', () => open());
      Then('the upgrade notice "这个浏览器需要升级" is shown', () => {
        expect(texts('h1')).toEqual(['这个浏览器需要升级']);
      });
      And('the application is not shown', () => {
        expect(document.querySelector('nav')).toBeNull();
      });
    },
  );

  Scenario(
    'A browser without light-dark() colours gets the upgrade notice',
    ({ Given, When, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto but not light-dark() in CSS', () => {
        supported();
        browserCss = { supports: () => false };
      });
      When('the person opens the client', () => open());
      Then('the upgrade notice "这个浏览器需要升级" is shown', () => {
        expect(texts('h1')).toEqual(['这个浏览器需要升级']);
      });
      And('the application is not shown', () => {
        expect(document.querySelector('nav')).toBeNull();
      });
    },
  );

  Scenario(
    'Every wire example of the node is read as a typed frame',
    ({ Given, When, Then, And }) => {
      let names: string[];
      let read: unknown[];
      Given('the wire examples in "internal/proto/testdata"', () => {
        names = examples;
        expect(names).toContain('welcome');
      });
      When('the client reads each one with the schema of its file name', () => {
        read = names.map((name) => proto.decode(schemaOf[name], goldens[name]));
      });
      Then('each one is read with every field as written', () => {
        expect(read).toStrictEqual(names.map((name) => JSON.parse(goldens[name])));
      });
      And('each one is read without a field added that the client does not know', () => {
        for (const name of names) {
          const text = goldens[name].replace('{', '{"unknown":1,');
          const value = proto.decode(schemaOf[name], text);
          expect(value, name).toStrictEqual(JSON.parse(goldens[name]));
          expect(value, name).not.toStrictEqual(JSON.parse(text));
        }
      });
    },
  );

  Scenario('Screens can sync a group with no node', ({ Given, When, Then }) => {
    const seen: string[] = [];
    let ctl: proto.Ctl;
    let welcome: proto.Welcome;
    Given('a mock connection, with no node', () => {
      ctl = mockCtl((push) => seen.push(push.t));
    });
    When('the client sends "hello"', async () => {
      const answer = await ctl.request({
        t: 'hello',
        v: 1,
        kind: 'browser',
        name: 'test',
        addrs: [],
      });
      welcome = answer as proto.Welcome;
    });
    Then('the answer lists the group "Website"', () => {
      expect(welcome.re).toBe(1);
      expect(welcome.groups.map((g) => g.name)).toEqual(['Website']);
    });
    When('the client syncs that group', async () => {
      const g = welcome.groups[0].g;
      const synced = await ctl.request({ t: 'sync', g, since: 0, state_only: false });
      seen.push(`${(synced as proto.Synced).t} ${(synced as proto.Synced).seq}`);
    });
    Then('the pushes "reset" and "rows" arrive before the answer "synced" at 815', () => {
      expect(seen).toEqual(['reset', 'rows', 'synced 815']);
    });
  });

  Scenario('Screens can page a thread and send a command with no node', ({ Given, When, Then }) => {
    let ctl: proto.Ctl;
    let page: proto.Fetched;
    let result: proto.CmdResult | proto.ErrorResponse;
    Given('a mock connection, with no node', () => {
      ctl = mockCtl(() => {});
    });
    When('the client fetches the newest page of the main line', async () => {
      const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
      page = (await ctl.request({
        t: 'fetch',
        g,
        before: 0,
        limit: 50,
        thread: null,
      })) as proto.Fetched;
    });
    Then('the page holds the message "Choose a location."', () => {
      expect(page.rows.map((row) => (row as proto.MsgRow).text)).toEqual(['Choose a location.']);
    });
    When('the client sends a command', async () => {
      const env = proto.decode(proto.Cmd, goldens.cmd).env;
      result = await ctl.request({ t: 'cmd', env });
    });
    Then('the command is accepted', () => {
      expect(result).toStrictEqual({ re: 2, ok: true });
    });
  });

  Scenario(
    'A browser that blocks site storage gets the storage notice',
    ({ Given, When, Then, And }) => {
      Given('the browser supports Ed25519 in WebCrypto but blocks site storage', () => {
        supported();
        // What Firefox does when the person blocks site data: IndexedDB refuses to open.
        browserIdb = () => {
          throw new DOMException('The operation is insecure.', 'SecurityError');
        };
      });
      When('the person opens the client', () => open());
      Then('the notice "站点存储被阻止" is shown', () => {
        expect(texts('h1')).toEqual(['站点存储被阻止']);
      });
      And('the application is not shown', () => {
        expect(document.querySelector('nav')).toBeNull();
      });
    },
  );

  Scenario('The browser keeps its device key between visits', ({ Given, When, Then, And }) => {
    let firstId = '';
    Given('the browser supports Ed25519 in WebCrypto', supported);
    And('the person has opened the client once', async () => {
      await open();
      firstId = (await thisDevice()).id;
    });
    When('the person opens the client again', () => open());
    Then('the browser is the same device as the first time', async () => {
      expect(texts('nav a[aria-current="page"]')).toEqual(['群聊']);
      expect((await thisDevice()).id).toBe(firstId);
    });
  });

  ScenarioOutline(
    'A receiver answers a signed command with one code',
    ({ Given, When, Then }, variables) => {
      const now = 1763600000000;
      let browser: Device;
      let node: Device;
      let env: { p: string; k: string; s: string };
      let receiver = '';
      let at = now;
      let valid = true;
      Given("a command that this browser signed for the owner's node", async () => {
        [browser, node] = [await newDevice(), await newDevice()];
        receiver = node.id;
        const n = 'Zk3aZk3aZk3aZk3aZk3aZg';
        env = await browser.sign(`{"t":"cmd","n":"${n}","ts":${now},"to":"${node.id}"}`);
      });
      When('<event>', () => {
        const event: string = variables.event;
        if (event.includes('is changed')) env = { ...env, p: env.p.replace('cmd', 'cme') };
        if (event.includes('revoked')) valid = false;
        if (/another device|misdirected/.test(event)) receiver = 'other';
        if (/25 hours|late/.test(event)) at = now + 25 * 3_600_000;
      });
      Then('the answer is "<answer>"', async () => {
        const opened = await openCommand(crypto, env, receiver, () => valid, at);
        expect('code' in opened ? opened.code : 'accepted').toBe(variables.answer);
      });
    },
  );

  Scenario('A revoked device is out of the log for good', ({ Given, When, Then, And }) => {
    let me: Device;
    let tablet: Device;
    let node: Device;
    let log: DeviceLog;
    let revoke: { p: string; k: string; s: string };
    const refused = (env: Promise<{ p: string; k: string; s: string }>) =>
      env
        .then((e) => log.apply(e))
        .then(
          () => 'accepted',
          (e: unknown) => (e instanceof Refused ? 'refused' : e),
        );
    Given('the device log of a person with this browser, a tablet and a node', async () => {
      [me, tablet, node] = [await newDevice(), await newDevice(), await newDevice()];
      log = await DeviceLog.replay(crypto, me.id, [
        await entry(me, me, 1, 'add', me),
        await entry(me, me, 2, 'add', tablet),
        await entry(tablet, me, 3, 'add', node),
      ]);
    });
    When('the node revokes the tablet', async () => {
      revoke = await entry(node, me, 4, 'revoke', tablet);
      expect(await log.apply(revoke)).toBe(true);
    });
    Then('the valid devices are this browser and the node', () => {
      expect(log.validDevices()).toStrictEqual([me.id, node.id].sort());
    });
    And('an entry signed by the tablet is refused', async () => {
      expect(await refused(entry(tablet, me, 5, 'add', tablet))).toBe('refused');
    });
    And('an entry that adds the tablet again is refused', async () => {
      expect(await refused(entry(me, me, 5, 'add', tablet))).toBe('refused');
    });
    And('the same revoke arriving a second time changes nothing', async () => {
      expect(await log.apply(revoke)).toBe(false);
      expect(log.entries).toHaveLength(4);
    });
  });

  Scenario(
    'Two devices that share a pairing secret recognise each other',
    ({ Given, When, Then, And }) => {
      let secret = '';
      let typed = '';
      let browser: Device;
      let node: Device;
      const pair = async (side: Device, role: string, as: string) => {
        const m = { k: side.id, kind: role === 'a' ? 'browser' : 'node', name: role, role };
        return { t: 'pair' as const, ...m, mac: await mac(crypto, as, m) };
      };
      Given('this browser created a pairing secret', async () => {
        secret = newSecret(crypto);
        [browser, node] = [await newDevice(), await newDevice()];
      });
      When('a node is given the secret as a person typed it, in lower case', () => {
        typed = parseSecret(shown(secret).toLowerCase());
      });
      Then('both sides meet in the same room', async () => {
        expect(typed).toBe(secret);
        expect(await room(crypto, typed)).toBe(await room(crypto, secret));
      });
      And("each side accepts the other's pair message", async () => {
        expect(await verifyPair(crypto, typed, await pair(browser, 'a', secret), 'a')).toBe(true);
        expect(await verifyPair(crypto, secret, await pair(node, 'b', typed), 'b')).toBe(true);
      });
      And('neither side accepts its own pair message sent back', async () => {
        expect(await verifyPair(crypto, secret, await pair(browser, 'a', secret), 'b')).toBe(false);
        expect(await verifyPair(crypto, typed, await pair(node, 'b', typed), 'a')).toBe(false);
      });
    },
  );
});
