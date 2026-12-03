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
let session: Storage;
const make = (
  options: { port?: Partial<Port>; items?: Item[]; modal?: (dialog: Element) => boolean } = {},
) => {
  const guide = new Guide(
    { ...port(), ...options.port },
    { storage, session, items: options.items ?? list, modal: options.modal },
  );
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
  session = memory();
  went.length = 0;
});

afterEach(() => {
  for (const guide of guides) if (guide.state.on) guide.close();
  guides = [];
  document.body.replaceChildren();
  vi.unstubAllGlobals();
  vi.useRealTimers();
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
    const demoPanel = new Panel(world, events, guide);
    const panel = document.querySelector<HTMLElement>('[data-demo=panel]')!;
    // No computer online to print a pairing link: it says so, and the page does not reload.
    expect(demoPanel.recover()).toBe(false);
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
    const label = () =>
      [...panel.querySelectorAll('button')].find((each) =>
        each.textContent?.startsWith('修复指引：'),
      )!;
    expect(label().textContent).toContain('（开）');
    // Closed by Escape in its own panel: the switch says so at once.
    press(key('all'), 'Escape');
    expect(guide.state.on).toBe(false);
    expect(label().textContent).toContain('（关）');
    expect(label().getAttribute('aria-pressed')).toBe('false');
  });
});

describe('the frame of a fix in a dialog', () => {
  /** Gives an element a box on the page, as a browser lays it out. */
  const at = (element: Element, x: number, y: number, w: number, h: number) => {
    element.getBoundingClientRect = () =>
      ({ x, y, width: w, height: h, left: x, top: y, right: x + w, bottom: y + h }) as DOMRect;
    return element;
  };

  it('frames a fix in a dialog whose markup stands in a scrolled column elsewhere', async () => {
    // As the invitation dialog: written inside the side column, which scrolls, and drawn in the
    // middle of the window, where the column is not.
    const side = at(document.createElement('aside'), 900, 0, 124, 700);
    side.setAttribute('style', 'overflow-x: auto; overflow-y: auto');
    const dialog = document.createElement('dialog');
    dialog.setAttribute('open', '');
    dialog.setAttribute('style', 'position: fixed; overflow-x: auto; overflow-y: auto');
    at(dialog, 250, 150, 400, 300);
    const target = at(document.createElement('div'), 300, 200, 120, 40);
    target.className = 'first';
    dialog.append(target);
    side.append(dialog);
    document.body.append(side);
    const guide = make();
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    guide.draw();
    const layer = document.querySelector<HTMLElement>('[data-demo=fix-guide-layer]')!;
    expect(layer.hidden).toBe(false);
    const frame = layer.querySelector<HTMLElement>('.sdfg-frame')!;
    expect([frame.style.left, frame.style.top, frame.style.width, frame.style.height]).toEqual([
      '294px',
      '194px',
      '132px',
      '52px',
    ]);
  });

  it('still keeps a frame inside the dialog’s own scrolled body', async () => {
    const dialog = document.createElement('dialog');
    dialog.setAttribute('open', '');
    dialog.setAttribute('style', 'position: fixed; overflow-x: auto; overflow-y: auto');
    at(dialog, 250, 150, 400, 100);
    const target = at(document.createElement('div'), 300, 200, 120, 200);
    target.className = 'first';
    dialog.append(target);
    document.body.append(dialog);
    const guide = make();
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    guide.draw();
    const frame = document.querySelector<HTMLElement>('.sdfg-frame')!;
    // Cut at the dialog's bottom edge (250, with 2 px of room), not at the target's own end.
    expect(frame.style.top).toBe('194px');
    expect(frame.style.height).toBe('58px');
  });
});

describe('the fix guide’s clicks', () => {
  it('waits until a control can take the click', async () => {
    const guide = make();
    const button = draw('<button class="first" disabled></button>') as HTMLButtonElement;
    const clicked = vi.fn();
    button.addEventListener('click', clicked);
    // The page enables it once it has what it acts on.
    setTimeout(() => (button.disabled = false), 150);
    const done = await guide.ctx(0).click(one('.first'), 2000);
    expect(done).toBe(true);
    expect(clicked).toHaveBeenCalledOnce();
  });

  it('gives up on a control that never becomes usable', async () => {
    const guide = make();
    const button = draw('<button class="first" disabled></button>');
    const clicked = vi.fn();
    button.addEventListener('click', clicked);
    expect(await guide.ctx(0).click(one('.first'), 300)).toBe(false);
    expect(clicked).not.toHaveBeenCalled();
  });
});

describe('the fix guide’s count', () => {
  it('counts the same total in the intro and on every item', async () => {
    const guide = make();
    expect(dock().textContent).toContain(`${list.length} 处修复和新增`);
    for (let i = 0; i < list.length; i++) {
      guide.go(i);
      await vi.waitFor(() => expect(guide.status).not.toBe('going'));
      expect(dock().querySelector('.sdfg-count')!.textContent).toBe(`${i + 1} / ${list.length}`);
      expect(dock().querySelectorAll('.sdfg-track i')).toHaveLength(list.length);
    }
  });
});

