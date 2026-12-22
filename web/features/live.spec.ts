import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import type { Page } from 'playwright';
import { flushSync } from 'svelte';
import { prefersReducedMotion } from 'svelte/motion';
import { expect, vi } from 'vitest';
// The chat loads this page when it is opened: loaded here, no step waits for it to compile.
import '../src/components/live/Live.svelte';
import { homes, newId } from '../src/lib/groups.svelte';
import type { LiveStep } from '../src/lib/live_shapes';
import { devChromium } from './chromium';
import { browser, example, TestHome, user } from './home';
import { all, closePage, go, one, openPage, read, scrollToTop, text, texts } from './page';
import { ids } from './sim/ids';

const feature = await loadFeature('../features/web_live.feature');
const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const ke = '1PC8WineBrUQ-apCjx7tug';
const ma = 'Y2xhdWRlLW1lbWJlci0wMQ';
const bob = 'bWluYS1tZW1iZXItMDAwMQ';
const [t1, t2, t3] = [newId(), newId(), newId()];
const live = `#/groups/${g}/live`;

const rules = (pays: string, sum: number, more = '') => `# Rules

${pays}

${more}

| Who | Pays |
| --- | ---: |
| Bob | ${sum} |

- [x] **Rules** written
- [ ] Example
`;

// The dinner of the simulated world, without its story: what is told there, these steps tell. The
// class is taken from the module that the page itself has loaded.
const quiet = `import('/features/sim/world.ts').then(({ World }) => {
  World.prototype.liveOpened = function () { window.world = this; };
})`;
const dev = devChromium('?demo&reset#/groups', '.list', quiet);

