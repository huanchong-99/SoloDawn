import { expect, it } from 'vitest';
import { Arrivals } from './arrivals.svelte';

it('counts each time a new card comes to wait, not what it opened with nor what left', () => {
  const arrivals = new Arrivals(['a', 'b']);
  arrivals.see(['a', 'b']);
  expect(arrivals.count).toBe(0);
  arrivals.see(['a', 'b', 'c']);
  expect(arrivals.count).toBe(1);
  arrivals.see(['c']);
  expect(arrivals.count).toBe(1);
  arrivals.see(['c', 'd', 'e']);
  expect(arrivals.count).toBe(2);
});

it('counts a card that comes as another leaves, though the number stays the same', () => {
  const arrivals = new Arrivals(['a']);
  arrivals.see(['b']);
  expect(arrivals.count).toBe(1);
});
