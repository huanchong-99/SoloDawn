import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
// The tests load it afresh. Loaded here first, it is compiled before a test's time limit runs.
import './jump';
import type { HumanMemberRow, Row, TaskRow } from './proto';

let reducedMotion: boolean;

async function load() {
  vi.resetModules();
  return import('./jump');
}

beforeEach(() => {
  reducedMotion = false;
  document.body.innerHTML = '';
  history.replaceState(null, '', '#/');
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() {
      return query === '(prefers-reduced-motion: reduce)' && reducedMotion;
    },
    addEventListener() {},
    removeEventListener() {},
  }));
});

afterEach(() => {
  document.body.innerHTML = '';
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('jumpToMessage', () => {
  it('prevents default navigation even when the target message is not in the DOM', async () => {
    const { jumpToMessage } = await load();
    const empty = document.body.appendChild(document.createElement('div'));
    empty.id = '';
    const unprefixed = document.body.appendChild(document.createElement('div'));
    unprefixed.id = 'card-1';
    const emptyScroll = vi.fn();
    const unprefixedScroll = vi.fn();
    empty.scrollIntoView = emptyScroll;
    unprefixed.scrollIntoView = unprefixedScroll;

    const event = new MouseEvent('click', { cancelable: true });
    jumpToMessage(event, 'card-1', 'approval');

    expect(event.defaultPrevented).toBe(true);
    expect(emptyScroll).not.toHaveBeenCalled();
    expect(unprefixedScroll).not.toHaveBeenCalled();
    expect(unprefixed.hasAttribute('tabindex')).toBe(false);
  });

  it('scrolls smoothly by default and focuses the first enabled button for non-decision kinds', async () => {
    const { jumpToMessage } = await load();
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-ap-1';
    el.innerHTML =
      '<input value="ignored" /><button disabled>Disabled</button><button>Approve</button>';
    const scroll = vi.fn();
    el.scrollIntoView = scroll;
    const approve = el.querySelectorAll('button')[1];
    const buttonFocus = vi.spyOn(approve, 'focus');
    const elFocus = vi.spyOn(el, 'focus');

    const event = new MouseEvent('click', { cancelable: true });
    jumpToMessage(event, 'ap-1', 'approval');

    expect(event.defaultPrevented).toBe(true);
    expect(scroll).toHaveBeenCalledExactlyOnceWith({ behavior: 'smooth', block: 'center' });
    expect(buttonFocus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true });
    expect(elFocus).not.toHaveBeenCalled();
    expect(el.hasAttribute('tabindex')).toBe(false);
    expect(document.activeElement).toBe(approve);
  });

  it('marks the card a jump from the waiting strip lands on for 1.6 s, and no other', async () => {
    vi.useFakeTimers();
    const { jumpToMessage } = await load();
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-ap-1';
    el.scrollIntoView = vi.fn();
    const bar = document.body.appendChild(document.createElement('nav'));
    bar.className = 'needbar';
    const link = bar.appendChild(document.createElement('a'));
    const elsewhere = document.body.appendChild(document.createElement('a'));
    const click = (from: Element) => {
      from.addEventListener('click', (event) => jumpToMessage(event, 'ap-1', 'approval'), {
        once: true,
      });
      from.dispatchEvent(new MouseEvent('click', { cancelable: true }));
    };

    click(elsewhere);
    expect(el.hasAttribute('data-landing')).toBe(false);
    click(link);
    expect(el.hasAttribute('data-landing')).toBe(true);
    vi.advanceTimersByTime(1599);
    expect(el.hasAttribute('data-landing')).toBe(true);
    vi.advanceTimersByTime(1);
    expect(el.hasAttribute('data-landing')).toBe(false);
    click(elsewhere);
    expect(el.hasAttribute('data-landing')).toBe(false);
    vi.useRealTimers();
  });

  it('gives a second mark within 1.6 s its full time', async () => {
    vi.useFakeTimers();
    const { jumpToMessage } = await load();
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-ap-2';
    el.scrollIntoView = vi.fn();
    const bar = document.body.appendChild(document.createElement('nav'));
    bar.className = 'needbar';
    const link = bar.appendChild(document.createElement('a'));
    const click = (from: Element, id: string) => {
      from.addEventListener('click', (event) => jumpToMessage(event, id, 'approval'), {
        once: true,
      });
      from.dispatchEvent(new MouseEvent('click', { cancelable: true }));
    };

    click(link, 'ap-2');
    expect(el.dataset.landing).toBe('1');
    vi.advanceTimersByTime(1000);
    click(link, 'ap-2');
    expect(el.dataset.landing).toBe('2');
    vi.advanceTimersByTime(1000);
    expect(el.dataset.landing).toBe('2');
    vi.advanceTimersByTime(600);
    expect(el.hasAttribute('data-landing')).toBe(false);

    vi.useRealTimers();
  });

  it('uses auto scrolling under reduced motion and focuses enabled inputs or textareas for decisions', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-dc-1';
    el.innerHTML = '<button>Option</button><input disabled /><textarea></textarea>';
    const scroll = vi.fn();
    el.scrollIntoView = scroll;
    const textarea = el.querySelector('textarea')!;
    const areaFocus = vi.spyOn(textarea, 'focus');
    const elFocus = vi.spyOn(el, 'focus');

    const event = new MouseEvent('click', { cancelable: true });
    jumpToMessage(event, 'dc-1', 'decision');

    expect(event.defaultPrevented).toBe(true);
    expect(scroll).toHaveBeenCalledExactlyOnceWith({ behavior: 'auto', block: 'center' });
    expect(areaFocus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true });
    expect(elFocus).not.toHaveBeenCalled();
    expect(el.hasAttribute('tabindex')).toBe(false);
    expect(document.activeElement).toBe(textarea);
  });

  it('falls back to focusing the message element with tabIndex -1 when no control is enabled', async () => {
    const { jumpToMessage } = await load();
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-sum-1';
    el.innerHTML = '<button disabled>Done</button>';
    const scroll = vi.fn();
    el.scrollIntoView = scroll;
    const elFocus = vi.spyOn(el, 'focus');

    const event = new MouseEvent('click', { cancelable: true });
    jumpToMessage(event, 'sum-1');

    expect(event.defaultPrevented).toBe(true);
    expect(scroll).toHaveBeenCalledExactlyOnceWith({ behavior: 'smooth', block: 'center' });
    expect(el.tabIndex).toBe(-1);
    expect(el.getAttribute('tabindex')).toBe('-1');
    expect(elFocus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true });
    expect(document.activeElement).toBe(el);
  });

  it("opens the thread of a task's card and focuses its line", async () => {
    const { jumpToMessage } = await load();
    const el = document.body.appendChild(document.createElement('article'));
    el.id = 'm-task-1';
    el.innerHTML =
      '<button>Menu</button><details><summary>Other</summary></details>' +
      '<details class="thread-fold"><summary>Thread</summary></details>';
    const scroll = vi.fn();
    el.scrollIntoView = scroll;
    jumpToMessage(new MouseEvent('click'), 'task-1', 'mention');
    expect(scroll.mock.calls).toEqual([[{ behavior: 'auto', block: 'center' }]]);
    expect([...el.querySelectorAll('details')].map((each) => each.open)).toEqual([false, true]);
    expect(document.activeElement?.textContent).toBe('Thread');
    jumpToMessage(new MouseEvent('click'), 'task-1', 'mention');
    expect(scroll.mock.calls[1]).toEqual([{ behavior: 'smooth', block: 'center' }]);
  });
});

