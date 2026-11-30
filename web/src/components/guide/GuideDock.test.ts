import { flushSync } from 'svelte';
import { afterEach, expect, it } from 'vitest';
import { all, closePage, one, openPage, show } from '../../../features/page';
import { Home, homes } from '../../lib/groups.svelte';
import { guideState, guideUi, resetGuideUi } from '../../lib/guide.svelte';
import type { Net } from '../../lib/net.svelte';
import { prefs } from '../../lib/prefs.svelte';
import GuideChip from './GuideChip.svelte';
import GuideDock from './GuideDock.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

afterEach(async () => {
  await closePage();
  resetGuideUi();
  guideState.value = 'new';
  prefs.lang = 'en';
  localStorage.clear();
});

// A phone's page of a group, as its terminal, has the screen to itself: the folded guide would lie
// over its bottom sheet.
it.each([
  ['#/groups', 1],
  [`#/groups/${g}`, 0],
  [`#/groups/${g}/board`, 0],
  [`#/groups/${g}/board/3`, 0],
])('on a phone at %s shows %i pill of the open guide', (hash, pills) => {
  guideState.value = 'open';
  openPage(hash, 390);
  expect(all('.guide-pill')).toHaveLength(pills);
});

// From 1024 px a group's side column, beside its chat or its board, keeps room for the folded
// guide; only above the chat's composer does the pill stand higher.
it.each([
  ['#/groups', []],
  [`#/groups/${g}`, ['over-chat', 'over-side']],
  [`#/groups/${g}/board`, ['over-side']],
])('on a wide screen at %s the folded pill keeps clear of %j', (hash, kept) => {
  guideState.value = 'open';
  guideUi.expanded = false;
  openPage(hash, 1440);
  const pill = all('.guide-pill')[0];
  expect([...pill.classList].filter((name) => name.startsWith('over-'))).toEqual(kept);
});

it('hides GuideDock, pill, and GuideChip while net.loading is true', () => {
  const main = document.createElement('main');
  document.body.appendChild(main);
  try {
    const net: Net = { source: 'live', homes, path: () => undefined, loading: true };
    guideState.value = 'open';
    guideUi.expanded = true;
    show(GuideDock, { net });
    expect(all('.guide-dock')).toHaveLength(0);
    expect(all('.guide-pill')).toHaveLength(0);

    guideUi.expanded = false;
    flushSync();
    expect(all('.guide-pill')).toHaveLength(0);

    guideState.value = 'closed';
    show(GuideChip, { net });
    expect(all('.guide-chip')).toHaveLength(0);
  } finally {
    main.remove();
  }
});

it('shows Connecting without offline text or action button while a paired computer is dialling', () => {
  const main = document.createElement('main');
  document.body.appendChild(main);
  try {
    const home = new Home({
      user: 'alex',
      sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
    });
    Object.assign(home, { device: 'dev-1', name: 'Studio Mac', owner: true, reaching: true });
    homes.push(home);
    const net: Net = { source: 'live', homes, path: () => undefined, loading: false };

    guideState.value = 'open';
    guideUi.expanded = true;
    show(GuideDock, { net });
    expect(one('.guide-dock .step.cur .body p').textContent).toBe('"Studio Mac" · Connecting');
    expect(all('.guide-dock .step.cur .body button')).toHaveLength(0);

    guideUi.expanded = false;
    flushSync();
    expect(one('.guide-pill .say').textContent).toBe('"Studio Mac" · Connecting');
    expect(all('.guide-pill .go')).toHaveLength(0);

    prefs.lang = 'zh-CN';
    flushSync();
    expect(all('.guide-pill .say').at(-1)?.textContent).toBe('「Studio Mac」连接中');
    guideUi.expanded = true;
    flushSync();
    expect(one('.guide-dock .step.cur .body p').textContent).toBe('「Studio Mac」连接中');
  } finally {
    main.remove();
  }
});
