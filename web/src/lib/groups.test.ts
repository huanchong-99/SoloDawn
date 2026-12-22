import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { watch } from '../../features/watch.svelte';
import {
  addingAI,
  creating,
  find,
  Group,
  Home,
  homes,
  lost,
  newId,
  recent,
  subject,
  takeAddAI,
  takeCreate,
} from './groups.svelte';
import type { LiveStep } from './live_shapes';
import { goldens } from './mock';
import * as p from './proto';
import { lastChat, route } from './route.svelte';

const user = 'akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs';
const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const task = 'DrtCn6htSBwmMPrFPbHJHA';
const codex = '1PC8WineBrUQ-apCjx7tug';

/** A wire example as a row, with some fields changed. */
const row = (name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), ...changes }) as p.Row;
const text = (id: string, seq: number, changes: object = {}) =>
  row('row-msg-text', { id, seq, pos: seq, ...changes }) as p.MsgRow;
const gone = (r: string, id: string, seq: number): p.GoneRow => ({ r, id, seq, gone: true });
const rows = (...of: p.Row[]): p.Push => ({ t: 'rows', g: website, rows: of });
const reset: p.Push = { t: 'reset', g: website };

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

/** Lets what waits on an answer run. */
const settle = () => new Promise((done) => setTimeout(done));

const signed: string[] = [];
const me = {
  user,
  sign: async (payload: string) => {
    signed.push(payload);
    return { p: payload, k: 'device', s: 'signature' };
  },
};
const welcome = (groups: p.Welcome['groups'], changes: object = {}): p.Welcome => ({
  ...p.decode(p.Welcome, goldens.welcome),
  groups,
  ...changes,
});
const listed = (g: string, name = 'Website') => ({ g, name, seq: 0 });
const synced = (seq: number) => ({ t: 'synced', re: 1, ok: true, g: website, seq });
const fetched = (page: p.Row[], more: boolean) => ({
  t: 'fetched',
  re: 2,
  ok: true,
  rows: page,
  more,
});
const sync = (since: number, g = website) => ({ t: 'sync', g, since, state_only: false });
const fetch = (before: number, thread: string | null = null) => ({
  t: 'fetch',
  g: website,
  thread,
  before,
  limit: 50,
});

/** A new connection of a home, on which the node has answered `hello`. */
function connect(home: Home, groups = [listed(website)], changes: object = {}) {
  const { ctl, asked } = connection();
  const link = home.connect();
  link.online(ctl, welcome(groups, changes));
  return { ctl, asked, link };
}

/** A home whose one group has been listed, and the request of its first read. */
function joined() {
  const home = new Home(me);
  return { home, ...connect(home), group: home.groups[0] };
}

/** The same, read to the end at sequence number S. */
async function read(seq = 815) {
  const all = joined();
  all.asked[0].answer(synced(seq));
  await settle();
  return all;
}

// Before any test adds one.
const homesAtFirst = [...homes];

beforeEach(() => {
  signed.length = 0;
  homes.length = 0;
});
afterEach(() => vi.useRealTimers());

describe('rows', () => {
  it('are held by type and id', () => {
    const { group } = joined();
    const member = row('row-member-human', { id: 'same' });
    const note = row('row-note', { id: 'same' });
    group.apply([member, note]);
    expect([...group.rows]).toEqual([
      ['member same', member],
      ['note same', note],
    ]);
  });

  it('replace the copy held only with a higher seq', () => {
    const { group } = joined();
    const first = text('a', 5);
    const equal = text('a', 5, { text: 'equal' });
    const lower = text('a', 4, { text: 'lower' });
    const higher = text('a', 6, { text: 'higher' });
    group.apply([first]);
    group.apply([equal]);
    expect(group.rows.get('msg a')).toBe(first);
    group.apply([lower]);
    expect(group.rows.get('msg a')).toBe(first);
    group.apply([higher]);
    expect(group.rows.get('msg a')).toBe(higher);
  });

  it('keep a deletion marker, unseen, so that an older copy cannot bring the row back', async () => {
    const { group, asked, link } = await read();
    const message = text('a', 700, { thread: task });
    const member = row('row-member-ai', { seq: 700 });
    group.apply([message, member]);
    expect(group.main).toEqual([]);
    expect(group.thread(task)).toEqual([message]);
    expect(group.members).toEqual([member]);

    link.push(rows(gone('msg', 'a', 816), gone('member', member.id, 817)));
    expect(group.rows.get('msg a')).toEqual(gone('msg', 'a', 816));
    expect(group.thread(task)).toEqual([]);
    expect(group.members).toEqual([]);
    expect(group.member(member.id)).toBeUndefined();

    // A page asked for before the deletion arrives after it.
    void group.older(task);
    asked[1].answer(fetched([message], false));
    await settle();
    expect(group.rows.get('msg a')).toEqual(gone('msg', 'a', 816));
    expect(group.thread(task)).toEqual([]);
  });

  it('of a marker for a row never seen are kept too', () => {
    const { group } = joined();
    group.apply([gone('msg', 'a', 9)]);
    group.apply([text('a', 8)]);
    expect(group.main).toEqual([]);
  });
});

describe('the cursor', () => {
  it('is 0 at the start and asks for everything', () => {
    const { group, asked } = joined();
    expect(group.cursor).toBe(0);
    expect(asked.map((ask) => ask.req)).toEqual([sync(0)]);
  });

  it('is not moved by rows that arrive before synced, and becomes S at synced', async () => {
    const { group, asked, link } = joined();
    link.push(reset);
    link.push(rows(text('a', 700), text('b', 710)));
    expect(group.main.map((msg) => msg.id)).toEqual(['a', 'b']);
    expect(group.cursor).toBe(0);
    asked[0].answer(synced(815));
    await settle();
    expect(group.cursor).toBe(815);
  });

  it('then follows each live row applied, and no row that changes nothing', async () => {
    const { group, link } = await read();
    link.push(rows(text('a', 816), text('b', 817)));
    expect(group.cursor).toBe(817);
    link.push(rows(text('a', 816)));
    expect(group.cursor).toBe(817);
    link.push(rows(text('b', 800)));
    expect(group.cursor).toBe(817);
    link.push(rows(gone('msg', 'a', 818)));
    expect(group.cursor).toBe(818);
  });

  it('is never moved by a page', async () => {
    const { group, asked } = await read();
    void group.older();
    asked[1].answer(fetched([text('z', 900)], false));
    await settle();
    expect(group.main.map((msg) => msg.id)).toEqual(['z']);
    expect(group.cursor).toBe(815);
  });

  it('returns to 0 with the cache at a reset, also when the read breaks off after its first batch', async () => {
    const { home, group, link } = await read();
    link.push(rows(text('a', 816)));
    link.offline();

    const again = connect(home);
    expect(again.asked[0].req).toEqual(sync(816));
    again.link.push(reset);
    expect(group.rows.size).toBe(0);
    expect(group.cursor).toBe(0);
    again.link.push(rows(text('n', 2400), text('o', 2401)));
    // The connection is lost here: no synced.
    again.link.offline();
    expect(group.cursor).toBe(0);

    const third = connect(home);
    expect(third.asked[0].req).toEqual(sync(0));
  });

  it('keeps its place when a delta breaks off', async () => {
    const { home, group, link } = await read();
    link.offline();
    const again = connect(home);
    again.link.push(rows(text('a', 816), text('b', 817)));
    again.link.offline();
    expect(group.main.map((msg) => msg.id)).toEqual(['a', 'b']);
    expect(group.cursor).toBe(815);
  });

  it('keeps its place when the home refuses the read or the connection loses it', async () => {
    const { home, group, asked, link } = await read();
    void group.sync(home.ctl!);
    asked[1].answer({ re: 2, err: { code: 'forbidden', msg: 'no' } });
    await settle();
    expect(group.cursor).toBe(815);
    link.push(rows(text('a', 816)));
    expect(group.cursor).toBe(815);

    void group.sync(home.ctl!);
    asked[2].fail();
    await settle();
    expect(group.cursor).toBe(815);
    link.push(rows(text('b', 817)));
    expect(group.cursor).toBe(815);
  });

  it('marks the paging as failed when the home refuses the read, so that the top does not wait', async () => {
    const { home, group, asked } = await read();
    expect(group.paging()).toMatchObject({ more: true, failed: false });
    void group.sync(home.ctl!);
    asked[1].answer({ re: 2, err: { code: 'forbidden', msg: 'no' } });
    await settle();
    expect(group.paging().failed).toBe(true);
    expect(group.paging().ready).toBe(false);
    // No page is asked for: only the read was.
    await group.older();
    expect(asked).toHaveLength(2);
  });

  it('does not mark the paging when a refusal comes too late', async () => {
    const { home, group, asked } = await read();
    void group.sync(home.ctl!);
    void group.sync(home.ctl!);
    asked[1].answer({ re: 2, err: { code: 'forbidden', msg: 'no' } });
    await settle();
    expect(group.paging().failed).toBe(false);
  });
});

describe('a read that waits', () => {
  it('is none for a group not read yet', () => {
    expect(new Group(new Home(me), website).reading).toBe(false);
  });

  it('lasts until the answer, whether it reads the group, refuses it or the connection loses it', async () => {
    const { home, group, asked } = joined();
    expect(group.reading).toBe(true);
    asked[0].answer(synced(815));
    await settle();
    expect(group.reading).toBe(false);

    void group.sync(home.ctl!);
    expect(group.reading).toBe(true);
    asked[1].answer({ re: 2, err: { code: 'forbidden', msg: 'no' } });
    await settle();
    expect(group.reading).toBe(false);

    void group.sync(home.ctl!);
    asked[2].fail();
    await settle();
    expect(group.reading).toBe(false);
  });

  it('is left to the read that overtook it, and ends when its connection is gone', async () => {
    const { home, group, asked, link } = joined();
    void group.sync(home.ctl!);
    asked[0].answer(synced(700));
    await settle();
    expect(group.reading).toBe(true);
    asked[1].answer(synced(815));
    await settle();
    expect(group.reading).toBe(false);

    void group.sync(home.ctl!);
    link.offline();
    asked[2].answer(synced(816));
    await settle();
    expect(group.reading).toBe(false);
    expect(group.cursor).toBe(815);
  });
});

