import { flushSync } from 'svelte';
import { prefersReducedMotion } from 'svelte/motion';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
import { blocks, compare } from '../../lib/doc';
import type { LiveStep } from '../../lib/live_shapes';
import { prefs } from '../../lib/prefs.svelte';
import type { AIMemberRow } from '../../lib/proto';
import Blocks from './Blocks.svelte';
import { marked, plain, type Span } from './changes';
import type { Told } from './corrections.svelte';
import { Follow } from './follow.svelte';
import { find, roomBy, selected, stepOf, thingAt, wordsIn } from './pick';
import { base, called, lines, saying, tells } from './steps';
import { rewrite, words, write } from './typing';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(async () => {
  await closePage();
  document.body.innerHTML = '';
  vi.useRealTimers();
});

describe('the lines of the work', () => {
  const day = Date.UTC(2026, 11, 20, 12);
  const step = (n: number, k: string, changes: Partial<LiveStep> = {}): LiveStep => ({
    n: day + n,
    ai: 'ke',
    k,
    ...changes,
  });

  it('puts actions of one sort together and keeps the others apart', () => {
    const drawn = lines([
      step(1, 'act', { act: 'read' }),
      step(2, 'act', { act: 'fetch' }),
      step(3, 'act', { act: 'edit' }),
      step(4, 'say', { text: 'Done.' }),
      step(5, 'act', { act: 'edit' }),
      step(6, 'msg'),
      step(7, 'end', { text: 'failed' }),
      step(8, 'end'),
    ]);
    const from = ({ key }: (typeof drawn)[number]) => Number(key) - day;
    expect(drawn.map((line) => [line.k, from(line), 'about' in line && line.about])).toEqual([
      ['acts', 1, 'look'],
      ['acts', 3, 'edit'],
      ['say', 4, false],
      ['acts', 5, 'edit'],
      ['stop', 7, false],
    ]);
  });

  it('puts what a person said is wrong after the step it belongs to, also among actions', () => {
    const told = (n: number, id: string) => ({ n: day + n, msg: { id } }) as Told;
    const drawn = lines(
      [step(2, 'act', { act: 'read' }), step(4, 'act', { act: 'read' }), step(6, 'say')],
      [told(1, 'a'), told(2, 'b'), told(3, 'c'), { ...told(0, 'd'), n: Infinity }],
    );
    expect(drawn.map(({ k, key }) => (k === 'told' ? key : k))).toEqual([
      'a',
      'acts',
      'b',
      'c',
      'acts',
      'say',
      'd',
    ]);
  });

  it('calls a document by as much of its path as tells it from the others', () => {
    const paths = ['docs/rules.md', 'rules.md', 'a/docs/rules.md', 'src/notes.md'];
    expect(paths.map((path) => called(path, paths))).toEqual([
      'docs/rules.md',
      'rules.md',
      'a/docs/rules.md',
      'notes.md',
    ]);
    expect(called('docs/rules.md', ['docs/rules.md', 'plan/rules.md'])).toBe('docs/rules.md');
    expect(called('a/docs/rules.md', ['a/docs/rules.md', 'a/plan/rules.md'])).toBe('docs/rules.md');
  });

  it('says that the work goes on with another task or on another day, once there is some', () => {
    const next = 24 * 3600_000;
    const said = [
      step(1, 'say', { task: 'a' }),
      step(2, 'say', { task: 'b' }),
      step(next, 'say', { task: 'b' }),
    ];
    expect(lines(said).map(({ k }) => k)).toEqual(['say', 'turn', 'say', 'turn', 'say']);
    expect(lines([...said, step(2 * next, 'end')]).at(-1)!.k).toBe('say');
  });

  it('says what was done as one sentence', () => {
    const act = (name: string, text?: string) => step(1, 'act', { act: name, text });
    expect(saying([act('read', 'src/a.ts')])).toBe('Read a.ts');
    expect(saying([act('read', 'a.ts'), act('read', 'a.ts')])).toBe('Read a.ts');
    expect(saying([act('read', 'a'), act('search', 'b'), act('read', 'c'), act('web')])).toBe(
      'Read 2 files, searched for b, used ',
    );
    expect(saying([act('run', 'make'), act('run', 'make')])).toBe('Ran 2 commands');
    expect([base('C:\\work\\a.ts'), base('src/')]).toEqual(['a.ts', 'src/']);
  });
});