describe('the fix guide’s safety', () => {
  /** A page address whose reloads and assignments are only counted. */
  function address() {
    const at = Object.assign(new URL('http://demo.test/?demo=fresh#/groups'), {
      assign: vi.fn(),
      reload: vi.fn(),
    });
    vi.stubGlobal('location', at);
    return at;
  }

  it('reloads three times within 20 s on the way to one item, then stops', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const at = address();
    // A world other than the whole demo: every item first asks for it, by a reload.
    const guide = make({ port: { world: { mode: 'fresh' } as World } });
    for (let i = 0; i < 3; i++) {
      guide.go(0);
      expect(guide.status).toBe('reload');
    }
    expect(at.assign).toHaveBeenCalledTimes(3);
    guide.go(0);
    expect(guide.status).toBe('stuck');
    expect(at.assign).toHaveBeenCalledTimes(3);
    expect(dock().querySelector('.sdfg-status')!.textContent).toContain('页面刷新了几次');
    expect(key('again').textContent).toBe('再试一次');
  });

  it('counts the reloads again after 20 s', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const at = address();
    const guide = make({ port: { world: { mode: 'fresh' } as World } });
    for (let i = 0; i < 3; i++) guide.go(0);
    vi.setSystemTime(Date.now() + 21_000);
    guide.go(0);
    expect(guide.status).toBe('reload');
    expect(at.assign).toHaveBeenCalledTimes(4);
  });

  const rejoin: Item = {
    id: 'rejoin',
    group: 'account',
    title: { zh: '接回', en: 'Back' },
    note: { zh: '说明', en: 'Note' },
    need: { account: 'in' },
    go: async (ctx) => ctx.rejoin(),
    target: one('.rejoined'),
  };

  it('prints the pairing link once per visit of the item, not again after the reload', async () => {
    const recover = vi.fn(() => true);
    const guide = make({ port: { recover }, items: [rejoin] });
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('reload'));
    expect(recover).toHaveBeenCalledOnce();
    // The page opened again on the same visit: it waits for the link instead of printing another.
    const again = make({ port: { recover }, items: [rejoin] });
    // The page before the reload is gone: its guide stops (after the new one read the state).
    guide.close();
    await vi.waitFor(() => expect(again.status).toBe('looking'));
    expect(recover).toHaveBeenCalledOnce();
    // Picked again: a new visit, a new link.
    again.go(0);
    await vi.waitFor(() => expect(recover).toHaveBeenCalledTimes(2));
  });

  it('says why when no computer is online to print the link, and can try again', async () => {
    const recover = vi.fn(() => false);
    const guide = make({ port: { recover }, items: [rejoin] });
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('blocked'));
    expect(dock().querySelector('.sdfg-status')!.textContent).toContain('没有在线的电脑');
    guide.resolve();
    expect(guide.status).toBe('blocked');
    recover.mockReturnValue(true);
    key('again').click();
    await vi.waitFor(() => expect(guide.status).toBe('reload'));
    expect(recover).toHaveBeenCalledTimes(2);
  });

  it('moves its panel into an open modal dialog and back, keeping the focus', async () => {
    const guide = make({ modal: (dialog) => dialog.hasAttribute('open') });
    guide.go(0);
    key('next').focus();
    expect(document.activeElement).toBe(key('next'));
    const dialog = document.createElement('dialog');
    dialog.setAttribute('open', '');
    document.body.append(dialog);
    await vi.waitFor(() => expect(dock().parentElement).toBe(dialog));
    expect(document.activeElement).toBe(key('next'));
    dialog.remove();
    await vi.waitFor(() => expect(dock().parentElement).toBe(document.body));
    expect(document.activeElement).toBe(key('next'));
    expect(guide.state.at).toBe(0);
  });

  it('skips a fix whose lookup throws, without saying so four times a second', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const broken: Item = {
      ...list[0],
      go: undefined,
      target: () => {
        throw new Error('bad selector');
      },
    };
    const guide = make({ items: [broken] });
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('blocked'));
    await new Promise((resolve) => setTimeout(resolve, 600));
    expect(warn).toHaveBeenCalledOnce();
    expect(dock().querySelector('.sdfg-status')!.textContent).toContain('出了错');
    warn.mockRestore();
  });

  it('is the list only on a narrow screen, and draws no frame there', async () => {
    vi.stubGlobal('innerWidth', 500);
    draw('<p class="first"></p>');
    const guide = make();
    guide.go(0);
    await vi.waitFor(() => expect(guide.status).toBe('found'));
    guide.draw();
    const layer = document.querySelector<HTMLElement>('[data-demo=fix-guide-layer]')!;
    expect(layer.hidden).toBe(true);
    expect(dock().querySelector('h2')).toBeNull();
    expect(dock().querySelectorAll('h3')).toHaveLength(3);
    expect(dock().textContent).toContain('框和箭头要在更宽的屏幕上才显示');
    expect(dock().querySelector('[aria-current=step]')!.textContent).toContain('第一处');
    vi.stubGlobal('innerWidth', 1440);
    guide.draw();
    expect(layer.hidden).toBe(false);
  });

  it('leaves the page’s keys alone once closed', () => {
    const guide = make();
    guide.go(0);
    guide.close();
    const spy = vi.spyOn(guide, 'next');
    press(document.body, 'ArrowRight');
    expect(spy).not.toHaveBeenCalled();
    expect(guide.state.at).toBe(0);
  });
});
