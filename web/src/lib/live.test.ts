import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { watch } from '../../features/watch.svelte';
import type { Correcting } from './confirm';
import { Home, homes, lost } from './groups.svelte';
import { cameOf, correction, correctionsOf, LiveWork, type Work } from './live.svelte';
import { Live, LiveSteps, LiveWatching, type LiveStep } from './live_shapes';
import { goldens, mockCtl } from './mock';
import * as p from './proto';

const user = 'akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs';
const other = 'Lv2szNhGY15lg15boR6D-M2CEvnGodn3FQ_5HvwYEiE';
const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const codex = '1PC8WineBrUQ-apCjx7tug';
const claude = '4xq2Q8RPeg7IJLWdEZTWDQ';
const task = 'DrtCn6htSBwmMPrFPbHJHA';
const task2 = 'ErtCn6htSBwmMPrFPbHJHA';

const pushed = p.decode(Live, goldens.live).steps;
const page = p.decode(LiveSteps, goldens['live-steps']);
const watching = p.decode(LiveWatching, goldens['live-watch-answer']);
const row = (name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), ...changes }) as p.Row;

interface Asked {
  req: Record<string, unknown>;
  answer(frame: object): void;
  fail(): void;
}

/** A connection whose requests the test answers by hand, in its own time. */
function connection() {
  const asked: Asked[] = [];
  const ctl = {
    request: (req: Record<string, unknown>) =>
      new Promise((answer, fail) => asked.push({ req, answer, fail: () => fail(new Error()) })),
  } as p.Ctl;
  return { ctl, asked };
}

/** Lets what waits on an answer run, and then the effects. */
const settle = async () => {
  await new Promise((done) => setTimeout(done));
  flushSync();
};

const me = { user, sign: async (payload: string) => ({ p: payload, k: 'device', s: 'signature' }) };
const welcome: p.Welcome = {
  ...p.decode(p.Welcome, goldens.welcome),
  groups: [{ g: website, name: 'Website', seq: 0 }],
};
const synced = { t: 'synced', re: 1, ok: true, g: website, seq: 815 };
const refusal = (code: string, changes: object = {}) => ({
  re: 1,
  err: { code, msg: 'refused', ...changes },
});

const stops: (() => void)[] = [];
/** Runs an effect as a component that is there until the test ends, or `close` is called. */
function shows(read: () => void) {
  const close = watch(read);
  stops.push(close);
  flushSync();
  return close;
}

beforeEach(() => void (homes.length = 0));
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

/** Puts a home on a connection, where it answers the read of its group. */
async function goOnline(home: Home, { ctl, asked } = connection()) {
  const link = home.connect();
  link.online(ctl, welcome);
  flushSync();
  asked.findLast(({ req }) => req.t === 'sync')!.answer(synced);
  await settle();
  return { ctl, asked, link };
}

/** A page of the live work of a group whose home is online and was asked to push. */
async function opened() {
  const home = new Home(me);
  homes.splice(0, homes.length, home);
  const on = await goOnline(home);
  const [group] = home.groups;
  const live = new LiveWork(group);
  const close = shows(() => live.watch());
  return { home, group, live, close, ...on };
}

/** The same, with the home pushing. */
async function watched() {
  const all = await opened();
  all.asked.at(-1)!.answer(watching);
  await settle();
  return all;
}

const say = (n: number, changes: object = {}): LiveStep => ({
  n,
  ai: codex,
  task,
  k: 'say',
  text: `step ${n}`,
  ...changes,
});
const numbers = (from: number, to: number) =>
  Array.from({ length: to - from + 1 }, (_, i) => from + i);
/** A page of the steps from one number down to another. */
const back = (from: number, to: number, more: boolean) => ({
  ...page,
  steps: numbers(to, from)
    .reverse()
    .map((n) => say(n)),
  more,
});
const ns = (work: Work) => work.steps.map(({ n }) => n);
const push = (steps: LiveStep[], changes: object = {}): p.Push => ({
  t: 'live',
  g: website,
  steps,
  ...changes,
});
const read = (changes: object = {}) => ({
  t: 'live.read',
  g: website,
  ai: codex,
  before: 0,
  limit: 50,
  ...changes,
});

/** The same, with a part that shows the work of an AI, whose newest page was asked for. */
async function followed(of: [string?, string?] = [task]) {
  const all = await watched();
  const work = all.live.work(codex, ...of);
  const hide = shows(() => work.follow());
  return { ...all, work, hide };
}

/** The same, with steps 101 to 150 read and older ones left. */
async function filled(answer = back(150, 101, true)) {
  const all = await followed();
  all.asked.at(-1)!.answer(answer);
  await settle();
  return all;
}