describe('writing words out', () => {
  const page = (html: string) => {
    document.body.innerHTML = `<div>${html}</div>`;
    return one('body > div');
  };
  const seen = () => all('.word:not(.unwritten)').map(({ textContent }) => textContent);

  it('gives the marks and spaces after a word to it', () => {
    expect(words('One, two. "Three"')).toEqual(['One, ', 'two. "', 'Three"']);
  });

  it('brings the words in one after the other, with a pause where a person makes one', () => {
    vi.useFakeTimers();
    const done = vi.fn();
    const root = page('<p>One, two.</p><ul><li>Three</li></ul>');
    write(root, done);
    expect(seen()).toEqual(['One, ']);
    expect(one('ul').classList.contains('unwritten')).toBe(true);
    expect(one('.pen').previousElementSibling!.textContent).toBe('One, ');
    vi.advanceTimersByTime(42 + 59);
    expect(seen()).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(seen()).toEqual(['One, ', 'two.']);
    vi.advanceTimersByTime(42 + 129);
    expect(done).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(done).toHaveBeenCalledOnce();
    expect(all('.unwritten, .pen')).toEqual([]);
    expect(root.textContent).toBe('One, two.Three');
  });

  it('writes a long text in about sixty steps', () => {
    vi.useFakeTimers();
    write(page(`<p>${'word '.repeat(150)}</p>`), () => {});
    expect(seen()).toHaveLength(3);
  });

  it('is finished at once when it is asked to, and stopped as it is', () => {
    vi.useFakeTimers();
    const done = vi.fn();
    const writing = write(page('<p>One two three</p>'), done);
    writing.stop();
    vi.advanceTimersByTime(1000);
    expect(seen()).toEqual(['One ']);
    writing.finish();
    writing.finish();
    expect(seen()).toEqual(['One ', 'two ', 'three']);
    expect(done).toHaveBeenCalledOnce();
  });

  it('writes changes one after the other, and keeps what they replace until their turn', () => {
    vi.useFakeTimers();
    const chg = (was: string, now: string) => `<span class="chg" data-was="${was}">${now}</span>`;
    page(`<p>${chg('ten', 'nine')}</p><p>${chg('', 'new')}</p>`);
    const stop = rewrite(all('.chg'));
    const shown = () =>
      texts('p').map((text, i) => [text, all('p')[i].querySelector('del')?.className]);
    expect(shown()).toEqual([
      ['tennine', 'old'],
      ['new', 'old'],
    ]);
    expect(all('.chg.unwritten')).toHaveLength(2);
    vi.advanceTimersByTime(0);
    expect(one('del').className).toBe('old going');
    vi.advanceTimersByTime(380);
    expect(all('.chg.unwritten')).toHaveLength(1);
    expect(texts('p')).toEqual(['tennine', 'new']);
    vi.advanceTimersByTime(240);
    expect(all('del, .unwritten')).toEqual([]);
    stop();
  });

  it('leaves alone what is gone from the page', () => {
    vi.useFakeTimers();
    page('<p><span class="chg" data-was="ten">nine</span></p>');
    rewrite(all('.chg'))();
    vi.advanceTimersByTime(2000);
    expect(all('del.old:not(.going)')).toHaveLength(1);
  });
});

describe('what changed in a block', () => {
  const wordsOf = (text: string) => {
    const [block] = blocks(text);
    return 'words' in block ? block.words : [];
  };
  /** The changed words in brackets, each with what stood there. */
  const change = (old: string, now: string) =>
    marked(wordsOf(now), 'changed', wordsOf(old)).map((word) =>
      word.k === 'chg' ? `[${plain(word.words)}|${word.was}]` : plain([word]),
    );

  it('marks from the first changed word to the last', () => {
    expect(change('We pay ten each.', 'We pay nine each.')).toEqual([
      'We pay ',
      '[nine|ten]',
      ' each.',
    ]);
    expect(change('We pay.', 'We all pay.')).toEqual(['We ', '[all |]', 'pay.']);
  });

  it('marks the whole of it when words were only taken away', () => {
    expect(change('We all pay.', 'We pay.')).toEqual(['[We pay.|We all pay.]']);
  });

  it('marks a word in another type as one stretch with its neighbours', () => {
    const [head, stretch, tail] = marked(
      wordsOf('It is `ten` now ok'),
      'changed',
      wordsOf('It is old ok'),
    );
    expect(plain([head as never])).toBe('It is ');
    expect((stretch as Span).words.map(({ k }) => k)).toEqual(['code', 'text']);
    expect(plain([tail as never])).toBe(' ok');
  });

  it('marks all of a new block and nothing of one that is the same', () => {
    expect(marked(wordsOf('New'), 'new')).toEqual([
      { k: 'chg', words: [{ k: 'text', text: 'New' }], was: '' },
    ]);
    expect(marked(wordsOf('Same'), 'same')).toEqual(wordsOf('Same'));
    expect(marked(wordsOf('**Same**'), 'changed', wordsOf('Same'))).toEqual(wordsOf('**Same**'));
  });
});