describe('an answer that comes too late', () => {
  // Round 3, R3-5, with two connections: the first is replaced while its read is still open.
  it('of a connection that was replaced does not end the reset of the one that replaced it', async () => {
    const { home, group, asked } = joined();
    const second = connect(home);
    second.link.push(reset);
    second.link.push(rows(text('n', 2400), text('o', 2401)));
    asked[0].answer(synced(815));
    await settle();
    expect(group.cursor).toBe(0);
    // Nothing is live yet either: the second read has no synced.
    second.link.push(rows(text('p', 2402)));
    expect(group.cursor).toBe(0);
    second.link.offline();

    const third = connect(home);
    expect(third.asked[0].req).toEqual(sync(0));
  });

  it('to a read that was overtaken on the same connection moves nothing', async () => {
    const { home, group, asked, link } = joined();
    void group.sync(home.ctl!);
    asked[0].answer(synced(700));
    await settle();
    expect(group.cursor).toBe(0);
    link.push(rows(text('a', 701)));
    expect(group.cursor).toBe(0);

    asked[1].answer(synced(815));
    await settle();
    expect(group.cursor).toBe(815);
    link.push(rows(text('b', 816)));
    expect(group.cursor).toBe(816);
  });

  it('to a read whose connection is gone moves nothing', async () => {
    const { group, asked, link } = joined();
    link.offline();
    asked[0].answer(synced(815));
    await settle();
    expect(group.cursor).toBe(0);
  });

  it('with a page is dropped when the group is read again, on the same connection or another', async () => {
    const { home, group, asked } = await read();
    const before = group.paging();
    const sameConnection = group.older();
    void group.sync(home.ctl!);
    asked[1].answer(fetched([text('a', 300)], false));
    await sameConnection;
    expect([...group.rows.keys()]).toEqual([]);
    // Until the read ends the paging is the one of before, and as it was.
    expect(group.paging()).toBe(before);
    expect(before).toMatchObject({ before: undefined, more: true, busy: false, failed: false });
    asked[2].answer(synced(900));
    await settle();
    const fresh = group.paging();
    expect(fresh).not.toBe(before);

    const otherConnection = group.older();
    const again = connect(home);
    asked[3].answer(fetched([text('b', 400)], false));
    await otherConnection;
    expect([...group.rows.keys()]).toEqual([]);
    expect(group.paging()).toBe(fresh);
    expect(fresh).toMatchObject({ before: undefined, more: true, busy: false, failed: false });
    again.asked[0].answer(synced(950));
    await settle();
    expect(group.paging()).not.toBe(fresh);
    void group.older();
    expect(again.asked[1].req).toEqual(fetch(0));
  });

  it('with a page is dropped when the connection is gone, and the paging stays as it was', async () => {
    const { group, asked, link } = await read();
    const page = group.older();
    const paging = group.paging();
    link.offline();
    asked[1].answer(fetched([text('a', 300)], false));
    await page;
    expect([...group.rows.keys()]).toEqual([]);
    expect(group.paging()).toBe(paging);
    expect([paging.before, paging.more, paging.busy, paging.failed]).toEqual([
      undefined,
      true,
      false,
      false,
    ]);
  });
});

describe('pages', () => {
  it('are asked for one before the other, each before the lowest pos of the last', async () => {
    const { group, asked } = await read();
    const paging = group.paging();
    expect([paging.before, paging.more, paging.busy, paging.failed, paging.ready]).toEqual([
      undefined,
      true,
      false,
      false,
      true,
    ]);

    const first = group.older();
    expect(asked[1].req).toEqual(fetch(0));
    expect([paging.busy, paging.ready]).toEqual([true, false]);
    asked[1].answer(fetched([text('c', 790), text('b', 760), text('a', 720)], true));
    await first;
    expect([paging.before, paging.more, paging.busy, paging.ready]).toEqual([
      720,
      true,
      false,
      true,
    ]);
    expect(group.main.map((msg) => msg.id)).toEqual(['a', 'b', 'c']);

    void group.older();
    expect(asked[2].req).toEqual(fetch(720));
    asked[2].answer(fetched([text('0', 700)], false));
    await settle();
    expect([paging.before, paging.more, paging.busy, paging.ready]).toEqual([
      700,
      false,
      false,
      false,
    ]);
  });

  it('of the main line start before the oldest of the newest 50 held, whatever older card is held', async () => {
    const { group, asked } = await read();
    // A cold read: a card still pending from long ago, and the newest 50 of the main line.
    const card = row('row-msg-decision-pending', { id: 'card', seq: 5, pos: 5, thread: null });
    const newest = Array.from({ length: 50 }, (_, i) => text(`m${i}`, 700 + i));
    group.apply([card, ...newest]);
    void group.older();
    expect(asked[1].req).toEqual(fetch(700));
    // A message that arrives afterwards does not move the start of a page already asked for.
    group.apply([text('late', 800)]);
    asked[1].answer(fetched([text('l', 690)], true));
    await settle();
    expect(group.paging().before).toBe(690);
  });

  // The probe of the review: 100 messages read, 1500 written while away, and a page asked for the
  // moment the browser is back. The rows held then are about to be dropped by a reset.
  it('are not asked for while the group is being read, and then start from what the read brought', async () => {
    const { home, group, link } = await read();
    link.push(rows(...Array.from({ length: 100 }, (_, i) => text(`old${i}`, 816 + i))));
    const held = group.paging();
    link.offline();

    const again = connect(home);
    void group.older();
    expect(again.asked.map((ask) => ask.req)).toEqual([sync(915)]);
    expect(group.paging()).toBe(held);
    again.link.push(reset);
    void group.older();
    again.link.push(rows(...Array.from({ length: 50 }, (_, i) => text(`new${i}`, 2366 + i))));
    void group.older();
    expect(again.asked).toHaveLength(1);

    again.asked[0].answer(synced(2415));
    await settle();
    const fresh = group.paging();
    expect(fresh).not.toBe(held);
    void group.older();
    expect(again.asked[1].req).toEqual(fetch(2366));
    again.asked[1].answer(fetched([text('between', 2365)], true));
    await settle();
    expect([fresh.before, fresh.more]).toEqual([2365, true]);
  });

  it('of the main line start before the oldest message held when fewer than 50 are held', async () => {
    const { group, asked } = await read();
    group.apply([text('b', 720), text('c', 790), text('a', 705)]);
    void group.older();
    expect(asked[1].req).toEqual(fetch(705));
    // An empty page is the end, and leaves the place where it was asked from.
    asked[1].answer(fetched([], false));
    await settle();
    expect(group.paging()).toMatchObject({ before: 705, more: false, busy: false });
  });

  it('end at an empty page, whatever it says of more', async () => {
    const { group, asked } = await read();
    const page = group.older();
    asked[1].answer(fetched([], true));
    await page;
    expect(group.paging()).toMatchObject({ before: 0, more: false, busy: false, failed: false });
  });

  it('of a thread are read from its newest page, apart from the main line', async () => {
    const { group, asked } = await read();
    group.apply([text('main', 600), text('held', 650, { thread: task })]);
    void group.older(task);
    expect(asked[1].req).toEqual(fetch(0, task));
    const page = [text('b', 760, { thread: task }), text('a', 720, { thread: task })];
    asked[1].answer(fetched(page, true));
    await settle();
    expect(group.paging(task).before).toBe(720);
    expect(group.paging(task)).toBe(group.paging(task));
    expect(group.paging()).toBe(group.paging(null));
    expect(group.paging().before).toBeUndefined();
    expect(group.thread(task).map((msg) => msg.id)).toEqual(['held', 'a', 'b']);

    void group.older(task);
    expect(asked[2].req).toEqual(fetch(720, task));
  });

  it('are not asked for while one is on its way, when there are no more, or with no connection', async () => {
    const { group, asked, link } = await read();
    void group.older();
    void group.older();
    expect(asked).toHaveLength(2);
    asked[1].answer(fetched([text('a', 720)], false));
    await settle();
    void group.older();
    expect(asked).toHaveLength(2);

    void group.older(task);
    expect(asked).toHaveLength(3);
    link.offline();
    await group.older('another');
    expect(asked).toHaveLength(3);
    expect(group.paging('another').busy).toBe(false);
  });

  it('stop, with nothing changed, when the home refuses one or the connection fails it', async () => {
    const { group, asked } = await read();
    group.apply([text('a', 720)]);
    const refused = group.older();
    asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    await refused;
    expect(group.paging()).toMatchObject({
      before: undefined,
      more: true,
      busy: false,
      failed: true,
      ready: false,
    });
    void group.older();
    expect(asked).toHaveLength(2);

    const failing = group.older(task);
    asked[2].fail();
    await failing;
    expect(group.paging(task)).toMatchObject({ more: true, busy: false, failed: true });
    expect([...group.rows.keys()]).toEqual(['msg a']);
  });

  it('start again when a read of the group ends, not before', async () => {
    const { home, group, asked, link } = await read();
    const refused = group.older();
    asked[1].answer({ re: 2, err: { code: 'internal', msg: 'no' } });
    await refused;
    const before = group.paging();
    expect(before.failed).toBe(true);

    link.offline();
    const again = connect(home);
    expect(group.paging()).toBe(before);
    again.asked[0].answer(synced(900));
    await settle();
    const fresh = group.paging();
    expect(fresh).not.toBe(before);
    expect([fresh.before, fresh.more, fresh.busy, fresh.failed]).toEqual([
      undefined,
      true,
      false,
      false,
    ]);
    void group.older();
    expect(again.asked[1].req).toEqual(fetch(0));
  });

  it('do not start again when the read is refused', async () => {
    const { home, group, asked } = await read();
    const before = group.paging();
    void group.sync(home.ctl!);
    asked[1].answer({ re: 2, err: { code: 'forbidden', msg: 'no' } });
    await settle();
    expect(group.paging()).toBe(before);
    // Nor is a page asked for after a read that did not end: nothing says what is held is whole.
    void group.older();
    expect(asked).toHaveLength(2);
  });

  it('names the gap of the main line, reacts as pages land, and drops to 0 at the end', async () => {
    const { link, group, asked } = joined();
    const seen: number[] = [];
    const stop = watch(() => {
      seen.push(group.gap);
    });
    flushSync();
    try {
      expect(group.gap).toBe(0);
      const newest = Array.from({ length: 48 }, (_, i) => text(`m${i}`, 730 + i));
      link.push(rows(text('b', 720), text('a', 705), ...newest));
      flushSync();
      // Nothing is fixed until the read reaches `synced`.
      expect(group.gap).toBe(0);

      asked[0].answer(synced(815));
      await settle();
      flushSync();
      expect(group.gap).toBe(705);

      const sought = group.seek('card');
      asked[1].answer(fetched([text('card', 900, { pos: 5 })], false));
      await sought;
      flushSync();
      expect(group.gap).toBe(705);
      expect(group.cursor).toBe(815);

      // Arriving live messages never move `#floor`.
      link.push(rows(text('m48', 816), text('m49', 817)));
      flushSync();
      expect(group.gap).toBe(705);

      void group.older();
      asked[2].answer(fetched([text('p', 650)], true));
      await settle();
      flushSync();
      expect(group.gap).toBe(650);

      void group.older();
      asked[3].answer(fetched([text('start', 1)], false));
      await settle();
      flushSync();
      expect(group.gap).toBe(0);
      expect(seen).toEqual([0, 705, 650, 0]);
    } finally {
      stop();
    }
  });

  it('clears the gap floor after a reconnect read so paged history is not marked above', async () => {
    const { home, link, group, asked } = joined();
    const initial = Array.from({ length: 50 }, (_, i) => text(`m${i}`, 1000 + i));
    link.push(rows(...initial));
    asked[0].answer(synced(1050));
    await settle();
    expect(group.gap).toBe(1000);

    void group.older();
    const page = Array.from({ length: 50 }, (_, i) => text(`p${i}`, 950 + i)).reverse();
    asked[1].answer(fetched(page, true));
    await settle();
    expect(group.gap).toBe(950);

    link.offline();
    const again = connect(home);
    again.asked[0].answer(synced(1050));
    await settle();
    expect(group.gap).toBe(0);
  });
});