describe('watching a group', () => {
  it('has the home push once the group is read, and says who watches', async () => {
    const { live, group, asked } = await opened();
    group.apply([
      row('row-member-human', { id: 'm1', user, name: 'Pat' }),
      row('row-member-human', { id: 'm2', user: other, name: 'Ann' }),
      row('row-member-ai', { id: 'm3', user, name: 'Codex' }),
    ]);
    expect(asked.map(({ req }) => req)).toEqual([
      { t: 'sync', g: website, since: 0, state_only: false },
      { t: 'live.watch', g: website, on: true },
    ]);
    expect([live.state, live.who, live.people]).toEqual(['reading', [], []]);
    asked[1].answer(watching);
    await settle();
    expect([live.state, live.who]).toEqual(['ready', [user]]);
    expect(live.people.map(({ name }) => name)).toEqual(['Pat']);
  });

  it('hears when the people change, and only then', async () => {
    const { live, link } = await watched();
    link.push(p.decode(p.Frame, goldens['live-who']) as p.Push);
    expect(live.who).toEqual([user, other]);
    link.push(push([say(1)]));
    expect(live.who).toEqual([user, other]);
  });

  it('waits until the group is read', async () => {
    const home = new Home(me);
    const { ctl, asked } = connection();
    home.connect().online(ctl, welcome);
    const live = new LiveWork(home.groups[0]);
    shows(() => live.watch());
    await settle();
    expect(asked).toHaveLength(1);
    expect(live.state).toBe('reading');
    asked[0].answer(synced);
    await settle();
    expect(asked[1].req).toEqual({ t: 'live.watch', g: website, on: true });
  });

  it('has the home stop when the page closes', async () => {
    const { live, group, close, asked } = await watched();
    close();
    expect(asked[2].req).toEqual({ t: 'live.watch', g: website, on: false });
    expect([live.who, live.watched, group.onwork]).toEqual([[], undefined, undefined]);
    asked[2].fail();
    await settle();
    expect(asked).toHaveLength(3);
  });

  it('takes no answer after the page closed', async () => {
    const { live, close, asked } = await opened();
    close();
    asked[1].answer(watching);
    await settle();
    expect([live.who, live.watched]).toEqual([[], undefined]);
  });

  it('goes on in a page of the group that opened before this one closed', async () => {
    const { group, close, asked, link } = await watched();
    const next = new LiveWork(group);
    shows(() => next.watch());
    close();
    expect(asked.map(({ req }) => req.on)).toEqual([undefined, true, true]);
    asked[2].answer(watching);
    await settle();
    expect(next.state).toBe('ready');
    link.push(push([], { who: [other] }));
    expect(next.who).toEqual([other]);
  });

  it('starts again on a new connection', async () => {
    const { live, home, link } = await watched();
    const first = live.watched;
    link.offline();
    flushSync();
    expect([live.state, live.who]).toEqual(['offline', []]);
    const { asked } = await goOnline(home);
    expect(asked.map(({ req }) => [req.t, req.on])).toEqual([
      ['sync', undefined],
      ['live.watch', true],
    ]);
    expect(live.state).toBe('reading');
    asked[1].answer(watching);
    await settle();
    expect(live.state).toBe('ready');
    expect(live.watched).not.toBe(first);
  });

  it('starts again when the same peer replaces its connection at once', async () => {
    const { live, home, link, ctl, asked } = await watched();
    link.offline();
    await goOnline(home, { ctl, asked });
    expect(asked.slice(2).map(({ req }) => [req.t, req.on])).toEqual([
      ['sync', undefined],
      ['live.watch', false],
      ['live.watch', true],
    ]);
    asked[4].answer(watching);
    await settle();
    expect(live.state).toBe('ready');
  });

  it.each(['forbidden', 'bad_request'])('knows an old home by its %s', async (code) => {
    const { live, asked } = await opened();
    asked[1].answer(refusal(code));
    await settle();
    expect(live.state).toBe('old');
    expect(live.work(codex).state).toBe('old');
  });

  it('can be tried again when it failed', async () => {
    const { live, asked } = await opened();
    asked[1].answer(refusal('internal'));
    await settle();
    expect(live.state).toBe('failed');
    live.work(codex).retry();
    flushSync();
    expect(live.state).toBe('reading');
    asked.at(-1)!.fail();
    await settle();
    expect(live.state).toBe('failed');
    live.retry();
    flushSync();
    asked.at(-1)!.answer(watching);
    await settle();
    expect(live.state).toBe('ready');
  });

  it('follows a group that moved', async () => {
    const { live, home, asked } = await opened();
    home.onmove = vi.fn();
    asked[1].answer(refusal('moved', { home: 'far' }));
    await settle();
    expect(home.onmove).toHaveBeenCalledExactlyOnceWith(website, 'far');
    void live.read({ ai: codex, before: 0, limit: 1 });
    asked.at(-1)!.answer(refusal('moved', { home: 'farther' }));
    await settle();
    expect(home.onmove).toHaveBeenLastCalledWith(website, 'farther');
  });

  it('works with the connection of the wire examples', async () => {
    const home = new Home(me);
    const link = home.connect();
    link.online(mockCtl(link.push), p.decode(p.Welcome, goldens.welcome));
    await settle();
    const live = new LiveWork(home.groups[0]);
    const work = live.work(codex);
    shows(() => live.watch());
    shows(() => work.follow());
    await settle();
    await settle();
    expect([live.who, work.state, work.steps.length]).toEqual([[user], 'ready', 3]);
  });
});