describe('the blocks of a document', () => {
  it('draws every sort of them', () => {
    const text = [
      '# One\n\n## Two',
      'A **strong** *soft* ~~old~~ `code` [link](https://example.com/a)  \nword',
      '> Quoted',
      '```ts\nlet a;\n```',
      '---',
      '3. third\n4. fourth\n   - inner',
      '- [x] done\n- [ ] open',
      '| a | b | c |\n| :-: | --: | --- |\n| 1 | 2 | 3 |',
    ].join('\n\n');
    show(Blocks, { blocks: blocks(text) });
    expect([read(one('h3.h1')), read(one('h4.h2'))]).toEqual(['One', 'Two']);
    expect(['strong', 'em', 'p del', 'p code'].map((each) => read(one(each)))).toEqual([
      'strong',
      'soft',
      'old',
      'code',
    ]);
    const link = one<HTMLAnchorElement>('a');
    expect([link.href, link.rel, all('p br').length]).toEqual([
      'https://example.com/a',
      'noreferrer',
      1,
    ]);
    expect(texts('blockquote')).toEqual(['Quoted']);
    expect([read(one('pre code')), all('hr').length, all('.gone').length]).toEqual([
      'let a;',
      1,
      0,
    ]);
    expect(one('ol').getAttribute('start')).toBe('3');
    expect(texts('ol > li > ul li')).toEqual(['inner']);
    expect(texts('ul.tasks > li.task.on')).toEqual(['done']);
    expect(texts('td')).toEqual(['1', '2', '3']);
    expect([read(one('td.center')), read(one('td.end'))]).toEqual(['1', '2']);
    expect(texts('tr.head th[scope=col]')).toEqual(['a', 'b', 'c']);
  });

  it('opens what stood before from what changed, also where something is gone', () => {
    const old = blocks('Gone here.\n\n- one\n- two\n\n```\na\n```\n\n| a |\n| - |\n| 1 |\n| 2 |');
    const now = blocks('- one\n\n```\nb\n```\n\n| a |\n| - |\n| 1 |');
    const onshow = vi.fn();
    show(Blocks, { blocks: compare(old, now), onshow });
    const press = (element: Element, key: string) => {
      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
      element.dispatchEvent(event);
      return event.defaultPrevented;
    };
    const places = all('.gone');
    places.forEach((each) => each.click());
    expect(onshow.mock.calls.map(([, was]) => was)).toEqual(['Gone here.', 'two', 'a', '2']);
    expect(onshow.mock.calls.map(([at]) => at)).toEqual(places);
    expect([press(places[0], 'Tab'), press(places[0], ' '), press(places[0], 'Enter')]).toEqual([
      false,
      true,
      true,
    ]);
    expect(onshow).toHaveBeenCalledTimes(6);
  });
});

