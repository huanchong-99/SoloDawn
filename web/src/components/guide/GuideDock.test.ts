import { afterEach, expect, it } from 'vitest';
import { all, closePage, openPage } from '../../../features/page';
import { guideState, guideUi, resetGuideUi } from '../../lib/guide.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

afterEach(async () => {
  await closePage();
  resetGuideUi();
  guideState.value = 'new';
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
