import { describe, expect, it } from 'vitest';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import * as p from '../../lib/proto';
import { createArrivals } from './arrivals';

const sign = async (payload: string) => ({ p: payload, k: 'k', s: 's' });

/** A home with groups, each with a read waiting or not, and a connection when `connected`. */
function home(reading: boolean[], connected = true) {
  const made = new Home({ user: 'alex', sign });
  made.groups = reading.map((waits, i) =>
    Object.assign(new Group(made, `g${i}`), { reading: waits }),
  );
  if (connected) made.ctl = {} as p.Ctl;
  return made;
}

/** A home that comes online listing `groups`, on a connection whose requests the test answers. */
function online(made: Home, groups: string[]) {
  const asked: { answer(frame: object): void; fail(): void }[] = [];
  const ctl = {
    request: () =>
      new Promise((answer, fail) => asked.push({ answer, fail: () => fail(new Error()) })),
  } as unknown as p.Ctl;
  const listed = groups.map((g) => ({ g, name: g, seq: 0 }));
  made.connect().online(ctl, { ...p.decode(p.Welcome, goldens.welcome), groups: listed });
  return asked;
}

/** Lets what waits on an answer run. */
const settle = () => new Promise((done) => setTimeout(done));
const synced = (g: string) => ({ t: 'synced', re: 1, ok: true, g, seq: 1 });

describe('createArrivals', () => {
  it('sees nothing arrive from a home that cannot be reached', () => {
    const away = home([true], false);
    const arrivals = createArrivals([away]);
    expect(arrivals.next([away])).toBe(false);
  });

  it('sees nothing arrive from a home whose groups were read before it started', () => {
    const read = home([false, false]);
    const arrivals = createArrivals([read]);
    expect(arrivals.next([read])).toBe(false);
  });

  it('sees groups arrive on a connection until no read waits, and in the update the last ends', () => {
    const node = home([false, false], false);
    const arrivals = createArrivals([node]);
    node.ctl = {} as p.Ctl;
    for (const group of node.groups) group.reading = true;
    expect(arrivals.next([node])).toBe(true);
    node.groups[0]!.reading = false;
    expect(arrivals.next([node])).toBe(true);
    node.groups[1]!.reading = false;
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('sees the groups arrive again on a new connection', () => {
    const node = home([false]);
    const arrivals = createArrivals([node]);
    node.ctl = undefined;
    expect(arrivals.next([node])).toBe(false);
    node.ctl = {} as p.Ctl;
    node.groups[0]!.reading = true;
    expect(arrivals.next([node])).toBe(true);
    node.groups[0]!.reading = false;
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('does not wait for a group that is not being read', () => {
    const node = home([false], false);
    const arrivals = createArrivals([node]);
    node.ctl = {} as p.Ctl;
    expect(node.groups[0]!.live).toBe(false);
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('takes a group made or joined on a connection already read for a change, not an arrival', () => {
    const node = home([false]);
    const arrivals = createArrivals([node]);
    node.groups = [...node.groups, Object.assign(new Group(node, 'made'), { reading: true })];
    expect(arrivals.next([node])).toBe(false);
  });

  it('records every home whose groups are read, also beside one whose groups still arrive', () => {
    const slow = home([true]);
    const quick = home([false], false);
    const arrivals = createArrivals([slow, quick]);
    quick.ctl = {} as p.Ctl;
    expect(arrivals.next([slow, quick])).toBe(true);
    slow.groups[0]!.reading = false;
    expect(arrivals.next([slow, quick])).toBe(true);
    expect(arrivals.next([slow, quick])).toBe(false);
  });

  it('ends the arrival when a read is refused or breaks off, though the group is never read', async () => {
    const node = new Home({ user: 'alex', sign });
    const arrivals = createArrivals([node]);
    const asked = online(node, ['refused', 'broken', 'read']);
    expect(arrivals.next([node])).toBe(true);
    asked[0]!.answer({ re: 1, err: { code: 'forbidden', msg: 'no' } });
    asked[1]!.fail();
    await settle();
    expect(arrivals.next([node])).toBe(true);
    asked[2]!.answer(synced('read'));
    await settle();
    expect(node.groups.map((group) => [group.live, group.paging().failed])).toEqual([
      [false, true],
      [false, true],
      [true, false],
    ]);
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('ends the arrival when a group moved here is refused because the node does not list it yet', async () => {
    const from = new Home({ user: 'alex', sign });
    const here = new Home({ user: 'alex', sign });
    const toHere = online(here, ['own']);
    const arrivals = createArrivals([from, here]);
    const fromAsked = online(from, ['moved']);
    from.move('moved', here);
    expect(here.groups.map((group) => [group.g, group.reading])).toEqual([
      ['own', true],
      ['moved', true],
    ]);
    expect(arrivals.next([from, here])).toBe(true);
    toHere[0]!.answer(synced('own'));
    toHere[1]!.answer({ re: 2, err: { code: 'not_found', msg: 'no such group' } });
    fromAsked[0]!.answer(synced('moved'));
    await settle();
    // Not listed by this node, the group is not read again: it does not keep the home arriving.
    expect(here.groups.map((group) => [group.g, group.live])).toEqual([
      ['own', true],
      ['moved', false],
    ]);
    expect(arrivals.next([from, here])).toBe(true);
    expect(arrivals.next([from, here])).toBe(false);
  });
});