describeFeature(feature, ({ Background, Scenario, ScenarioOutline, AfterEachScenario }) => {
  let home: TestHome;
  let alex: ReturnType<typeof browser>;
  /** The number of the last step told. */
  let at: number;
  let page: Page | undefined;

  const settled = (check: () => void) =>
    vi.waitFor(() => {
      flushSync();
      check();
    });
  const step = (k: string, changes: Partial<LiveStep>): LiveStep => {
    at += 1;
    return { n: at, ai: ke, task: t1, k, ...changes };
  };
  const say = (words: string, changes: Partial<LiveStep> = {}) =>
    step('say', { text: words, ...changes });
  const act = (what: string, on: string, changes: Partial<LiveStep> = {}) =>
    step('act', { act: what, text: on, ...changes });
  const doc = (path: string, more?: string) => step('doc', { text: path, more });
  const tell = (...told: LiveStep[]) => {
    home.work(g, told);
    flushSync();
  };
  const ai = (id: string, changes: object) =>
    home.write(g, example('row-member-ai', { id, g, state: 'working', since: 1, ...changes }));
  const isKe = (changes: object = {}) =>
    ai(ke, { name: 'Ke', cli: 'claude', user, task: t1, ...changes });
  const task = (id: string, num: number, title: string, state = 'active', assignee = ke) =>
    home.write(g, example('row-task', { id, g, num, title, assignee, state }));

  /** Opens the live work and waits until it is read: until then the page only says that it reads. */
  const open = async (hash = `${live}/${ke}`) => {
    openPage(hash);
    await settled(() => expect(all('.live .panes > :not(.reading)')).not.toEqual([]));
  };
  const lines = () => [...texts('.work .marks > div > *'), ...texts('.work .inner > .quiet')];
  const words = () => read(one('.work .inner'));
  /** What the tabs say, without the letter that stands in for a person's picture. */
  const tabs = (part: string) =>
    texts(`[role=tab] ${part}`).map((each) => each.replace(/ [AB] /, ' '));
  const hidden = () => all('.work .unwritten').length;
  const button = (scope: string, name: string) =>
    all<HTMLButtonElement>(`${scope} :is(button, a, label)`).find((each) =>
      read(each).startsWith(name),
    )!;
  const press = (scope: string, name: string) => {
    button(scope, name).click();
    flushSync();
  };
  const marks = () => texts('.paper .chg');

  /** Gives the scroller of the work a size, which the test DOM does not, and scrolls it. */
  const scroll = (top: number) => {
    const scroller = one('.work .scroll');
    Object.defineProperty(scroller, 'scrollHeight', { value: 1000, configurable: true });
    Object.defineProperty(scroller, 'clientHeight', { value: 300, configurable: true });
    scroller.scrollTop = top;
    scroller.dispatchEvent(new Event('scroll'));
    flushSync();
  };

  AfterEachScenario(async () => {
    await page?.context().close();
    page = undefined;
    await closePage();
  });

  Background(({ Given, And }) => {
    Given('a group "Dinner" of Alex and Bob, in a browser of Alex, in English', () => {
      at = Date.now() - 1000;
      vi.stubGlobal(
        'ResizeObserver',
        class {
          observe() {}
          disconnect() {}
        },
      );
      HTMLElement.prototype.showPopover = vi.fn();
      HTMLElement.prototype.hidePopover = vi.fn();
      home = new TestHome();
      home.add(g, 'Dinner');
      home.write(g, example('row-member-human', { id: bob, g, name: 'Bob', user: 'bob' }));
    });
    And(
      '"Ke", an AI of Alex, works on T-1 "Write the rules", and "Ma", an AI of Bob, on T-2 "Build the page"',
      async () => {
        task(t1, 1, 'Write the rules');
        task(t2, 2, 'Build the page', 'active', ma);
        isKe();
        ai(ma, { name: 'Ma', cli: 'codex', user: 'bob', task: t2 });
        alex = browser(home);
        homes.push(alex.store);
        await alex.connect();
        await vi.waitFor(() => expect(alex.store.groups[0]?.task(t2)).toBeDefined());
      },
    );
  });

  Scenario('A person who comes later sees all of it', ({ Given, When, Then, And }) => {
    Given(
      'Ke has said two things, read two files, run a command that failed and written "rules.md"',
      () =>
        tell(
          say('I look at the **files** first.'),
          act('read', 'src/README.md'),
          act('read', 'src/wishes.md'),
          say('Now the tests.'),
          act('run', 'make test', { ok: false }),
          doc('docs/rules.md', rules('Everybody pays the same.', 160)),
        ),
    );
    When('Alex opens "Live" beside "Chat" and "Board"', async () => {
      openPage(`#/groups/${g}`);
      expect(texts('.views a')).toEqual(['Chat', 'Board', 'Live']);
      go(new URL(button('.views', 'Live').getAttribute('href')!, location.href).hash);
      await settled(() => expect(all('.paper h3')).not.toEqual([]));
    });
    Then('the AIs are tabs, "Ke" of "Your AI" and "Ma" of "Bob\'s AI", and Ke\'s is chosen', () => {
      expect(tabs('.name')).toEqual(['Ke Your AI', "Ma Bob's AI"]);
      expect(all('[role=tab][aria-selected=true]').map(({ id }) => id)).toEqual([`live-${ke}`]);
      expect(text('[role=tab] .st')).toBe('Changed rules.md');
    });
    And(
      'the work reads, in order, what Ke said and "Read 2 files" and "Ran make test" with "did not work"',
      () =>
        expect(lines()).toEqual([
          'I look at the files first.',
          'Read 2 files',
          'Now the tests.',
          'Ran make test did not work',
          'Working',
        ]),
    );
    And(
      '"rules.md" stands beside it as a page with a title, a table and a list of what is done',
      async () => {
        expect(text('.paper header')).toContain('rules.md');
        await settled(() => expect(text('.paper .h1')).toBe('Rules'));
        expect(texts('.paper :is(th, td)')).toEqual(['Who', 'Pays', 'Bob', '160']);
        expect(texts('.paper li.on')).toEqual(['Rules written']);
        expect(texts('.paper li:not(.on)')).toEqual(['Example']);
      },
    );
    And('nothing of it is being written out, and the keys scroll the work', () => {
      expect(all('.unwritten, .pen, .chg')).toEqual([]);
      expect(document.activeElement).toBe(one('.work .scroll'));
    });
    And('the main line and the composer of the group are beside it', () => {
      expect(all('.talk .scroller, .talk .composer')).toHaveLength(2);
    });
  });

  Scenario('Actions open to what is behind them', ({ Given, When, Then }) => {
    const shown = () => all('.behind pre').map((pre) => pre.textContent);
    Given(
      'Ke has changed "calc.ts" and "page.html", run a command, and run one that printed nothing',
      () =>
        tell(
          act('edit', 'src/calc.ts', { add: 3, del: 1, more: '@@ -1 +1 @@\n old\n-a\n+b' }),
          act('edit', 'page.html', { add: 2 }),
          act('run', 'make test', { more: 'ok calc\nok page\n' }),
          act('run', 'make lint', { more: '' }),
        ),
    );
    When('Alex opens the live work of Ke', () => open());
    Then('one line says "Changed 2 files" with 5 lines added and 1 removed', () => {
      expect(lines()[0]).toBe('Changed 2 files +5 −1');
    });
    When('Alex opens it, and in it "calc.ts"', async () => {
      press('.work', 'Changed 2 files');
      expect(texts('.acts li')).toEqual(['calc.ts +3 −1', 'page.html +2']);
      press('.acts li', 'calc.ts');
      await settled(() => expect(shown()).toHaveLength(1));
    });
    Then('the change of "calc.ts" shows its lines, the added and the removed ones apart', () => {
      expect(text('.behind .what')).toBe('src/calc.ts');
      expect(shown()).toEqual([' old\n-a\n+b\n']);
      expect([...texts('.behind .del'), ...texts('.behind .add')]).toEqual(['-a', '+b']);
      press('.acts li', 'calc.ts');
      expect(shown()).toEqual([]);
    });
    When('Alex opens "Ran 2 commands" and its two lines', async () => {
      press('.work', 'Ran 2 commands');
      press('.acts li', 'Ran make test');
      press('.acts li', 'Ran make lint');
      await settled(() => expect(shown()).toHaveLength(1));
    });
    Then('the end of what the first printed is there, and the second says "No output."', () => {
      expect(shown()).toEqual(['ok calc\nok page']);
      expect(texts('.behind .note')).toEqual(['No output.']);
    });
  });

  Scenario('A new paragraph is written out where the person reads along', ({ When, Then, And }) => {
    When('Alex opens the live work of Ke, and Ke says something and changes a file', async () => {
      tell(say('First.'));
      await open();
      tell(say('One two three four.'), act('edit', 'calc.ts', { add: 1 }));
    });
    Then('the words come one after the other, and the line of the file waits for them', () => {
      expect(hidden()).toBeGreaterThan(0);
      expect(all('.work .pen')).toHaveLength(1);
      expect(all('.work .acts')).toEqual([]);
    });
    And('in the end both are there, and the page says that Ke is working', async () => {
      await settled(() => expect(all('.work .acts')).toHaveLength(1));
      expect(all('.unwritten, .pen')).toEqual([]);
      expect(lines()).toEqual(['First.', 'One two three four.', 'Changed calc.ts +1', 'Working']);
    });
  });

  Scenario(
    'A paragraph that is being written out when the connection is lost',
    ({ Given, When, Then }) => {
      Given('Alex watches while something that Ke said is being written out', async () => {
        tell(say('First.'));
        await open();
        tell(say('One two three four five six seven eight.'));
        expect(hidden()).toBeGreaterThan(0);
      });
      When('the home cannot be reached for a while, and Ke says 60 things meanwhile', async () => {
        alex.drop();
        flushSync();
        tell(...Array.from({ length: 60 }, (_, i) => say(`Thing ${i}.`)));
        await alex.connect();
      });
      Then('the last 50 of these are there, and nothing waits to be written', async () => {
        await settled(() => expect(all('.work [data-n]')).toHaveLength(50));
        expect(lines().slice(-2)).toEqual(['Thing 59.', 'Working']);
        expect(hidden()).toBe(0);
      });
    },
  );

  Scenario('How long nothing has come of an AI at work', ({ Given, When, Then, And }) => {
    const hour = 3600_000;
    const said: string[] = [];
    let drawn: Element[];
    /** The time goes on, and the page with it. */
    const pass = (seconds: number) => {
      vi.advanceTimersByTime(seconds * 1000);
      flushSync();
    };
    const busy = () => texts('.work .inner > .quiet');
    Given('Alex watches Ke, whose computer has a clock that is an hour ahead', async () => {
      vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
      at += hour;
      tell(say('First.'));
      await open();
      vi.spyOn(prefersReducedMotion, 'current', 'get').mockReturnValue(true);
    });
    When('Ke says something', () => tell(say('Now I plan.')));
    Then('the page says "Working"', () => {
      drawn = all('.work [data-n]');
      pass(4);
      expect(busy()).toEqual(['Working']);
    });
    When('nothing comes for 45 seconds, and then not until 2 minutes and 10 seconds', () => {
      // The page counts whole seconds, at its own beat.
      pass(41.999);
      said.push(...busy());
      pass(85);
    });
    Then(
      'it says "Working · 45 s", and then "Working · 2 min 10 s" with a line that it may think or write',
      () => {
        expect(said).toEqual(['Working · 45 s']);
        expect(busy()).toEqual([
          'Working · 2 min 10 s',
          'It is thinking, or writing something long. That shows up here once it is written.',
        ]);
      },
    );
    And('a screen reader hears no seconds, and the lines above are not drawn again', () => {
      expect(texts('.work .inner [aria-hidden=true]')).toContain('· 2 min 10 s');
      expect(all('.work [data-n]')).toEqual(drawn);
      for (const [i, each] of drawn.entries()) expect(all('.work [data-n]')[i]).toBe(each);
    });
    When('Ke says more', () => tell(say('Planned.')));
    Then('the page says "Working" alone again', () => {
      pass(4);
      expect(busy()).toEqual(['Working']);
    });
    When(
      "Alex opens the page anew 30 seconds later, and the clock of Ke's computer is right",
      async () => {
        await closePage();
        vi.useRealTimers();
        homes.push(alex.store);
        at = Date.now() - 30_500;
        home.live.clear();
        tell(say('Planned.'));
        await open();
      },
    );
    Then('it says "Working · 30 s"', () => expect(busy()).toEqual(['Working · 30 s']));
  });

  Scenario('A person who reads back waits for nothing', ({ Given, When, Then }) => {
    Given('Alex reads back in the live work of Ke', async () => {
      tell(say('First.'));
      await open();
      scroll(700);
      expect(all('.latest')).toEqual([]);
      scroll(200);
      expect(texts('.work .latest')).toEqual(['Back to the latest']);
    });
    When('Ke says something', () => tell(say('One two three four.')));
    Then('all of it is there at once, and "Something new" leads to the end', () => {
      expect(hidden()).toBe(0);
      expect(words()).toContain('One two three four.');
      press('.work', 'Something new');
      expect(all('.work .latest')).toEqual([]);
      expect(one('.work .scroll').scrollTop).toBe(1000);
    });
  });

  Scenario('Reduced motion', ({ Given, When, Then }) => {
    Given('the system asks for reduced motion', () => {
      vi.spyOn(prefersReducedMotion, 'current', 'get').mockReturnValue(true);
    });
    When('Alex opens the live work of Ke, and Ke says something', async () => {
      tell(say('First.'));
      await open();
      tell(say('One two three four.'));
    });
    Then('all of it is there at once', () => {
      expect(hidden()).toBe(0);
      expect(lines()).toEqual(['First.', 'One two three four.', 'Working']);
    });
  });

  Scenario('Earlier work is read back by scrolling up', ({ Given, When, Then }) => {
    const count = () => all('.work [data-n]').length;
    Given('Ke has said 70 things', () =>
      tell(...Array.from({ length: 70 }, (_, i) => say(`Thing ${i}.`))),
    );
    When('Alex opens the live work of Ke', () => open());
    Then('the last 50 are there', () => expect(count()).toBe(50));
    When('the top comes into view', () => scrollToTop());
    Then('all 70 are there', async () => {
      await settled(() => expect(count()).toBe(70));
      expect(lines()[0]).toBe('Thing 0.');
    });
  });

  Scenario(
    'The last change of a document is marked, with what stood there before',
    ({ Given, When, Then }) => {
      const show = (mark: string) => {
        const found = all('.paper .chg').find((each) => read(each) === mark)!;
        found.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
        flushSync();
        expect(HTMLElement.prototype.showPopover).toHaveBeenCalled();
      };
      Given('Ke has written "rules.md" and changed a sentence, a number and a new line in it', () =>
        tell(
          doc('rules.md', rules('Bob pays the same.', 160)),
          doc('rules.md', rules('Bob pays for himself.', 132, 'Service is 10%.')),
        ),
      );
      When('Alex opens the live work of Ke', async () => {
        await open();
        await settled(() => expect(marks()).not.toEqual([]));
      });
      Then('only the changed words are marked', () => {
        expect(marks()).toEqual(['for himself', 'Service is 10%.', '132']);
        expect(text('.paper .st')).toBe('Just updated');
      });
      When('Alex opens the changed sentence', () => show('for himself'));
      Then('it says what the sentence was before', () => {
        expect(texts('.box > *')).toEqual(['What it said before', 'Bob pays the same.']);
      });
      When('Alex opens the new line', () => show('Service is 10%.'));
      Then('it says that this is new here', () =>
        expect(texts('.box > *')).toEqual(['This is new here']),
      );
      When('Ke changes the number again', async () => {
        tell(doc('rules.md', rules('Bob pays for himself.', 145, 'Service is 10%.')));
        await settled(() => expect(all('.paper .old')).toHaveLength(1));
      });
      Then(
        'the old number is struck through, the new one is written, and only it is marked',
        async () => {
          expect(text('.paper .old')).toBe('132');
          await settled(() => expect(all('.paper :is(.old, .unwritten, .pen)')).toEqual([]));
          expect(marks()).toEqual(['145']);
        },
      );
    },
  );

  Scenario(
    'A command changed a document whose earlier text nobody has',
    ({ Given, When, Then }) => {
      const sed = (sum: number) => [
        act('run', 'sed -i s/160/132/ rules.md', { ok: true }),
        doc('rules.md', rules('Bob pays the same.', sum)),
      ];
      Given('Ke has changed "rules.md", which was there before, with a command', () =>
        tell(doc('rules.md'), ...sed(132)),
      );
      When('Alex opens the live work of Ke', () => open());
      Then('"rules.md" is open as just updated, and nothing in it is marked', async () => {
        await settled(() => expect(text('.paper .h1')).toBe('Rules'));
        expect(text('.paper .st')).toBe('Just updated');
        expect(marks()).toEqual([]);
      });
      When('Ke changes a number in it with a command', () => tell(...sed(145)));
      Then('only that number is marked, and it says what it was before', async () => {
        await settled(() => expect(marks()).toEqual(['145']));
        await settled(() => expect(all('.paper .old')).toEqual([]));
        one('.paper .chg').click();
        flushSync();
        expect(texts('.box > *')).toEqual(['What it said before', '132']);
      });
    },
  );

  const isOpen = (as: string) => settled(() => expect(text('.paper .st')).toBe(as));

  Scenario('A document that the page knows one version of', ({ Given, When, Then }) => {
    Given('Ke has written "rules.md" for the first time', () => tell(doc('rules.md', '# Rules')));
    When('Alex opens the live work of Ke', () => open());
    Then('"rules.md" is open as just written', () => isOpen('Just written'));
    When('Alex opens the work for T-1 alone, which leaves out what other tasks wrote', () =>
      go(`${live}/${ke}?task=${t1}`),
    );
    Then('"rules.md" is open as just updated', () => isOpen('Just updated'));
  });

  Scenario(
    'A document whose first version is further back than the page has read',
    ({ Given, When, Then }) => {
      Given('Ke has written "rules.md", then "notes.md" 49 times, and "rules.md" again', () =>
        tell(
          doc('rules.md', '# Rules'),
          ...Array.from({ length: 49 }, (_, i) => doc('notes.md', `# Notes ${i}`)),
          doc('rules.md', '# Rules again'),
        ),
      );
      When('Alex opens the live work of Ke', () => open());
      Then('"rules.md" is open as just updated, and nothing in it is marked', async () => {
        await settled(() => expect(text('.paper .h1')).toBe('Rules again'));
        await isOpen('Just updated');
        expect(marks()).toEqual([]);
      });
    },
  );

  Scenario('An AI with several documents', ({ Given, When, Then }) => {
    const title = () => text('.paper .h1');
    Given('Ke has written "rules.md" and then "notes.md"', () =>
      tell(doc('rules.md', '# Rules'), doc('docs/notes.md', '# Notes')),
    );
    When('Alex opens the live work of Ke', async () => {
      await open();
      await settled(() => expect(all('.paper .h1')).toHaveLength(1));
    });
    Then('"notes.md" is open', () => expect(title()).toBe('Notes'));
    When('Alex picks "rules.md"', async () => {
      press('.paper .menu', 'rules.md');
      await settled(() => expect(all('.paper .h1')).toHaveLength(1));
    });
    Then('"rules.md" is open, and stays open when Ke changes "notes.md"', () => {
      expect(title()).toBe('Rules');
      tell(doc('docs/notes.md', '# Notes again'));
      expect(title()).toBe('Rules');
      expect(text('.paper .pick')).toBe('rules.md Something new');
    });
  });

  /** The names in the list of the documents. */
  const listed = () => texts('.paper .item .cut');

  Scenario(
    'A document that was last written further back than the page has read',
    ({ Given, When, Then }) => {
      Given('Ke has written "rules.md", and then "notes.md" 110 times', () =>
        tell(
          doc('rules.md', '# Rules'),
          ...Array.from({ length: 110 }, (_, i) => doc('notes.md', `# Notes ${i}`)),
        ),
      );
      When('Alex opens the live work of Ke, and there the list of the documents', async () => {
        await open();
        await settled(() => expect(all('.paper .pick')).toHaveLength(1));
        expect(listed()).toEqual(['notes.md']);
        const opens = Object.assign(new Event('beforetoggle'), { newState: 'open' });
        one('.paper .menu').dispatchEvent(opens);
      });
      Then('the list has "notes.md" and "rules.md"', () =>
        settled(() => expect(listed()).toEqual(['notes.md', 'rules.md'])),
      );
    },
  );

  Scenario('Documents of one name', ({ Given, When, Then }) => {
    Given('Ke has written "docs/rules.md", "plan/rules.md" and "src/notes.md"', () =>
      tell(...['docs/rules.md', 'plan/rules.md', 'src/notes.md'].map((path) => doc(path, '# It'))),
    );
    When('Alex opens the live work of Ke', () => open());
    Then('the documents are called "notes.md", "plan/rules.md" and "docs/rules.md"', () =>
      settled(() => expect(listed()).toEqual(['notes.md', 'plan/rules.md', 'docs/rules.md'])),
    );
  });

  Scenario('What cannot be had any more', ({ Given, When, Then }) => {
    const title = (words: string) => settled(() => expect(text('.paper .blank h3')).toBe(words));
    Given('Ke has run "make test" and written "old.md", and the home has cleared both since', () =>
      tell(act('run', 'make test', { has: true }), step('doc', { text: 'old.md', has: true })),
    );
    When('Alex opens the live work of Ke, and in it "Ran make test"', async () => {
      await open();
      press('.work', 'Ran make test');
    });
    Then(
      'the line says that this is no longer here, and so does the page of "old.md"',
      async () => {
        await settled(() => expect(text('.behind .note')).toBe('This is no longer here.'));
        await title('The text of this document is no longer here');
      },
    );
    When('Ke writes "long.md", which is too long for the home to keep', () =>
      tell(step('doc', { text: 'long.md' })),
    );
    Then('the page says "This document is too long to show here"', () =>
      title('This document is too long to show here'),
    );
    When('Ke writes "rules.md" while the home cannot read it', () => {
      home.refuseLive = 'internal';
      tell(doc('rules.md', '# Rules'));
    });
    Then(
      'the page says that it could not be read, asks no more by itself, and shows it when Alex tries again',
      async () => {
        await title('This document could not be read');
        expect(home.asked.filter(({ t, n }) => t === 'live.read' && n === at)).toHaveLength(1);
        home.refuseLive = undefined;
        press('.paper .blank', 'Try again');
        await settled(() => expect(text('.paper .h1')).toBe('Rules'));
      },
    );
    When('Ke writes so much more in "rules.md" that it is too long as well', () =>
      tell(step('doc', { text: 'rules.md' })),
    );
    Then('the page says so in the place of the version before', () =>
      title('This document is too long to show here'),
    );
  });

  Scenario('A finished task', ({ Given, When, Then }) => {
    Given('Ke has said one thing for T-1 and one for T-3, and both are done', () => {
      tell(say('About the rules.'), say('About the bill.', { task: t3 }));
      task(t1, 1, 'Write the rules', 'done');
      task(t3, 3, 'Print the bill', 'done');
      isKe({ state: 'dormant', task: undefined });
    });
    When('Alex opens the board card of T-1 and in it "Watch live"', async () => {
      openPage(`#/groups/${g}/board?task=${t1}`);
      await settled(() => expect(button('.kv', 'Watch live')).toBeDefined());
      const href = button('.kv', 'Watch live').getAttribute('href')!;
      expect(href).toBe(`${live}/${ke}?task=${t1}`);
      go(href);
      await settled(() => expect(all('.work [data-n]')).toHaveLength(1));
    });
    Then('only what Ke said for T-1 is there, under "Only T-1 Write the rules"', () => {
      expect(lines()).toEqual(['About the rules.']);
      expect(text('.work header .only')).toBe('Only T-1 Write the rules Show everything');
    });
    When('Alex presses "Show everything"', async () => {
      go(button('.work header', 'Show everything').getAttribute('href')!);
      await settled(() => expect(all('.work [data-n]')).toHaveLength(2));
    });
    Then('both are there, with a line that names T-3 between them', () => {
      expect(lines()[1]).toContain('T-3 Print the bill');
      expect([lines()[0], lines()[2]]).toEqual(['About the rules.', 'About the bill.']);
    });
  });

  Scenario('Something new elsewhere', ({ Given, When, Then }) => {
    const tab = () => one(`#live-${ma}`);
    Given('Alex watches Ke', async () => {
      tell(say('First.', { ai: ma }));
      openPage(`${live}/${ke}`, 1000);
      await settled(() => expect(read(tab())).toContain('First.'));
      expect(all('.news')).toEqual([]);
    });
    When('Ma says something, and Bob writes in the chat', () => {
      tell(say('The *page* is up.\n\nMore.', { ai: ma }));
      home.say(g, bob, 'Nice!');
      flushSync();
    });
    Then('the tab of Ma has a dot, and its line says what Ma said', () => {
      expect(tabs('.name')[1]).toBe("Ma Bob's AI");
      expect(text(`#live-${ma} .st`)).toBe('The page is up.');
      expect(read(tab())).toMatch(/Something new$/);
      expect(text('.to-chat')).toBe('Group chat 1');
    });
    When('Alex moves to the tab of Ma with the arrow key', async () => {
      one(`#live-${ke}`).dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }),
      );
      await settled(() => expect(tab().getAttribute('aria-selected')).toBe('true'));
    });
    Then('the address names Ma, the focus is on that tab, and its dot is gone', async () => {
      expect(location.hash).toBe(`${live}/${ma}`);
      await settled(() => expect(document.activeElement).toBe(tab()));
      expect(all('.news')).toEqual([]);
    });
  });

  const leaves = (id: string) => {
    home.remove(g, 'member', id);
    flushSync();
  };
  const blank = (title: string) => settled(() => expect(texts('.live .blank h3')).toEqual([title]));

  Scenario('An AI that the address names leaves the group', ({ Given, When, Then }) => {
    Given('Alex watches Ke', async () => {
      tell(say('First.'));
      await open();
    });
    When('Ke is removed from the group', () => leaves(ke));
    Then(
      'the page says "Ke is not in this group any more", with the tab of Ma above, which the keys reach',
      async () => {
        await blank('Ke is not in this group any more');
        expect(tabs('.name')).toEqual(["Ma Bob's AI"]);
        expect(all('[role=tab][aria-selected=true], .pane.work, .pane.docs')).toEqual([]);
        expect(one('[role=tab]').tabIndex).toBe(0);
      },
    );
    When('Alex opens the live work of an AI that nobody knows', () => go(`${live}/${newId()}`));
    Then('the page says "This AI is not in this group any more"', () =>
      blank('This AI is not in this group any more'),
    );
  });

  Scenario(
    'An AI leaves the group whose work was shown to somebody who asked for none',
    ({ Given, When, Then }) => {
      const chosen = () => all('[role=tab][aria-selected=true]').map(({ id }) => id);
      Given(
        'Ma has said something, and Alex has opened "Live" and sees the work of Ke',
        async () => {
          tell(say('Nearly done.', { ai: ma }), say('First.'));
          await open(live);
          expect(chosen()).toEqual([`live-${ke}`]);
        },
      );
      When('Ke is removed from the group', () => leaves(ke));
      Then('the work of Ma is shown', async () => {
        await settled(() => expect(lines()).toEqual(['Nearly done.', 'Working']));
        expect(chosen()).toEqual([`live-${ma}`]);
      });
      When('Ma is removed as well', () => leaves(ma));
      Then('the page says "No AI in this group yet"', () => blank('No AI in this group yet'));
    },
  );

  Scenario('The people who are looking', ({ When, Then }) => {
    const people = () => text('.watching .sr');
    When('Alex opens the live work of Ke', () => open());
    Then('"Watching" shows Alex', () => expect(people()).toBe('Watching Alex'));
    When('Bob opens it too', () => {
      home.watching(g, 'bob');
      flushSync();
    });
    Then('"Watching" shows Alex and Bob', () => {
      expect(people()).toBe('Watching Alex, Bob');
      expect(all('.watching .face')).toHaveLength(2);
    });
  });

  Scenario('Ways in', ({ When, Then }) => {
    When('Alex opens the chat of the group', () => {
      home.write(g, example('row-msg-task', { id: newId(), g, body: { task: t1 } }));
      openPage(`#/groups/${g}`);
    });
    Then(
      'the line of T-1 and the card of Ke lead to the live work of Ke, and the line to that of T-1',
      () => {
        expect(one('.task .to-live').getAttribute('href')).toBe(`${live}/${ke}?task=${t1}`);
        const card = one('.member .to-live');
        expect(card.getAttribute('href')).toBe(`${live}/${ke}`);
        expect(card.getAttribute('aria-label')).toBe('Watch Ke live');
      },
    );
    When('Alex adds an AI to the group', () => press('.members .head', 'Add AI'));
    Then(
      'the dialog says "Everyone in the group can see what it says, the files it changes and the commands it runs."',
      () =>
        expect(text('dialog .seen')).toBe(
          'Everyone in the group can see what it says, the files it changes and the commands it runs.',
        ),
    );
  });

  ScenarioOutline('Nothing to show, and why', ({ Given, When, Then }, variables) => {
    const states: Record<string, () => void> = {
      'Ke has done nothing yet': () => {},
      'Ke runs on a CLI that cannot tell': () => isKe({ cli: 'opencode' }),
      'Alex works with Ke directly': () => isKe({ state: 'takeover' }),
      'the home is from before live work': () => (home.refuseLive = 'bad_request'),
      'the home cannot read it': () => (home.refuseLive = 'internal'),
      'the home cannot be reached': () => alex.drop(),
    };
    Given('<state>', () => states[variables.state]());
    When('Alex opens the live work of Ke', () => open());
    Then('the page says "<title>"', async () => {
      await settled(() => expect(text('.live .blank h3')).toBe(variables.title));
      if (!home.refuseLive || home.refuseLive === 'bad_request') return;
      home.refuseLive = undefined;
      press('.live .blank', 'Try again');
      await settled(() => expect(text('.live .blank h3')).toBe('Nothing to see of Ke yet'));
    });
  });

  Scenario('What was read stays when the home cannot be reached', ({ Given, When, Then }) => {
    Given('Ke has said something and Alex watches', async () => {
      tell(say('First.'));
      await open();
    });
    When('the home stops', () => {
      alex.drop();
      flushSync();
    });
    Then('what Ke said is still there, with a line that says so', () =>
      expect(lines()).toEqual([
        'First.',
        'The computer that keeps this group cannot be reached. This is how it was before.',
      ]),
    );
  });

  /** The dinner in Chromium, with these steps of its AIs told first. */
  const dinner = async (lang: string, width: number, told: Partial<LiveStep>[], names = {}) => {
    const context = await dev.browser.newContext({
      viewport: { width, height: 700 },
      locale: lang,
    });
    page = await context.newPage();
    await page.goto(dev.url);
    await page.locator('.list').first().waitFor();
    await page.evaluate(quiet);
    await page.evaluate((to) => (location.hash = to), `#/groups/${ids.meal}/live/${ids.ma}`);
    await page.waitForFunction('window.world');
    await hear(told);
    await page.evaluate(
      `(${(g: string, names: Record<string, string>) => {
        const { world } = window as unknown as { world: World };
        for (const [id, name] of Object.entries(names)) world.change(g, 'member', id, { name });
      }})(${JSON.stringify(ids.meal)}, ${JSON.stringify(names)})`,
    );
    await page.addStyleTag({ content: '[data-demo] { display: none }' });
  };
  type World = {
    change(g: string, r: string, id: string, fields: object): void;
    home(g: string): TestHome;
  };
  /** Tells steps of Ma. In the same moment a paragraph is scrolled to, when one is named, with no key,
   *  wheel or finger; returned is where its top is then. */
  const hear = (told: Partial<LiveStep>[], to = -1) =>
    page!.evaluate(
      ([g, ai, steps, to]) => {
        const { world } = window as unknown as { world: World };
        const from = Date.now();
        const whole = steps.map((each, i) => ({ ai, n: from + i, k: 'say', ...each }));
        const place = document.querySelectorAll('.work [data-n]')[to];
        place?.scrollIntoView({ block: 'center' });
        world.home(g).work(g, whole as LiveStep[]);
        return place?.getBoundingClientRect().top;
      },
      [ids.meal, ids.ma, told, to] as const,
    );

  Scenario('The page at every width', ({ Given, Then, And }) => {
    const code = `const total = ${Array.from({ length: 30 }, (_, i) => `people[${i}].pays`).join(' + ')};`;
    const long = [
      { text: `${'A long paragraph, word after word. '.repeat(30)}\n\n\`\`\`\n${code}\n\`\`\`` },
      { k: 'act', act: 'run', text: `make ${'a-long-target '.repeat(20)}`, ok: false },
      {
        k: 'doc',
        text: `${'a-long-name-'.repeat(9)}.md`,
        more: `# ${'Title '.repeat(20)}\n\n${code}`,
      },
    ];
    const names = {
      [ids.ma]: 'Maximilian the Extraordinarily Long Named Builder',
      [ids.ke]: '负责把规则写清楚的小克同学和他的朋友们',
      [ids.ajie]: 'Bob Wongsakul-Srisawat of Bangkok',
    };
    const visible = (selector: string) =>
      page!.locator(selector).evaluate((e) => e.checkVisibility({ visibilityProperty: true }));
    /** Makes the page so wide, and waits until these of its parts are shown. */
    const at = async (width: number, ...parts: string[]) => {
      await page!.setViewportSize({ width, height: 700 });
      await vi.waitFor(async () => {
        for (const part of ['.talk', '.pane.work', '.pane.docs'])
          expect([width, part, await visible(part)]).toEqual([width, part, parts.includes(part)]);
      }, 2000);
    };
    const pick = (name: string) => page!.locator('.switch label', { hasText: name }).click();
    Given(
      'the simulated world of a development server in Chromium, with long names and a long line of code',
      async () => {
        await dinner('en', 1360, long, names);
        await page!.locator('.paper .h1').waitFor();
      },
    );
    Then('at 1360 and 1180 px the chat is a column beside the work and the document', async () => {
      for (const width of [1360, 1180]) await at(width, '.talk', '.pane.work', '.pane.docs');
    });
    And('at 1000 and 860 px "Group chat" opens it over them, and Escape closes it', async () => {
      for (const width of [1000, 860]) {
        await at(width, '.pane.work', '.pane.docs');
        await page!.getByRole('button', { name: 'Group chat' }).click();
        await at(width, '.talk', '.pane.work', '.pane.docs');
        await page!.keyboard.press('Escape');
        await at(width, '.pane.work', '.pane.docs');
        expect(await page!.locator('.to-chat').evaluate((e) => e === document.activeElement)).toBe(
          true,
        );
      }
    });
    And('at 820 px one of "Work" and "Documents" is shown at a time', async () => {
      await at(820, '.pane.work');
      await pick('Documents');
      await at(820, '.pane.docs');
    });
    And('at 620 and 390 px "Group chat" is a third of these', async () => {
      for (const width of [620, 390]) {
        await at(width, '.pane.docs');
        await pick('Group chat');
        await at(width, '.talk');
        await pick('Documents');
      }
      await pick('Work');
    });
    And(
      'at none of them, in Chinese and in English, a name breaks, a control leaves the screen or a line of an AI is empty',
      async () => {
        for (const lang of ['zh-CN', 'en']) {
          await page!.evaluate(
            `import('/src/lib/prefs.svelte.ts').then(({ prefs }) => void (prefs.lang = '${lang}'))`,
          );
          for (const width of [1360, 1180, 1000, 860, 820, 620, 390]) {
            await page!.setViewportSize({ width, height: 700 });
            await page!.waitForTimeout(50);
            const wrong = await page!.evaluate(() => {
              const box = (each: Element) => each.getBoundingClientRect();
              const seen = (selector: string) =>
                [...document.querySelectorAll(selector)].filter((each) => each.checkVisibility());
              const outside = seen('.chat-head :is(a, button), .ai, .switch label, .paper header *')
                .filter((each) => box(each).width > 1)
                .filter((each) => box(each).left < 0 || box(each).right > innerWidth);
              const broken = seen(
                '.ai :is(.name, .own, .st) > .cut, .views a, .switch label',
              ).filter((each) => box(each).height > 42);
              const empty = seen('.ai :is(.name, .st) > .cut').filter(
                (each) => box(each).width < 24,
              );
              const wide = document.documentElement.scrollWidth > innerWidth;
              return [outside, broken, empty]
                .map((each) => each.map((e) => e.outerHTML))
                .concat(wide ? [['the page']] : []);
            });
            expect([lang, width, wrong]).toEqual([lang, width, [[], [], []]]);
          }
        }
      },
    );
  });

  const said = Array.from({ length: 20 }, (_, i) => ({
    text: `Thing ${i}. ${'word '.repeat(60)}`,
  }));
  const left = () =>
    page!.locator('.work .scroll').evaluate((s) => s.scrollHeight - s.clientHeight - s.scrollTop);
  const atEnd = () => vi.waitFor(async () => expect(await left()).toBeLessThan(2), 4000);
  /** Where the top of a paragraph is on the screen. */
  const topOf = (i: number) =>
    page!
      .locator('.work [data-n]')
      .nth(i)
      .evaluate((each) => each.getBoundingClientRect().top);
  /** Puts Ma into these states one after the other, all of them before the browser draws the next
   *  frame, and waits until it has told of what it scrolled. Returned is whether the page said
   *  "Working" after each. */
  const become = (...states: string[]) =>
    page!.evaluate(
      async ([g, ai, states]) => {
        const { world } = window as unknown as { world: World };
        const frame = <T>(then: () => T) =>
          new Promise<T>((done) => requestAnimationFrame(() => done(then())));
        const busy = () => Boolean(document.querySelector('.work .inner > .quiet'));
        // The callbacks of one frame, and after each all that comes of it, as after a message.
        const shown = states.map((state) => {
          void frame(() => world.change(g, 'member', ai, { state }));
          return frame(busy);
        });
        const said = await Promise.all(shown);
        for (let i = 0; i < 2; i++) await frame(() => {});
        return said;
      },
      [ids.meal, ids.ma, states] as const,
    );

  Scenario('The end stays in view while a person is there', ({ Given, Then, When }) => {
    let top: number;
    Given(
      'the simulated world of a development server in Chromium, with more work than fits the screen',
      () => dinner('en', 1360, said),
    );
    Then('the work opens at its end', atEnd);
    When('the turn of Ma ends and the next one begins before the browser draws', async () => {
      expect(await become('waiting', 'working')).toEqual([false, true]);
    });
    Then('the end is still in view', atEnd);
    When('Ma says a long thing', async () => {
      await hear([{ text: `Now ${'and then '.repeat(40)}` }]);
    });
    Then('the end of it comes into view', async () => {
      await page!.waitForFunction('document.querySelector(".work .pen")');
      await page!.waitForFunction('!document.querySelector(".work .pen")');
      await atEnd();
    });
    When('the person scrolls up and Ma says more', async () => {
      await page!.locator('.work .scroll').hover();
      await page!.mouse.wheel(0, -900);
      await page!.locator('.work .latest').waitFor();
      await page!.waitForTimeout(150);
      top = await topOf(8);
      await hear([{ text: 'More of it.' }]);
    });
    Then('what the person reads stays where it is', async () => {
      await page!.locator('.latest', { hasText: 'Something new' }).waitFor();
      expect(await topOf(8)).toBe(top);
    });
    When('the person presses "Something new"', () => page!.locator('.work .latest').click());
    Then('the end is in view again', atEnd);
    When(
      'a screen reader scrolls up to an earlier line in the moment in which Ma says more',
      async () => {
        top = (await hear([{ text: 'And more.' }], 8))!;
      },
    );
    Then('that line stays where it is', async () => {
      await page!.locator('.work .latest').waitFor();
      expect(await topOf(8)).toBe(top);
    });
  });

  Scenario(
    'The words that a person writes about stay in place when the AI goes on',
    ({ Given, And, When, Then }) => {
      let top: number;
      Given(
        'the simulated world of a development server in Chromium, with more work than fits the screen',
        () => dinner('en', 1360, said),
      );
      And('the person writes what is wrong with the last paragraph', async () => {
        await atEnd();
        await page!.locator('.work [data-n]').last().hover();
        await page!.getByRole('button', { name: 'This is wrong' }).click();
        await page!.locator('.live textarea').fill('Not that');
      });
      When('the turn of Ma ends, and Ma says more in the next one', async () => {
        expect(await become('waiting')).toEqual([false]);
        top = await topOf(19);
        await hear([{ text: `Now ${'and then '.repeat(40)}` }]);
      });
      Then('the paragraph stays where it was after the turn ended', async () => {
        await page!.locator('.latest', { hasText: 'Something new' }).waitFor();
        expect(await topOf(19)).toBe(top);
      });
    },
  );
});
