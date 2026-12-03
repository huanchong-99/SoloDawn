// The fix guide over the demo: on the first visit it introduces itself; it opens an item, frames
// its fix and captions it, or points at the step still missing and can take it; it steps on and
// back around the list, remembers where it was across a reload, and closes on Escape; the arrow
// keys step unless the person is typing or choosing on the page; the list opens any item; and the
// demo panel shows its entry beside its own button and its switch in the sheet.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { prefs } from '../../src/lib/prefs.svelte';
import type { Director } from './director';
import type { Events } from './events';
import { Guide, type Port } from './guide';
import { one } from './guide-find';
import type { Item } from './guide-items';
import { Panel } from './panel';
import type { World } from './world';

/** A Storage kept in memory. */
function memory(): Storage {
  const map = new Map<string, string>();
  return {
    get length() {
      return map.size;
    },
    clear: () => map.clear(),
    getItem: (key) => map.get(key) ?? null,
    key: (i) => [...map.keys()][i] ?? null,
    removeItem: (key) => void map.delete(key),
    setItem: (key, value) => void map.set(key, String(value)),
  };
}

/** Adds a part to the page that takes room, as the client draws it. */
function draw(html: string) {
  const host = document.createElement('div');
  host.innerHTML = html;
  const made = host.firstElementChild!;
  made.getBoundingClientRect = () =>
    ({
      x: 300,
      y: 200,
      width: 120,
      height: 40,
      left: 300,
      top: 200,
      right: 420,
      bottom: 240,
    }) as DOMRect;
  document.body.append(made);
  return made;
}

const port = (): Port => ({
  world: { mode: 'full' } as World,
  director: { tasksOf: () => [] } as unknown as Director,
  events: { minaAsks: vi.fn() } as unknown as Events,
  recover: vi.fn(),
});

const went: string[] = [];
const list: Item[] = [
  {
    id: 'one',
    group: 'chat',
    finding: '8',
    title: { zh: '第一处', en: 'The first' },
    note: { zh: '说明一', en: 'Note one' },
    need: { account: 'in' },
    go: async () => void went.push('one'),
    target: one('.first'),
  },
  {
    id: 'two',
    group: 'secretary',
    title: { zh: '第二处', en: 'The second' },
    note: { zh: '说明二', en: 'Note two' },
    need: { account: 'in' },
    go: async () => void went.push('two'),
    target: one('.second'),
    preps: [
      {
        target: one('.before'),
        say: { zh: '先点这里', en: 'Press this first' },
        act: {
          label: { zh: '替我点', en: 'Press it for me' },
          run: () => void draw('<p class="second"></p>'),
        },
      },
    ],
  },
  {
    id: 'three',
    group: 'account',
    title: { zh: '第三处', en: 'The third' },
    note: { zh: '说明三', en: 'Note three' },
    need: { account: 'in' },
    target: one('.third'),
  },
];

let storage: Storage;
let guides: Guide[] = [];
const make = () => {
  const guide = new Guide(port(), { storage, session: memory(), items: list });
  guides.push(guide);
  return guide;
};
const dock = () => document.querySelector<HTMLElement>('[data-demo=fix-guide]')!;
const key = (name: string) => dock().querySelector<HTMLButtonElement>(`[data-key="${name}"]`)!;
const press = (target: EventTarget, name: string) =>
  target.dispatchEvent(
    new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }),
  );

beforeEach(() => {
  prefs.lang = 'zh-CN';
  storage = memory();
  went.length = 0;
});

afterEach(() => {
  for (const guide of guides) if (guide.state.on) guide.close();
  guides = [];
  document.body.replaceChildren();
});

