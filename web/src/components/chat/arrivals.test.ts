import { expect, it } from 'vitest';
import { Arrivals } from './arrivals.svelte';

it('counts each growth of the list, not what it opened with nor what left', () => {
  const arrivals = new Arrivals(2);
  arrivals.see(2);
  expect(arrivals.count).toBe(0);
  arrivals.see(3);
  expect(arrivals.count).toBe(1);
  arrivals.see(1);
  expect(arrivals.count).toBe(1);
  arrivals.see(2);
  expect(arrivals.count).toBe(2);
});
