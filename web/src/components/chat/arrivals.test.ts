import { expect, it } from 'vitest';
import { Arrivals } from './arrivals.svelte';

const card = (id: string, seq: number) => ({ id, seq });

it('takes what waits when the group is first live as the baseline, not as arrivals', () => {
  const arrivals = new Arrivals();
  arrivals.see(false, [], 0);
  // The read brings the cards that already waited in one batch, before the group is live.
  arrivals.see(false, [card('a', 40), card('b', 50)], 0);
  arrivals.see(true, [card('a', 40), card('b', 50)], 60);
  expect(arrivals.count).toBe(0);
});

it('counts each card that comes to wait after the group is live, once', () => {
  const arrivals = new Arrivals();
  arrivals.see(true, [card('a', 40)], 60);
  arrivals.see(true, [card('a', 40), card('c', 61)], 61);
  expect(arrivals.count).toBe(1);
  arrivals.see(true, [card('c', 61)], 61);
  expect(arrivals.count).toBe(1);
  arrivals.see(true, [card('c', 61), card('d', 62), card('e', 63)], 63);
  expect(arrivals.count).toBe(2);
});

it('counts a card that comes as another leaves, though the number stays the same', () => {
  const arrivals = new Arrivals();
  arrivals.see(true, [card('a', 40)], 60);
  arrivals.see(true, [card('b', 70)], 70);
  expect(arrivals.count).toBe(1);
});

it('ignores the cards a page of older messages brings', () => {
  const arrivals = new Arrivals();
  arrivals.see(true, [card('a', 40)], 60);
  arrivals.see(true, [card('old', 12), card('a', 40)], 60);
  expect(arrivals.count).toBe(0);
});
