import { afterEach, expect, it } from 'vitest';
import { all, closePage, show } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs, type Lang } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import SummaryCard from './SummaryCard.svelte';

type SummaryMsg = Extract<p.MsgRow, { kind: 'summary' }>;

const base = p.decode(p.MsgRow, goldens['row-msg-summary']) as SummaryMsg;

function makeGroup() {
  const human = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const me = {
    user: human.user,
    sign: async (payload: string) => ({ p: payload, k: 'k', s: 's' }),
  };
  const group = new Group(new Home(me), base.g);
  group.apply([human]);
  return group;
}

afterEach(async () => {
  prefs.lang = 'en';
  await closePage();
});

it.each<{ lang: Lang; minutes: number; expected: string }>([
  { lang: 'zh-CN', minutes: 0, expected: '不到 1 分钟' },
  { lang: 'en', minutes: 0, expected: 'Under a minute' },
  { lang: 'zh-CN', minutes: 5, expected: '5 分钟' },
  { lang: 'en', minutes: 5, expected: '5m' },
  { lang: 'zh-CN', minutes: 60, expected: '1 小时' },
  { lang: 'en', minutes: 60, expected: '1h' },
  { lang: 'zh-CN', minutes: 72, expected: '1 小时 12 分钟' },
  { lang: 'en', minutes: 72, expected: '1h 12m' },
])('formats $minutes minutes in $lang as "$expected"', ({ lang, minutes, expected }) => {
  prefs.lang = lang;
  const msg: SummaryMsg = { ...base, body: { ...base.body, minutes } };
  show(SummaryCard, { group: makeGroup(), msg });
  expect(all('.card .stats li b')[2].textContent).toBe(expected);
});
