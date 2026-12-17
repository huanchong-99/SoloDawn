import { describe, expect, it } from 'vitest';
import { Group, Home } from '../../lib/groups.svelte';
import type { Ctl } from '../../lib/proto';
import { createArrivals } from './arrivals';

const sign = async (payload: string) => ({ p: payload, k: 'k', s: 's' });

/** A home with groups, each read or not, and a connection when `connected`. */
function home(live: boolean[], connected = true) {
  const made = new Home({ user: 'alex', sign });
  made.groups = live.map((read, i) => Object.assign(new Group(made, `g${i}`), { live: read }));
  if (connected) made.ctl = {} as Ctl;
  return made;
}

describe('createArrivals', () => {
  it('sees nothing arrive from a home that cannot be reached', () => {
    const away = home([false], false);
    const arrivals = createArrivals([away]);
    expect(arrivals.next([away])).toBe(false);
  });

  it('sees nothing arrive from a home whose groups were read before it started', () => {
    const read = home([true, true]);
    const arrivals = createArrivals([read]);
    expect(arrivals.next([read])).toBe(false);
  });

  it('sees groups arrive on a connection until each is read, and in the update the last one is', () => {
    const node = home([false, false], false);
    const arrivals = createArrivals([node]);
    node.ctl = {} as Ctl;
    expect(arrivals.next([node])).toBe(true);
    node.groups[0]!.live = true;
    expect(arrivals.next([node])).toBe(true);
    node.groups[1]!.live = true;
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('sees the groups arrive again on a new connection', () => {
    const node = home([true]);
    const arrivals = createArrivals([node]);
    node.ctl = undefined;
    expect(arrivals.next([node])).toBe(false);
    node.ctl = {} as Ctl;
    node.groups[0]!.live = false;
    expect(arrivals.next([node])).toBe(true);
    node.groups[0]!.live = true;
    expect(arrivals.next([node])).toBe(true);
    expect(arrivals.next([node])).toBe(false);
  });

  it('takes a group made or joined on a connection already read for a change, not an arrival', () => {
    const node = home([true]);
    const arrivals = createArrivals([node]);
    node.groups = [...node.groups, new Group(node, 'made')];
    expect(arrivals.next([node])).toBe(false);
  });

  it('records every home whose groups are read, also beside one whose groups still arrive', () => {
    const slow = home([false]);
    const quick = home([true], false);
    const arrivals = createArrivals([slow, quick]);
    quick.ctl = {} as Ctl;
    expect(arrivals.next([slow, quick])).toBe(true);
    slow.groups[0]!.live = true;
    expect(arrivals.next([slow, quick])).toBe(true);
    expect(arrivals.next([slow, quick])).toBe(false);
  });
});