describe('staying at the end', () => {
  let grown: () => void;
  let frames: (() => void)[];
  const place = { scrollHeight: 1000, clientHeight: 300 };

  function open() {
    frames = [];
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(changed: () => void) {
          grown = changed;
        }
        observe() {}
        disconnect() {}
      },
    );
    vi.stubGlobal('requestAnimationFrame', (next: () => void) => frames.push(next));
    vi.stubGlobal('cancelAnimationFrame', () => (frames = []));
    document.body.innerHTML = '<div><div></div></div>';
    const scroller = one('body > div');
    let top = 0;
    const end = () => place.scrollHeight - place.clientHeight;
    for (const key of ['scrollHeight', 'clientHeight'] as const)
      Object.defineProperty(scroller, key, { get: () => place[key] });
    Object.defineProperty(scroller, 'scrollTop', {
      get: () => top,
      set: (to: number) => {
        top = Math.max(0, Math.min(to, end()));
        scroller.dispatchEvent(new Event('scroll'));
      },
    });
    const follow = new Follow();
    const close = follow.attach(scroller);
    return { scroller, follow, close };
  }
  const run = () => {
    for (let i = 0; frames.length && i < 200; i += 1) frames.shift()!();
  };
  const grow = (by: number) => {
    place.scrollHeight += by;
    grown();
  };
  beforeEach(() => {
    place.scrollHeight = 1000;
    place.clientHeight = 300;
  });

  it('opens at its end and glides along as it grows', () => {
    const { scroller } = open();
    grown();
    expect(scroller.scrollTop).toBe(700);
    grow(200);
    expect(scroller.scrollTop).toBeGreaterThan(700);
    expect(scroller.scrollTop).toBeLessThan(900);
    run();
    expect(scroller.scrollTop).toBeGreaterThan(899);
    grow(1000);
    expect(scroller.scrollTop).toBe(1900);
  });

  it('waits for a size while it is not shown', () => {
    place.clientHeight = 0;
    const { scroller } = open();
    grown();
    expect(scroller.scrollTop).toBe(0);
  });

  it('jumps along when reduced motion is asked for', () => {
    vi.spyOn(prefersReducedMotion, 'current', 'get').mockReturnValue(true);
    const { scroller } = open();
    grown();
    grow(200);
    expect(scroller.scrollTop).toBe(900);
  });

  it('lets a person read back, also while it glides, until they are at the end again', () => {
    const { scroller, follow } = open();
    grown();
    grow(200);
    scroller.scrollTop = 650;
    run();
    expect([scroller.scrollTop, follow.on, follow.away]).toEqual([650, false, true]);
    grow(100);
    expect(scroller.scrollTop).toBe(650);
    scroller.scrollTop = 900;
    expect([follow.on, follow.away]).toEqual([false, true]);
    scroller.scrollTop = 990;
    expect([follow.on, follow.away]).toEqual([true, false]);
  });

  it('stays where something was opened, and offers the way back once the end is far', () => {
    const { scroller, follow } = open();
    grown();
    follow.leave();
    grow(40);
    expect([scroller.scrollTop, follow.away]).toEqual([700, false]);
    grow(100);
    expect([scroller.scrollTop, follow.away]).toEqual([700, true]);
    follow.toEnd();
    run();
    expect(scroller.scrollTop).toBeGreaterThan(839);
  });

  it('keeps what is read in place when older work comes in above it', async () => {
    const { scroller, follow, close } = open();
    grown();
    scroller.scrollTop = 100;
    const above = follow.above(Promise.resolve());
    place.scrollHeight += 500;
    await above;
    expect(scroller.scrollTop).toBe(600);
    close();
    scroller.scrollTop = 0;
    flushSync();
    expect(follow.on).toBe(false);
  });
});

it('knows the CLIs that tell what they do as they work', () => {
  const told = ['claude', 'codex', 'dsh', 'opencode'].filter((cli) =>
    tells({ cli } as AIMemberRow),
  );
  expect(told).toEqual(['claude', 'codex', 'dsh']);
});