describe('the lists of a group', () => {
  it('order messages by pos, whatever order they arrive in', () => {
    const { group } = joined();
    group.apply([text('b', 20), row('row-member-human'), text('c', 30), text('a', 10)]);
    expect(group.main.map((msg) => msg.id)).toEqual(['a', 'b', 'c']);
    // Neither does a marker among them disturb the order.
    const marked = joined().group;
    marked.apply([text('b', 20), gone('msg', 'x', 25), text('c', 30), text('a', 10)]);
    expect(marked.main.map((msg) => msg.id)).toEqual(['a', 'b', 'c']);
    // A card that is decided gets a new seq and keeps its pos.
    group.apply([text('a', 40, { pos: 10 })]);
    expect(group.main.map((msg) => msg.id)).toEqual(['a', 'b', 'c']);
  });

  it('put in the main line what is outside a thread or raised from one', () => {
    const { group } = joined();
    group.apply([
      text('plain', 1),
      text('raised', 2, { thread: task, main: true }),
      text('threaded', 3, { thread: task }),
      text('other', 4, { thread: 'another-task' }),
      row('row-note', { seq: 5 }),
    ]);
    expect(group.main.map((msg) => msg.id)).toEqual(['plain', 'raised']);
    expect(group.thread(task).map((msg) => msg.id)).toEqual(['raised', 'threaded']);
  });

  it('list the members by name, and find one by id', () => {
    const { group } = joined();
    const owner = row('row-member-human') as p.HumanMemberRow;
    const ai = row('row-member-ai') as p.AIMemberRow;
    const claude = row('row-member-ai', { id: 'claude', name: 'Claude Code' });
    group.apply([owner, ai, text('a', 1), claude]);
    expect(group.members).toEqual([claude, ai, owner]);
    expect(group.member(ai.id)).toBe(ai);
    expect(group.member('system')).toBeUndefined();
  });

  it('name a person who left twice under two names by the name they left with last', () => {
    const { group } = joined();
    group.apply([row('row-member-human', { id: 'first', user: 'mina', name: 'Mina', seq: 3 })]);
    group.apply([gone('member', 'first', 4)]);
    group.apply([row('row-member-human', { id: 'again', user: 'mina', name: 'Mina Li', seq: 5 })]);
    group.apply([gone('member', 'again', 6)]);
    expect(group.personName('mina')).toBe('Mina Li');
    expect(group.nameOf('first')).toBe('Mina');
  });

  it('name a member that left by the last row held of it, and one never held as a former member', () => {
    const { group } = joined();
    const person = row('row-member-human', { id: 'mina', name: 'Mina', seq: 3 });
    group.apply([person, row('row-member-human', { id: 'mina', name: 'Mina Li', seq: 4 })]);
    expect(group.nameOf('mina')).toBe('Mina Li');
    group.apply([gone('member', 'mina', 900), gone('member', 'never-held', 901)]);
    group.reset();
    expect(group.member('mina')).toBeUndefined();
    expect(group.nameOf('mina')).toBe('Mina Li');
    expect(group.nameOf('never-held')).toBe('Former member');
    expect(group.nameOf(undefined)).toBe('Former member');
  });

  it('know the person at this browser among the members, and find a person name or task by id', () => {
    const { group } = joined();
    expect(group.me).toBeUndefined();
    expect(group.personName(user)).toBeUndefined();
    expect(group.task(task)).toBeUndefined();
    // An AI carries its owner's user id too, and comes first by name.
    const ai = row('row-member-ai', { name: 'Alpha AI' });
    const aiOnly = row('row-member-ai', { id: 'solo-ai', user: 'ai-owner', name: 'Beta AI' });
    const stranger = row('row-member-human', { id: 'other', user: 'someone', name: 'Mina' });
    const owner = row('row-member-human', { name: 'Zoe' }) as p.HumanMemberRow;
    const taskRow = row('row-task') as p.TaskRow;
    const sameIdNote = row('row-note', { id: 'same' });
    group.apply([ai, aiOnly, stranger, owner, taskRow, sameIdNote]);
    expect(group.me).toBe(owner);
    expect(group.personName(user)).toBe('Zoe');
    expect(group.personName('someone')).toBe('Mina');
    expect(group.personName('ai-owner')).toBeUndefined();
    expect(group.personName('nobody')).toBeUndefined();
    expect(group.task(taskRow.id)).toBe(taskRow);
    expect(group.task('same')).toBeUndefined();
    expect(group.task('missing')).toBeUndefined();

    group.apply([gone('member', owner.id, 900), gone('task', taskRow.id, 901)]);
    expect(group.personName(user)).toBe('Zoe');
    expect(group.task(taskRow.id)).toBeUndefined();
  });

  it('hold the group row and the time of the last main-line message', () => {
    const { group } = joined();
    expect(group.info).toBeUndefined();
    expect(group.latest).toBe(0);
    const info = row('row-group');
    group.apply([info, row('row-group', { id: 'another-group', created: 1 })]);
    expect(group.info).toBe(info);
    expect(group.latest).toBe(1763599995000);
    group.apply([text('a', 10, { ts: 30 }), text('b', 20, { ts: 50 }), text('c', 30, { ts: 40 })]);
    expect(group.latest).toBe(40);
    group.apply([text('d', 40, { ts: 90, thread: task })]);
    expect(group.latest).toBe(40);
  });

  it('take the name from the list of the node', () => {
    const { home, group } = joined();
    expect(group.name).toBe('Website');
    expect(group.g).toBe(website);
    expect(group.home).toBe(home);
  });
});

describe('waiting for you', () => {
  const brief = (id: string, seq: number, changes: object = {}) =>
    row('row-msg-brief-pending', { id, seq, pos: seq, ...changes });
  const approval = (id: string, seq: number, changes: object = {}) =>
    row('row-msg-approval-pending', { id, seq, pos: seq, ...changes });
  const decision = (id: string, seq: number, changes: object = {}) =>
    row('row-msg-decision-pending', { id, seq, pos: seq, ...changes });
  const confirm = (id: string, seq: number, to: string[]) =>
    row('row-msg-confirm-pending', {
      id,
      seq,
      pos: seq,
      by: 'system',
      ...body('row-msg-confirm-pending', { to }),
    });
  const body = (name: string, changes: object) => ({
    body: { ...(p.decode(p.MsgRow, goldens[name]).body as object), ...changes },
  });

  function withMe() {
    const { group } = joined();
    group.apply([row('row-member-human')]);
    return group;
  }

  it('lists the pending cards that this person has to act on, oldest first', () => {
    const group = withMe();
    group.apply([
      confirm('confirm', 40, [user]),
      decision('decision', 30),
      brief('brief', 10),
      approval('approval', 20),
    ]);
    expect(group.waiting.map((msg) => msg.id)).toEqual([
      'brief',
      'approval',
      'decision',
      'confirm',
    ]);
  });

  it('leaves out the cards of other people', () => {
    const group = withMe();
    group.apply([
      brief('brief', 10, body('row-msg-brief-pending', { requester: 'someone-else' })),
      approval('approval', 20, body('row-msg-approval-pending', { approvers: ['someone'] })),
      decision('decision', 30, body('row-msg-decision-pending', { to: ['someone'] })),
      confirm('confirm', 40, ['someone']),
    ]);
    expect(group.waiting).toEqual([]);
  });

  it('leaves out a brief while this person is no member of the group', () => {
    const { group } = joined();
    group.apply([brief('mine', 10)]);
    expect(group.waiting).toEqual([]);
  });

  it('leaves out what is decided, and what is no card to decide', () => {
    const group = withMe();
    group.apply([
      row('row-msg-brief-confirmed', { id: 'confirmed' }),
      row('row-msg-approval-approved', { id: 'approved' }),
      row('row-msg-decision-decided', { id: 'decided' }),
      row('row-msg-confirm-denied', {
        id: 'denied',
        ...body('row-msg-confirm-denied', { to: [user] }),
      }),
      row('row-msg-call-waiting', { id: 'call' }),
      text('text', 5),
      // A kind that is no card is never waited for, whatever it carries.
      text('odd', 6, { state: { status: 'pending' }, body: { to: [user], approvers: [user] } }),
    ]);
    expect(group.waiting).toEqual([]);
  });
});

