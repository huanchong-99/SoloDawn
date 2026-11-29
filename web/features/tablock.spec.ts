import { locks } from 'node:worker_threads';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import { expect, vi } from 'vitest';
import { homes } from '../src/lib/groups.svelte';
import { isDevice } from '../src/lib/identity';
import type { Source } from '../src/lib/net.svelte';
import { runTab } from '../src/lib/tablock';
import { all, closePage, one, openPage } from './page';

const feature = await loadFeature('../features/web_tablock.feature');

// The shell's connection, whose other-tab state follows a lock that the scenario's second tab
// waits for with `runTab`.
const tabState = new SvelteMap<'otherTab', boolean>();
let chooseHere: (() => void) | undefined;
vi.mock('../src/lib/net.svelte', async (actual) => ({
  ...(await actual<typeof import('../src/lib/net.svelte')>()),
  start: (source: Source) => ({
    net: {
      source,
      homes,
      path: () => undefined,
      get otherTab() {
        return tabState.get('otherTab') ?? false;
      },
      useHere: () => chooseHere?.(),
    },
    stop: () => {},
  }),
}));

const opened = ['open signalling', 'open peer'];
const closed = ['close signalling', 'close peer'];

/** One tab of the browser: what it opened, closed and showed, in order. */
function tab(device: string) {
  const log: string[] = [];
  const triggers = new EventTarget();
  const useHere = Promise.withResolvers<void>();
  const end = Promise.withResolvers<void>();
  const active = (signal: AbortSignal) => {
    log.push(...opened);
    for (const trigger of ['reconnect', 'probe'])
      triggers.addEventListener(trigger, () => log.push(...opened), { signal });
    signal.addEventListener('abort', () => log.push(...closed));
    return end.promise;
  };
  const notice = () => {
    log.push('other-tab notice');
    return useHere.promise;
  };
  void runTab(device, active, notice);
  return { log, triggers, useHere, end };
}

describeFeature(feature, ({ Background, Scenario, BeforeEachScenario, AfterEachScenario }) => {
  let device: string;
  let first: ReturnType<typeof tab> | undefined;
  let second: ReturnType<typeof tab> | undefined;
  let endActive: (() => void) | undefined;
  let releaseWait: (() => void) | undefined;

  BeforeEachScenario(() => {
    Object.defineProperty(navigator, 'locks', {
      configurable: true,
      value: locks,
    });
  });

  AfterEachScenario(async () => {
    await closePage();
    tabState.clear();
    first?.end.resolve();
    second?.end.resolve();
    endActive?.();
    releaseWait?.();
    first = second = endActive = releaseWait = undefined;
    await vi.waitFor(async () =>
      expect(await navigator.locks.query()).toStrictEqual({ held: [], pending: [] }),
    );
    vi.restoreAllMocks();
  });

  Background(({ Given }) => {
    Given('a browser whose device id begins with "-"', () => {
      device = '-mLU3DYJV6Ej75jYvS8F5Zre6xyO33qzmpZHe4KZ0xg';
      expect(isDevice(device)).toBe(true);
    });
  });

  async function connectFirst() {
    first = tab(device);
    await vi.waitFor(() => expect(first!.log).toStrictEqual(opened));
  }

  async function openSecond() {
    second = tab(device);
    await vi.waitFor(() => expect(second!.log).toStrictEqual(['other-tab notice']));
  }

  async function takeOver() {
    second!.useHere.resolve();
    await vi.waitFor(() => expect(second!.log).toStrictEqual(['other-tab notice', ...opened]));
  }

  Scenario('The second tab offers no connection', ({ Given, When, Then }) => {
    Given('the first tab has connected', connectFirst);
    When('a second tab opens', openSecond);
    Then('the second tab shows the other-tab notice and has opened nothing', async () => {
      expect(second!.log).toStrictEqual(['other-tab notice']);
      expect(first!.log).toStrictEqual(opened);
      expect((await navigator.locks.query()).held).toStrictEqual([
        { name: `solodawn-device-${device}`, mode: 'exclusive', clientId: expect.any(String) },
      ]);
    });
  });

  Scenario('"Use here" moves the connection to the second tab', ({ Given, When, Then, And }) => {
    Given('the first tab has connected', connectFirst);
    And('a second tab shows the other-tab notice', openSecond);
    When('the person chooses "Use here" in the second tab', takeOver);
    Then(
      'the first tab closes its signalling and peer connections and shows the other-tab notice',
      () => {
        expect(first!.log).toStrictEqual([...opened, ...closed, 'other-tab notice']);
      },
    );
    And('the second tab connects', () => {
      expect(second!.log).toStrictEqual(['other-tab notice', ...opened]);
    });
  });

  Scenario(
    'A tab that lost the lock does not connect again on its own',
    ({ Given, When, Then }) => {
      Given('the second tab took the connection from the first', async () => {
        await connectFirst();
        await openSecond();
        await takeOver();
      });
      When('the first tab is asked to reconnect and to probe', () => {
        first!.triggers.dispatchEvent(new Event('reconnect'));
        first!.triggers.dispatchEvent(new Event('probe'));
      });
      Then('the first tab opens no signalling or peer connection', () => {
        expect(first!.log).toStrictEqual([...opened, ...closed, 'other-tab notice']);
      });
    },
  );

  Scenario(
    'The inactive second tab shows only the other-tab page until "Use here"',
    ({ Given, When, Then }) => {
      Given('the first tab has connected', connectFirst);
      When('a second tab opens its empty group list', async () => {
        const session = Promise.withResolvers<void>();
        endActive = () => session.resolve();
        void runTab(
          device,
          () => session.promise,
          () =>
            new Promise<void>((resolve) => {
              tabState.set('otherTab', true);
              chooseHere = () => {
                chooseHere = undefined;
                tabState.set('otherTab', false);
                resolve();
              };
              releaseWait = chooseHere;
            }),
        );
        openPage('#/groups');
        await vi.waitFor(() => {
          flushSync();
          expect(tabState.get('otherTab')).toBe(true);
        });
      });
      Then(
        'the second tab shows only "SoloDawn is open in another tab." and no group list or empty-state prompt',
        () => {
          expect(one('.tab-page h1').textContent).toBe('SoloDawn is open in another tab.');
          expect(all('.app, .groups, .empty')).toEqual([]);
          expect(document.body.textContent).not.toContain('No groups yet');
          expect(document.body.textContent).not.toContain(
            'No computer of yours is connected yet. A group lives on one of them.',
          );
          expect(document.body.textContent).not.toContain('New group');
          expect(document.body.textContent).not.toContain('Open Computers');
        },
      );
      When('the person chooses "Use here" in the second tab', async () => {
        one<HTMLButtonElement>('.tab-page button').click();
        await vi.waitFor(() => {
          flushSync();
          expect(tabState.get('otherTab')).toBe(false);
          expect(first!.log).toStrictEqual([...opened, ...closed, 'other-tab notice']);
        });
      });
      Then('the group list returns to the normal empty state', () => {
        const empty = document.querySelector('.empty')!;
        expect(empty.querySelector('h3')?.textContent).toBe('No groups yet');
        expect(empty.textContent).toContain(
          'No computer of yours is connected yet. A group lives on one of them.',
        );
        expect(empty.textContent).toContain('Open Computers');
        expect(all('.tab-page')).toEqual([]);
      });
    },
  );
});