describe('the words that a person means', () => {
  const page = `<div class="scroll">
    <div data-n="1"><h3>How to split</h3><p>By <b>heads</b>: the sum,\n shared.</p></div>
    <span>5 lines</span>
    <div data-n="2"><p>All pay <span class="chg">160</span><del class="old">90</del>.</p>
      <table><tbody>
        <tr><td>Bob</td><td>90</td><td>160</td></tr>
        <tr><td>Ann</td><td>70</td><td>160</td></tr>
      </tbody></table>
    </div>
  </div><p id="chat">Hello.</p>`;
  const root = () => one('.scroll');
  /** From the first place of some words to the end of others. */
  function range(from: string, to: string, nth = 0) {
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    const nodes: Text[] = [];
    while (walk.nextNode()) nodes.push(walk.currentNode as Text);
    const at = (words: string) => nodes.filter(({ data }) => data.includes(words));
    const [a, b] = [at(from)[from === to ? nth : 0], at(to)[nth]];
    const out = document.createRange();
    out.setStart(a, a.data.indexOf(from));
    out.setEnd(b, b.data.indexOf(to) + to.length);
    return out;
  }
  const quote = (from: string, to = from, nth = 0) => selected(range(from, to, nth))?.text;
  beforeEach(() => {
    document.body.innerHTML = page;
  });

  it('are read as they stand, over what is marked in them', () => {
    expect(quote('sum')).toBe('sum');
    expect(quote('By', 'shared.')).toBe('By heads: the sum, shared.');
    expect(wordsIn(thingAt(range('160', '160').startContainer)!).text).toBe('All pay 160.');
  });

  it('run on from one paragraph to the next, without what stands between two texts', () => {
    expect(quote('split', 'heads')).toBe('split By heads');
    const over = selected(range('shared', 'pay'))!;
    expect(over.text).toBe('shared. All pay');
    expect(stepOf(over)).toBe(1);
    expect(find(root(), 1, over.text)?.spots).toEqual(over.spots);
  });

  it('are a whole row for a figure that stands in the table twice', () => {
    expect(quote('70')).toBe('70');
    expect(quote('160', '160', 2)).toBe('Ann 70 160');
    expect(quote('Bob', '160', 1)).toBe('Bob 90 160');
  });

  it('end where the text ends, and are none outside of it', () => {
    expect(quote('Ann', 'Hello')).toBe('Ann 70 160');
    expect(quote('Hello')).toBeUndefined();
    expect(quote('5 lines')).toBeUndefined();
    expect(thingAt(one('#chat'))).toBeUndefined();
  });

  it('are found again in the text of their step, unless they are gone', () => {
    const { spots } = find(root(), 2, 'pay 160')!;
    expect(spots[0][0].data.slice(spots[0][1])).toBe('pay ');
    expect(find(root(), 2, 'heads')).toBeUndefined();
    expect(find(root(), 3, 'heads')).toBeUndefined();
  });

  describe('leave room beside them', () => {
    /** Draws a thing from 0 to 400, with a line for each list, 30 apart and 20 high, and its
     *  words at these places. */
    const drawn = (selector: string, ...places: [from: number, to: number][][]) => {
      const boxes = places.flatMap((line, i) =>
        line.map(([from, to]) => new DOMRect(from, i * 30, to - from, 20)),
      );
      vi.spyOn(Range.prototype, 'getClientRects').mockImplementation(
        () => boxes.splice(0, 1) as unknown as DOMRectList,
      );
      const thing = one(selector);
      thing.getBoundingClientRect = () => new DOMRect(0, 0, 400, places.length * 30);
      return thing;
    };
    afterEach(() => {
      vi.restoreAllMocks();
    });

    it('after the last word, by what stands on its line alone', () => {
      expect(roomBy(drawn('p', [[0, 390]], [[0, 100]]), 292)).toEqual({ left: 108, middle: 40 });
      expect(roomBy(drawn('p', [[0, 390]], [[0, 100]]), 293)).toEqual({ middle: 40 });
      expect(roomBy(drawn('p', [[0, 390]]), 20)).toEqual({ middle: 10 });
    });

    it('in a row where it is widest, clear of a cell that takes two lines', () => {
      const cells: [number, number][][] = [
        [
          [0, 90],
          [200, 230],
          [370, 390],
        ],
      ];
      expect(roomBy(drawn('tr', ...cells), 100)).toEqual({ left: 250, middle: 15 });
      expect(roomBy(drawn('tr', ...cells), 121)).toEqual({ middle: 15 });
      const two: [number, number][][] = [
        [
          [0, 180],
          [220, 260],
        ],
        [[10, 40]],
      ];
      expect(roomBy(drawn('tr', ...two), 100)).toEqual({ left: 280, middle: 30 });
    });

    it('but not in what scrolls sideways', () => {
      const code = document.createElement('pre');
      one('p').replaceWith(code);
      code.append(document.createElement('p'));
      code.firstElementChild!.append('make test');
      vi.spyOn(code, 'scrollWidth', 'get').mockReturnValue(500);
      vi.spyOn(code, 'clientWidth', 'get').mockReturnValue(400);
      expect(roomBy(drawn('pre p', [[0, 90]]), 20)).toEqual({ middle: 10 });
    });
  });
});