describe('the request of a confirm card that waits', () => {
  const caller = row('row-member-ai', { id: 'caller', name: 'Caller' });
  const answerer = row('row-member-ai', { id: codex, name: 'Codex' });
  const call = row('row-msg-call-waiting', { id: 'call', by: 'caller', thread: task });
  const card = (id: string, re: string | null, changes: object = {}) =>
    row('row-msg-confirm-pending', {
      id,
      re,
      by: 'system',
      body: { what: 'ask', ai: codex, to: [user] },
      ...changes,
    }) as p.MsgRow;
  const fetchRow = (id: string) => ({
    t: 'fetch',
    g: website,
    r: 'msg',
    row: id,
    before: 0,
    limit: 1,
  });

  /** A cold read that brings these rows. */
  async function readWith(...of: p.Row[]) {
    const all = joined();
    all.link.push(rows(caller, answerer, ...of));
    all.asked[0].answer(synced(815));
    await settle();
    return { ...all, asked: all.asked.slice(1) };
  }

  it('is fetched when the read did not bring it, once for each request', async () => {
    const { group, asked } = await readWith(
      card('first', 'call'),
      card('second', 'call'),
      card('third', 'mention'),
    );
    expect(asked.map((ask) => ask.req)).toEqual([fetchRow('call'), fetchRow('mention')]);
    const sentence = () => subject(group, group.waiting[0]);
    expect(sentence()).toBe('Let Codex answer the call from an unknown requester.');
    asked[0].answer(fetched([call], false));
    asked[1].answer({ re: 2, err: { code: 'internal', msg: 'no' } });
    await settle();
    expect(sentence()).toBe('Let Codex answer the call from Caller.');
    expect(group.rows.has('msg mention')).toBe(false);
    expect(group.cursor).toBe(815);
  });

  it('is not fetched when it is held, was removed, or there is none', async () => {
    const { asked } = await readWith(
      call,
      gone('msg', 'removed', 700),
      row('row-task', { id: 'started' }),
      card('held', 'call'),
      card('gone', 'removed'),
      card('role', 'started'),
      card('watch', null, { by: 'caller', body: { what: 'watch', ai: codex, to: [user] } }),
      card('other', 'theirs', { body: { what: 'ask', ai: codex, to: ['somebody'] } }),
      card('over', 'past', { state: { status: 'expired', at: 1 } }),
      row('row-msg-decision-pending', { id: 'decision', re: 'question' }),
    );
    expect(asked).toEqual([]);
  });

  it('is dropped when it comes too late', async () => {
    const { home, group, asked } = await readWith(card('first', 'call'));
    void group.sync(home.ctl!);
    asked[0].answer(fetched([call], false));
    await settle();
    expect(group.rows.has('msg call')).toBe(false);
  });

  it('stays unknown when the connection loses it', async () => {
    const { group, asked } = await readWith(card('first', 'call'));
    asked[0].fail();
    await settle();
    expect(group.rows.has('msg call')).toBe(false);
  });
});

describe('the thread of an active task that ends with a notice', () => {
  const noticed = (id: string, changes: object = {}) =>
    row('row-task', {
      id,
      thread: { count: 2, rounds: 0, last: { by: 'system', kind: 'system', text: '', ts: 5 } },
      ...changes,
    });

  it('has its newest page read with the group, so that what the notice says is held', async () => {
    const all = joined();
    all.link.push(
      rows(
        noticed('stuck'),
        noticed('second', { num: 13 }),
        noticed('paused', { state: 'paused' }),
        noticed('done', { state: 'done' }),
        row('row-task', { id: 'talking' }),
        row('row-task', { id: 'silent', thread: { count: 0, rounds: 0 } }),
        gone('task', 'removed', 700),
        { ...noticed('gone-noticed'), gone: true } as unknown as p.Row,
        row('row-member-ai'),
        row('row-member-ai', { id: 'ai-active', state: 'active' }),
      ),
    );
    all.asked[0].answer(synced(815));
    await settle();
    const { group, asked } = all;
    expect(asked.slice(1).map((ask) => ask.req)).toEqual([fetch(0, 'stuck'), fetch(0, 'second')]);
    const notice = row('row-msg-system', { id: 'n', thread: 'stuck', seq: 700, pos: 700 });
    asked[1].answer(fetched([notice], false));
    await settle();
    expect(group.thread('stuck').map((msg) => msg.id)).toEqual(['n']);
    expect(group.paging('stuck').more).toBe(false);
    expect(group.cursor).toBe(815);
  });
});

describe('a message sought by its id', () => {
  it('is settled when it is held, and when the home answers, also with a refusal', async () => {
    const { group, asked } = joined();
    group.apply([text('held', 5)]);
    expect(await group.seek('held')).toBe(true);
    expect(asked).toHaveLength(1);
    const refused = group.seek('old');
    asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no' } });
    expect(await refused).toBe(true);
    const found = group.seek('old');
    asked[2].answer(fetched([text('old', 1)], false));
    expect(await found).toBe(true);
    expect(group.rows.has('msg old')).toBe(true);
  });

  it('is not settled without a connection, by one that loses it, or by an answer that is late', async () => {
    const { home, group, asked, link } = joined();
    const late = group.seek('old');
    void group.sync(home.ctl!);
    asked[1].answer(fetched([text('old', 1)], false));
    expect(await late).toBe(false);
    const lost = group.seek('old');
    asked[3].fail();
    expect(await lost).toBe(false);
    link.offline();
    expect(await group.seek('old')).toBe(false);
    expect(asked).toHaveLength(4);
  });
});

describe('the subject of a message', () => {
  const group = joined().group;
  const msg = (name: string, changes: object = {}) => row(name, changes) as p.MsgRow;
  const without = (name: string, field: string) => {
    const { [field]: _dropped, ...body } = p.decode(p.MsgRow, goldens[name]).body as Record<
      string,
      unknown
    >;
    return msg(name, { body });
  };

  it('is the title of a brief and the question of a decision', () => {
    expect(subject(group, msg('row-msg-brief-pending', { text: 'Here is the brief.' }))).toBe(
      'Show connection paths',
    );
    expect(subject(group, msg('row-msg-decision-pending'))).toBe('Where should the path appear?');
  });

  it('is the reason of an approval, or else the request itself', () => {
    expect(subject(group, msg('row-msg-approval-pending'))).toBe(
      'Time the path change in a browser.',
    );
    expect(subject(group, without('row-msg-approval-pending', 'why'))).toBe(
      'pnpm exec playwright install chromium',
    );
  });

  it('is the request of a confirmation', () => {
    group.apply([row('row-member-ai', { id: 'TEcBBAeLwcuEpP9Z0Sekug', name: 'Claude Code' })]);
    group.apply([row('row-member-human', { name: 'Pat' })]);
    expect(subject(group, msg('row-msg-confirm-pending'))).toBe(
      'Let Pat watch Claude Code’s terminal.',
    );
  });

  it('is the text of any other message', () => {
    expect(subject(group, text('a', 1))).toBe('The path is direct.');
    expect(subject(group, msg('row-msg-question'))).toBe('Should the path include latency?');
  });
});

