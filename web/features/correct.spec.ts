import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import type { Locator, Page } from 'playwright';
import { flushSync } from 'svelte';
import { expect, vi } from 'vitest';
import { homes, newId } from '../src/lib/groups.svelte';
import type { LiveStep } from '../src/lib/live_shapes';
import { devChromium } from './chromium';
import { ActHome, browser, example, owner, user, type TestHome } from './home';
import { all, closePage, fill, go, one, openPage, read, text, texts } from './page';
import { ids } from './sim/ids';

const feature = await loadFeature('../features/web_correct.feature');
const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const ke = '1PC8WineBrUQ-apCjx7tug';
const ma = 'Y2xhdWRlLW1lbWJlci0wMQ';
const bob = 'bWluYS1tZW1iZXItMDAwMQ';
const [t1, t2, c1, c2, card] = Array.from({ length: 5 }, newId);
const chat = `#/groups/${g}`;
const path = 'docs/rules.md';
const rules = (split: string) => `# Rules\n\nEverybody pays ${split}.\n\nDrinks are shared.\n`;
/** Longer than any line, so that it shows where something is cut. */
const passage = `From here ${'on and on '.repeat(40)}to the end`;
const remark = Array.from({ length: 40 }, (_, i) => `Line ${i + 1}.`).join('\n');

const quiet = `Promise.all([import('/features/sim/world.ts'), import('/features/sim/live.ts')])
  .then(([{ World }, { Work }]) => {
    World.prototype.liveOpened = function () { window.world = this; };
    Work.prototype.heard = () => true;
  })`;
const dev = devChromium('?demo&reset#/groups', '.list', quiet);

