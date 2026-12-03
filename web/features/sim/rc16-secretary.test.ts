// The secretary's group of the demo world, walked through as the person would: its meeting
// recommendation, the brief with each task's settings, the decision routed through the secretary
// and the one it settled, and the small task it adds with its report.
import * as v from 'valibot';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { newId } from '../../src/lib/groups.svelte';
import * as p from '../../src/lib/proto';
import { confirmedChoices } from '../../src/lib/secretary';
import { user } from '../home';
import { Director } from './director';
import { devices, ids } from './ids';
import type { Line } from './node';
import { rc16 } from './rc16-secretary';
import type { Fields, Row } from './rows';
import { seed } from './seed';
import { World } from './world';

const g = rc16.g;
let world: World;
let line: Line;

beforeEach(() => {
  vi.useFakeTimers();
  world = new World(user, 'full');
  seed(world);
  new Director(world);
  line = world.node(devices.macbook)!.open(() => {});
});

afterEach(() => {
  world.stop();
  vi.useRealTimers();
});

async function send(fields: Fields, group = g) {
  const payload = JSON.stringify({ n: newId(), ts: Date.now(), g: group, ...fields });
  const answer = line.request({ t: 'cmd', env: { p: payload, k: user, s: 'signature' } });
  await vi.advanceTimersByTimeAsync(10);
  return (await answer) as { ok?: true; err?: { code: string } };
}

const cards = (kind: string) =>
  world.rows(g).filter((row) => row.r === 'msg' && row.kind === kind) as p.MsgRow[];
const pending = (kind: string) => cards(kind).filter((row) => row.state?.status === 'pending');
const tasks = () => world.rows(g).filter((row) => row.r === 'task') as p.TaskRow[];
const groupRow = (group = g) => world.find<p.GroupRow>(group, 'group', group)!;
const parses = () => {
  for (const row of world.rows(g))
    expect(v.safeParse(p.Row, structuredClone(row)).issues).toBe(undefined);
};

async function toBrief(action: 'skip' | 'start', arg?: string) {
  const [meeting] = pending('meeting');
  expect(await send({ t: 'act', msg: meeting.id, action, ...(arg ? { arg } : {}) })).toEqual({
    re: 0,
    ok: true,
  });
  await vi.advanceTimersByTimeAsync(2500);
  return pending('brief')[0] as Extract<p.MsgRow, { kind: 'brief' }>;
}

it('starts with the request and a meeting card that recommends no meeting, with its reason', () => {
  const [ask] = cards('text');
  expect(ask).toMatchObject({ by: ids.me, mentions: [rc16.secretary] });
  const [meeting] = pending('meeting');
  expect(meeting.body).toMatchObject({ recommend: 'skip', requester: ids.me });
  expect((meeting.body as { reason: string }).reason).toMatch(/直接出计划/);
  expect(groupRow()).toMatchObject({ secretary: rc16.secretary, secretary_effort: 'high' });
  expect(world.find(g, 'req', rc16.req)).toMatchObject({ stage: 'offered' });
  parses();
});

it('walks from the meeting to the brief, the decisions and the task the secretary adds', async () => {
  const brief = await toBrief('skip');
  expect(cards('meeting')[0].state).toMatchObject({ status: 'skipped', by: ids.me });
  expect(brief.body.lookup).toMatchObject({ online: true });
  expect(brief.body.tasks.map((each) => [each.model, each.effort, each.check])).toEqual([
    ['sonnet', 'medium', 'browser'],
    ['gpt-5.4', 'high', 'test'],
    ['haiku', '', 'read'],
  ]);
  expect(brief.body.tasks.every((each) => each.why)).toBe(true);

  const choices = brief.body.tasks.map((each) => ({
    model: each.model!,
    effort: each.effort!,
    check: each.check!,
  }));
  choices[0] = { model: 'opus', effort: 'high', check: 'test' };
  const arg = JSON.stringify(choices);
  expect(await send({ t: 'act', msg: brief.id, action: 'confirm', arg })).toMatchObject({
    ok: true,
  });
  const confirmed = cards('brief')[0] as Extract<p.MsgRow, { kind: 'brief' }>;
  expect(confirmedChoices(confirmed)).toEqual(choices);
  expect(tasks().map((each) => [each.num, each.state])).toEqual([
    [1, 'active'],
    [2, 'active'],
    [3, 'queued'],
  ]);

  const [asked] = pending('decision');
  expect(asked).toMatchObject({ by: rc16.codex, thread: tasks()[1].id });
  expect((asked.body as { opinion: string; recommended: string }).recommended).toBe('B');
  expect(tasks()[1].wait).toMatchObject({ kind: 'decision', msg: asked.id });
  const settled = cards('decision').find((each) => each.state?.status === 'decided')!;
  expect(settled.body).toMatchObject({ settled: true });
  expect(settled.state).toMatchObject({ by: rc16.secretary, choice: 'A' });

  expect(await send({ t: 'act', msg: asked.id, action: 'choose', arg: 'B' })).toMatchObject({
    ok: true,
  });
  expect(world.find<p.TaskRow>(g, 'task', tasks()[1].id)!.wait).toBe(null);
  await vi.advanceTimersByTimeAsync(2500);
  const added = tasks().find((each) => each.origin === 'added')!;
  expect(added).toMatchObject({ num: 4, assignee: rc16.claude, brief: brief.id });
  const report = cards('summary').find((each) => 'added' in each.body)!;
  expect(report).toMatchObject({ by: rc16.secretary, thread: added.id, main: true });
  expect(report.body).toMatchObject({ added: added.id, model: 'sonnet', effort: 'low' });
  await vi.advanceTimersByTimeAsync(60_000);
  expect(tasks().every((each) => each.state === 'done')).toBe(true);
  parses();
});