describe('the fix guide', () => {
  it('introduces itself on the first visit, without moving the page', () => {
    const guide = make();
    expect(dock().getAttribute('role')).toBe('region');
    expect(dock().textContent).toContain('3 处修复和新增');
    expect(key('start').textContent).toBe('从第 1 条开始');
    expect(guide.pill().hidden).toBe(true);
    expect(went).toEqual([]);
  });

  it('opens an item, frames its fix and captions it with its number and finding', async () => {
    const guide = make();
    draw('<p class="first"></p>');
    key('start').click();
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    expect(went).toEqual(['one']);
    expect(guide.elements.map((each) => each.className)).toEqual(['first']);
    const layer = document.querySelector('[data-demo=fix-guide-layer]')!;
    expect(layer.getAttribute('aria-hidden')).toBe('true');
    expect(layer.querySelector('.sdfg-tab')!.textContent).toBe('#1');
    expect(layer.querySelector('.sdfg-caption')!.textContent).toBe('第一处发现 #8');
    expect(dock().querySelector('h2')!.textContent).toBe('第一处');
    expect(dock().textContent).toContain('1 / 3');
  });

  it('points at the step still missing, and takes it when asked', async () => {
    const guide = make();
    draw('<button class="before"></button>');
    guide.go(1);
    await vi.waitFor(() => expect(guide.status).toBe('prep'));
    expect(guide.elements.map((each) => each.className)).toEqual(['before']);
    expect(dock().querySelector('.sdfg-todo')!.textContent).toBe('先点这里');
    key('act').click();
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    expect(guide.elements.map((each) => each.className)).toEqual(['second']);
  });

  it('says so when the fix is not on the page', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      const guide = make();
      guide.go(2);
      await vi.waitFor(() => expect(guide.status).toBe('looking'));
      vi.setSystemTime(Date.now() + 7000);
      guide.resolve();
      expect(guide.status).toBe('missing');
      expect(key('again').textContent).toBe('再试一次');
    } finally {
      vi.useRealTimers();
    }
  });

  it('steps around the ends of the list, and resumes there after a reload', async () => {
    const guide = make();
    guide.go(0);
    guide.prev();
    expect(guide.state.at).toBe(2);
    guide.next();
    expect(guide.state.at).toBe(0);
    guide.next();
    await vi.waitFor(() => expect(went.at(-1)).toBe('two'));
    guide.close();
    went.length = 0;
    const again = make();
    expect(again.state).toMatchObject({ on: false, at: 1, view: 'item' });
    again.open();
    await vi.waitFor(() => expect(went).toEqual(['two']));
  });

  it('closes on Escape and leaves its entry point behind', () => {
    const guide = make();
    press(key('all'), 'Escape');
    expect(guide.state.on).toBe(false);
    expect(document.querySelector('[data-demo=fix-guide]')).toBeNull();
    expect(guide.pill().hidden).toBe(false);
    expect(guide.pill().getAttribute('aria-pressed')).toBe('false');
    expect(JSON.parse(storage.getItem('sd-demo-fix-guide')!).on).toBe(false);
  });

  it('steps with the arrow keys, unless the person is typing on the page', async () => {
    const guide = make();
    guide.go(0);
    press(document.body, 'ArrowRight');
    expect(guide.state.at).toBe(1);
    const field = draw('<input />');
    press(field, 'ArrowRight');
    expect(guide.state.at).toBe(1);
    press(key('next'), 'ArrowLeft');
    expect(guide.state.at).toBe(0);
    press(document.body, 'Escape');
    expect(guide.state.on).toBe(false);
  });

  it('lists every fix by group, the current one marked, and opens any of them', async () => {
    const guide = make();
    guide.go(1);
    key('list').click();
    const heads = [...dock().querySelectorAll('h3')].map((each) => each.firstChild!.textContent);
    expect(heads).toEqual(['对话与黑板', '秘书与卡片', '账号与引导']);
    expect(dock().querySelector('[aria-current=step]')!.textContent).toContain('第二处');
    expect(dock().querySelector('h3:last-of-type .sdfg-new')).not.toBeNull();
    key('row-2').click();
    expect(guide.state).toMatchObject({ at: 2, view: 'item' });
  });

  it('speaks English when the client does', async () => {
    prefs.lang = 'en';
    const guide = make();
    expect(key('start').textContent).toBe('Start with the first');
    draw('<p class="first"></p>');
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    expect(dock().querySelector('h2')!.textContent).toBe('The first');
    expect(dock().textContent).toContain('Finding #8');
  });

  it('can be made small and expanded again', () => {
    const guide = make();
    guide.go(0);
    key('min').click();
    expect(dock().querySelector('.sdfg-min')).not.toBeNull();
    key('next').click();
    expect(guide.state.at).toBe(1);
    key('expand').click();
    expect(dock().querySelector('h2')!.textContent).toBe('第二处');
  });
});

describe('the demo panel with the fix guide', () => {
  const world = {
    mode: 'full',
    pace: 1,
    groups: () => [],
    find: () => undefined,
  } as unknown as World;
  const events = {
    unpaired: () => undefined,
    computers: () => [],
    movable: () => false,
  } as unknown as Events;

  it('shows the guide’s entry beside its button and its switch in the sheet', () => {
    const guide = make();
    guide.close();
    new Panel(world, events, guide);
    const panel = document.querySelector<HTMLElement>('[data-demo=panel]')!;
    expect(panel.contains(guide.pill())).toBe(true);
    expect(guide.pill().textContent).toBe('修复指引3');
    const open = [...panel.querySelectorAll('button')].find((each) => each.textContent === '演示')!;
    open.click();
    const toggle = [...panel.querySelectorAll('button')].find((each) =>
      each.textContent?.startsWith('修复指引：'),
    )!;
    expect(toggle.getAttribute('aria-pressed')).toBe('false');
    toggle.click();
    expect(guide.state.on).toBe(true);
    expect(dock()).not.toBeNull();
  });
});