describe('the steps of an AI', () => {
  it('are read when the home pushes, and joined with what it pushes', async () => {
    const { live, link, asked, group } = await watched();
    const work = live.work(codex, task);
    expect([work.state, work.steps]).toEqual(['reading', []]);
    shows(() => work.follow());
    expect(asked[2].req).toEqual(read({ task }));
    asked[2].answer(page);
    await settle();
    expect(work.steps).toEqual([...page.steps].reverse());
    expect([work.state, work.paging.more, work.paging.before]).toEqual([
      'ready',
      true,
      page.steps[2].n,
    ]);
    const [held] = work.steps;
    link.push(p.decode(p.Frame, goldens.live) as p.Push);
    expect(work.steps).toEqual(pushed);
    expect(work.steps).toContain(held);
    flushSync();
    expect(asked).toHaveLength(3);
    expect(group.rows.size).toBe(0);
  });

  it('are not asked for before the home pushes, nor taken in', async () => {
    const { live, link, asked } = await opened();
    const work = live.work(codex, task);
    link.push(push([say(150)]));
    shows(() => work.follow());
    await settle();
    expect(asked).toHaveLength(2);
    expect([work.state, work.steps]).toEqual(['reading', []]);
  });

  it('are skipped when a page has some of a kind that is not known', async () => {
    const dream = say(151, { k: 'dream' });
    const newest = back(150, 101, true);
    const { work, asked } = await filled({ ...newest, steps: [dream, ...newest.steps] });
    void work.older();
    asked[3].answer({ ...page, steps: [say(100), say(99, { k: 'dream' })], more: true });
    await settle();
    expect(ns(work)).toEqual(numbers(100, 150));
    expect(work.paging.before).toBe(99);
  });

  it('hold a step once that comes by both ways, and what came before the page', async () => {
    const { work, link, asked } = await followed();
    link.push(push([say(150), say(151)]));
    expect([work.state, work.steps]).toEqual(['reading', []]);
    asked[2].answer(back(150, 101, true));
    await settle();
    expect(ns(work)).toEqual(numbers(101, 151));
  });

  it('are those asked for and of a kind that is known', async () => {
    const { live, link, asked } = await watched();
    const all = [
      live.work(codex),
      live.work(codex, task),
      live.work(codex, task, 'doc'),
      live.work(claude),
    ];
    for (const work of all) shows(() => work.follow());
    expect(asked.slice(2).map(({ req }) => req)).toEqual([
      read(),
      read({ task }),
      read({ task, k: 'doc' }),
      read({ ai: claude }),
    ]);
    for (const { answer } of asked.slice(2)) answer({ ...page, steps: [], more: false });
    await settle();
    link.push(
      push([
        say(1),
        say(2, { task: undefined }),
        say(3, { k: 'doc' }),
        say(4, { k: 'doc', task: task2 }),
        say(5, { ai: claude }),
        say(6, { k: 'dream' }),
        say(7, { k: 'act' }),
        say(8, { k: 'msg' }),
        say(9, { k: 'end' }),
      ]),
    );
    expect(all.map(ns)).toEqual([[1, 2, 3, 4, 7, 8, 9], [1, 3, 7, 8, 9], [3], [5]]);
  });

  it('stay as they are when another AI does something', async () => {
    const { work, link, asked } = await followed();
    asked[2].answer(page);
    await settle();
    const { steps, got } = work;
    link.push(push([say(Date.now(), { ai: claude })]));
    expect(work.steps).toBe(steps);
    expect(work.got).toBe(got);
  });

  it('say when the last of them came, by the clock of this browser', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: 1000 });
    const { work, link, asked } = await followed();
    expect(work.got).toBe(0);
    // The clock of the AI's computer is ahead: the step is not from the future.
    asked[2].answer(back(5000, 4990, false));
    await settle();
    expect(work.got).toBe(1000);
    vi.setSystemTime(2000);
    link.push(push([say(5001)]));
    expect(work.got).toBe(2000);
    vi.useRealTimers();
  });

  it('are as old as they say when the page read them, unless one was pushed meanwhile', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: 9000 });
    const late = await followed();
    late.asked[2].answer(back(5000, 4990, false));
    await settle();
    expect(late.work.got).toBe(5000);

    const { work, link, asked } = await followed();
    link.push(push([say(5001)]));
    vi.setSystemTime(9500);
    asked[2].answer(back(5001, 4990, false));
    await settle();
    expect(work.got).toBe(9000);
    vi.useRealTimers();
  });

  it('are the same object for the same AI, task and kind', async () => {
    const { live } = await opened();
    expect(live.work(codex, task)).toBe(live.work(codex, task));
    const all = [live.work(codex), live.work(codex, task), live.work(codex, undefined, 'doc')];
    expect(new Set([...all, live.work(codex, task, 'doc'), live.work(claude)]).size).toBe(5);
  });

  it('reach the derived value and the effect that first asked for them', async () => {
    const { live, link, asked } = await watched();
    const seen: number[] = [];
    shows(() => {
      live.work(codex).follow();
      seen.push(live.work(codex).steps.length);
    });
    asked[2].answer(back(150, 101, true));
    await settle();
    link.push(push([say(151)]));
    flushSync();
    expect(seen).toEqual([0, 50, 51]);
  });

  it('say when there is nothing of what the AI says and does', async () => {
    const { work, link } = await filled({ ...page, steps: [], more: false });
    expect(work.state).toBe('silent');
    link.push(push([say(1, { k: 'msg' }), say(2, { k: 'end' })]));
    expect([work.state, ns(work)]).toEqual(['silent', [1, 2]]);
    for (const k of ['say', 'act', 'doc']) {
      const { work: next, link: to } = await filled({ ...page, steps: [], more: false });
      to.push(push([say(1, { k })]));
      expect(next.state).toBe('ready');
    }
  });

  it('go back page by page', async () => {
    const { work, asked } = await filled();
    const older = work.older();
    expect(asked[3].req).toEqual(read({ task, before: 101 }));
    expect(work.paging.busy).toBe(true);
    await work.older();
    expect(asked).toHaveLength(4);
    asked[3].answer(back(100, 90, false));
    await older;
    expect(ns(work)).toEqual(numbers(90, 150));
    expect([work.paging.busy, work.paging.more, work.paging.before]).toEqual([false, false, 90]);
    await work.older();
    expect(asked).toHaveLength(4);
  });

  it('do not go back before the newest page is there', async () => {
    const { work, asked } = await followed();
    await work.older();
    expect(asked).toHaveLength(3);
  });

  it('stop going back at a failure until it is tried again', async () => {
    const { work, asked } = await filled();
    void work.older();
    asked[3].answer(refusal('internal'));
    await settle();
    expect([work.paging.failed, work.paging.busy, work.state]).toEqual([true, false, 'ready']);
    await work.older();
    expect(asked).toHaveLength(4);
    work.retry();
    expect(work.paging.failed).toBe(false);
    expect(asked[4].req).toEqual(read({ task, before: 101 }));
    asked[4].answer(back(100, 51, true));
    await settle();
    expect(ns(work)).toEqual(numbers(51, 150));
  });

  it('can be read again when the newest page failed', async () => {
    const { work, link, asked } = await followed();
    asked[2].answer(refusal('internal'));
    await settle();
    expect([work.state, work.steps]).toEqual(['failed', []]);
    link.push(push([say(151)]));
    expect(work.steps).toEqual([]);
    work.retry();
    expect(work.state).toBe('reading');
    expect(asked[3].req).toEqual(read({ task }));
    asked[3].answer(back(150, 101, true));
    await settle();
    expect([work.state, ns(work)]).toEqual(['ready', numbers(101, 151)]);
  });

  describe('after a lost connection', () => {
    /** The connection is lost, and the next one watches and has asked for the newest page. */
    async function again(all: Awaited<ReturnType<typeof filled>>) {
      all.link.offline();
      flushSync();
      const next = await goOnline(all.home);
      next.asked.at(-1)!.answer(watching);
      await settle();
      return next;
    }

    it('are held meanwhile', async () => {
      const { work, link } = await filled();
      link.offline();
      flushSync();
      expect([work.state, work.steps.length]).toEqual(['offline', 50]);
    });

    it('go on where they were when the newest page reaches them', async () => {
      const all = await filled();
      void all.work.older();
      all.asked[3].answer(back(100, 51, true));
      await settle();
      const next = await again(all);
      expect(next.asked.at(-1)!.req).toEqual(read({ task }));
      next.asked.at(-1)!.answer(back(199, 150, true));
      await settle();
      expect(ns(all.work)).toEqual(numbers(51, 199));
      expect([all.work.paging.before, all.work.paging.more]).toEqual([51, true]);
    });

    it('are as old as before when nothing came meanwhile', async () => {
      vi.useFakeTimers({ toFake: ['Date'], now: 9000 });
      const all = await filled();
      // The clock of the AI's computer is behind: the step came just now.
      all.link.push(push([say(151)]));
      vi.setSystemTime(9500);
      const next = await again(all);
      next.asked.at(-1)!.answer(back(151, 102, true));
      await settle();
      expect([ns(all.work), all.work.got]).toEqual([numbers(101, 151), 9000]);
      vi.useRealTimers();
    });

    it('start again from the newest page when it leaves a gap', async () => {
      const all = await filled();
      const older = all.work.older();
      const next = await again(all);
      next.link.push(push([say(201)]));
      next.asked.at(-1)!.answer(back(200, 151, true));
      await settle();
      expect(ns(all.work)).toEqual(numbers(151, 201));
      expect([all.work.paging.before, all.work.paging.more]).toEqual([151, true]);
      // The page that was asked for before is below the gap.
      all.asked[3].answer(back(100, 51, false));
      await older;
      expect(ns(all.work)).toEqual(numbers(151, 201));
      expect([all.work.paging.before, all.work.paging.more]).toEqual([151, true]);
      expect(all.work.paging.busy).toBe(false);
    });

    it('keep everything when the newest page is all there is', async () => {
      const all = await filled(back(3, 1, false));
      const next = await again(all);
      next.asked.at(-1)!.answer(back(9, 5, false));
      await settle();
      expect(ns(all.work)).toEqual([1, 2, 3, 5, 6, 7, 8, 9]);
      expect(all.work.paging.more).toBe(false);
    });

    it('forget what was pushed before a page that never came', async () => {
      const all = await followed();
      all.link.push(push([say(120)]));
      const next = await again(all);
      all.asked[2].answer(back(119, 70, true));
      await settle();
      expect(all.work.state).toBe('reading');
      next.asked.at(-1)!.answer(back(300, 251, true));
      await settle();
      expect(ns(all.work)).toEqual(numbers(251, 300));
    });

    it('can go back again after a page that failed', async () => {
      const all = await filled();
      void all.work.older();
      all.asked[3].fail();
      await settle();
      expect(all.work.paging.failed).toBe(true);
      const next = await again(all);
      next.asked.at(-1)!.answer(back(150, 101, true));
      await settle();
      expect(all.work.paging.ready).toBe(true);
    });

    it('take nothing in while no part shows them, and are read when one does', async () => {
      const all = await filled();
      all.hide();
      all.link.push(push([say(151)]));
      const next = await again(all);
      expect(next.asked.at(-1)!.req.t).toBe('live.watch');
      next.link.push(push([say(400)]));
      expect(ns(all.work)).toEqual(numbers(101, 151));
      shows(() => all.work.follow());
      next.asked.at(-1)!.answer(back(400, 351, true));
      await settle();
      expect(ns(all.work)).toEqual(numbers(351, 400));
    });
  });
});