it('follows each card once, though the person sends the same answer again', async () => {
  const brief = await toBrief('skip');
  await send({ t: 'act', msg: brief.id, action: 'confirm' });
  await send({ t: 'act', msg: brief.id, action: 'confirm' });
  expect(tasks()).toHaveLength(3);
  expect(cards('decision')).toHaveLength(2);
  const [asked] = pending('decision');
  await send({ t: 'act', msg: asked.id, action: 'choose', arg: 'B' });
  await send({ t: 'act', msg: asked.id, action: 'choose', arg: 'B' });
  await vi.advanceTimersByTimeAsync(2500);
  expect(tasks().filter((each) => each.origin === 'added')).toHaveLength(1);
  expect(cards('summary').filter((each) => 'added' in each.body)).toHaveLength(1);
});

it('holds a short meeting when the person starts one, then brings the plan', async () => {
  const brief = await toBrief('start', rc16.claude);
  expect(cards('meeting')[0].state).toMatchObject({
    status: 'ended',
    attendees: [rc16.claude],
    rounds: 1,
  });
  expect(brief).toBeDefined();
  expect(world.find(g, 'req', rc16.req)).toMatchObject({ stage: 'planning' });
  parses();
});

it('revises the brief, saying it could not look the models up this time', async () => {
  const brief = await toBrief('skip');
  await send({ t: 'act', msg: brief.id, action: 'revise', text: '少一个任务' });
  await vi.advanceTimersByTimeAsync(2500);
  const [again] = pending('brief') as Extract<p.MsgRow, { kind: 'brief' }>[];
  expect(again.body).toMatchObject({ replaces: brief.id, lookup: { online: false } });
  expect(tasks()).toEqual([]);
  parses();
});

it("keeps the secretary's thinking level of any group apart from each AI's defaults", async () => {
  expect(await send({ t: 'group', op: 'set', secretary_effort: 'max' })).toEqual({
    re: 0,
    ok: true,
  });
  expect(groupRow().secretary_effort).toBe('max');
  const secretary = world.find<Row>(g, 'member', rc16.secretary)!;
  expect(secretary.effort).toBe('high');
  await send({ t: 'group', op: 'set', secretary_effort: '', name: '帮助' });
  expect(groupRow()).toMatchObject({ name: '帮助' });
  expect(groupRow().secretary_effort).toBeUndefined();
  await send({ t: 'group', op: 'set', secretary_effort: 'low' }, ids.site);
  expect(groupRow(ids.site).secretary_effort).toBe('low');
});

it('leaves a decided meeting card and the posts of the group to the test home and the director', async () => {
  const [meeting] = pending('meeting');
  await send({ t: 'act', msg: meeting.id, action: 'skip' });
  expect(await send({ t: 'act', msg: meeting.id, action: 'skip' })).toMatchObject({ ok: true });
  await vi.advanceTimersByTimeAsync(2500);
  expect(cards('brief')).toHaveLength(1);
  const post = { t: 'post', kind: 'text', thread: null, main: false, mentions: [], re: null };
  expect(await send({ ...post, text: 'hi', body: {} })).toMatchObject({ ok: true });
  expect(cards('text').at(-1)).toMatchObject({ text: 'hi' });
});

it('adds the group to a saved world that lacks it, and not to one that has it or is not full', () => {
  const saved = world.saved();
  const again = new World(user, 'full');
  seed(again);
  again.restore(saved);
  new Director(again);
  expect(again.rows(g).filter((row) => row.kind === 'meeting')).toHaveLength(1);
  const empty = new World(user, 'fresh');
  new Director(empty);
  expect(empty.groups()).toEqual([]);
  again.stop();
  empty.stop();
});