describe('jumpToMessage in the main line', () => {
  // The main line's layout: a reversed scroller 600 px high whose line is `height` px, with the
  // message's top `at` px below the line's top. The scroller ends where the line ends.
  function line(at: number, height = 3000) {
    document.body.innerHTML =
      '<div class="scroller"><div class="line"><article id="m-x-1"></article></div></div>';
    const scroller = document.querySelector<HTMLElement>('.scroller')!;
    const content = scroller.firstElementChild as HTMLElement;
    const el = content.firstElementChild as HTMLElement;
    const layout = { at, height, top: 0 };
    const sized = (node: HTMLElement, props: Record<string, () => number>) => {
      for (const [name, get] of Object.entries(props))
        Object.defineProperty(node, name, { configurable: true, get });
    };
    sized(scroller, {
      clientHeight: () => 600,
      scrollHeight: () => layout.height,
      scrollTop: () => layout.top,
    });
    sized(content, { offsetTop: () => 0, offsetHeight: () => layout.height });
    sized(el, { offsetTop: () => layout.at, offsetHeight: () => 100 });
    const scrollTo = vi.fn(({ top }: ScrollToOptions) => {
      layout.top = top!;
    });
    scroller.scrollTo = scrollTo as unknown as HTMLElement['scrollTo'];
    return { scroller, el, layout, scrollTo };
  }

  // The ResizeObserver of the line: what it calls back, and whether it still observes.
  let sizes: { changed: () => void; observed: Element[] };
  beforeEach(() => {
    sizes = { changed: () => {}, observed: [] };
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(changed: () => void) {
          sizes.changed = changed;
        }
        observe(el: Element) {
          sizes.observed.push(el);
        }
        disconnect() {
          sizes.observed = [];
        }
      },
    );
  });

  it('scrolls the message to the middle, smoothly, and turns the browser anchoring off', async () => {
    const { jumpToMessage } = await load();
    const { scroller, el, scrollTo } = line(1000);
    const scroll = vi.fn();
    el.scrollIntoView = scroll;
    jumpToMessage(new MouseEvent('click'), 'x-1');
    // Its top 250 px below the scroller's top: 600 - 250 - (3000 - 1000).
    expect(scrollTo.mock.calls).toEqual([[{ top: -1650, behavior: 'smooth' }]]);
    expect(scroll).not.toHaveBeenCalled();
    expect(scroller.style.overflowAnchor).toBe('none');
    expect(sizes.observed).toEqual([scroller.firstElementChild]);
    expect(document.activeElement).toBe(el);
  });

  it('keeps the message in place as the line grows below and above it', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { layout, scrollTo } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.height += 500;
    sizes.changed();
    layout.height += 700;
    layout.at += 700;
    sizes.changed();
    expect(scrollTo.mock.calls.map(([options]) => options)).toEqual([
      { top: -1650, behavior: 'auto' },
      { top: -2150, behavior: 'auto' },
    ]);
  });

  // Its first call, in the first frame of the jump.
  it('leaves a smooth jump on its way while the line has not moved the message', async () => {
    const { jumpToMessage } = await load();
    const { scrollTo } = line(1000);
    scrollTo.mockImplementation(() => {});
    jumpToMessage(new MouseEvent('click'), 'x-1');
    sizes.changed();
    expect(scrollTo.mock.calls).toEqual([[{ top: -1650, behavior: 'smooth' }]]);
  });

  it('keeps the message where it was before its thread opened', async () => {
    const { jumpToMessage } = await load();
    const { el, layout, scrollTo } = line(1000);
    el.innerHTML = '<details class="thread-fold"><summary>Thread</summary></details>';
    Object.defineProperty(el, 'offsetHeight', { configurable: true, value: 100 });
    const open = Object.getOwnPropertyDescriptor(HTMLDetailsElement.prototype, 'open')!;
    vi.spyOn(el.querySelector('details')!, 'open', 'set').mockImplementation(function (
      this: HTMLDetailsElement,
      value: boolean,
    ) {
      open.set!.call(this, value);
      layout.height += 400;
      Object.defineProperty(el, 'offsetHeight', { configurable: true, value: 500 });
    });
    jumpToMessage(new MouseEvent('click'), 'x-1');
    // The top of the closed card in the middle, 250 px down: 600 - 250 - (3400 - 1000).
    expect(scrollTo.mock.calls).toEqual([[{ top: -2050, behavior: 'auto' }]]);
    sizes.changed();
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });

  it('puts the message back at once, also while the smooth scroll of the jump is on its way', async () => {
    const { jumpToMessage } = await load();
    const { layout, scrollTo } = line(1000);
    scrollTo.mockImplementation(() => {});
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.top = -900;
    layout.height += 500;
    sizes.changed();
    expect(scrollTo.mock.lastCall).toEqual([{ top: -2150, behavior: 'auto' }]);
  });

  it('does not hold a message the jump puts at the end of the line', async () => {
    const { jumpToMessage } = await load();
    const { scroller, scrollTo } = line(2950);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    expect(scrollTo.mock.calls).toEqual([[{ top: 0, behavior: 'smooth' }]]);
    expect([scroller.style.overflowAnchor, sizes.observed]).toEqual(['', []]);
  });

  // A scroll by Space, Tab to a control out of view, the scrollbar, assistive technology or find.
  // The jump's scroll is to -1650; a scroll within a pixel of it is the jump's own.
  it.each([-1300, -1648, -1652])(
    'lets the message go on a scroll to %i that is not its own, once the jump has landed',
    async (away) => {
      const { jumpToMessage } = await load();
      const { scroller, layout, scrollTo } = line(1000);
      scrollTo.mockImplementation(() => {});
      jumpToMessage(new MouseEvent('click'), 'x-1');
      const scroll = (top: number) => {
        layout.top = top;
        scroller.dispatchEvent(new Event('scroll'));
      };
      scroll(-900);
      expect(scroller.style.overflowAnchor).toBe('none');
      scroll(-1649);
      scroll(-1651);
      expect(scroller.style.overflowAnchor).toBe('none');
      scroll(away);
      expect([scroller.style.overflowAnchor, sizes.observed]).toEqual(['', []]);
    },
  );

  it('keeps the message on its own scroll that a growth of the line overtook', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { scroller, layout } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.height += 1400;
    scroller.dispatchEvent(new Event('scroll'));
    expect(scroller.style.overflowAnchor).toBe('none');
  });

  // The line, at its top, grows below the message: the browser keeps its top, and the message.
  it('keeps the message on a scroll that leaves it in place', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { scroller, layout } = line(50);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.height += 1400;
    layout.top -= 1400;
    scroller.dispatchEvent(new Event('scroll'));
    expect(scroller.style.overflowAnchor).toBe('none');
    // Its top two pixels off `y` is not in place.
    layout.top += 2;
    scroller.dispatchEvent(new Event('scroll'));
    expect(scroller.style.overflowAnchor).toBe('');
  });

  it('lets the message go on a scroll that is not its own after an instant jump', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { scroller, layout } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.height += 500;
    sizes.changed();
    scroller.dispatchEvent(new Event('scroll'));
    expect(scroller.style.overflowAnchor).toBe('none');
    layout.top += 300;
    scroller.dispatchEvent(new Event('scroll'));
    expect(scroller.style.overflowAnchor).toBe('');
  });

  it('keeps a message the line cannot bring to the middle where the jump put it', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { layout, scrollTo } = line(50);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    // The line's top: 3000 - 600. Messages before it then make room above.
    layout.height += 1000;
    layout.at += 1000;
    sizes.changed();
    layout.height += 300;
    sizes.changed();
    // 600 - 50 - (4300 - 1050), not the middle.
    expect(scrollTo.mock.calls.map(([options]) => options.top)).toEqual([-2400, -2700]);
  });

  it.each([
    ['wheel', new WheelEvent('wheel')],
    ['touchmove', new Event('touchmove')],
  ])(
    'lets the message go when the person scrolls during the smooth scroll (%s)',
    async (_, event) => {
      const { jumpToMessage } = await load();
      const { scroller, scrollTo } = line(1000);
      jumpToMessage(new MouseEvent('click'), 'x-1');
      scroller.dispatchEvent(event);
      expect(scroller.style.overflowAnchor).toBe('');
      expect(sizes.observed).toEqual([]);
      scroller.dispatchEvent(event);
      expect(scrollTo).toHaveBeenCalledTimes(1);
    },
  );

  it('keeps the message, once landed, while the person clicks or types in it', async () => {
    const { jumpToMessage } = await load();
    reducedMotion = true;
    const { scroller } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    scroller.dispatchEvent(new Event('pointerdown'));
    scroller.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    expect(scroller.style.overflowAnchor).toBe('none');
  });

  it.each([
    ['a press on the scrollbar', new Event('pointerdown')],
    ['Space', new KeyboardEvent('keydown', { key: ' ', bubbles: true })],
    ['PageDown', new KeyboardEvent('keydown', { key: 'PageDown', bubbles: true })],
  ])('lets the message go on %s during the smooth scroll of the jump', async (_, event) => {
    const { jumpToMessage } = await load();
    const { scroller, scrollTo } = line(1000);
    scrollTo.mockImplementation(() => {});
    jumpToMessage(new MouseEvent('click'), 'x-1');
    for (const key of ['a', 'BrowserHome', 'EndCall']) {
      scroller.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
    }
    expect(scroller.style.overflowAnchor).toBe('none');
    scroller.dispatchEvent(event);
    expect([scroller.style.overflowAnchor, sizes.observed]).toEqual(['', []]);
  });

  it('listens for the wheel and touch without blocking the scroll', async () => {
    const { jumpToMessage } = await load();
    const { scroller } = line(1000);
    const add = vi.spyOn(scroller, 'addEventListener');
    jumpToMessage(new MouseEvent('click'), 'x-1');
    const passive = add.mock.calls
      .filter(([type]) => type === 'wheel' || type === 'touchmove')
      .map(([type, , options]) => [type, options]);
    expect(passive).toEqual([
      ['wheel', { passive: true }],
      ['touchmove', { passive: true }],
    ]);
  });

  // The scroller of a message let go no longer concerns the hold of the next one, on another.
  it.each([
    ['wheel', new WheelEvent('wheel'), false],
    ['touchmove', new Event('touchmove'), false],
    ['a press on the scrollbar', new Event('pointerdown'), false],
    ['Space', new KeyboardEvent('keydown', { key: ' ', bubbles: true }), false],
    ['a scroll', new Event('scroll'), true],
  ])('keeps the hold of a message when a scroller let go gets %s', async (_, event, landed) => {
    const { jumpToMessage } = await load();
    reducedMotion = landed;
    const { scroller: before } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    const { scroller, layout, scrollTo } = line(1000);
    scrollTo.mockImplementation(() => {});
    jumpToMessage(new MouseEvent('click'), 'x-1');
    layout.top = -300;
    before.dispatchEvent(event);
    expect(scroller.style.overflowAnchor).toBe('none');
    expect(sizes.observed).toEqual([scroller.firstElementChild]);
  });

  it('lets the message go when it is released, gone, or another is jumped to', async () => {
    const { jumpToMessage, release } = await load();
    const { scroller, el, scrollTo } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    release();
    expect([scroller.style.overflowAnchor, sizes.observed]).toEqual(['', []]);

    jumpToMessage(new MouseEvent('click'), 'x-1');
    el.remove();
    sizes.changed();
    expect([scroller.style.overflowAnchor, sizes.observed]).toEqual(['', []]);
    expect(scrollTo).toHaveBeenCalledTimes(2);

    const { scroller: next } = line(1000);
    jumpToMessage(new MouseEvent('click'), 'x-1');
    const first = sizes.changed;
    jumpToMessage(new MouseEvent('click'), 'x-1');
    expect(sizes.changed).not.toBe(first);
    expect(sizes.observed).toEqual([next.firstElementChild]);
  });
});

