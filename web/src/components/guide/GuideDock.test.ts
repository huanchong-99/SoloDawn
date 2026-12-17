import { flushSync } from 'svelte';
import { afterEach, expect, it } from 'vitest';
import { all, closePage, one, openPage, show } from '../../../features/page';
import { Home, homes } from '../../lib/groups.svelte';
import { guideState, guideUi, resetGuideUi } from '../../lib/guide.svelte';
import { goldens } from '../../lib/mock';
import type { Net } from '../../lib/net.svelte';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import GuideChip from './GuideChip.svelte';
import GuideDock from './GuideDock.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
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

// From 1024 px a group's side column, beside its chat or its board, keeps the lane of the folded
// guide at its foot; elsewhere the page ends above the lane (the layout: features/guide.spec.ts).
it.each([
  ['#/groups', []],
  [`#/groups/${g}`, ['over-side']],
  [`#/groups/${g}/board`, ['over-side']],
])('on a wide screen at %s the folded pill keeps clear of %j', (hash, kept) => {
  guideState.value = 'open';
  guideUi.expanded = false;
  openPage(hash, 1440);
  const pill = all('.guide-pill')[0];
  expect([...pill.classList].filter((name) => name.startsWith('over-'))).toEqual(kept);
});

// The page keeps the guide's lane wherever the pill can show, open or folded alike, so that it
// does not change size as the guide opens or folds; beside a group the lane is the side column's.
it.each([
  ['#/nodes', 1440, ['lane'], ['lane']],
  [`#/groups/${g}`, 1440, ['lane', 'over-side'], ['lane', 'over-side']],
  ['#/groups', 390, ['lane'], ['lane']],
  [`#/groups/${g}`, 390, [], []],
])('at %s on %i px the layer keeps %j folded and %j open', (hash, width, folded, open) => {
  const lane = () =>
    [...one('.guide-layer').classList].filter((name) => name === 'lane' || name === 'over-side');
  guideState.value = 'open';
  guideUi.expanded = false;
  openPage(hash, width);
  expect(lane()).toEqual(folded);
  guideUi.expanded = true;
  flushSync();
  expect(lane()).toEqual(open);
  guideState.value = 'closed';
  flushSync();
  expect(lane()).toEqual([]);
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

it('shows the external-AI note on step 2 when AIs are found or none are found, and omits it when offline', () => {
  const main = document.createElement('main');
  document.body.appendChild(main);
  try {
    const home = new Home({
      user: 'alex',
      sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
    });
    const ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
    Object.assign(home, { device: 'dev-1', name: 'Studio Mac', owner: true, ctl });
    const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
    const claude = { ...base.agents[0], agent: 'claude', account: null };
    homes.push(home);
    const net: Net = { source: 'live', homes, path: () => undefined, loading: false };
    guideState.value = 'open';
    guideUi.expanded = true;

    // Found state: main body + guide.step.ais.other.
    nodes.infos.set(home, { ...base, name: 'Studio Mac', agents: [claude] });
    show(GuideDock, { net });
    expect(one('.guide-dock .step.cur .body p.other').textContent).toBe(
      'Other AIs, such as Antigravity or Cursor, can join a group later as working AIs: they set themselves up from a prompt.',
    );

    // None state: guide.step.ais.none + guide.step.ais.none.other + "Check again".
    nodes.infos.set(home, { ...base, name: 'Studio Mac', agents: [] });
    flushSync();
    expect(all('.guide-dock .step.cur .body p').map((el) => el.textContent)).toEqual([
      'No AI that can be the secretary was found. The secretary needs Claude Code, Codex, OpenCode, Qwen Code or DSH: install and sign in to one of them on this computer, then check again.',
      'Any other AI, such as Antigravity or Cursor, can join later as a working AI.',
    ]);
    expect(one('.guide-dock .step.cur .body p.other').textContent).toBe(
      'Any other AI, such as Antigravity or Cursor, can join later as a working AI.',
    );
    expect(one('.guide-dock .step.cur .body button').textContent?.trim()).toBe('Check again');

    // Offline state: neither extra line is shown.
    home.ctl = undefined;
    flushSync();
    expect(all('.guide-dock .step.cur .body p.other')).toEqual([]);
    expect(all('.guide-dock .step.cur .body p').map((el) => el.textContent)).toEqual([
      '"Studio Mac" is offline. This updates by itself once it is on and its node runs.',
    ]);
  } finally {
    main.remove();
  }
});