describe('a home', () => {
  it('lists the groups of its node and reads each', () => {
    const home = new Home(me);
    expect([home.ctl, home.groups, home.device, home.name, home.owner]).toEqual([
      undefined,
      [],
      '',
      '',
      false,
    ]);
    expect(home.me).toBe(me);
    const { ctl, asked } = connect(home, [listed('one', 'One'), listed('two', 'Two')]);
    expect(home.ctl).toBe(ctl);
    expect([home.device, home.name, home.owner]).toEqual([
      'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q',
      'workstation',
      true,
    ]);
    expect(home.groups.map((group) => [group.g, group.name])).toEqual([
      ['one', 'One'],
      ['two', 'Two'],
    ]);
    expect(asked.map((ask) => ask.req)).toEqual([sync(0, 'one'), sync(0, 'two')]);
  });

  it('says whose node it is not', () => {
    const home = new Home(me);
    connect(home, [], { name: 'laptop', owner: false });
    expect([home.name, home.owner]).toEqual(['laptop', false]);
  });

  it('shows its groups from the rows held while the node cannot be reached, and reads on when it returns', async () => {
    const { home, group, link } = await read();
    link.push(rows(text('a', 816)));
    link.offline();
    expect(home.ctl).toBeUndefined();
    expect(home.groups).toEqual([group]);
    expect(group.main.map((msg) => msg.id)).toEqual(['a']);

    const again = connect(home, [listed(website, 'Website 2')]);
    expect(home.ctl).toBe(again.ctl);
    expect(home.groups).toEqual([group]);
    expect(group.name).toBe('Website 2');
    expect(again.asked.map((ask) => ask.req)).toEqual([sync(816)]);
  });

  it('replaces its list at a groups push and reads only the group that is new', async () => {
    const { home, group, asked, link } = await read();
    link.push({ t: 'groups', groups: [listed('new', 'Docs'), listed(website, 'Site')] });
    expect(home.groups.map((each) => [each.g, each.name])).toEqual([
      ['new', 'Docs'],
      [website, 'Site'],
    ]);
    expect(home.groups[1]).toBe(group);
    expect(asked.slice(1).map((ask) => ask.req)).toEqual([sync(0, 'new')]);

    // One that left the list stays until the home has said that it did not move.
    asked[1].answer({ ...synced(0), g: 'new' });
    await settle();
    link.push({ t: 'groups', groups: [listed('new', 'Docs')] });
    expect(home.groups.map((each) => each.g)).toEqual(['new', website]);
    expect(asked.slice(2).map((ask) => ask.req)).toEqual([sync(815)]);
    asked[2].answer({ re: 3, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(home.groups.map((each) => each.g)).toEqual(['new']);
  });

  it('gives each push to the group it names and drops the others', async () => {
    const home = new Home(me);
    const { link } = connect(home, [listed('one'), listed('two')]);
    const [one, two] = home.groups;
    link.push({ t: 'rows', g: 'two', rows: [text('a', 5)] });
    link.push({ t: 'rows', g: 'one', rows: [text('b', 6)] });
    link.push({ t: 'rows', g: 'gone', rows: [text('c', 7)] });
    link.push({ t: 'reset', g: 'gone' });
    link.push({ t: 'devlog', user, entries: [] });
    expect([...one.rows.keys()]).toEqual(['msg b']);
    expect([...two.rows.keys()]).toEqual(['msg a']);
    link.push({ t: 'reset', g: 'two' });
    expect([one.rows.size, two.rows.size]).toEqual([1, 0]);
    expect(home.hostInfo).toBeUndefined();
    expect([...home.terminalSizes]).toEqual([]);
  });

  it('gives live work to who watches the group it names, and drops the rest', () => {
    const home = new Home(me);
    const { link } = connect(home, [listed('one'), listed('two')]);
    const heard: unknown[] = [];
    home.groups[0].onwork = (push) => heard.push(push);
    const live = (g: string): p.Push => ({ t: 'live', g, steps: [] });
    for (const g of ['gone', 'two', 'one']) link.push(live(g));
    link.push({ t: 'rows', g: 'one', rows: [text('a', 5)] });
    expect(heard).toEqual([live('one')]);
  });

  it('keeps a group that is listed again before the home has said where it went', async () => {
    const { home, group, link, asked } = await read(815);
    link.push({ t: 'groups', groups: [] });
    link.push({ t: 'groups', groups: [listed(website, 'Listed again')] });
    expect(asked.map(({ req }) => req)).toEqual([sync(0), sync(815), sync(815)]);
    asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(home.groups).toEqual([group]);
    asked[2].answer(synced(815));
    await settle();
    // Listed, it is no longer on its way out: a read that fails does not drop it.
    link.push({ t: 'groups', groups: [listed(website)] });
    expect(asked).toHaveLength(3);
    home.refused(group, { code: 'internal', msg: 'the node failed' });
    expect(home.groups).toEqual([group]);
  });

  it('asks again after a lost connection where a group that left its list went', async () => {
    const { home, group, link } = await read(815);
    link.push({ t: 'groups', groups: [] });
    link.offline();
    await settle();
    expect(home.groups).toEqual([group]);
    const again = connect(home, []);
    expect(again.asked.map(({ req }) => req)).toEqual([sync(815)]);
    again.asked[0].answer({ re: 1, err: { code: 'unknown_device', msg: 'not a member' } });
    await settle();
    expect(home.groups).toEqual([]);
  });

  it('reads a fresh group when one that is gone is listed again', async () => {
    const { home, group, link, asked } = await read(815);
    link.push({ t: 'groups', groups: [] });
    asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(home.groups).toEqual([]);
    link.push({ t: 'groups', groups: [listed(website, 'Listed again')] });
    expect(home.groups).toHaveLength(1);
    expect(home.groups[0]).not.toBe(group);
    expect([home.groups[0].name, home.groups[0].cursor, home.groups[0].rows.size]).toEqual([
      'Listed again',
      0,
      0,
    ]);
    expect(asked.map(({ req }) => req)).toEqual([sync(0), sync(815), sync(0)]);
  });

  it('hands on the homes a host.info push names', () => {
    const { home, link } = joined();
    const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
    link.push(info);
    expect(home.hostInfo).toBe(info);
    home.onhomes = vi.fn();
    link.push(info);
    expect(home.onhomes).toHaveBeenCalledExactlyOnceWith(info.homes);
  });

  it('takes pushes from the last connection to come online and from no other', async () => {
    const home = new Home(me);
    const early = home.connect();
    const first = connect(home);
    const group = home.groups[0];
    // A connection on which the node has not answered hello is not the home's yet.
    early.push(rows(text('early', 1)));
    expect(group.rows.size).toBe(0);
    first.link.push(rows(text('a', 2)));
    expect([...group.rows.keys()]).toEqual(['msg a']);

    const second = connect(home);
    first.link.push(rows(text('stale', 3)));
    first.link.push(reset);
    first.link.push({ t: 'groups', groups: [] });
    expect([...group.rows.keys()]).toEqual(['msg a']);
    expect(home.groups).toEqual([group]);
    second.link.push(rows(text('b', 4)));
    expect([...group.rows.keys()]).toEqual(['msg a', 'msg b']);
  });

  it('stays online when a connection that was replaced goes, and takes nothing from one that is gone', () => {
    const home = new Home(me);
    expect(home.reaching).toBe(false);
    home.reaching = true;
    const first = connect(home);
    expect(home.reaching).toBe(false);
    const second = connect(home);
    first.link.offline();
    expect(home.ctl).toBe(second.ctl);

    second.link.offline();
    expect(home.ctl).toBeUndefined();
    expect(home.reaching).toBe(false);
    second.link.push(rows(text('a', 2)));
    expect(home.groups[0].rows.size).toBe(0);
  });
});

describe('commands', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(1763600000000);
  });

  const keysOf = (example: string) => Object.keys(JSON.parse(goldens[example]));

  it('are signed by this device and answered by the node', async () => {
    const { home, group, asked } = joined();
    const sending = group.post('Hello @Codex', [codex]);
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    const payload = p.decode(p.Post, signed[0]);
    expect(payload).toEqual({
      t: 'post',
      n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
      ts: 1763600000000,
      g: website,
      kind: 'text',
      thread: null,
      main: false,
      text: 'Hello @Codex',
      mentions: [codex],
      re: null,
      body: {},
    });
    // The fields of the wire example of a post, in its order; only an AI's post has `as`.
    expect(Object.keys(JSON.parse(signed[0]))).toEqual(
      keysOf('post-text').filter((field) => field !== 'as'),
    );
    expect(asked[1].req).toEqual({
      t: 'cmd',
      env: { p: signed[0], k: 'device', s: 'signature' },
    });
    asked[1].answer({ re: 2, ok: true });
    expect(await sending).toEqual({ re: 2, ok: true });

    void group.post('In the thread', [], 'DrtCn6htSBwmMPrFPbHJHA');
    await vi.waitFor(() => expect(signed).toHaveLength(2));
    expect(p.decode(p.Post, signed[1])).toMatchObject({
      thread: 'DrtCn6htSBwmMPrFPbHJHA',
      main: false,
      text: 'In the thread',
    });
    await vi.waitFor(() => expect(asked).toHaveLength(3));

    const refused = home.command({ t: 'jump', g: website, msg: 'a' });
    await vi.waitFor(() => expect(asked).toHaveLength(4));
    asked[3].answer({ re: 4, err: { code: 'conflict', msg: 'nothing to jump' } });
    expect(await refused).toEqual({ re: 4, err: { code: 'conflict', msg: 'nothing to jump' } });
  });

  describe('that correct an AI', () => {
    const rules = {
      n: 1798000002101,
      ai: codex,
      task,
      k: 'doc',
      text: 'docs/rules.md',
      has: true as const,
    };
    const at = { task: rules.task, assignee: codex };

    /** The post that says what is wrong with a step while the group holds the rows. */
    async function corrected(step: LiveStep, quote: string, ...held: p.Row[]) {
      const { group } = joined();
      group.apply(held);
      void group.correct(step, quote, 'By dishes, not by people.');
      await vi.waitFor(() => expect(signed).toHaveLength(1));
      return JSON.parse(signed.splice(0)[0]);
    }

    it('say which words of which step are wrong, as the wire example does', async () => {
      const running = row('row-task', { id: at.task, assignee: at.assignee, state: 'running' });
      const post = await corrected(rules, 'split by people', running);
      expect(post).toEqual({
        t: 'post',
        n: expect.any(String),
        ts: 1763600000000,
        g: website,
        kind: 'text',
        thread: task,
        main: false,
        text: 'By dishes, not by people.',
        mentions: [codex],
        re: task,
        body: { at: { n: rules.n, doc: 'docs/rules.md', quote: 'split by people' } },
      });
      const example = JSON.parse(goldens['post-text-at']);
      expect(Object.keys(post)).toEqual(Object.keys(example));
      expect(Object.keys(post.body.at)).toEqual(Object.keys(example.body.at));
      p.decode(p.Post, JSON.stringify(post));
    });

    it('name a document only when the step is a version of one', async () => {
      const post = await corrected({ ...rules, k: 'act', act: 'edit' }, 'by people');
      expect(post.body).toEqual({ at: { n: rules.n, quote: 'by people' } });
    });

    it('go to the thread of a task only while the AI is at it, and always name the task', async () => {
      const of = (changes: object) => row('row-task', { ...at, id: at.task, ...changes });
      const sent = async (step: LiveStep, ...held: p.Row[]) => {
        const { thread, re } = await corrected(step, 'words', ...held);
        return [thread, re];
      };
      expect(await sent(rules, of({ state: 'review' }))).toEqual([task, task]);
      expect(await sent(rules, of({ state: 'done' }))).toEqual([null, task]);
      expect(await sent(rules, of({ state: 'cancelled' }))).toEqual([null, task]);
      expect(await sent(rules, of({ state: 'running', assignee: user }))).toEqual([null, task]);
      expect(await sent(rules)).toEqual([null, task]);
      const none = { ...rules, task: undefined };
      expect(await sent(none, of({ state: 'running' }))).toEqual([null, null]);
    });

    it('quote the beginning of many words, and no half of a character', async () => {
      const post = await corrected(rules, `${'😀'.repeat(500)}rest`);
      expect(post.body.at.quote).toBe('😀'.repeat(500));
    });
  });

  it('create a group that the nonce names, as the wire example of the command has it', async () => {
    const { home, asked } = joined();
    const creating = home.create({ name: 'Docs', member_name: 'Alex' });
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    const payload = p.decode(p.GroupCreate, signed[0]);
    expect(payload).toEqual({
      t: 'group',
      n: expect.any(String),
      ts: 1763600000000,
      g: payload.n,
      op: 'create',
      name: 'Docs',
      member_name: 'Alex',
    });
    expect(Object.keys(JSON.parse(signed[0]))).toEqual(keysOf('group-create'));
    asked[1].answer({ re: 2, ok: true });
    expect(await creating).toEqual({ g: payload.n, answer: { re: 2, ok: true } });
  });

  it('give each command a nonce of its own, or the one handed to them', async () => {
    const { home, asked } = joined();
    void home.command({ t: 'jump', g: website, msg: 'a' });
    void home.command({ t: 'jump', g: website, msg: 'a' });
    void home.command({ t: 'jump', g: website, msg: 'a' }, 'again');
    await vi.waitFor(() => expect(asked).toHaveLength(4));
    const nonces = signed.map((payload) => JSON.parse(payload).n);
    expect(nonces[0]).not.toBe(nonces[1]);
    expect(nonces[2]).toBe('again');
  });

  it('are answered as lost when the node cannot be reached or the connection breaks', async () => {
    const { group, asked, link } = joined();
    const breaking = group.post('one', []);
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    asked[1].fail();
    expect(await breaking).toEqual(lost());

    link.offline();
    expect(await group.post('two', [])).toEqual(lost());
    expect(signed).toHaveLength(2);
    expect(asked).toHaveLength(2);
  });
});

