import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import DecisionCard from './DecisionCard.svelte';

type DecisionMsg = Extract<p.MsgRow, { kind: 'decision' }>;

const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const atlas = '1PC8WineBrUQ-apCjx7tug';

const decode = <T>(name: string) => p.decode(p.Row, goldens[name]) as T;

function setup() {
  const human = decode<p.HumanMemberRow>('row-member-human');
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