describe('the documents of an AI', () => {
  it('are listed by path, the last changed first, with their versions', async () => {
    const { work, link, asked } = await followed([task, 'doc']);
    const doc = (n: number, text: string) => say(n, { k: 'doc', text, has: true });
    asked[2].answer({ ...page, steps: [doc(3, 'a.md'), doc(2, 'b.md'), doc(1, 'a.md')] });
    await settle();
    expect(work.docs).toEqual([
      { path: 'a.md', versions: [doc(3, 'a.md'), doc(1, 'a.md')] },
      { path: 'b.md', versions: [doc(2, 'b.md')] },
    ]);
    link.push(push([doc(4, 'b.md'), say(5)]));
    expect(work.docs.map(({ path }) => path)).toEqual(['b.md', 'a.md']);
    expect(ns(work)).toEqual([1, 2, 3, 4]);
  });

  it('are found among all steps too', async () => {
    const { work, link } = await filled({ ...page, steps: [], more: false });
    link.push(p.decode(p.Frame, goldens.live) as p.Push);
    expect(work.docs).toEqual([{ path: 'docs/rules.md', versions: [pushed[3]] }]);
  });
});

describe('what is behind a step', () => {
  const [, , , step] = pushed;

  it('is read when it is asked for, once', async () => {
    const { live, asked } = await watched();
    const detail = live.detail(step);
    expect(live.detail({ ...step })).toBe(detail);
    expect(live.detail(pushed[2])).not.toBe(detail);
    expect(live.detail({ ...step, ai: claude })).not.toBe(detail);
    expect([detail.state, detail.text]).toEqual(['none', '']);
    detail.read();
    expect(detail.state).toBe('reading');
    expect(asked[2].req).toEqual(read({ n: step.n, limit: 1 }));
    detail.read();
    asked[2].answer(p.decode(LiveSteps, goldens['live-steps-one']));
    await settle();
    expect(detail.state).toBe('ready');
    expect(detail.text).toBe('# Rules\n\nEach person pays for what they ordered.\n');
    detail.read();
    expect(asked).toHaveLength(3);
  });

  it('is gone when the home does not have it', async () => {
    const { live, asked } = await watched();
    const detail = live.detail(step);
    detail.read();
    asked[2].answer({ ...page, steps: [], more: false });
    await settle();
    expect([detail.state, detail.text]).toEqual(['gone', '']);
    detail.read();
    expect(asked).toHaveLength(3);
  });

  it('can be asked for again, and in an effect is when the home is back', async () => {
    const { live, home, link, asked } = await watched();
    const detail = live.detail(step);
    detail.read();
    asked[2].answer(refusal('internal'));
    await settle();
    expect(detail.state).toBe('failed');
    detail.read();
    asked[3].fail();
    await settle();
    expect(detail.state).toBe('failed');

    link.offline();
    shows(() => detail.read());
    await settle();
    expect(detail.state).toBe('failed');
    const { asked: next } = await goOnline(home);
    expect(next.map(({ req }) => req.t)).toEqual(['sync', 'live.read', 'live.watch']);
    expect(detail.state).toBe('reading');
  });
});