describe('every group', () => {
  const home = (...groups: string[]) => {
    const made = new Home(me);
    connect(
      made,
      groups.map((g) => listed(g, g)),
    );
    homes.push(made);
    return made;
  };

  it('starts with no home', () => {
    expect(homesAtFirst).toEqual([]);
  });

  it('is listed with the newest main line first', () => {
    const first = home('quiet', 'old');
    const second = home('busy', 'new');
    expect(recent().map((group) => group.g)).toEqual(['quiet', 'old', 'busy', 'new']);
    first.groups[1].apply([text('a', 1, { ts: 100 })]);
    second.groups[0].apply([text('a', 1, { ts: 300 })]);
    second.groups[1].apply([text('a', 1, { ts: 200 })]);
    expect(recent().map((group) => group.g)).toEqual(['busy', 'new', 'old', 'quiet']);
    expect(first.groups.map((group) => group.g)).toEqual(['quiet', 'old']);
  });

  it('is found by its id', () => {
    const first = home('one');
    const second = home('two', 'three');
    expect(find('three')).toBe(second.groups[1]);
    expect(find('one')).toBe(first.groups[0]);
    expect(find('four')).toBeUndefined();
    expect(find(undefined)).toBeUndefined();
  });
});

describe('following a moved group', () => {
  const moved = { re: 1, err: { code: 'moved', msg: 'The group has moved.', home: 'destination' } };

  function destination(home: Home) {
    home.device = 'source';
    const target = new Home(me);
    target.device = 'destination';
    home.onmove = vi.fn((g, id) => {
      expect(id).toBe('destination');
      home.move(g, target);
    });
    return target;
  }

  it('keeps cached rows and the route while following sync, and reads again after import', async () => {
    const { home, group, asked, link } = joined();
    group.apply([text('kept', 4)]);
    const target = destination(home);
    const read = vi.spyOn(group, 'sync').mockResolvedValue(undefined);
    homes.push(home, target);
    asked[0].answer(moved);
    await settle();
    expect(read).toHaveBeenCalledTimes(0);
    read.mockRestore();
    expect(home.groups).toEqual([]);
    expect(target.groups).toEqual([group]);
    expect(find(website)).toBe(group);
    expect(group.home).toBe(target);
    expect(group.main.map((msg) => msg.id)).toEqual(['kept']);
    link.push(rows(text('late', 5)));
    expect(group.main.map((msg) => msg.id)).toEqual(['kept']);
    const next = connect(target, [], { device: 'destination' });
    expect(target.groups).toEqual([group]);
    expect(next.asked.map(({ req }) => req)).toEqual([sync(0)]);
    next.asked[0].answer({ re: 1, err: { code: 'not_found', msg: 'not imported' } });
    await settle();
    expect(group.paging().failed).toBe(true);
    next.link.push({ t: 'groups', groups: [listed(website, 'Imported')] });
    expect(next.asked.map(({ req }) => req)).toEqual([sync(0), sync(0)]);
    next.asked[1].answer(synced(6));
    await settle();
    expect([group.name, group.paging().failed, group.cursor]).toEqual(['Imported', false, 6]);
    expect(target.groups).toEqual([group]);
    // Imported, it can leave the list of its new home as any other.
    next.link.push({ t: 'groups', groups: [] });
    expect(next.asked.map(({ req }) => req)).toEqual([sync(0), sync(0), sync(6)]);
    next.asked[2].answer({ re: 3, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(target.groups).toEqual([]);
  });

  it('follows fetch responses and reads the retained cursor on an already-connected destination', async () => {
    const { home, group, asked, link } = await read(815);
    link.push({ t: 'groups', groups: [listed(website), listed('stays')] });
    asked[1].answer({ ...synced(0), g: 'stays' });
    await settle();
    const target = destination(home);
    const existing = connect(target, [listed('other'), listed(website)]);
    const page = group.older();
    asked[2].answer(moved);
    await page;
    expect(home.groups.map((item) => item.g)).toEqual(['stays']);
    expect(target.groups.map((item) => item.g)).toEqual(['other', website]);
    expect(target.groups[1]).toBe(group);
    expect(existing.asked.map(({ req }) => req)).toEqual([sync(0, 'other'), sync(0), sync(815)]);
    home.follow(website, moved.err);
    expect(existing.asked.map(({ req }) => req)).toEqual([sync(0, 'other'), sync(0), sync(815)]);
    home.move('absent', target);
    expect(target.groups.map((item) => item.g)).toEqual(['other', website]);
    existing.link.push({ t: 'groups', groups: [listed(website)] });
    expect(target.groups.map((item) => item.g)).toEqual([website, 'other']);
    expect(existing.asked.map(({ req }) => req).slice(3)).toEqual([sync(0, 'other')]);
  });

  it('follows a group that left the list to the home that the old one names', async () => {
    const { home, group, asked, link } = await read();
    const target = destination(home);
    const { asked: there, link: imported } = connect(target, [], { device: 'destination' });
    link.push({ t: 'groups', groups: [listed('stays')] });
    expect([home.groups.map(({ g }) => g), group.home]).toEqual([['stays', website], home]);
    expect(asked.slice(1).map(({ req }) => req)).toEqual([sync(0, 'stays'), sync(815)]);
    asked[2].answer(moved);
    await settle();
    expect([home.groups.map(({ g }) => g), group.home]).toEqual([['stays'], target]);
    expect(target.groups).toEqual([group]);
    expect(there.map(({ req }) => req)).toEqual([sync(815)]);
    // Not imported yet: it stays, and a list without it changes nothing.
    there[0].answer({ re: 1, err: { code: 'not_found', msg: 'not imported' } });
    await settle();
    imported.push({ t: 'groups', groups: [] });
    expect(target.groups).toEqual([group]);
    expect(there).toHaveLength(1);
    // It is no longer the old home's to drop, nor to take back.
    home.refused(group, { code: 'not_found', msg: 'no such group' });
    expect(target.groups).toEqual([group]);
    imported.push({ t: 'groups', groups: [listed(website, 'Imported')] });
    expect(there.map(({ req }) => req)).toEqual([sync(815), sync(815)]);
  });

  it('follows the command whose answer names the new home while the old one is asked', async () => {
    const { home, group, asked, link } = await read();
    const target = destination(home);
    const command = group.post('once', []);
    await settle();
    link.push({ t: 'groups', groups: [] });
    asked[1].answer(moved);
    expect(await command).toEqual(moved);
    expect([home.groups, target.groups, group.home]).toEqual([[], [group], target]);
    asked[2].answer({ re: 3, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(target.groups).toEqual([group]);
    expect(home.onmove).toHaveBeenCalledExactlyOnceWith(website, 'destination');
  });

  it('ignores missing, empty and self destinations and other errors', () => {
    const { home } = joined();
    destination(home);
    for (const err of [
      { code: 'forbidden', home: 'destination' },
      { code: 'moved' },
      { code: 'moved', home: '' },
      { code: 'moved', home: 'source' },
    ])
      home.follow(website, { ...err, msg: 'refused' });
    expect(home.onmove).toHaveBeenCalledTimes(0);
    const standalone = new Home(me);
    standalone.follow(website, moved.err);
    expect(standalone.groups).toEqual([]);
  });

  it('does not follow a command response from a connection that was replaced or lost', async () => {
    const { home, group, asked, link } = await read();
    destination(home);
    const command = group.post('late', []);
    await settle();
    link.offline();
    asked[1].answer(moved);
    expect(await command).toEqual(moved);
    expect(home.onmove).toHaveBeenCalledTimes(0);
    expect(group.home).toBe(home);
  });
});

describe('a group restored on another node', () => {
  it('is taken over from a home out of reach, and read from the start', async () => {
    const { home: lostHome, group, link } = await read(815);
    group.apply([text('kept', 815)]);
    const other = new Home(me);
    const otherConn = connect(other, [listed('mine')], { device: 'other' });
    const target = new Home(me);
    homes.push(other, lostHome, target);
    link.offline();
    const { asked, link: restored } = connect(target, [listed('also')], { device: 'restored' });
    restored.push({ t: 'groups', groups: [listed('also'), listed(website, 'Restored')] });
    expect([lostHome.groups, group.home, group.name]).toEqual([[], target, 'Restored']);
    expect(target.groups[1]).toBe(group);
    expect(find(website)).toBe(group);
    expect(group.main.map((msg) => msg.id)).toEqual(['kept']);
    // The rows of the copy can be older than those held.
    expect(asked.map(({ req }) => req)).toEqual([sync(0, 'also'), sync(0)]);
    expect(other.groups.map(({ g }) => g)).toEqual(['mine']);
    expect(otherConn.asked).toHaveLength(1);
  });

  it('is left to the home that lists it, while that one can be reached', async () => {
    const { home, group } = await read(815);
    const target = new Home(me);
    homes.push(home, target);
    const { asked, link } = connect(target, [listed(website, 'Copy'), listed('mine')]);
    expect([home.groups, group.home, group.cursor]).toEqual([[group], home, 815]);
    expect([group.name, target.groups.map(({ g }) => g)]).toEqual(['Website', ['mine']]);
    expect(asked.map(({ req }) => req)).toEqual([sync(0, 'mine')]);
    // The home's own list is not another's.
    link.push({ t: 'groups', groups: [listed('mine', 'Renamed')] });
    expect(target.groups.map(({ name }) => name)).toEqual(['Renamed']);
  });
});

describe('a group that a home within reach no longer lists', () => {
  const pair = (home: Home) => {
    const target = new Home(me);
    home.device = 'source';
    target.device = 'destination';
    home.onmove = (g) => home.move(g, target);
    homes.push(home, target);
    return target;
  };
  const moved = { re: 1, err: { code: 'moved', msg: 'The group has moved.', home: 'destination' } };

  it('is taken over by the home that lists it, before the old one has said that it moved', async () => {
    const { home, group, link } = await read(815);
    const target = pair(home);
    link.offline();
    const again = connect(home, [], { device: 'source' });
    expect(again.asked.map(({ req }) => req)).toEqual([sync(815)]);
    const { asked, link: there } = connect(target, [listed(website, 'Moved')]);
    expect(recent()).toEqual([group]);
    expect([home.groups, group.home, group.name]).toEqual([[], target, 'Moved']);
    expect(asked.map(({ req }) => req)).toEqual([sync(0)]);
    again.asked[0].answer(moved);
    await settle();
    expect(recent()).toEqual([group]);
    expect(asked).toHaveLength(1);
    there.push({ t: 'groups', groups: [listed(website, 'Moved'), listed('new')] });
    expect(target.groups.map(({ g }) => g)).toEqual([website, 'new']);
  });

  it('returns to the old home when its import failed and the file was imported there again', async () => {
    const { home, group, link, asked } = await read(815);
    const target = pair(home);
    const there = connect(target, [], { device: 'destination' });
    link.push({ t: 'groups', groups: [] });
    asked[1].answer(moved);
    await settle();
    there.asked[0].answer({ re: 1, err: { code: 'not_found', msg: 'not imported' } });
    await settle();
    expect(target.groups).toEqual([group]);
    link.push({ t: 'groups', groups: [listed(website, 'Again')] });
    expect(recent()).toEqual([group]);
    expect([target.groups, group.home, group.name]).toEqual([[], home, 'Again']);
    expect(asked.slice(2).map(({ req }) => req)).toEqual([sync(0)]);
    link.push({ t: 'groups', groups: [listed(website, 'Again'), listed('new')] });
    expect(home.groups.map(({ g }) => g)).toEqual([website, 'new']);
  });

  it('is listed by its new home once that has answered a read of it', async () => {
    const { home, group, asked } = await read(815);
    const target = pair(home);
    // The old connection is dead, and the browser does not know yet.
    const there = connect(target, [listed(website)], { device: 'destination' });
    expect(target.groups).toEqual([]);
    const page = group.older();
    asked[1].answer(moved);
    await page;
    expect(there.asked.map(({ req }) => req)).toEqual([sync(815)]);
    there.asked[0].answer(synced(820));
    await settle();
    there.link.push({ t: 'groups', groups: [] });
    expect(there.asked.map(({ req }) => req)).toEqual([sync(815), sync(820)]);
    there.asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(recent()).toEqual([]);
  });
});

describe('a group known from another node', () => {
  it('is shown by its name until its home lists it', async () => {
    const home = new Home(me);
    homes.push(home);
    home.expect(website, 'Website');
    home.expect(website, 'Again');
    home.expect('gone', 'Gone');
    expect(home.groups.map(({ g, name, home }) => [g, name, home])).toEqual([
      [website, 'Website', home],
      ['gone', 'Gone', home],
    ]);
    const [group] = home.groups;
    const { asked } = connect(home, [listed(website, 'Site')]);
    expect(home.groups[0]).toBe(group);
    expect(group.name).toBe('Site');
    expect(asked.map(({ req }) => req)).toEqual([sync(0), sync(0, 'gone')]);
    asked[1].answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    await settle();
    expect(home.groups).toEqual([group]);
  });

  it('is asked for at a home that can be reached: one that moved is followed', async () => {
    const home = new Home(me);
    const target = new Home(me);
    homes.push(home, target);
    const { asked } = connect(home, [], { device: 'source' });
    home.onmove = vi.fn((g) => home.move(g, target));
    home.expect(website, 'Website');
    expect(home.groups.map(({ g, name }) => [g, name])).toEqual([[website, 'Website']]);
    expect(asked.map(({ req }) => req)).toEqual([sync(0)]);
    asked[0].answer({ re: 1, err: { code: 'moved', msg: 'moved', home: 'destination' } });
    await settle();
    expect(home.onmove).toHaveBeenCalledExactlyOnceWith(website, 'destination');
    expect([home.groups, target.groups.map(({ g }) => g)]).toEqual([[], [website]]);
  });

  it('is dropped when a home that can be reached does not let it be read', async () => {
    const home = new Home(me);
    homes.push(home);
    const { asked } = connect(home, []);
    home.expect(website, 'Website');
    asked[0].answer({ re: 1, err: { code: 'forbidden', msg: 'not a member' } });
    await settle();
    expect(home.groups).toEqual([]);
  });

  it('is left to any home that holds it', () => {
    const other = new Home(me);
    homes.push(other);
    other.expect(website, 'Website');
    expect(other.groups.map(({ g }) => g)).toEqual([website]);
    new Home(me).expect(website, 'Website');
    const third = new Home(me);
    third.expect(website, 'Website');
    expect(third.groups).toEqual([]);
  });
});

describe('ids and lost answers', () => {
  it('makes a new random id each time', () => {
    const ids = [newId(), newId()];
    expect(ids[0]).not.toBe(ids[1]);
    for (const id of ids) expect(p.decode(p.Id, JSON.stringify(id))).toBe(id);
  });

  it('answers a lost request with a code of its own', () => {
    expect(lost()).toEqual({ re: 0, err: { code: 'lost', msg: 'connection lost' } });
  });

  it('makes a group for a home', () => {
    const home = new Home(me);
    const group = new Group(home, 'g');
    expect([group.home, group.g, group.name, group.cursor]).toEqual([home, 'g', '', 0]);
    // Nothing is live before the first synced.
    group.apply([text('a', 7)]);
    expect(group.cursor).toBe(0);
  });
});

describe('the request to open the create-group dialog', () => {
  it('starts closed and is taken once', async () => {
    vi.resetModules();
    const fresh = await import('./groups.svelte');
    expect(fresh.creating).toEqual({ open: false });
    expect(fresh.takeCreate()).toBe(false);

    expect(takeCreate()).toBe(false);
    creating.open = true;
    expect(takeCreate()).toBe(true);
    expect(takeCreate()).toBe(false);
  });
});

describe('blackboard rows, archiving and fetches', () => {
  it('lists non-gone requirements newest first and returns open entries by pos', () => {
    const { group } = joined();
    const r1 = row('row-req', { id: 'r1', num: 1, pos: 100, seq: 100 });
    const r2 = row('row-req', { id: 'r2', num: 2, pos: 200, seq: 200 });
    const r3 = row('row-req', { id: 'r3', num: 3, pos: 300, seq: 300 });
    const e1 = row('row-board-claim', { id: 'e1', req: 'r1', pos: 150, seq: 150 });
    const e1b = row('row-board-claim', { id: 'e1b', req: 'r1', pos: 130, seq: 130 });
    const e2 = row('row-board-question', { id: 'e2', req: 'r1', pos: 120, seq: 120 });
    const e3 = row('row-board-claim', { id: 'e3', req: 'r2', pos: 210, seq: 210 });
    group.apply([r1, r3, r2, e1, e1b, e2, e3, gone('req', 'r3', 310), gone('board', 'e2', 311)]);
    expect(group.reqs.map((r) => r.id)).toEqual(['r2', 'r1']);
    expect(group.entries('r1').map((e) => e.id)).toEqual(['e1b', 'e1']);
    expect(group.entries('r2').map((e) => e.id)).toEqual(['e3']);
  });

  it('ignores rev rows on apply and drops or ignores board rows for archived requirements', async () => {
    const { group, link } = await read(900);
    const openReq = row('row-req', { id: 'r-open', num: 3, seq: 901, pos: 901, stage: 'working' });
    const otherReq = row('row-req', {
      id: 'r-other',
      num: 4,
      seq: 902,
      pos: 902,
      stage: 'working',
    });
    const eOpen = row('row-board-claim', { id: 'b1', req: 'r-open', seq: 903, pos: 903 });
    const eOther = row('row-board-claim', { id: 'b2', req: 'r-other', seq: 904, pos: 904 });
    const rev = row('row-rev', { id: 'b1:1', entry: 'b1', req: 'r-open', seq: 905, pos: 905 });

    link.push(rows(openReq, otherReq, eOpen, eOther, rev));
    expect(group.rows.has('rev b1:1')).toBe(false);
    expect(group.cursor).toBe(905);
    expect(group.entries('r-open').map((e) => e.id)).toEqual(['b1']);

    // Updating an open req or applying a non-req row sharing a req id does not drop its entries.
    link.push(
      rows(
        row('row-req', { id: 'r-open', num: 3, seq: 906, pos: 901, stage: 'working' }),
        text('r-other', 907, { stage: 'archived' }),
      ),
    );
    expect(group.entries('r-open').map((e) => e.id)).toEqual(['b1']);
    expect(group.entries('r-other').map((e) => e.id)).toEqual(['b2']);

    // Archiving r-open drops its held board rows while keeping r-other's rows.
    const archivedReq = row('row-req', {
      id: 'r-open',
      num: 3,
      seq: 910,
      pos: 901,
      stage: 'archived',
      archived: 1763602000000,
    });
    link.push(rows(archivedReq));
    expect(group.rows.has('board b1')).toBe(false);
    expect(group.entries('r-open')).toEqual([]);
    expect(group.entries('r-other').map((e) => e.id)).toEqual(['b2']);

    // Board rows arriving after the requirement is archived are ignored, while live cursor advances.
    const lateEntry = row('row-board-question', { id: 'b3', req: 'r-open', seq: 911, pos: 911 });
    link.push(rows(lateEntry));
    expect(group.rows.has('board b3')).toBe(false);
    expect(group.cursor).toBe(911);

    // Same-batch order [board, archived req] drops the entry too.
    const r5Entry = row('row-board-claim', { id: 'b4', req: 'r5', seq: 912, pos: 912 });
    const r5Arch = row('row-req', {
      id: 'r5',
      num: 5,
      seq: 913,
      pos: 912,
      stage: 'archived',
      archived: 1,
    });
    link.push(rows(r5Entry, r5Arch));
    expect(group.rows.has('board b4')).toBe(false);
    expect(group.entries('r5')).toEqual([]);
  });

  it('fetches paginated entry versions and archived entries newest first without caching', async () => {
    const { home, group, asked, link } = await read(900);
    const rev3 = row('row-rev', { id: 'e1:3', entry: 'e1', n: 3, pos: 950, seq: 950 });
    const rev2 = row('row-rev', { id: 'e1:2', entry: 'e1', n: 2, pos: 920, seq: 920 });
    const rev1 = row('row-rev', { id: 'e1:1', entry: 'e1', n: 1, pos: 880, seq: 880 });

    const verPromise = group.versions('e1');
    expect(asked[1].req).toEqual({
      t: 'fetch',
      g: website,
      kind: 'rev',
      entry: 'e1',
      before: 0,
      limit: 50,
    });
    asked[1].answer(fetched([rev2, rev3], true));
    await settle();
    expect(asked[2].req).toEqual({
      t: 'fetch',
      g: website,
      kind: 'rev',
      entry: 'e1',
      before: 920,
      limit: 50,
    });
    asked[2].answer(fetched([rev1, gone('rev', 'e1:0', 960), text('stray', 961)], false));
    expect(await verPromise).toEqual([rev3, rev2, rev1]);
    expect(group.rows.has('rev e1:3')).toBe(false);

    const archA = row('row-board-agreement', { id: 'a1', req: 'r1', pos: 800, seq: 800 });
    const archB = row('row-board-decision', { id: 'a2', req: 'r1', pos: 750, seq: 750 });
    const archPromise = group.archived('r1');
    expect(asked[3].req).toEqual({
      t: 'fetch',
      g: website,
      kind: 'board',
      req: 'r1',
      before: 0,
      limit: 50,
    });
    asked[3].answer(fetched([archA], true));
    await settle();
    expect(asked[4].req).toEqual({
      t: 'fetch',
      g: website,
      kind: 'board',
      req: 'r1',
      before: 800,
      limit: 50,
    });
    asked[4].answer(fetched([archB], false));
    expect(await archPromise).toEqual([archA, archB]);
    expect(group.rows.has('board a1')).toBe(false);

    // Refusal rejects with the error code and follows moved errors.
    home.device = 'src';
    const moved = vi.fn();
    home.onmove = moved;
    const refused = group.versions('e1');
    asked[5].answer({ re: 6, err: { code: 'moved', msg: 'moved', home: 'dst' } });
    await expect(refused).rejects.toMatchObject({ code: 'moved' });
    expect(moved).toHaveBeenCalledWith(website, 'dst');

    // Superseded by a new sync rejects with lost.
    const late = group.archived('r1');
    void group.sync(home.ctl!);
    asked[6].answer(fetched([archA], false));
    await expect(late).rejects.toMatchObject({ code: 'lost' });
    asked[7].answer(synced(950));
    await settle();

    // Offline rejects with lost.
    link.offline();
    await expect(group.versions('e1')).rejects.toMatchObject({ code: 'lost' });
  });

  it('includes pending meeting cards in waiting for requester and admins, and subjects meeting/summary', () => {
    const { group } = joined();
    const requesterId = 'req-member-1';
    const adminId = 'admin-member-1';
    const otherId = 'other-member-1';
    const meeting = row('row-msg-meeting-pending', {
      id: 'meet-1',
      pos: 50,
      seq: 50,
      body: {
        req: 'r1',
        title: 'Export as CSV',
        topic: 'Columns',
        attendees: [codex],
        requester: requesterId,
      },
    }) as p.MsgRow;

    // Non-admin requester sees the pending meeting card.
    group.apply([
      row('row-member-human', { id: requesterId, user, role: 'member', seq: 10 }),
      meeting,
    ]);
    expect(group.waiting.map((m) => m.id)).toEqual(['meet-1']);
    expect(subject(group, meeting)).toBe('Export as CSV');

    // Another non-admin member does not wait for the meeting card.
    group.apply([
      gone('member', requesterId, 11),
      row('row-member-human', { id: otherId, user, role: 'member', seq: 12 }),
    ]);
    expect(group.waiting).toEqual([]);

    // Admin (not requester) sees the pending meeting card.
    group.apply([
      gone('member', otherId, 13),
      row('row-member-human', { id: adminId, user, role: 'admin', seq: 14 }),
    ]);
    expect(group.waiting.map((m) => m.id)).toEqual(['meet-1']);

    // Owner (not requester) also sees the pending meeting card.
    const ownerId = 'owner-member-1';
    group.apply([
      gone('member', adminId, 15),
      row('row-member-human', { id: ownerId, user, role: 'owner', seq: 16 }),
    ]);
    expect(group.waiting.map((m) => m.id)).toEqual(['meet-1']);

    // Viewer without a member row (`me === undefined`) does not wait for the meeting card.
    group.apply([gone('member', ownerId, 17)]);
    expect(group.me).toBeUndefined();
    expect(group.waiting).toEqual([]);

    // Restore admin and mark meeting started: started meeting is no longer waiting.
    group.apply([
      row('row-member-human', { id: 'admin-member-2', user, role: 'admin', seq: 18 }),
      row('row-msg-meeting-started', { id: 'meet-1', seq: 60 }),
    ]);
    expect(group.waiting).toEqual([]);

    // Summary subject supports both task summaries and requirement summaries.
    const reqSummary = row('row-msg-summary-req') as p.MsgRow;
    expect(subject(group, reqSummary)).toBe(
      'The connection path is shown and a relayed path warns. Open the site and look at the top bar.',
    );
    const reqSummaryNoText = row('row-msg-summary-req', { id: 'sum-notext', text: '' }) as p.MsgRow;
    expect(subject(group, reqSummaryNoText)).toBe('Show the connection path; warn when relayed');
    const taskSummary = row('row-msg-summary', { id: 'sum-task', text: '' }) as p.MsgRow;
    expect(subject(group, taskSummary)).toBe('');
    const plainWithTitle = text('plain-title', 70, { text: '', body: { title: 'ignored' } });
    expect(subject(group, plainWithTitle)).toBe('');
  });

  it('consumes addingAI only for the matching group id and clears it once taken', () => {
    addingAI.g = undefined;
    expect(takeAddAI('g-1')).toBe(false);

    addingAI.g = 'g-1';
    expect(takeAddAI('g-2')).toBe(false);
    expect(addingAI.g).toBe('g-1');

    expect(takeAddAI('g-1')).toBe(true);
    expect(addingAI.g).toBeUndefined();
    expect(takeAddAI('g-1')).toBe(false);
  });
});

describe('deleted groups', () => {
  it('drops groups listed in groups.deleted without syncing and leaves open routes', async () => {
    const { home, group, asked, link } = await read(815);
    group.apply([text('a', 816)]);
    const ondeleted = vi.fn();
    home.ondeleted = ondeleted;
    route.page = 'chat';
    route.params = { g: website };
    lastChat.g = website;
    location.hash = `#/groups/${website}`;

    link.push({ t: 'groups', groups: [], deleted: [website] });
    expect(home.groups).toEqual([]);
    expect(group.rows.size).toBe(0);
    expect(asked).toHaveLength(1);
    expect(ondeleted).toHaveBeenCalledExactlyOnceWith([website]);
    expect(lastChat.g).toBeUndefined();
    expect(location.hash).toBe('#/groups');
  });

  it('drops groups listed in welcome.deleted on reconnect without syncing', async () => {
    const { home, group, link } = await read(815);
    group.apply([text('a', 816)]);
    const ondeleted = vi.fn();
    home.ondeleted = ondeleted;
    link.offline();

    const again = connect(home, [], { deleted: [website] });
    expect(home.groups).toEqual([]);
    expect(group.rows.size).toBe(0);
    expect(again.asked).toEqual([]);
    expect(ondeleted).toHaveBeenCalledExactlyOnceWith([website]);
  });

  it('drops a group immediately on a deleted error from a command', async () => {
    const { home, group, asked } = await read(815);
    const ondeleted = vi.fn();
    home.ondeleted = ondeleted;
    route.page = 'terminal';
    route.params = { g: website, member: codex };
    location.hash = `#/terminal/${website}/${codex}`;

    const posting = group.post('late', []);
    await settle();
    asked[1].answer({ re: 2, err: { code: 'deleted', msg: 'group deleted' } });
    await posting;
    expect(home.groups).toEqual([]);
    expect(ondeleted).toHaveBeenCalledExactlyOnceWith([website]);
    expect(location.hash).toBe('#/groups');
  });

  it('keeps other routes, skips empty deleted lists, tolerates unset ondeleted/unknown ids, and clears unlisted state', async () => {
    const { home, group, asked, link } = await read(815);
    const ondeleted = vi.fn();
    home.ondeleted = ondeleted;
    route.page = 'chat';
    route.params = { g: 'other-group' };
    lastChat.g = 'other-group';
    location.hash = '#/groups/other-group';

    // Empty or omitted deleted lists do not fire ondeleted.
    link.push({ t: 'groups', groups: [{ g: website, name: 'Website', seq: 815 }], deleted: [] });
    link.push({ t: 'groups', groups: [{ g: website, name: 'Website', seq: 815 }] });
    expect(ondeleted).not.toHaveBeenCalled();

    // Unknown deleted ids and unset ondeleted callback do not throw or disturb other routes.
    home.ondeleted = undefined;
    link.push({
      t: 'groups',
      groups: [{ g: website, name: 'Website', seq: 815 }],
      deleted: ['unknown-group'],
    });
    expect(home.groups).toEqual([group]);
    expect(lastChat.g).toBe('other-group');
    expect(location.hash).toBe('#/groups/other-group');

    // Deleting website leaves unrelated route/lastChat untouched even with ondeleted unset.
    link.push({ t: 'groups', groups: [], deleted: [website] });
    expect(home.groups).toEqual([]);
    expect(lastChat.g).toBe('other-group');
    expect(location.hash).toBe('#/groups/other-group');

    // Reconnecting with welcome.deleted and follow('deleted') also work when ondeleted is unset.
    const r2 = await read(815);
    r2.link.offline();
    connect(r2.home, [], { deleted: [website] });
    expect(r2.home.groups).toEqual([]);

    const r3 = await read(815);
    r3.home.follow(website, { code: 'deleted', msg: 'gone' });
    expect(r3.home.groups).toEqual([]);

    // Deleting a group that was marked unlisted ('arrives' via move) clears #unlisted so a later
    // offline expect + unlisted reconnect triggers sync.
    const r4 = await read(815);
    const dest = new Home(r4.home.me);
    r4.home.move(website, dest);
    const destOnline = connect(dest, [], { deleted: [website] });
    expect(dest.groups).toEqual([]);
    destOnline.link.offline();
    dest.expect(website, 'Restored');
    const destAgain = connect(dest, []);
    expect(destAgain.asked.map((item) => item.req.t)).toEqual(['sync']);
    destAgain.link.push({ t: 'groups', groups: [] });
    expect(destAgain.asked).toHaveLength(2);
    dest.refused(dest.groups[0], { code: 'not_found', msg: 'gone' });
    expect(dest.groups).toEqual([]);
    expect(asked).toHaveLength(1);
  });

  it('normalizes legacy req stages accepting and accepted on apply while keeping current stages', async () => {
    const { group } = await read(815);
    group.apply([
      row('row-req', { id: 'req-accepting', seq: 816, num: 1, stage: 'accepting' }),
      row('row-req', { id: 'req-accepted', seq: 817, num: 2, stage: 'accepted' }),
      row('row-req', { id: 'req-open', seq: 818, num: 3, stage: 'open' }),
    ]);
    const stages = Object.fromEntries(group.reqs.map((r) => [r.id, r.stage]));
    expect(stages).toEqual({
      'req-accepting': 'working',
      'req-accepted': 'ready',
      'req-open': 'open',
    });
  });
});