describeFeature(feature, ({ Background, Scenario, ScenarioOutline, AfterEachScenario }) => {
  let home: ActHome;
  /** The number of the last step told. */
  let at: number;
  let page: Page | undefined;

  /** A slow runner takes its time, up to what a step may take. */
  const soon = <T>(check: () => T | Promise<T>) => vi.waitFor(check, 4000);
  const settled = (check: () => void) =>
    soon(() => {
      flushSync();
      check();
    });
  const step = (ai: string, k: string, changes: Partial<LiveStep>): LiveStep => {
    at += 1;
    return { n: at, ai, task: ai === ke ? t1 : t2, k, ...changes };
  };
  const tell = (...told: LiveStep[]) => {
    home.work(g, told);
    flushSync();
    return told.at(-1)!.n;
  };
  const write = (name: string, changes: object) => home.write(g, example(name, { g, ...changes }));
  const button = (scope: string, name: string) =>
    all<HTMLButtonElement>(`${scope} :is(button, a)`).find((each) => read(each) === name)!;
  const press = (scope: string, name: string) => {
    button(scope, name).click();
    flushSync();
  };

  const opened = async (ai: string) => {
    openPage(`${chat}/live/${ai}`);
    await settled(() => expect(all('.work [data-n]')).not.toEqual([]));
    if (ai === ke) await settled(() => expect(all('.docs [data-n]')).not.toEqual([]));
  };
  /** Selects words of the page and lets the selection settle. */
  const select = async (scope: string, words: string) => {
    const walk = document.createTreeWalker(one(scope), NodeFilter.SHOW_TEXT);
    while (!(walk.nextNode() as Text).data.includes(words));
    const node = walk.currentNode as Text;
    const from = node.data.indexOf(words);
    getSelection()!.setBaseAndExtent(node, from, node, from + words.length);
    document.dispatchEvent(new Event('selectionchange'));
    await settled(() => expect(all('.wrong')).toHaveLength(1));
  };
  const box = () => one('.box[role=dialog]');
  const boxes = () => all('.box[role=dialog]');
  const field = () => one<HTMLTextAreaElement>('.box textarea');
  const key = (init: KeyboardEventInit) => {
    field().dispatchEvent(
      new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }),
    );
    flushSync();
  };
  const beside = () => {
    for (const type of ['pointerdown', 'pointerup'])
      document.body.dispatchEvent(new PointerEvent(type, { bubbles: true }));
    flushSync();
  };
  const about = async (scope: string, words: string, said: string) => {
    await select(scope, words);
    press('.live', 'This is wrong');
    await settled(() => expect(document.activeElement).toBe(field()));
    if (said) fill(field(), said);
    flushSync();
  };
  /** The corrections that came to the home, as sent. */
  const came = () =>
    home.asked
      .filter(({ t }) => t === 'cmd')
      .map(({ env }) => JSON.parse((env as { p: string }).p))
      .filter(({ t }) => t === 'post');
  const entries = () => all('.line article.msg');

  /** Somebody's correction, as the home writes it. */
  const told = (id: string, by: string, ai: string, about: object, words: string) =>
    write('row-msg-text-at', {
      id,
      by,
      ts: at + 1,
      thread: null,
      main: true,
      text: words,
      mentions: [ai],
      re: ai === ke ? t1 : t2,
      body: { at: about },
      fix: undefined,
    });
  const asked = (id: string, ai: string, to: string, state: object = { status: 'pending' }) =>
    write('row-msg-confirm-pending', {
      id: card,
      by: 'system',
      thread: null,
      main: true,
      re: id,
      ts: at + 2,
      body: { what: 'direct', ai, to: [to] },
      state,
    });
  const fixed = (id: string, fix: object) => {
    home.write(g, { ...home.groups.get(g)!.rows.get(`msg ${id}`)!, fix } as never);
    flushSync();
  };

  AfterEachScenario(async () => {
    await page?.context().close();
    page = undefined;
    getSelection()!.removeAllRanges();
    await closePage();
  });

  Background(({ Given, And }) => {
    Given('a group "Dinner" of Alex and Bob, in a browser of Alex, in English', () => {
      at = Date.now() - 60_000;
      vi.stubGlobal(
        'ResizeObserver',
        class {
          observe() {}
          disconnect() {}
        },
      );
      vi.stubGlobal(
        'visualViewport',
        Object.assign(new EventTarget(), { offsetTop: 0, height: 800 }),
      );
      HTMLElement.prototype.showPopover = vi.fn();
      HTMLElement.prototype.hidePopover = vi.fn();
      home = new ActHome();
      home.add(g, 'Dinner');
      write('row-member-human', { id: bob, name: 'Bob', user: 'bob' });
    });
    And(
      '"Ke", an AI of Alex, works on T-1 "Write the rules", and "Ma", an AI of Bob, on T-2 "Build the page"',
      () => {
        const works = { state: 'working', since: 1 };
        write('row-task', {
          id: t1,
          num: 1,
          title: 'Write the rules',
          assignee: ke,
          state: 'active',
        });
        write('row-task', {
          id: t2,
          num: 2,
          title: 'Build the page',
          assignee: ma,
          state: 'active',
        });
        write('row-member-ai', { ...works, id: ke, name: 'Ke', cli: 'claude', user, task: t1 });
        write('row-member-ai', {
          ...works,
          id: ma,
          name: 'Ma',
          cli: 'codex',
          user: 'bob',
          task: t2,
        });
      },
    );
    And(
      'Ke has said "I split by heads." and written "rules.md", and Ma has said "Nearly done."',
      async () => {
        tell(
          step(ma, 'say', { text: 'Nearly done.' }),
          step(ke, 'say', { text: 'I split by heads.' }),
        );
        tell(step(ke, 'doc', { text: path, more: rules('by heads') }));
        const alex = browser(home);
        homes.push(alex.store);
        await alex.connect();
        await soon(() => expect(alex.store.groups[0]?.task(t2)).toBeDefined());
      },
    );
  });

  Scenario('A person says what is wrong with words of a document', ({ Given, When, Then, And }) => {
    Given('Alex has opened the live work of Ke', () => opened(ke));
    When('Alex selects "by heads" in the document', () => select('.docs [data-n]', 'by heads'));
    Then('"This is wrong" is offered', () => expect(text('.wrong')).toBe('This is wrong'));
    When('Alex presses it', () => press('.live', 'This is wrong'));
    Then('a box quotes the words, has the focus, and sends nothing while it is empty', async () => {
      await settled(() => expect(document.activeElement).toBe(field()));
      expect(text('.box .words')).toBe('“by heads”');
      expect(all('.box .word')).toEqual([]);
      expect(button('.box', 'Send to Ke').disabled).toBe(true);
      fill(field(), '   ');
      key({ key: 'Enter' });
      expect(button('.box', 'Send to Ke').disabled).toBe(true);
      expect(came()).toEqual([]);
    });
    When('Alex writes "By dishes." and presses Enter', () => {
      fill(field(), 'By dishes. ');
      key({ key: 'Enter' });
    });
    Then(
      'the message is in the thread of T-1 and names the task, the version, the document and the words',
      async () => {
        await settled(() => expect(came()).toHaveLength(1));
        expect(came()[0]).toMatchObject({
          thread: t1,
          re: t1,
          mentions: [ke],
          text: 'By dishes.',
          body: { at: { n: at, doc: path, quote: 'by heads' } },
        });
      },
    );
    And('the box is gone, and the keys scroll the document again', async () => {
      await settled(() => expect(boxes()).toEqual([]));
      expect(document.activeElement).toBe(one('.docs .scroll'));
    });
    And(
      'the work shows "You corrected Ke" with the document, the words and "Sent to Ke"',
      async () => {
        await settled(() => expect(all('.told')).toHaveLength(1));
        expect(text('.told .head')).toBe('You corrected Ke Sent to Ke');
        expect(text('.told .place')).toBe('rules.md “by heads”');
        expect(text('.told .text')).toBe('By dishes.');
        expect(texts('.docs .chip')).toEqual(['A Alex Sent to Ke']);
      },
    );
  });

  const writes = async () => {
    await opened(ke);
    await about('.docs [data-n]', 'by heads', 'By dishes.');
  };

  Scenario('Accepting a candidate of an input method in Safari', ({ Given, When, Then }) => {
    Given('Alex writes about "by heads" in the document of Ke', writes);
    When('Alex presses the Enter that accepts a candidate, as Safari reports it', () =>
      key({ key: 'Enter', isComposing: false, keyCode: 229 }),
    );
    Then('nothing is sent', () => {
      // A send disables the button at once; the home hears of it only later.
      expect(button('.box', 'Send to Ke').disabled).toBe(false);
      expect(came()).toEqual([]);
    });
    When('Alex presses Enter again', () => key({ key: 'Enter' }));
    Then('the correction is sent', () => settled(() => expect(came()).toHaveLength(1)));
  });

  Scenario('Leaving the box', ({ Given, When, Then }) => {
    const gone = () => {
      expect(boxes()).toEqual([]);
      expect(came()).toEqual([]);
    };
    Given('Alex writes about "by heads" in the document of Ke', writes);
    When('Alex presses Enter while an input method composes', () =>
      key({ key: 'Enter', isComposing: true }),
    );
    Then('nothing is sent', () => expect(came()).toEqual([]));
    When('Alex presses beside the box', beside);
    Then('what Alex wrote is still there', () => expect(field().value).toBe('By dishes.'));
    When('Alex presses Escape', () => key({ key: 'Escape' }));
    Then('the box is gone, and nothing was sent', gone);
    When('Alex opens it again and presses beside it before writing', async () => {
      await about('.docs [data-n]', 'by heads', '');
      expect(field().value).toBe('');
      beside();
    });
    Then('the box is gone as well', gone);
  });

  Scenario('A home that does not take it', ({ Given, When, Then }) => {
    Given('Alex writes about "by heads" in the document of Ke', writes);
    When('Alex sends it to a home that refuses', () => {
      home.refuse = 'forbidden';
      press('.box', 'Send to Ke');
    });
    Then('the box says so and keeps what Alex wrote', async () => {
      await settled(() => expect(all('.box .fail')).toHaveLength(1));
      expect(field().value).toBe('By dishes.');
      expect(button('.box', 'Send to Ke').disabled).toBe(false);
    });
  });

  Scenario('The text changes while a person writes about it', ({ Given, When, Then, And }) => {
    let seen: number;
    Given('Alex writes about "by heads" in the document of Ke', async () => {
      await writes();
      seen = at;
    });
    When('Ke writes "rules.md" again and says more', async () => {
      tell(step(ke, 'doc', { text: path, more: rules('alone') }), step(ke, 'say', { text: 'So.' }));
      await settled(() => expect(all('.work [data-n]')).toHaveLength(2));
      await soon(() =>
        expect(home.asked.filter(({ t, n }) => t === 'live.read' && n === at - 1)).toHaveLength(1),
      );
      await new Promise((later) => setTimeout(later, 20));
      flushSync();
    });
    Then('the document waits, and what Alex wrote is still there', () => {
      expect(text('.docs [data-n]')).toContain('Everybody pays by heads.');
      expect(field().value).toBe('By dishes.');
      expect(text('.box .words')).toBe('“by heads”');
    });
    When('Alex sends it', () => press('.box', 'Send to Ke'));
    Then('the message names the version that Alex saw', async () => {
      await settled(() => expect(came()).toHaveLength(1));
      expect(came()[0].body.at.n).toBe(seen);
    });
    And('the document is the new one', () =>
      settled(() => expect(text('.docs .chg:last-of-type')).toBe('alone')),
    );
  });

  ScenarioOutline(
    'How far the AI is with a correction',
    ({ Given, When, Then, And }, { fix, edits, words, way }) => {
      Given('Alex has corrected Ke', async () => {
        await opened(ke);
        told(c1, owner, ke, { n: at, doc: path, quote: 'by heads' }, 'By dishes.');
        await settled(() => expect(text('.told .says')).toBe('Sent to Ke'));
        expect(text('.live > [role=status]')).toBe('Sent to Ke');
      });
      When('the home says "<fix>" with <edits> files changed', () => {
        const done = fix === 'got' ? {} : { edits: Number(edits) };
        const n = tell(step(ke, fix === 'got' ? 'msg' : 'end', { text: 'completed' }));
        fixed(c1, { s: fix, n, ...done });
      });
      Then('the chat and the live work say "<words>", and a screen reader hears it', async () => {
        await settled(() => expect(text('.told .says')).toBe(words));
        expect(text('.line .says')).toBe(words);
        expect(text('.live > [role=status]')).toBe(words);
      });
      And('the way to the change is there: "<way>"', () => {
        const ways = [button('.told', 'See the change'), button('.line', 'See the change')];
        expect(ways.filter(Boolean)).toHaveLength(way === 'yes' ? 2 : 0);
      });
    },
  );

  Scenario('To what the AI changed', ({ Given, When, Then }) => {
    const gone: Element[] = [];
    Given('Alex has corrected Ke, who wrote "rules.md" again and is done', async () => {
      told(c1, owner, ke, { n: at, doc: path, quote: 'by heads' }, 'By dishes.');
      at += 5;
      tell(step(ke, 'msg', { msg: c1 }), step(ke, 'doc', { text: path, more: rules('by dishes') }));
      const n = tell(step(ke, 'end', { text: 'completed', edits: 1, msgs: [c1] }));
      fixed(c1, { s: 'done', n, edits: 1 });
      Element.prototype.scrollIntoView = function (this: Element) {
        gone.push(this);
      };
      openPage(chat);
      await settled(() => expect(button('.line', 'See the change')).toBeDefined());
    });
    When('Alex presses "See the change" in the chat', () => {
      const way = button('.line', 'See the change');
      way.click();
      go(new URL(way.getAttribute('href')!, location.href).hash);
    });
    const shown = () =>
      settled(() => {
        expect(one('.live').dataset.pane).toBe('docs');
        expect(all('.docs .chg')).not.toEqual([]);
        expect(gone).toContain(one('.docs .chg'));
      });
    Then('the live work of Ke opens at the document, where the new words are marked', shown);
    When('Alex opens the new words', () => {
      one('.docs .chg').click();
      flushSync();
    });
    Then('it says what stood there, and "You said: By dishes."', () => {
      expect(text('.docs .box p')).toContain('by heads');
      expect(text('.docs .why')).toBe('A You said: By dishes.');
    });
    When('Alex presses the quote in the work', () => {
      gone.length = 0;
      one('.told .place').click();
      flushSync();
    });
    Then('the document is shown again', shown);
  });

  Scenario('An AI of somebody else', ({ Given, When, Then }) => {
    Given('Alex has opened the live work of Ma', () => opened(ma));
    When('Alex writes "Is it?" about "Nearly done."', () =>
      about('.work [data-n]', 'Nearly done.', 'Is it?'),
    );
    Then('the box says that Ma follows this once Bob agrees', () =>
      expect(text('.box .word')).toBe('B Ma belongs to Bob. It follows this once Bob agrees.'),
    );
    let id: string;
    When('Alex sends it, and the home asks Bob', async () => {
      press('.box', 'Send to Ma');
      await settled(() => expect(came()).toHaveLength(1));
      const [post] = came();
      expect(post.body.at).toEqual({
        n: Number(one('.work [data-n]').dataset.n),
        quote: 'Nearly done.',
      });
      id = post.n;
      asked(id, ma, 'bob');
    });
    Then(
      'the chat shows one entry, "Waiting for Bob to agree", and does not offer to go first',
      async () => {
        await settled(() => expect(text('.line .says')).toBe('Waiting for Bob to agree'));
        expect(entries()).toHaveLength(1);
        expect(all('.line :is(.card, .wait)')).toEqual([]);
        expect(text('.told .says')).toBe('Waiting for Bob to agree');
        expect(all('.ask')).toEqual([]);
      },
    );
    When('Bob refuses', () => {
      const act = { p: '', k: '', s: '' };
      asked(id, ma, 'bob', { status: 'denied', by: bob, at: Date.now(), act });
    });
    Then('it says "Bob did not agree"', () =>
      settled(() => expect(text('.line .says')).toBe('Bob did not agree')),
    );
  });

  const bobAsks = () => {
    told(c2, bob, ke, { n: at, doc: 'docs/plans/rules.md', quote: passage }, remark);
    asked(c2, ke, user);
  };
  const whole = (scope: string) => {
    expect(text(`${scope} .quote`)).toBe(`rules.md “${passage}”`);
    expect(one(`${scope} .quote strong`).title).toBe('docs/plans/rules.md');
  };
  const answered = () =>
    home.asked
      .filter(({ t }) => t === 'cmd')
      .map(({ env }) => JSON.parse((env as { p: string }).p))
      .filter(({ t }) => t === 'act')
      .map(({ msg, action }) => [msg, action]);

  Scenario('Somebody wants to correct an AI of the reader', ({ Given, When, Then, And }) => {
    Given(
      'Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex',
      bobAsks,
    );
    When('Alex opens the live work of Ma', () => opened(ma));
    Then(
      'a card over the work says "Bob wants to correct your Ke" with the document, the whole passage and all that Bob wrote',
      () => {
        expect(text('.ask h3')).toBe('Bob wants to correct your Ke');
        whole('.ask');
        expect(one('.ask p').textContent).toBe(remark);
      },
    );
    And(
      'the tab of Ke says "Waiting for you to agree", and the strip over the chat does not ask as well',
      () => {
        expect(text(`[id="live-${ke}"] .st`)).toBe('Waiting for you to agree');
        expect(all('.top .needbar')).toEqual([]);
      },
    );
    When('Alex presses "Let Ke do it"', () => press('.ask', 'Let Ke do it'));
    Then('the card is confirmed and gone, and the focus is on the live work', async () => {
      expect(document.activeElement).toBe(one('.live'));
      await soon(() => expect(answered()).toEqual([[card, 'confirm']]));
      await settled(() => expect(text(`[id="live-${ke}"] .st`)).not.toContain('Waiting'));
    });
  });

  Scenario('The same question outside of the live work', ({ Given, When, Then, And }) => {
    Given(
      'Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex',
      bobAsks,
    );
    When('Alex opens the chat', async () => {
      Element.prototype.scrollIntoView = vi.fn();
      openPage(chat);
      await settled(() => expect(entries()).toHaveLength(1));
    });
    Then(
      'the strip says "Bob wants to correct Ke." with the document and the whole passage',
      () => {
        expect(text('.top .whole')).toContain('Bob wants to correct Ke.');
        whole('.top');
      },
    );
    And(
      'the chat has one entry for it, with the document, the whole passage and all that Bob wrote',
      () => {
        whole('.line article');
        expect(one('.line .text').textContent).toContain(`@Ke ${remark}`);
        expect(all('.line .card')).toEqual([]);
        expect(one(`[id="m-${c2}"]`).closest('article')!.id).toBe(`m-${card}`);
      },
    );
    When('Alex follows the strip', () => one('.top .whole').click());
    Then('the focus is on "Let Ke do it"', () =>
      settled(() => expect(document.activeElement).toBe(button('.line', 'Let Ke do it'))),
    );
    When('Alex presses "No"', () => press('.line', 'No'));
    Then('the entry says "You said no, Ke was not given it"', async () => {
      await settled(() => expect(text('.line .says')).toBe('You said no, Ke was not given it'));
      expect(answered()).toEqual([[card, 'deny']]);
      expect(all('.top .needbar')).toEqual([]);
    });
  });

  Scenario('What is waited for in all groups', ({ Given, When, Then }) => {
    Given(
      'Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex',
      bobAsks,
    );
    When('Alex opens the group list', () => openPage('#/groups'));
    Then('what waits there has the document and the whole passage', async () => {
      await settled(() => expect(all('.todo')).toHaveLength(1));
      expect(text('.todo b.cut')).toBe('Confirm · Bob wants to correct Ke.');
      whole('.todo');
    });
  });

  type World = {
    change(g: string, r: string, id: string, fields: object): void;
    home(g: string): TestHome;
    rows(g: string): Record<string, unknown>[];
    write(g: string, row: object): void;
  };
  const sheet = [
    '# Rules',
    'Everybody pays by heads, and that is the end of it.',
    'Drinks are shared.',
    '| Who | Dish | Pays |\n| --- | --- | ---: |\n| Bob | Noodles | 160 |\n| Ann | Curry | 160 |',
    ...Array.from({ length: 30 }, (_, i) => `More to read, part ${i}.`),
  ].join('\n\n');
  const dinner = async (width: number, touch: boolean) => {
    const context = await dev.browser.newContext({
      viewport: { width, height: 800 },
      locale: 'en',
      hasTouch: touch,
      isMobile: touch,
      reducedMotion: 'reduce',
    });
    page = await context.newPage();
    await page.goto(dev.url);
    await page.locator('.list').first().waitFor();
    await page.evaluate(quiet);
    await page.evaluate((to) => (location.hash = to), `#/groups/${ids.meal}/live/${ids.ke}`);
    await page.waitForFunction('window.world');
    await page.evaluate(
      ([group, ai, task, more]) => {
        const { world } = window as unknown as { world: World };
        world.change(group, 'member', ai, { name: 'Ke' });
        const n = Date.now();
        const steps = [
          { k: 'say', text: 'Written.' },
          { k: 'doc', text: 'rules.md', more },
        ];
        world.home(group).work(
          group,
          steps.map((each, i) => ({ ...each, n: n + i, ai, task })),
        );
      },
      [ids.meal, ids.ke, ids.mealTasks[0], sheet] as const,
    );
    await page.addStyleTag({ content: '[data-demo] { display: none }' });
    if (touch) await page.locator('.switch label', { hasText: 'Documents' }).tap();
    await page.locator('.docs table').waitFor();
  };
  const wrong = () => page!.locator('.wrong');
  const spot = async (what: Locator) => (await what.boundingBox())!;
  /** The boxes of some words on the screen, a line each. */
  const wordsAt = (...words: string[]) =>
    page!.evaluate((words) => {
      const walk = document.createTreeWalker(
        document.querySelector('.docs [data-n]')!,
        NodeFilter.SHOW_TEXT,
      );
      const out: { left: number; right: number; top: number; bottom: number }[] = [];
      while (walk.nextNode()) {
        const { data } = walk.currentNode as Text;
        for (const each of words) {
          if (!data.includes(each)) continue;
          const range = document.createRange();
          range.setStart(walk.currentNode, data.indexOf(each));
          range.setEnd(walk.currentNode, data.indexOf(each) + each.length);
          const { left, right, top, bottom } = range.getBoundingClientRect();
          out.push({ left, right, top, bottom });
        }
      }
      return out;
    }, words);
  type Box = Awaited<ReturnType<typeof spot>>;
  const covers = (it: Box, words: Awaited<ReturnType<typeof wordsAt>>) =>
    words.filter(
      ({ left, right, top, bottom }) =>
        it.x < right && it.x + it.width > left && it.y < bottom - 4 && it.y + it.height > top + 4,
    );
  const atRightEdge = async (paragraph: Locator) => {
    await wrong().waitFor();
    const [it, near, view] = [
      await spot(wrong()),
      await spot(paragraph),
      await spot(page!.locator('.docs .scroll')),
    ];
    expect(it.x + it.width).toBeGreaterThan(near.x + near.width - 12);
    expect(it.x + it.width).toBeLessThanOrEqual(view.x + view.width);
    expect(Math.abs(it.y + it.height - near.y)).toBeLessThan(16);
  };

  Scenario('With a mouse', ({ Given, When, Then }) => {
    const paragraph = () => page!.locator('.docs p', { hasText: 'Everybody' });
    const row = () => page!.locator('.docs tr', { hasText: 'Ann' });
    Given(
      'the simulated world of a development server in Chromium, with the live work of an AI of the reader',
      () => dinner(1360, false),
    );
    When('the person points at a paragraph', () => paragraph().hover());
    Then('"This is wrong" stands at its right edge, inside the page', () =>
      atRightEdge(paragraph()),
    );
    When('the person points at a row of the table', () => row().hover());
    Then('it covers no words of the row', async () => {
      await soon(async () => {
        const [it, near] = [await spot(wrong()), await spot(row())];
        expect(it.y).toBeGreaterThan(near.y - 4);
        expect(it.y + it.height).toBeLessThan(near.y + near.height + 4);
        expect(covers(it, await wordsAt('Ann', 'Curry', '160'))).toEqual([]);
      });
    });
    When('the person drags over words that go on in the next paragraph', async () => {
      const [from, to] = await wordsAt('the end of it.', 'Drinks');
      await page!.mouse.move(from.left + 1, from.top + 8);
      await page!.mouse.down();
      await page!.mouse.move(to.right, to.top + 8, { steps: 4 });
      await page!.mouse.up();
    });
    Then('it stands under the last of them', async () => {
      const [last] = await wordsAt('Drinks');
      await soon(async () => {
        const it = await spot(wrong());
        expect(it.y - last.bottom).toBeGreaterThan(0);
        expect(it.y - last.bottom).toBeLessThan(12);
      });
    });
    When('the person presses it', () => wrong().click());
    const besideWords = async () => {
      const words = await wordsAt('the end of it.', 'Drinks');
      const it = await spot(page!.locator('.box textarea').locator('..'));
      expect(covers(it, words)).toEqual([]);
      expect(it.y - words[1].bottom).toBeLessThan(16);
    };
    Then(
      'the box stands beside the words and covers none of them, and these are marked',
      async () => {
        await page!.locator('.box textarea').waitFor();
        expect(await page!.locator('.box .words').innerText()).toBe('“the end of it. Drinks”');
        await besideWords();
        const words = await wordsAt('the end of it.', 'Drinks');
        const marks = await page!
          .locator('.docs i.open')
          .evaluateAll((each) =>
            each
              .map((mark) => mark.getBoundingClientRect())
              .map(({ left, right }) => [left, right]),
          );
        expect(marks.map((mark) => mark.map(Math.round))).toEqual(
          words.map(({ left, right }) => [left, right].map(Math.round)),
        );
      },
    );
    When('the page scrolls', () =>
      page!.locator('.docs .scroll').evaluate((s) => s.scrollBy(0, 60)),
    );
    Then('the box stays beside the words', () => soon(besideWords));
    When('the person sends "By dishes."', async () => {
      await page!.locator('.box textarea').fill('By dishes.');
      await page!.keyboard.press('Enter');
    });
    Then('a note beside the paragraph says "Sent to Ke" and covers no words', async () => {
      const note = page!.locator('.docs .chip', { hasText: 'Sent to Ke' });
      await note.waitFor();
      const words = await wordsAt(
        'Everybody pays by heads, and that is the end of it.',
        'Drinks are shared.',
      );
      expect(covers(await spot(note), words)).toEqual([]);
    });
  });

  Scenario('On a phone', ({ Given, When, Then }) => {
    const paragraph = () => page!.locator('.docs p', { hasText: 'Everybody' });
    Given('the simulated world on a phone, with the live work of an AI of the reader', () =>
      dinner(390, true),
    );
    When('the person taps a paragraph', () => paragraph().tap());
    Then('"This is wrong" stands at its right edge, inside the page', () =>
      atRightEdge(paragraph()),
    );
    const away = async (words: string) => {
      await page!.evaluate((words) => {
        const walk = document.createTreeWalker(
          document.querySelector('.docs [data-n]')!,
          NodeFilter.SHOW_TEXT,
        );
        while (!(walk.nextNode() && (walk.currentNode as Text).data.includes(words)));
        const node = walk.currentNode as Text;
        node.parentElement!.scrollIntoView({ block: 'nearest' });
        const from = node.data.indexOf(words);
        getSelection()!.setBaseAndExtent(node, from, node, from + words.length);
      }, words);
      await soon(async () => {
        const [it, [near], view] = [
          await spot(wrong()),
          await wordsAt(words),
          await spot(page!.locator('.docs .scroll')),
        ];
        expect(it.y).toBeGreaterThanOrEqual(view.y);
        expect(it.y + it.height).toBeLessThanOrEqual(view.y + view.height);
        const gap = Math.max(it.y - near.bottom, near.top - it.y - it.height);
        expect(gap).toBeGreaterThan(70);
      });
    };
    When('the person selects words', () => away('by heads'));
    Then('it stands well away from them, where the menu of the system does not come', () =>
      away('part 27.'),
    );
    When('somebody else asks to correct that AI, and the person goes to the chat', async () => {
      await page!.evaluate(
        ([group, ai, by, quote, text]) => {
          const { world } = window as unknown as { world: World };
          const rows = world.rows(group);
          const said = rows.find((row) => row.r === 'msg' && row.kind === 'text')!;
          const to = [rows.find((row) => row.r === 'member' && row.id === ai)!.user];
          const about = { ...said, main: true, thread: null, ts: Date.now() };
          const at = { n: 1, doc: 'docs/rules.md', quote };
          world.write(group, { ...about, id: 'told', by, text, mentions: [ai], body: { at } });
          const card = { id: 'asks', by: 'system', kind: 'confirm', re: 'told', text: '' };
          const body = { what: 'direct', ai, to };
          world.write(group, { ...about, ...card, body, state: { status: 'pending' } });
        },
        [ids.meal, ids.ke, ids.ajie, passage.slice(0, 200), remark] as const,
      );
      await page!.evaluate((to) => (location.hash = to), `#/groups/${ids.meal}`);
    });
    Then('the strip over the chat shows all of the words on the screen', async () => {
      const strip = page!.locator('.top .needbar');
      const words = await spot(strip.locator('.quote'));
      expect(words.x).toBeGreaterThan(0);
      expect(words.x + words.width).toBeLessThan(390);
      const cut = await strip.evaluate((e) => [
        e.scrollWidth - e.clientWidth,
        e.scrollHeight - e.clientHeight,
      ]);
      expect(cut).toEqual([0, 0]);
    });
  });
});
