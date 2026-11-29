import 'fake-indexeddb/auto';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import { expect, vi } from 'vitest';
import { homes } from '../src/lib/groups.svelte';
import type { Home } from '../src/lib/groups.svelte';
import type { Source } from '../src/lib/net.svelte';
import { browser, TestHome } from './home';
import { all, closePage, go, one, openPage, read, text, texts } from './page';

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const feature = await loadFeature('../features/web_status.feature');
const tabState = new SvelteMap<'otherTab', boolean>();

vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => ({
      net: {
        source,
        homes,
        path: (_home: Home) => undefined,
        get otherTab() {
          return tabState.get('otherTab') ?? false;
        },
        useHere: () => {
          tabState.set('otherTab', false);
        },
      },
      stop: () => {},
    }),
  };
});

/** All the page's text: the other-tab page's, and nothing else (R33). */
const notice =
  'SoloDawn is open in another tab. Only one tab can use SoloDawn at a time. Choose “Use here” to move it to this tab. Use here';

describeFeature(feature, ({ Scenario, AfterEachScenario }) => {
  AfterEachScenario(async () => {
    tabState.clear();
    vi.unstubAllEnvs();
    await closePage();
  });

  /** The page is the other-tab page alone: no shell, page, banner or layer. */
  function onlyNotice() {
    expect(read(document.body)).toBe(notice);
    expect(one('main.tab-page h1').textContent).toBe('SoloDawn is open in another tab.');
    expect(all('.app, nav, .bar, .ban, .conn, .notify, .groups, .composer')).toEqual([]);
  }

  Scenario(
    'An inactive tab shows only the other-tab page, and "Use here" brings the client back',
    ({ Given, When, Then }) => {
      Given(
        'an online computer "workstation" with no selected candidate pair while another tab holds the lock',
        async () => {
          const home = new TestHome('workstation');
          const client = browser(home);
          homes.push(client.store);
          await client.connect();
          tabState.set('otherTab', true);
        },
      );

      When('the browser opens "#/groups"', () => {
        openPage('#/groups');
      });

      Then(
        'the page shows only "SoloDawn is open in another tab." with "Use here", and no navigation, connection indicator or group list',
        () => {
          onlyNotice();
          expect(one('.tab-page button').textContent!.trim()).toBe('Use here');
          expect(document.activeElement).toBe(one('main.tab-page'));
        },
      );

      When('the person chooses "Use here"', () => {
        one<HTMLButtonElement>('.tab-page button').click();
        flushSync();
      });

      Then(
        'the other-tab page is gone and the indicator has state "linking" reading "Reconnecting"',
        () => {
          expect(all('.tab-page')).toEqual([]);
          const conn = one<HTMLAnchorElement>('.bar .conn');
          expect(conn.dataset.st).toBe('linking');
          expect(texts('.bar .conn')).toEqual(['Reconnecting']);
        },
      );
    },
  );

  Scenario(
    'An inactive tab says nothing of a group or a computer it does not reach',
    ({ Given, When, Then }) => {
      const seen: string[] = [];
      Given('a group "Website" read before another tab took the lock', async () => {
        const home = new TestHome('workstation');
        home.add(website, 'Website');
        const client = browser(home);
        homes.push(client.store);
        await client.connect();
        await vi.waitFor(() =>
          expect(client.store.groups.map((group) => group.g)).toEqual([website]),
        );
        client.drop();
        tabState.set('otherTab', true);
      });

      When('the browser opens the chat of "Website" and then the Computers page', () => {
        openPage(`#/groups/${website}`);
        seen.push(read(document.body));
        go('#/nodes');
        flushSync();
        seen.push(read(document.body));
      });

      Then(
        'both show only the other-tab page, and no text says that the group or a computer is unread, unreachable or offline',
        () => {
          expect(seen).toEqual([notice, notice]);
          onlyNotice();
          for (const page of seen)
            expect(page).not.toMatch(/Cannot reach|not been read|offline|Website|workstation/i);
        },
      );

      When('the person chooses "Use here"', () => {
        one<HTMLButtonElement>('.tab-page button').click();
        flushSync();
      });

      Then('the Computers page is drawn in place of the other-tab page', async () => {
        expect(all('.tab-page')).toEqual([]);
        expect(text('#page-title')).toBe('My computers and AIs');
        await vi.waitFor(() => expect(document.activeElement).toBe(one('.app main')));
      });
    },
  );
});
