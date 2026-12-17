import { flushSync } from 'svelte';
import { afterEach, expect, it } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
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
  expect(all('.card .stats li b')[0].textContent).toBe(expected);
});

it.each<{ lang: Lang; minutes: number; expected: string }>([
  { lang: 'en', minutes: 0, expected: 'Under a minute' },
  { lang: 'zh-CN', minutes: 0, expected: '不到 1 分钟' },
  { lang: 'en', minutes: 15, expected: '15 min' },
  { lang: 'zh-CN', minutes: 15, expected: '15 分钟' },
  { lang: 'en', minutes: 120, expected: '2 h' },
  { lang: 'zh-CN', minutes: 120, expected: '2 小时' },
  { lang: 'en', minutes: 212, expected: '3 h 32 min' },
  { lang: 'zh-CN', minutes: 212, expected: '3 小时 32 分钟' },
])(
  'formats requirement summary $minutes minutes in $lang as "$expected"',
  ({ lang, minutes, expected }) => {
    prefs.lang = lang;
    const reqSummary = p.decode(p.MsgRow, goldens['row-msg-summary-req']) as SummaryMsg;
    const msg: SummaryMsg = { ...reqSummary, body: { ...reqSummary.body, minutes } };
    show(SummaryCard, { group: makeGroup(), msg });
    expect(all('.card .card-head .mono')[0].textContent).toBe('REQ-3');
    expect(all('.card .card-head .badge')[0].textContent?.trim()).toBe(
      lang === 'zh-CN' ? 'REQ-3 已完成' : 'REQ-3 done',
    );
    expect(all('.card .stats li b').map((el) => el.textContent)).toEqual(['4', '57', expected]);
  },
);

it.each<{ lang: Lang; tasks: number; wakes: number; labels: string[] }>([
  { lang: 'en', tasks: 1, wakes: 1, labels: ['Task', 'Wake-up', 'Time spent'] },
  { lang: 'en', tasks: 0, wakes: 0, labels: ['Tasks', 'Wake-ups', 'Time spent'] },
  { lang: 'en', tasks: 4, wakes: 57, labels: ['Tasks', 'Wake-ups', 'Time spent'] },
  { lang: 'zh-CN', tasks: 1, wakes: 1, labels: ['完成任务', '唤醒次数', '用时'] },
  { lang: 'zh-CN', tasks: 4, wakes: 57, labels: ['完成任务', '唤醒次数', '用时'] },
])(
  'pluralizes requirement summary labels for $tasks/$wakes in $lang',
  ({ lang, tasks, wakes, labels }) => {
    prefs.lang = lang;
    const reqSummary = p.decode(p.MsgRow, goldens['row-msg-summary-req']) as SummaryMsg;
    const msg: SummaryMsg = { ...reqSummary, body: { ...reqSummary.body, tasks, wakes } };
    show(SummaryCard, { group: makeGroup(), msg });
    expect(all('.card .stats li span').map((el) => el.textContent)).toEqual(labels);
  },
);

it('reports a task the secretary added: who, which model and level, why, and the way to the board', () => {
  const group = makeGroup();
  const ai = p.decode(p.AIMemberRow, goldens['row-member-ai']);
  const task = p.decode(p.TaskRow, goldens['row-task']);
  group.apply([ai, { ...task, assignee: ai.id, num: 7, title: 'Add a feedback link' }]);
  const added = { added: task.id, model: 'sonnet', effort: 'low', why: 'Small, no need to wait.' };
  show(SummaryCard, { group, msg: { ...base, body: added } });
  const card = one('.card');
  expect(card.getAttribute('aria-label')).toBe(
    'The secretary added a small task · T-7 · Add a feedback link',
  );
  expect(texts('.card-head .mono')).toEqual(['T-7']);
  expect(texts('.facts dt')).toEqual(['Who', 'Model and level', 'Why']);
  expect(texts('.facts dd')).toEqual([ai.name, 'sonnet · low', 'Small, no need to wait.']);
  expect(one<HTMLAnchorElement>('.card-foot a').getAttribute('href')).toBe(
    `#/groups/${group.g}/board/7`,
  );
  prefs.lang = 'zh-CN';
  flushSync();
  expect(texts('.facts dt')).toEqual(['谁来做', '模型和思考等级', '为什么']);
  expect(read(one('.card-foot a'))).toBe('在黑板上看');
});

it('names the model of an added task as its AI offers it, and as sent where it does not', async () => {
  const group = makeGroup();
  const offers = [
    { model: 'deepseek-account/deepseek-flash', name: 'DeepSeek Flash (account)', efforts: [] },
  ];
  const ai = { ...p.decode(p.AIMemberRow, goldens['row-member-ai']), offers };
  const task = p.decode(p.TaskRow, goldens['row-task']);
  group.apply([ai, { ...task, assignee: ai.id }]);
  const level = async (model: string) => {
    await closePage();
    show(SummaryCard, {
      group,
      msg: { ...base, body: { added: task.id, model, effort: 'low', why: 'Small.' } },
    });
    return texts('.facts .level');
  };
  expect(await level('deepseek-account/deepseek-flash')).toEqual([
    'DeepSeek Flash (account) · low',
  ]);
  expect(await level('deepseek-chat')).toEqual(['deepseek-chat · low']);
  const person = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  group.apply([{ ...task, assignee: person.id, seq: task.seq + 1 }]);
  expect(await level('deepseek-account/deepseek-flash')).toEqual([
    'deepseek-account/deepseek-flash · low',
  ]);
});

it('reports an added task not held here with the defaults of its CLI', () => {
  const group = makeGroup();
  show(SummaryCard, { group, msg: { ...base, body: { added: 'gone', why: 'Why.' } } });
  expect(one('.card').getAttribute('aria-label')).toBe('The secretary added a small task');
  expect(texts('.facts dt')).toEqual(['Model and level', 'Why']);
  expect(texts('.facts dd')[0]).toBe("The CLI's default · The CLI's default");
  expect(one<HTMLAnchorElement>('.card-foot a').getAttribute('href')).toBe(
    `#/groups/${group.g}/board`,
  );
});