describe('a correction', () => {
  const msg = (changes: object = {}) =>
    row('row-msg-text-at', { fix: undefined, ...changes }) as p.MsgRow;
  const card = (status: string, changes: object = {}) =>
    row(`row-msg-confirm-${status}`, { re: msg().id, main: true, ...changes }) as p.MsgRow;
  const group = (...rows: p.Row[]) => {
    const made = new Home(me);
    made.connect().online(connection().ctl, welcome);
    made.groups[0].apply(rows);
    return made.groups[0];
  };

  it.each<[string, p.MsgRow['fix']]>([
    ['sent', undefined],
    ['got', { s: 'got', n: 5 }],
    ['changed', { s: 'done', n: 6, edits: 2 }],
    ['answered', { s: 'done', n: 7 }],
    ['stopped', { s: 'stopped', n: 8 }],
  ])('is %s when the home says %j', (s, fix) => {
    const correcting = msg({ fix });
    const from = s === 'got' ? fix?.n : undefined;
    const said = { s, ai: codex, card: undefined, n: fix?.n, from, edits: fix?.edits };
    expect(correction(group(correcting), correcting)).toEqual(said);
  });

  it('is what the owner of the AI answered', () => {
    const pending = card('pending');
    expect(correction(group(msg(), pending), msg())).toEqual({
      s: 'asked',
      ai: codex,
      card: pending,
    });
    const denied = card('denied');
    expect(correction(group(msg(), denied), msg())).toEqual({
      s: 'denied',
      ai: codex,
      card: denied,
    });
    const expired = card('pending', { state: { status: 'expired', at: 5 } });
    expect(correction(group(msg(), expired), msg())).toEqual({
      s: 'expired',
      ai: codex,
      card: expired,
    });
    const yes = card('confirmed');
    expect(correction(group(yes), msg())).toEqual({ s: 'sent', ai: codex, card: yes });
    const got = msg({ fix: { s: 'got', n: 5 } });
    expect(correction(group(yes), got)).toEqual({ s: 'got', ai: codex, card: yes, n: 5, from: 5 });
  });

  it.each<[string, number | undefined, string]>([
    ['working', undefined, 'got'],
    ['working', 2, 'changing'],
    ['paused', 2, 'stopped'],
    ['takeover', 2, 'stopped'],
    ['waiting', undefined, 'stopped'],
    ['dormant', undefined, 'stopped'],
  ])('that was interrupted, of an AI that is %s, with %s edits, is %s', (state, edits, s) => {
    const correcting = msg({ fix: { s: 'stopped', n: 8, edits } });
    const others = row('row-member-ai', { id: claude, state: 'working' });
    const all = group(row('row-member-ai', { state }), others, correcting);
    expect(correction(all, correcting)).toMatchObject({ s, n: 8, from: undefined });
  });

  describe('while its turn goes on, on a page of the live work', () => {
    const doc = 'docs/rules.md';
    const at = (changes: object) => ({ n: 1, quote: 'by heads', ...changes });
    const wrote = (n: number, text: string) => say(n, { k: 'doc', text });
    const edited = (n: number, changes: object = {}) =>
      say(n, { k: 'act', act: 'edit', text: 'src/calc.ts', ...changes });
    /** What is said of a correction that the AI got at step 5, after these steps. */
    const far = async (about: object, ...steps: LiveStep[]) => {
      const { group, asked, link, close } = await followed([]);
      asked[2].answer({ ...page, steps: [], more: false });
      await settle();
      const correcting = msg({ fix: { s: 'got', n: 5 }, body: { at: at(about) } });
      group.apply([correcting]);
      link.push(push([say(5, { k: 'msg', text: undefined, msg: correcting.id }), ...steps]));
      flushSync();
      const { s } = correction(group, correcting)!;
      close();
      flushSync();
      expect(correction(group, correcting)!.s).toBe('got');
      return s;
    };

    it('is changing once the document that it is about has changed after it', async () => {
      expect(await far({ doc }, wrote(6, doc))).toBe('changing');
      expect(await far({ doc }, wrote(4, doc), wrote(6, 'notes.md'), edited(7))).toBe('got');
    });

    it('is changing once any file has, when it is about no document', async () => {
      expect(await far({}, edited(6))).toBe('changing');
      expect(await far({}, wrote(6, 'notes.md'))).toBe('changing');
      const others = [say(7), say(8, { k: 'act', act: 'run', text: 'make' })];
      expect(await far({}, edited(4), edited(6, { ok: false }), ...others)).toBe('got');
    });

    it.each<[string, string, string]>([
      ['working', doc, 'changing'],
      ['working', 'notes.md', 'got'],
      ['paused', doc, 'stopped'],
    ])(
      'goes by the steps after an interruption: an AI that is %s and wrote %s has it %s',
      async (state, path, s) => {
        const { group, asked, link } = await followed([]);
        group.apply([row('row-member-ai', { state })]);
        asked[2].answer({ ...page, steps: [], more: false });
        await settle();
        const fix = { s: 'stopped', n: 8, edits: 1 };
        const correcting = msg({ fix, body: { at: at({ doc }) } });
        group.apply([correcting]);
        const gave = say(5, { k: 'msg', text: undefined, msg: correcting.id });
        const end = say(8, { k: 'end', text: 'interrupted', msgs: [correcting.id] });
        link.push(push([gave, wrote(6, path), end]));
        expect(correction(group, correcting)).toMatchObject({ s, from: 5, n: 8 });
      },
    );

    it('goes by the steps after an interruption when the one that gave it is not held', async () => {
      const { group, asked, link } = await followed([]);
      group.apply([row('row-member-ai', { state: 'working' })]);
      const correcting = msg({ fix: { s: 'stopped', n: 8 }, body: { at: at({ doc }) } });
      group.apply([correcting]);
      const end = say(8, { k: 'end', text: 'interrupted', msgs: [correcting.id] });
      asked[2].answer({ ...page, steps: [say(9), end], more: true });
      await settle();
      expect(correction(group, correcting)).toMatchObject({ s: 'got', from: undefined });
      link.push(push([wrote(10, doc)]));
      expect(correction(group, correcting)).toMatchObject({ s: 'changing', from: undefined });
    });

    it('is still changing on a page that opened before the one that showed it closed', async () => {
      const { group, close, asked } = await followed([]);
      const correcting = msg({ fix: { s: 'got', n: 5 }, body: { at: at({ doc }) } });
      group.apply([correcting]);
      const next = new LiveWork(group);
      shows(() => next.watch());
      shows(() => next.work(codex).follow());
      close();
      asked.at(-1)!.answer(watching);
      await settle();
      asked.at(-1)!.answer({ ...page, steps: [wrote(6, doc)], more: false });
      await settle();
      expect(correction(group, correcting)!.s).toBe('changing');
    });

    it('is over when the turn is, and knows the step that gave it', async () => {
      const { group, asked, link } = await followed([]);
      asked[2].answer({ ...page, steps: [], more: false });
      await settle();
      const done = msg({ fix: { s: 'done', n: 8, edits: 1 }, body: { at: at({ doc }) } });
      const gave = say(5, { k: 'msg', text: undefined, msg: done.id });
      link.push(push([gave, wrote(6, doc), say(8, { k: 'end', text: 'completed' })]));
      expect(correction(group, done)).toMatchObject({ s: 'changed', from: 5, n: 8 });
    });
  });

  describe('and what the AI changed', () => {
    const [first, second] = [msg().id, 'second'];
    const gave = (n: number, id: string) => say(n, { k: 'msg', text: undefined, msg: id });
    const wrote = (n: number) => say(n, { k: 'doc', text: 'docs/rules.md' });
    const end = (n: number, ...msgs: string[]) =>
      say(n, { k: 'end', text: 'completed', msgs: msgs.length ? msgs : undefined });
    const got = (n: number) => ({ s: 'got', n });
    const done = (n: number) => ({ s: 'done', n });
    const stopped = (n: number) => ({ s: 'stopped', n });
    /** Has steps be of a task, or of the group session. */
    const on =
      (task?: string) =>
      (...steps: LiveStep[]) =>
        steps.map((step) => ({ ...step, task }));
    /** For which of two corrections the changes at some steps were made, by what the home noted on
     *  both and the steps that the page holds. The words of both are those of step 1. */
    const whose = async (fixes: p.MsgRow['fix'][], held: LiveStep[], ...changes: number[]) => {
      const { group, asked } = await followed([]);
      const both = [first, second].map((id, i) =>
        msg({ id, main: true, fix: fixes[i], body: { at: { n: 1, quote: 'by heads' } } }),
      ) as Correcting[];
      const others = msg({ id: 'other', main: true, mentions: [claude], fix: got(2) });
      const plain = msg({ id: 'plain', main: true, body: {} });
      group.apply([...both, others, plain]);
      expect(correctionsOf(group, codex).map(({ id }) => id)).toEqual([first, second]);
      asked[2].answer({ ...page, steps: held.toReversed(), more: true });
      await settle();
      return changes.map((n) =>
        both.filter((each) => cameOf(group, each, n)).map(({ id }) => (id === first ? 1 : 2)),
      );
    };

    it('is for the one that the end of its turn names, whichever is still open', async () => {
      const given = on(undefined)(gave(5, first), gave(6, second), end(7));
      const steps = [...given, wrote(8), say(9), end(10, first), ...on('t8')(wrote(12))];
      expect(await whose([done(10), got(6)], steps, 8, 12)).toEqual([[1], [2]]);
      const all = [...steps, ...on('t8')(end(14, second))];
      expect(await whose([done(10), done(14)], all, 8, 12)).toEqual([[1], [2]]);
      const both = [gave(5, first), gave(6, second), wrote(8), end(10, first, second)];
      expect(await whose([done(10), done(10)], both, 8)).toEqual([[1, 2]]);
    });

    it('is for one that was interrupted, up to where it was', async () => {
      const steps = [gave(5, first), wrote(6), end(7, first), gave(8, second), wrote(9)];
      expect(await whose([stopped(7), got(8)], steps, 6, 9)).toEqual([[1], [2]]);
      const all = [...steps, end(10, second), wrote(11), end(12, first)];
      expect(await whose([done(12), done(10)], all, 6, 9, 11)).toEqual([[1], [2], [1]]);
    });

    it('is for one that was interrupted while its task goes on, and not for the one that came between', async () => {
      const steps = [
        ...on('t7')(wrote(3), end(4)),
        ...on(undefined)(gave(5, first), end(6)),
        ...on('t7')(wrote(7), end(8, first)),
        ...on(undefined)(gave(9, second), end(10)),
        ...on('t7')(wrote(11)),
      ];
      expect(await whose([stopped(8), got(9)], steps, 7, 11)).toEqual([[1], [1]]);
      const all = [...steps, ...on('t7')(end(12, first)), ...on('t8')(wrote(13))];
      expect(await whose([done(12), got(9)], all, 7, 11, 13)).toEqual([[1], [1], [2]]);
    });

    it('is for the one that its task goes on with after a turn for the other', async () => {
      const steps = [gave(5, first), end(6, first), gave(7, second), end(8, second), wrote(9)];
      expect(await whose([stopped(6), done(8)], steps, 9)).toEqual([[1]]);
      expect(await whose([stopped(6), stopped(8)], steps, 9)).toEqual([[]]);
    });

    it('is for the later one when the AI never went on with one that was interrupted', async () => {
      const old = [gave(3, first), end(4, first)];
      const next = [...on(undefined)(gave(7, second), end(8)), ...on('t8')(wrote(9))];
      expect(await whose([stopped(4), got(7)], [...old, ...next], 9)).toEqual([[2]]);
      expect(await whose([stopped(4), got(7)], [...old, gave(7, second), wrote(9)], 9)).toEqual([
        [2],
      ]);
      const ended = [...old, wrote(5), end(6)];
      expect(await whose([stopped(4), undefined], [...ended, wrote(9)], 9)).toEqual([[]]);
      const between = [...ended, ...on(undefined)(gave(7, second), end(8)), wrote(9)];
      expect(await whose([stopped(4), got(7)], between, 9)).toEqual([[]]);
    });

    it('is for none in the first turn of a task that may be for one that was interrupted', async () => {
      const group = on(undefined)(gave(5, first), end(6, first), gave(7, second), end(8));
      const steps = [...group, ...on('t8')(wrote(9))];
      expect(await whose([stopped(6), got(7)], steps, 9)).toEqual([[]]);
      const failed = steps.map((step) => (step.n === 6 ? { ...step, text: 'failed' } : step));
      expect(await whose([stopped(6), got(7)], failed, 9)).toEqual([[2]]);
      expect(await whose([stopped(6), done(20)], steps, 9)).toEqual([[2]]);
      expect(await whose([stopped(6), undefined], steps, 9)).toEqual([[]]);
      expect(await whose([stopped(6), got(7)], [wrote(9)], 9)).toEqual([[]]);
      expect(await whose([stopped(6), done(25)], [say(20)], 9)).toEqual([[2]]);
    });

    it('is for none while the turn goes on and the AI has two', async () => {
      const steps = [gave(5, first), gave(6, second), wrote(8)];
      expect(await whose([got(5), got(6)], steps, 8)).toEqual([[]]);
      expect(await whose([got(5), undefined], steps, 8)).toEqual([[1]]);
    });

    it('is for none when the end of its turn names none', async () => {
      const steps = [wrote(8), end(10)];
      expect(await whose([got(5), undefined], steps, 8)).toEqual([[]]);
      expect(await whose([done(14), undefined], [...steps, end(14, first)], 8)).toEqual([[]]);
    });

    it('is for none that the AI got later; a turn is from the step that gave it to its end', async () => {
      const steps = [wrote(4), gave(5, first), wrote(8), end(10, first)];
      expect(await whose([done(10), undefined], steps, 4, 5, 8, 10)).toEqual([[], [], [1], [1]]);
      expect(await whose([got(5), undefined], [gave(5, first), end(10)], 10)).toEqual([[]]);
      const both = [gave(5, first), gave(6, second), end(10, first, second), end(14, first)];
      expect(await whose([done(14), done(10)], both, 10)).toEqual([[1, 2]]);
      expect(await whose([got(5), undefined], [], 4, 5, 6)).toEqual([[], [], [1]]);
    });

    it('is known by the rows where the page has not read back to it', async () => {
      const steps = [say(20), end(25, second)];
      expect(await whose([done(10), done(25)], steps, 8, 12)).toEqual([[1], [2]]);
      expect(await whose([done(25), done(25)], steps, 8)).toEqual([[1, 2]]);
      expect(await whose([got(5), done(6)], steps, 8)).toEqual([[]]);
      expect(await whose([done(10), done(25)], [], 8, 10, 12)).toEqual([[1], [1], [2]]);
    });

    it('is known by the rows where no page of the live work is open', () => {
      const about = { main: true, body: { at: { n: 1, quote: 'by heads' } } };
      const one = msg({ ...about, fix: got(5) }) as Correcting;
      const it = group(one);
      expect([4, 6].map((n) => cameOf(it, one, n))).toEqual([false, true]);
    });
  });

  it('has no card of another message, nor another card that answers it', () => {
    const others = [
      card('pending', { re: 'another' }),
      row('row-msg-decision-pending', { re: msg().id, main: true }),
    ];
    expect(correction(group(...others), msg())?.s).toBe('sent');
  });

  it('is no other message', () => {
    expect(correction(group(), row('row-msg-text') as p.MsgRow)).toBeUndefined();
    expect(correction(group(), row('row-msg-progress') as p.MsgRow)).toBeUndefined();
    const { body } = msg();
    expect(correction(group(), row('row-msg-progress', { body }) as p.MsgRow)).toBeUndefined();
  });
});

it('is answered as lost while the home cannot be reached', async () => {
  const { live, link } = await watched();
  link.offline();
  expect(await live.read({ ai: codex, before: 0, limit: 1 })).toEqual(lost());
});
