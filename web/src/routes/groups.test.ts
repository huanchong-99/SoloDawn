import { afterEach, beforeEach, expect, it } from 'vitest';
import { closePage, one, show } from '../../features/page';
import { homes } from '../lib/groups.svelte';
import type { Net } from '../lib/net.svelte';
import { prefs } from '../lib/prefs.svelte';
import { tab } from '../lib/tab.svelte';
import Groups from './Groups.svelte';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(async () => {
  await closePage();
  homes.length = 0;
  tab.other = false;
});

// R27: a group URL opened in a tab that is not the active one has nothing read.
it('says that the group is in use in another tab, not that it is unread, in an inactive tab', () => {
  const net = { source: 'live', homes, path: () => undefined } as Net;
  tab.other = true;
  show(Groups, { params: { g: 'g-1' }, net });
  expect(one('.missing p').textContent).toBe('This group is in use in another tab.');
});

it('says that the group is unread when this tab is the active one', () => {
  const net = { source: 'live', homes, path: () => undefined } as Net;
  show(Groups, { params: { g: 'g-1' }, net });
  expect(one('.missing p').textContent).toContain('has not been read yet');
});
