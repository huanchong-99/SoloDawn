import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
import { cardWaitsFor, Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { classify } from '../../lib/notify.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import DecisionCard from './DecisionCard.svelte';

type DecisionMsg = Extract<p.MsgRow, { kind: 'decision' }>;

const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const atlas = '1PC8WineBrUQ-apCjx7tug';

const decode = <T>(name: string) => p.decode(p.Row, goldens[name]) as T;

function setup(role: p.HumanMemberRow['role'] = 'owner') {
  const human = { ...decode<p.HumanMemberRow>('row-member-human'), role };
  const home = new Home({
    user: human.user,
    sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
  });
  const request = vi.fn().mockResolvedValue({ re: 1, ok: true });
  home.ctl = { request: request as p.Ctl['request'] };
  const group = new Group(home, human.g);
  const ai = decode<p.AIMemberRow>('row-member-ai');
  group.apply([
    human,
    { ...ai, id: secretary, name: 'Secretary', secretary: true },
    { ...ai, id: atlas, name: 'Atlas' },
  ]);
  return { group, human, request };
}

const options = [
  { id: 'A', label: 'Modern only', effect: 'Faster.' },
  { id: 'B', label: 'Old Safari too', effect: 'Ten more minutes.' },
];

function card(name: string, body: Record<string, unknown>, state?: object): DecisionMsg {
  const base = decode<DecisionMsg>(name);
  return {
    ...base,
    by: atlas,
    body: { ...base.body, options, recommended: 'B', ...body },
    ...(state ? { state } : {}),
  } as DecisionMsg;
}

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

it("puts the secretary's opinion before the options, marks its recommendation and still lets the person choose", async () => {
  const { group, human, request } = setup();
  const msg = card('row-msg-decision-pending', {
    opinion: 'B: worth ten minutes.',
    to: [human.user],
  });
  show(DecisionCard, { group, msg });
  expect(read(one('.asked'))).toBe('Asked by Atlas');
  expect(read(one('.opinion p'))).toBe("The secretary's opinion B: worth ten minutes.");
  const order = [...one('.card').children].map((el) => el.className.split(' ')[0]);
  expect(order.indexOf('opinion')).toBeLessThan(order.indexOf('opts'));
  expect(all('.opt').map((el) => el.querySelector('.badge')?.textContent ?? '')).toEqual([
    '',
    'Recommended',
  ]);
  expect(document.querySelector('.settled-note')).toBeNull();
  all<HTMLButtonElement>('.opt')[1].click();
  await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
  expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({ action: 'choose', arg: 'B' });
  prefs.lang = 'zh-CN';
  flushSync();
  expect(read(one('.asked'))).toBe('Atlas 提出');
  expect(read(one('.opinion p'))).toBe('秘书的意见 B: worth ten minutes.');
});

it('reports a question the secretary settled, with nothing left to choose', () => {
  const { group, human } = setup();
  const decided = decode<DecisionMsg>('row-msg-decision-decided').state;
  const msg = card(
    'row-msg-decision-decided',
    { opinion: 'A: inside my authority.', settled: true, to: [human.user] },
    { ...decided, by: secretary, choice: 'A' },
  );
  show(DecisionCard, { group, msg });
  expect(texts('.card-head .badge')).toEqual(['Settled by the secretary']);
  expect(read(one('.card-head .kind'))).toBe('For your information');
  expect(one('h3').classList.contains('settled-note')).toBe(true);
  expect(read(one('.settled-note'))).toBe('Settled by the secretary: Modern only');
  expect(texts('.context')).toEqual(['Faster.']);
  expect(read(one('.asked'))).toBe(`Atlas asked: ${msg.body.question}`);
  expect(read(one('.opinion p'))).toBe("The secretary's opinion A: inside my authority.");
  expect(document.querySelector('.opts')).toBeNull();
  expect(all('button.opt')).toEqual([]);
  prefs.lang = 'zh-CN';
  flushSync();
  expect(read(one('.settled-note'))).toBe('秘书已处理：Modern only');
  expect(texts('.card-head .badge')).toEqual(['秘书已处理']);
});

it('keeps the words of an option as written in the report, $ signs and all', () => {
  const { group, human } = setup();
  const decided = decode<DecisionMsg>('row-msg-decision-decided').state;
  const label = "Keep $& and $' and $` as they are";
  const msg = card(
    'row-msg-decision-decided',
    { options: [{ id: 'A', label, effect: 'As is.' }], settled: true, to: [human.user] },
    { ...decided, by: secretary, choice: 'A' },
  );
  show(DecisionCard, { group, msg });
  expect(read(one('.settled-note'))).toBe(`Settled by the secretary: ${label}`);
});

it('reports a settled free answer, and keeps the old card without an opinion', async () => {
  const { group, human } = setup();
  const decided = decode<DecisionMsg>('row-msg-decision-decided').state;
  const msg = card(
    'row-msg-decision-decided',
    { options: [], settled: true, to: [human.user] },
    {
      status: 'decided',
      by: secretary,
      at: 1,
      act: (decided as { act: p.Envelope }).act,
      text: 'Later.',
    },
  );
  show(DecisionCard, { group, msg });
  expect(read(one('.settled-note'))).toBe('Settled by the secretary: Later.');
  await closePage();
  show(DecisionCard, { group, msg: card('row-msg-decision-pending', { to: [human.user] }) });
  expect(document.querySelector('.opinion')).toBeNull();
  expect(document.querySelector('.asked')).toBeNull();
  await closePage();
  show(DecisionCard, {
    group,
    msg: card('row-msg-decision-decided', { to: [human.user] }, { ...decided, choice: 'A' }),
  });
  expect(texts('.card-head .badge')[0]).toContain('owner decided');
  expect(document.querySelector('.settled-note')).toBeNull();
});

it('shows a card the secretary has first as being looked at, and still lets the person decide', async () => {
  const { group, human, request } = setup();
  const msg = card('row-msg-decision-asked', { to: [human.user] });
  show(DecisionCard, { group, msg });
  expect(texts('.card-head .badge')).toEqual(['With the secretary']);
  expect(one('.card-head .badge').classList.contains('looking')).toBe(true);
  expect(document.querySelector('.card-head .badge[data-tone="dawn"]')).toBeNull();
  expect(one('.card').classList.contains('need')).toBe(false);
  expect(one('.card').classList.contains('settled')).toBe(false);
  expect(read(one('.first .says'))).toBe(
    'The secretary looks first: it may settle this or pass it to you. You are reminded only then, or after 5 minutes; you can also decide now.',
  );
  expect(one('.first .av')).not.toBeNull();
  const order = [...one('.card').children].map((el) => el.className.split(' ')[0]);
  expect(order.indexOf('first')).toBeLessThan(order.indexOf('opts'));
  expect(all<HTMLButtonElement>('button.opt').map((el) => el.disabled)).toEqual([false, false]);
  expect(one<HTMLInputElement>('.free-answer input').disabled).toBe(false);
  expect(read(one('.hint'))).toBe(
    'Pick an option (with an optional note), or send your own answer.',
  );
  prefs.lang = 'zh-CN';
  flushSync();
  expect(texts('.card-head .badge')).toEqual(['秘书正在看']);
  expect(read(one('.first .says'))).toBe(
    '秘书先看：它可能自己处理，也可能转给你。转给你或 5 分钟后才会提醒你；你也可以现在就拍板。',
  );
  all<HTMLButtonElement>('button.opt')[0].click();
  await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
  expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({ action: 'choose', arg: 'A' });
});

const mina = 'mina-user';
const minaJoins = (group: Group) =>
  group.apply([
    {
      ...decode<p.HumanMemberRow>('row-member-human'),
      id: 'mina-member',
      user: mina,
      name: 'Mina',
      role: 'member',
    },
  ]);

it.each([
  ['row-msg-decision-asked', 'With the secretary'],
  ['row-msg-decision-pending', 'Waiting on Mina'],
])('lets an admin answer for the person a card is put to, unasked: %s', async (name, badge) => {
  const { group, human, request } = setup('admin');
  minaJoins(group);
  const msg = card(name, { to: [mina] });
  group.apply([msg]);
  show(DecisionCard, { group, msg });
  expect(texts('.card-head .badge')).toEqual([badge]);
  expect(one('.card').classList.contains('need')).toBe(false);
  expect(cardWaitsFor(msg, human.user, group.me)).toBe(false);
  expect(group.waiting).toEqual([]);
  expect(read(one('.hint'))).toBe('This is up to Mina. As an admin, you can decide too.');
  prefs.lang = 'zh-CN';
  flushSync();
  expect(read(one('.hint'))).toBe('这件事在等 Mina 拍板；你是管理员，也可以代为拍板。');
  all<HTMLButtonElement>('button.opt')[0].click();
  await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
  expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({ action: 'choose', arg: 'A' });
});

it('tells a member the card is not put to that the secretary looks first, with nothing to press', () => {
  const { group } = setup('member');
  minaJoins(group);
  show(DecisionCard, { group, msg: card('row-msg-decision-asked', { to: [mina] }) });
  expect(texts('.card-head .badge')).toEqual(['With the secretary']);
  expect(read(one('.first .says'))).toBe(
    'The secretary looks first: it may settle this or pass it to Mina.',
  );
  expect(all<HTMLButtonElement>('button.opt').map((el) => el.disabled)).toEqual([true, true]);
  expect(document.querySelector('.free-answer')).toBeNull();
  expect(document.querySelector('.hint')).toBeNull();
  prefs.lang = 'zh-CN';
  flushSync();
  expect(read(one('.first .says'))).toBe('秘书先看：它可能自己处理，也可能转给 Mina 拍板。');
});

it('neither counts nor announces a card the secretary has first, and does once it is the person’s', () => {
  const { group, human } = setup();
  const asked = card('row-msg-decision-asked', { to: [human.user] });
  group.apply([asked]);
  expect(cardWaitsFor(asked, human.user, group.me)).toBe(false);
  expect(group.waiting).toEqual([]);
  expect(classify(group, asked)).toBeUndefined();
  const referred = {
    ...asked,
    seq: asked.seq + 1,
    body: { ...asked.body, opinion: 'You know the users.' },
    state: { status: 'pending' as const },
  };
  group.apply([referred]);
  expect(group.waiting.map((msg) => msg.id)).toEqual([asked.id]);
  expect(classify(group, referred)).toBe('decision');
});