describe('jumpToMessage to the board', () => {
  async function loadBoardEnv() {
    vi.resetModules();
    const [jump, groups, routeMod, mockMod, proto, svelte, boardLib, taskEntryMod] =
      await Promise.all([
        import('./jump'),
        import('./groups.svelte'),
        import('./route.svelte'),
        import('./mock'),
        import('./proto'),
        import('svelte'),
        import('./board'),
        import('../components/board/TaskEntry.svelte'),
      ]);
    const row = <T extends Row = Row>(name: string, changes: object = {}) =>
      ({ ...proto.decode(proto.Row, mockMod.goldens[name]), ...changes }) as T;

    const owner = row<HumanMemberRow>('row-member-human');
    const home = new groups.Home({ user: owner.user, sign: () => new Promise(() => {}) });
    const group = new groups.Group(home, owner.g);
    home.groups = [group];
    groups.homes.push(home);
    group.apply([row('row-group'), owner, row('row-member-ai')]);
    return {
      ...jump,
      ...routeMod,
      ...svelte,
      ...boardLib,
      TaskEntry: taskEntryMod.default,
      group,
      row,
    };
  }

  function makeBoardNode(tag = 'div') {
    const node = document.createElement(tag);
    node.scrollIntoView = vi.fn();
    return node;
  }

  it('opens .archived, #req-<id> .chev, and #b-<taskId> .row-btn, then focuses Approve on #b-<msgId>', async () => {
    const env = await loadBoardEnv();
    const req = env.row('row-req', { id: 'req-1', num: 3 });
    const task = env.row('row-task', { id: 't-1', req: 'req-1', num: 1 });
    const baseAp = env.row('row-msg-approval-pending') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'approval' }
    >;
    env.group.apply([
      req,
      task,
      { ...baseAp, id: 'ap-1', thread: 't-1', body: { ...baseAp.body, task: 't-1' } },
    ]);

    // Stale chat node in DOM must not be targeted instead of `#b-ap-1`.
    const stale = document.body.appendChild(makeBoardNode());
    stale.id = 'm-ap-1';
    const staleBtn = stale.appendChild(document.createElement('button'));

    const board = document.body.appendChild(makeBoardNode());
    board.className = 'board';
    const archBtn = board.appendChild(document.createElement('button'));
    archBtn.className = 'archived';
    archBtn.setAttribute('aria-expanded', 'false');

    let approveBtn: HTMLButtonElement | undefined;
    let trayFocused = false;
    archBtn.addEventListener('click', () => {
      archBtn.setAttribute('aria-expanded', 'true');
      const sec = board.appendChild(makeBoardNode('section'));
      sec.id = 'req-req-1';
      const head = sec.appendChild(makeBoardNode('header'));
      head.className = 'sec-head';
      const chev = head.appendChild(document.createElement('button'));
      chev.className = 'chev';
      chev.setAttribute('aria-expanded', 'false');
      chev.addEventListener('click', () => {
        chev.setAttribute('aria-expanded', 'true');
        const foldBtn = sec.appendChild(document.createElement('button'));
        foldBtn.className = 'fold-btn';
        foldBtn.setAttribute('aria-expanded', 'false');
        foldBtn.addEventListener('click', () => {
          foldBtn.setAttribute('aria-expanded', 'true');
          const taskEntry = sec.appendChild(makeBoardNode());
          taskEntry.id = 'b-t-1';
          const rowBtn = taskEntry.appendChild(document.createElement('button'));
          rowBtn.className = 'row-btn';
          rowBtn.setAttribute('aria-expanded', 'false');
          rowBtn.addEventListener('click', () => {
            rowBtn.setAttribute('aria-expanded', 'true');
            const tray = taskEntry.appendChild(makeBoardNode());
            tray.className = 'tray';
            tray.tabIndex = -1;
            const trayCard = tray.appendChild(makeBoardNode('section'));
            trayCard.className = 'card';
            void env.tick().then(() => {
              trayFocused = true;
              tray.focus({ preventScroll: true });
            });
          });
          const card = sec.appendChild(makeBoardNode('li'));
          card.id = 'b-ap-1';
          approveBtn = card.appendChild(document.createElement('button'));
          approveBtn.textContent = 'Approve';
        });
      });
    });

    const ev = new MouseEvent('click', { cancelable: true });
    env.jumpToMessage(ev, 'ap-1', 'approval');
    expect(ev.defaultPrevented).toBe(true);
    expect(location.hash).toBe(`#/groups/${env.group.g}/board/3`);

    await vi.waitFor(() => {
      expect(trayFocused).toBe(true);
      expect(document.activeElement).toBe(approveBtn);
    });
    expect(document.activeElement).not.toBe(staleBtn);
    expect(env.route.page).toBe('board');
  });

  it('opens General #req-<g> with a real TaskEntry, focuses decision/task/thread targets', async () => {
    const env = await loadBoardEnv();
    const task = env.row<TaskRow>('row-task', {
      id: 't-gen',
      req: undefined,
      num: 2,
      thread: { count: 1, rounds: 0 },
    });
    const baseDc = env.row('row-msg-decision-pending') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'decision' }
    >;
    const baseReply = env.row('row-msg-text') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'text' }
    >;
    const baseTaskMsg = env.row('row-msg-task') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'task' }
    >;
    env.group.apply([
      task,
      { ...baseDc, id: 'dc-1', thread: 't-gen', body: { ...baseDc.body, task: 't-gen' } },
      { ...baseTaskMsg, id: 'tm-1', body: { task: 't-gen' } },
      { ...baseReply, id: 'rep-1', thread: 't-gen', main: false },
    ]);

    const board = document.body.appendChild(makeBoardNode());
    board.className = 'board';
    const sec = board.appendChild(makeBoardNode('section'));
    sec.id = `req-${env.group.g}`;
    const head = sec.appendChild(makeBoardNode('header'));
    head.className = 'sec-head';
    const chev = head.appendChild(document.createElement('button'));
    chev.className = 'chev';
    chev.setAttribute('aria-expanded', 'false');

    let dcInput: HTMLInputElement | undefined;
    let mounted: Record<string, never> | undefined;
    chev.addEventListener('click', () => {
      chev.setAttribute('aria-expanded', 'true');
      const host = sec.appendChild(makeBoardNode());
      mounted = env.mount(env.TaskEntry, {
        target: host,
        props: {
          group: env.group,
          item: { task, view: env.taskLine(env.group, task) },
        },
      }) as Record<string, never>;
      env.flushSync();
      const dcSlot = sec.appendChild(makeBoardNode('li'));
      dcSlot.id = 'b-dc-1';
      dcInput = dcSlot.appendChild(document.createElement('input'));
    });

    env.jumpToMessage(new MouseEvent('click'), 'dc-1', 'decision');
    expect(location.hash).toBe(`#/groups/${env.group.g}/board`);
    await vi.waitFor(() => {
      expect(sec.querySelector('#b-t-gen .row-btn')?.getAttribute('aria-expanded')).toBe('true');
      expect(document.activeElement).toBe(dcInput);
    });

    // Jumping to `tm-1` (`kind: 'task'`) focuses the opened tray card's `.thread-fold > summary`.
    env.jumpToMessage(new MouseEvent('click'), 'tm-1', 'task');
    await vi.waitFor(() => {
      const summary = sec.querySelector('#b-t-gen .tray section.card .thread-fold > summary');
      expect(summary).not.toBeNull();
      expect(document.activeElement).toBe(summary);
    });

    // A reply in the task's thread: the real thread renders it, but the board gives a thread's
    // messages no `#m-<id>` (only the main line does), so the jump opens the closed thread of
    // `#b-<taskId>` and focuses its summary.
    const entry = sec.querySelector<HTMLElement>('#b-t-gen')!;
    const fold = entry.querySelector<HTMLDetailsElement>('details.thread-fold')!;
    fold.open = false;
    fold.dispatchEvent(new Event('toggle'));
    env.flushSync();
    (document.activeElement as HTMLElement).blur();
    const reply = [...fold.querySelectorAll('.tlist .ti .text')].find(
      (el) => el.textContent?.trim() === baseReply.text,
    );
    expect(reply).toBeDefined();
    expect(entry.querySelector('[id="m-rep-1"]')).toBeNull();

    env.jumpToMessage(new MouseEvent('click'), 'rep-1', 'text');
    await vi.waitFor(() => {
      expect(fold.open).toBe(true);
      expect(document.activeElement).toBe(fold.querySelector('summary'));
    });
    expect(reply!.isConnected).toBe(true);
    if (mounted) await env.unmount(mounted);
  });

  it('does not route to the board when a task row exists without the target message row', async () => {
    const env = await loadBoardEnv();
    const task = env.row('row-task', { id: 't-missing-msg', num: 4 });
    env.group.apply([task]);

    const composer = document.body.appendChild(document.createElement('textarea'));
    composer.focus();
    const ev = new MouseEvent('click', { cancelable: true });
    env.jumpToMessage(ev, 't-missing-msg', 'mention');
    await env.tick();

    expect(ev.defaultPrevented).toBe(true);
    expect(location.hash).toBe('#/');
    expect(document.activeElement).toBe(composer);
  });

  it('keeps in the chat what the board has no place for, and routes a waiting card of a task to the board', async () => {
    const env = await loadBoardEnv();
    const baseConf = env.row('row-msg-confirm-pending') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'confirm' }
    >;
    const task = env.row('row-task', {
      id: 't-wait',
      wait: { kind: 'confirm', msg: 'cf-watch', who: [env.group.me!.id], since: 1 },
    });
    const task2 = env.row('row-task', {
      id: 't-direct',
      num: 8,
      wait: { kind: 'confirm', msg: 'cf-direct-wait', who: [env.group.me!.id], since: 2 },
    });
    const direct = { ...baseConf.body, what: 'direct' as const };
    const approval = env.row('row-msg-approval-pending') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'approval' }
    >;
    env.group.apply([
      task,
      task2,
      { ...baseConf, id: 'cf-watch', thread: null, body: { ...baseConf.body, what: 'watch' } },
      { ...baseConf, id: 'cf-direct-free', thread: null, body: direct },
      // Waited on by T-8 but tied to it by neither thread nor request: the board does not mount it.
      { ...baseConf, id: 'cf-direct-wait', thread: null, body: direct },
      { ...baseConf, id: 'cf-direct-task', thread: 't-direct', body: direct },
      // An approval of the main line that was answered, and one whose task is not held here.
      env.row('row-msg-approval-approved', {
        id: 'ap-done',
        body: { ...approval.body, task: 't-direct' },
      }),
      env.row('row-msg-approval-pending', {
        id: 'ap-orphan',
        body: { ...approval.body, task: 't-gone' },
      }),
    ]);

    for (const [id, kind] of [
      ['cf-watch', 'confirm'],
      ['cf-direct-free', 'confirm'],
      ['cf-direct-wait', 'confirm'],
      ['ap-done', 'approval'],
      ['ap-orphan', 'approval'],
    ]) {
      const card = document.body.appendChild(makeBoardNode());
      card.id = `m-${id}`;
      const btn = card.appendChild(document.createElement('button'));
      env.jumpToMessage(new MouseEvent('click'), id, kind);
      expect(location.hash, id).toBe('#/');
      expect(document.activeElement, id).toBe(btn);
    }

    env.jumpToMessage(new MouseEvent('click'), 'cf-direct-task', 'confirm');
    expect(location.hash).toBe(`#/groups/${env.group.g}/board`);
  });

  it('keeps briefs in chat and returns from board to chat when jumping to a chat-only message', async () => {
    const env = await loadBoardEnv();
    const baseBrief = env.row('row-msg-brief-pending') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'brief' }
    >;
    const baseText = env.row('row-msg-text') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'text' }
    >;
    env.group.apply([
      { ...baseBrief, id: 'br-1', thread: null, main: true },
      { ...baseText, id: 'txt-1', thread: null, main: true },
    ]);

    const briefEl = document.body.appendChild(makeBoardNode());
    briefEl.id = 'm-br-1';
    const briefBtn = briefEl.appendChild(document.createElement('button'));

    location.hash = `#/groups/${env.group.g}/board`;
    await vi.waitFor(() => expect(env.route.page).toBe('board'));

    env.jumpToMessage(new MouseEvent('click'), 'br-1', 'brief');
    await vi.waitFor(() => expect(document.activeElement).toBe(briefBtn));
    expect(location.hash).toBe(`#/groups/${env.group.g}`);

    const txtEl = document.body.appendChild(makeBoardNode());
    txtEl.id = 'm-txt-1';
    env.jumpToMessage(new MouseEvent('click'), 'txt-1', 'text');
    expect(location.hash).toBe(`#/groups/${env.group.g}`);
    expect(document.activeElement).toBe(txtEl);
  });

  it.each([
    ['stays with the live work while the main line is beside it', true, '/live'],
    ['goes to the chat from live work that has folded the main line', false, ''],
  ])('%s', async (_, shown, page) => {
    const env = await loadBoardEnv();
    env.group.apply([env.row('row-msg-text', { id: 'txt-1', thread: null, main: true })]);
    const line = document.body.appendChild(document.createElement('div'));
    line.className = 'scroller';
    const looked = (line.checkVisibility = vi.fn(() => shown));
    const text = document.body.appendChild(makeBoardNode());
    text.id = 'm-txt-1';
    location.hash = `#/groups/${env.group.g}/live`;
    await vi.waitFor(() => expect(env.route.page).toBe('live'));

    env.jumpToMessage(new MouseEvent('click'), 'txt-1', 'text');
    await vi.waitFor(() => expect(document.activeElement).toBe(text));
    expect(location.hash).toBe(`#/groups/${env.group.g}${page}`);
    // A drawer that is closed is there, only not visible.
    expect(looked.mock.calls).toEqual([[{ visibilityProperty: true }]]);
  });

  // Two General tasks with a thread message each, and two main-line texts. Only `#b-t-1` and
  // `#m-txt-1` are on the page, so a jump to `th-2` or `txt-2` lands nowhere.
  async function loadMarkEnv(page: 'board' | 'chat') {
    const env = await loadBoardEnv();
    const text = env.row('row-msg-text') as Extract<
      Parameters<typeof env.group.apply>[0][number],
      { kind: 'text' }
    >;
    env.group.apply([
      env.row('row-task', { id: 't-1', req: undefined, num: 1 }),
      env.row('row-task', { id: 't-2', req: undefined, num: 2 }),
      { ...text, id: 'th-1', thread: 't-1', main: false },
      { ...text, id: 'th-2', thread: 't-2', main: false },
      { ...text, id: 'txt-1', thread: null, main: true },
      { ...text, id: 'txt-2', thread: null, main: true },
    ]);
    const sec = document.body.appendChild(makeBoardNode('section'));
    sec.id = `req-${env.group.g}`;
    const entry = sec.appendChild(makeBoardNode());
    entry.id = 'b-t-1';
    const txt = document.body.appendChild(makeBoardNode());
    txt.id = 'm-txt-1';
    const bar = document.body.appendChild(document.createElement('nav'));
    bar.className = 'needbar';
    const link = bar.appendChild(document.createElement('a'));
    const strip = (id: string) => {
      link.addEventListener('click', (event) => env.jumpToMessage(event, id, 'text'), {
        once: true,
      });
      link.dispatchEvent(new MouseEvent('click', { cancelable: true }));
    };
    location.hash = page === 'board' ? `#/groups/${env.group.g}/board` : `#/groups/${env.group.g}`;
    await vi.waitFor(() => expect(env.route.page).toBe(page));
    return { ...env, entry, txt, strip };
  }

  it.each([
    { by: 'the board', page: 'chat', earlier: 'th-1', nowhere: 'th-2' },
    { by: 'the chat', page: 'board', earlier: 'txt-1', nowhere: 'txt-2' },
    { by: 'the page in view', page: 'board', earlier: 'txt-1', nowhere: 'gone' },
  ] as const)(
    'a strip jump by $by that lands nowhere leaves no mark for an earlier jump landing later',
    async ({ page, earlier, nowhere }) => {
      const env = await loadMarkEnv(page);
      const target = earlier === 'th-1' ? env.entry : env.txt;
      env.jumpToMessage(new MouseEvent('click'), earlier, 'text');
      env.strip(nowhere);

      await vi.waitFor(() => expect(document.activeElement).toBe(target));
      expect(target.hasAttribute('data-landing')).toBe(false);
    },
  );

  it('keeps the mark of a later strip jump when an earlier one settles first', async () => {
    const env = await loadMarkEnv('board');
    env.strip('th-2');
    env.strip('txt-1');

    await vi.waitFor(() => expect(document.activeElement).toBe(env.txt));
    expect(env.txt.dataset.landing).toBe('1');
    expect(env.entry.hasAttribute('data-landing')).toBe(false);
  });
});
