import { vi } from 'vitest';
import type { Net, Source } from '../src/lib/net.svelte';

// happy-dom sets navigator.locks to null; every browser in the baseline implements Web Locks
// (planning/flows/connect.md section F), so unit and feature suites get a granted-lock stub unless
// a test installs its own LockManager.
if (!navigator.locks) {
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: (_name: string, _options: unknown, callback: (lock: object) => unknown) =>
        Promise.resolve(callback({})),
    },
  });
}

// happy-dom eagerly creates `Animation.finished` and rejects it on `cancel()`, which Svelte's
// `out:` transition calls during normal handoff and unmount.
if (typeof Element !== 'undefined' && Element.prototype.animate) {
  const rawAnimate = Element.prototype.animate;
  Element.prototype.animate = function (...args: Parameters<Element['animate']>) {
    const animation = rawAnimate.apply(this, args);
    animation.finished.catch(() => undefined);
    return animation;
  };
}

// A live shell draws nothing until its tab lock and initial storage read have answered
// (`tabPending`, `loading`), which take IndexedDB and the lock a few turns of the event loop; the
// suites that mount the shell look at it at once, so their tab knows at once. `src/lib/net.test.ts`
// unmocks this to test the wait itself.
vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => {
      const { net, stop } = real.start(source);
      return {
        net: Object.create(net, { tabPending: { value: false }, loading: { value: false } }) as Net,
        stop,
      };
    },
  };
});
