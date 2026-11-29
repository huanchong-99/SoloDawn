import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { Group, Home } from './groups.svelte';
import { goldens } from './mock';
import { prefs } from './prefs.svelte';
import { decode, Row, TaskAssign, TaskCommand, type TaskRow } from './proto';
import {
  assignNotes,
  cancelNotes,
  changedRoles,
  ownTerminals,
  replyNote,
  sendTask,
  taskHold,
  taskOps,
  threadMembers,
  workingAIs,
} from './taskops';

const codex = '1PC8WineBrUQ-apCjx7tug';
const claude = 'LXCZmuGAXkvO-bSrOkuCfw';
const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const qwen = 'cXdlbi1tZW1iZXItMDAwMQ';

const row = <T extends Row = Row>(name: string, changes: object = {}) =>
  ({ ...decode(Row, goldens[name]), ...changes }) as T;
const owner = row<Extract<Row, { kind: 'human' }>>('row-member-human', { name: 'Alex' });
const base = row<TaskRow>('row-task', { assignee: codex, reviewer: claude });
const task = (changes: Partial<TaskRow> = {}): TaskRow => ({ ...base, ...changes });
const wait = (kind: string) => ({ kind, since: 1 });

const sent: string[] = [];

function makeGroup(role = 'owner', ...more: Row[]) {
  const sign = async (p: string) => {
    sent.push(p);
    return { p, k: 'this-browser', s: 'signature' };
  };
  const group = new Group(new Home({ user: owner.user, sign }), owner.g);
  group.apply([
    row('row-group'),
    { ...owner, role },
    row('row-member-human', { id: 'mina', name: 'Mina', user: 'mina-user', role: 'member' }),
    row('row-member-ai', { id: codex, name: 'Codex', state: 'waiting' }),
    row('row-member-ai', { id: claude, name: 'Claude Code', state: 'waiting' }),
    row('row-member-ai', { id: qwen, name: 'Qwen Code', user: 'mina-user', state: 'waiting' }),
    row('row-member-ai', { id: secretary, name: 'Secretary', secretary: true }),
    ...more,
  ]);
  return group;
}

beforeEach(() => {
  prefs.lang = 'en';
  sent.length = 0;
});
afterEach(() => {
  prefs.lang = 'en';
});

describe('what a person may do to a task', () => {
  it('is for an admin, by its state', () => {
    for (const role of ['owner', 'admin']) {
      const group = makeGroup(role);
      expect(taskOps(group, task({ state: 'queued', step: 'work' }))).toEqual(['assign', 'cancel']);
      expect(taskOps(group, task({ state: 'active' }))).toEqual(['pause', 'assign', 'cancel']);
      expect(taskOps(group, task({ state: 'paused' }))).toEqual(['resume', 'assign', 'cancel']);
      expect(taskOps(group, task({ state: 'failed' }))).toEqual(['resume', 'assign', 'cancel']);
      expect(taskOps(group, task({ state: 'done' }))).toEqual([]);
      expect(taskOps(group, task({ state: 'cancelled' }))).toEqual([]);
    }
    const member = makeGroup('member');
    for (const state of ['queued', 'active', 'paused', 'failed'])
      expect(taskOps(member, task({ state }))).toEqual([]);
  });

  it('is sent as the commands of the contract, with the roles of an assign', async () => {
    const group = makeGroup();
    await sendTask(group, task(), 'resume');
    expect(decode(TaskCommand, sent[0])).toEqual({
      t: 'task',
      n: expect.any(String),
      ts: expect.any(Number),
      g: owner.g,
      op: 'resume',
      id: base.id,
    });
    await sendTask(group, task(), 'assign', { reviewer: qwen });
    expect(JSON.parse(sent[1])).not.toHaveProperty('assignee');
    expect(decode(TaskAssign, sent[1])).toMatchObject({
      op: 'assign',
      id: base.id,
      reviewer: qwen,
    });
  });

  it('gives a role to any AI but the secretary', () => {
    const ids = workingAIs(makeGroup()).map((ai) => ai.id);
    expect(ids).toEqual([claude, codex, qwen]);
    const none = new Group(new Home({ user: owner.user, sign: async () => ({}) as never }), 'g');
    none.apply([row('row-member-ai', { id: codex })]);
    expect(workingAIs(none).map((ai) => ai.id)).toEqual([codex]);
  });

  it('names in an assign only the roles that change', () => {
    expect(changedRoles(base, { assignee: codex, reviewer: claude })).toEqual({});
    expect(changedRoles(base, { assignee: qwen, reviewer: claude })).toEqual({ assignee: qwen });
    expect(changedRoles(base, { assignee: codex, reviewer: qwen })).toEqual({ reviewer: qwen });
    expect(changedRoles(base, { assignee: claude, reviewer: codex })).toEqual({
      assignee: claude,
      reviewer: codex,
    });
    // Nobody is named to review, and nobody is chosen.
    expect(changedRoles(task({ reviewer: undefined }), { assignee: codex, reviewer: '' })).toEqual(
      {},
    );
  });

  it('says what an assign does: who stops, and which owners are asked', () => {
    const group = makeGroup();
    expect(assignNotes(group, base, {})).toEqual([]);
    const stops = 'Codex stops here. What it changed stays in its folder.';
    expect(assignNotes(group, base, { assignee: claude })).toEqual([stops]);
    for (const state of ['paused', 'failed'])
      expect(assignNotes(group, task({ state }), { assignee: claude })).toEqual([stops]);
    expect(assignNotes(group, base, { assignee: qwen })).toEqual([
      stops,
      'Mina is asked first: Qwen Code is theirs.',
    ]);
    expect(assignNotes(group, base, { reviewer: qwen })).toEqual([
      'Mina is asked first: Qwen Code is theirs.',
    ]);
    prefs.lang = 'zh-CN';
    expect(assignNotes(group, base, { assignee: qwen })).toEqual([
      'Codex 就此停下。它做的改动留在它的文件夹里。',
      'Qwen Code 是 Mina 的，要先等对方确认。',
    ]);
    prefs.lang = 'en';
    // A task that has not started has nobody at work; an AI that left is nobody's to stop.
    expect(assignNotes(group, task({ state: 'queued' }), { assignee: claude })).toEqual([]);
    expect(assignNotes(group, task({ assignee: 'gone' }), { assignee: claude })).toEqual([]);
    const stray = makeGroup('owner', row('row-member-ai', { id: 'stray', name: 'S', user: 'x' }));
    expect(assignNotes(stray, base, { reviewer: 'stray' })).toEqual([
      'Former member is asked first: S is theirs.',
    ]);
  });

  it('says what a cancel does', () => {
    const queued = (id: string, changes: object) =>
      row('row-task', { id, state: 'queued', depends: [base.id], ...changes });
    const group = makeGroup(
      'owner',
      queued('a', { num: 20 }),
      queued('b', { num: 21 }),
      queued('c', { num: 22, depends: ['other'] }),
      queued('d', { num: 23, state: 'active' }),
      { r: 'task', id: 'e', seq: 900, gone: true },
    );
    const tell = ['Its AIs stop and its open cards close.'];
    expect(cancelNotes(makeGroup(), base)).toEqual(tell);
    expect(cancelNotes(group, base)).toEqual([
      ...tell,
      'Tasks that wait for it could then never start: T-20, T-21.',
    ]);
    const before = task({ state: 'queued', step: 'work' });
    expect(cancelNotes(makeGroup(), before)).toEqual(['It will never start.']);
  });
});

describe('why a task stands still', () => {
  it('is said for every wait that no card carries', () => {
    const group = makeGroup();
    const paused = (kind: string) => task({ state: 'paused', wait: wait(kind) });
    expect(taskHold(group, row<TaskRow>('row-task-paused'))).toEqual({
      kind: 'manual',
      text: 'Secretary paused the task. Its AIs stay stopped until it is resumed.',
      tone: undefined,
    });
    expect(taskHold(group, { ...paused('rounds'), thread: { count: 12, rounds: 10 } })).toEqual({
      kind: 'rounds',
      text: 'The AIs went 10 rounds without a person. Reply in its thread to carry on.',
      tone: 'dawn',
    });
    expect(taskHold(group, paused('preempted'))).toEqual({
      kind: 'preempted',
      text: 'A message jumped the queue. It carries on by itself afterwards.',
      tone: undefined,
    });
    expect(taskHold(group, task({ wait: wait('reviewer') }))).toEqual({
      kind: 'reviewer',
      text: 'Ready for review, and nobody is named to do it. The secretary or an admin names a reviewer.',
      tone: undefined,
    });
    for (const kind of ['approval', 'decision', 'confirm'])
      expect(taskHold(group, task({ wait: wait(kind) }))).toBeUndefined();
    expect(taskHold(group, base)).toBeUndefined();
    expect(taskHold(group, task({ state: 'done' }))).toBeUndefined();
  });

  it('names who paused a task by hand, also after they left', () => {
    const group = makeGroup();
    const paused = (by: string) =>
      taskHold(group, task({ state: 'paused', wait: { ...wait('manual'), by } }))!.text;
    expect(paused(owner.id)).toBe(
      'Alex paused the task. Its AIs stay stopped until it is resumed.',
    );
    group.apply([{ r: 'member', id: 'mina', seq: 900, gone: true }]);
    prefs.lang = 'zh-CN';
    expect(paused('mina')).toBe('Mina 暂停了任务。恢复之前，做它的 AI 都先停着。');
  });

  it('is said of a task queued for its folder by the started task that has it', () => {
    const folder = { host: 'office', workspace: '/home/dev/site', seq: 900 };
    const group = makeGroup(
      'owner',
      row('row-member-ai', { id: codex, name: 'Codex', ...folder }),
      row('row-member-ai', { id: claude, name: 'Claude Code', state: 'paused', ...folder }),
      row('row-member-ai', { id: qwen, name: 'Qwen', user: 'mina-user', host: 'pc', seq: 900 }),
      row('row-task', { id: 'a', num: 7, state: 'paused', assignee: claude }),
      row('row-task', { id: 'b', num: 8, state: 'done', assignee: codex }),
      row('row-task', { id: 'c', num: 9, state: 'active', assignee: qwen }),
      { r: 'task', id: 'd', seq: 900, gone: true },
    );
    const queued = task({ id: 'q', state: 'queued', wait: wait('busy') });
    group.apply([{ ...queued, seq: 901 }]);
    expect(taskHold(group, queued)).toEqual({
      kind: 'busy',
      text: 'Waits for its folder, which T-7 is using.',
      tone: undefined,
    });
    group.apply([row('row-task', { id: 'a', seq: 902, state: 'done', assignee: claude })]);
    expect(taskHold(group, queued)).toBeUndefined();
    prefs.lang = 'zh-CN';
    group.apply([row('row-task', { id: 'c', num: 9, seq: 903, state: 'failed', assignee: codex })]);
    expect(taskHold(group, queued)!.text).toBe('等它的文件夹空出来：T-9 正在用。');
  });

  it('is said of a stopped task by what its reader can do', () => {
    const stopped = task({ state: 'failed', wait: null });
    expect(taskHold(makeGroup(), stopped)).toEqual({
      kind: 'failed',
      text: 'Its AIs stay stopped until you resume it or give it to another AI. The count then starts again.',
      tone: 'danger',
    });
    expect(taskHold(makeGroup('member'), stopped)).toEqual({
      kind: 'failed',
      text: 'Its AIs stay stopped until an admin resumes it or gives it to another AI.',
      tone: 'danger',
    });
    expect(
      taskHold(makeGroup('member'), task({ state: 'paused', wait: wait('manual') }))!.kind,
    ).toBe('manual');
  });

  it('is said of a queued task by the tasks it waits for', () => {
    const group = makeGroup(
      'owner',
      row('row-task', { id: 'a', num: 3, state: 'done' }),
      row('row-task', { id: 'b', num: 4, state: 'active' }),
      row('row-task', { id: 'c', num: 5, state: 'failed' }),
      row('row-task', { id: 'd', num: 6, state: 'cancelled' }),
    );
    const queued = (...depends: string[]) =>
      taskHold(group, task({ state: 'queued', depends, wait: wait('depends') }));
    expect(queued('a', 'b', 'c')).toEqual({
      kind: 'depends',
      text: 'Waits for T-4, T-5 to be done.',
      tone: undefined,
    });
    expect(queued('b', 'd')!.text).toBe('Cannot start: a task it waits for was cancelled (T-6).');
    expect(queued('a')).toBeUndefined();
    expect(queued('unknown')).toBeUndefined();
    prefs.lang = 'zh-CN';
    expect(queued('b', 'c')!.text).toBe('等 T-4、T-5 完成以后开工。');
  });
});

describe('a role that an owner denied', () => {
  const text =
    'Mina said no to Qwen Code here. The secretary or an admin gives the role to another AI.';
  const card = (changes: object = {}, ai = qwen) =>
    row('row-msg-confirm-denied', {
      ...{ id: 'card', re: base.id, body: { what: 'direct', ai, to: ['mina-user'] } },
      ...changes,
    });
  const given = task({ assignee: qwen, brief: undefined, asked: [qwen] });
  const said = (changes: Partial<TaskRow> = {}, ...cards: Row[]) =>
    taskHold(makeGroup('owner', ...(cards.length ? cards : [card()])), { ...given, ...changes });

  it('is said of its assignee at every step, and of its reviewer at the review', () => {
    for (const step of ['work', 'review']) expect(said({ step })).toEqual({ kind: 'denied', text });
    const reviews = { assignee: codex, reviewer: qwen };
    expect(said({ ...reviews, step: 'review' })?.text).toBe(text);
    expect(said({ ...reviews, step: 'work' })).toBeUndefined();
    expect(said({ assignee: codex, step: 'review' })).toBeUndefined();
    prefs.lang = 'zh-CN';
    expect(said()!.text).toBe('Mina 没同意 Qwen Code 参与。由秘书或管理员换一个 AI。');
  });

  it('is not said of a role that the owner gave in spite of it', () => {
    expect(said({ asked: undefined })).toBeUndefined();
    expect(said({ asked: [codex] })).toBeUndefined();
  });

  it('is of the request that the task came from', () => {
    expect(said({ brief: 'the-brief' })).toBeUndefined();
    expect(said({ brief: 'the-brief' }, card({ re: 'the-brief' }))!.text).toBe(text);
  });

  it('is not said of any other card or message, of another AI, or beside another reason', () => {
    for (const status of ['pending', 'confirmed', 'expired'])
      expect(said({}, card({ state: { status } }))).toBeUndefined();
    expect(said({}, card({ kind: 'approval' }))).toBeUndefined();
    expect(said({ asked: [qwen, codex] }, card({}, codex))).toBeUndefined();
    expect(said({}, card({}, 'gone'))).toBeUndefined();
    expect(said({ wait: wait('confirm') })).toBeUndefined();
    expect(said({ state: 'done' })).toBeUndefined();
    expect(said({ state: 'failed', wait: null })!.kind).toBe('failed');
    expect(said({ wait: wait('reviewer') })!.kind).toBe('reviewer');
  });
});

describe('the terminals of a task', () => {
  const names = (changes: Partial<TaskRow>, group = makeGroup()) =>
    ownTerminals(group, task(changes)).map((ai) => ai.name);

  it("are of the reader's own assignee, and of their reviewer from the first review on", () => {
    expect(names({ step: 'review' })).toEqual(['Claude Code', 'Codex']);
    expect(names({ step: 'work' })).toEqual(['Claude Code', 'Codex']);
    expect(names({ step: 'work', review: undefined })).toEqual(['Codex']);
    expect(names({ step: 'review', review: undefined })).toEqual(['Claude Code', 'Codex']);
    expect(names({ step: 'work', reviewer: qwen })).toEqual(['Codex']);
    expect(names({ reviewer: qwen })).toEqual(['Codex']);
    expect(names({ assignee: qwen, reviewer: undefined })).toEqual([]);
    expect(names({ state: 'paused' })).toEqual(['Claude Code', 'Codex']);
    for (const state of ['queued', 'done', 'cancelled']) expect(names({ state })).toEqual([]);
  });

  it('are not offered again while one is open', () => {
    const taken = row('row-member-ai', { id: codex, name: 'Codex', state: 'takeover', seq: 900 });
    expect(names({}, makeGroup('owner', taken))).toEqual(['Claude Code']);
  });
});

describe("a message in a task's thread", () => {
  it("can mention every member, the task's own AIs first", () => {
    const of = (changes: Partial<TaskRow>) =>
      threadMembers(makeGroup(), task(changes)).map((member) => member.name);
    expect(of({})).toEqual(['Codex', 'Claude Code', 'Alex', 'Mina', 'Qwen Code', 'Secretary']);
    expect(of({ reviewer: undefined })).toEqual([
      'Codex',
      'Alex',
      'Claude Code',
      'Mina',
      'Qwen Code',
      'Secretary',
    ]);
  });

  it('says what becomes of it when it does not simply reach the AIs it names', () => {
    const group = makeGroup();
    expect(replyNote(group, base, [codex])).toBeUndefined();
    expect(replyNote(group, base, ['mina', codex])).toBeUndefined();
    const silent = '@ an AI if one should answer. Otherwise this just stays in the thread.';
    expect(replyNote(group, base, [])).toBe(silent);
    expect(replyNote(group, base, ['mina'])).toBe(silent);
    expect(replyNote(group, base, ['gone'])).toBe(silent);
    const paused = task({ state: 'paused', wait: wait('manual') });
    expect(replyNote(group, paused, [])).toBe(silent);
    expect(replyNote(group, paused, [codex])).toBe(
      'T-12 is paused: its AIs get this once it resumes.',
    );
    expect(replyNote(group, task({ state: 'failed', wait: null }), [codex])).toBe(
      'T-12 is stopped: its AIs get this once it resumes.',
    );
    const rounds = task({ state: 'paused', wait: wait('rounds') });
    expect(replyNote(group, rounds, [])).toBe('Sending this carries the task on.');
    expect(replyNote(group, rounds, [codex])).toBe('Sending this carries the task on.');
  });
});

describe('acceptance and missing-assignee task holds', () => {
  it('lists unfinished tasks of the same requirement for a queued acceptance task', () => {
    const reqId = 'w_e99TfEZyQ5LEQo5H4EwQ';
    const group = makeGroup(
      'owner',
      row('row-task-req', { id: 'p1', num: 11, state: 'done', req: reqId }),
      row('row-task-req', { id: 'p2', num: 12, state: 'active', req: reqId }),
      row('row-task-req', { id: 'p3', num: 13, state: 'queued', req: reqId }),
      row('row-task-req', { id: 'other', num: 14, state: 'active', req: 'other-req' }),
    );
    const accept = row<TaskRow>('row-task-accept', { req: reqId });
    expect(taskHold(group, accept)).toEqual({
      kind: 'depends',
      text: 'Waits for T-12, T-13 to be done.',
      tone: undefined,
    });
    prefs.lang = 'zh-CN';
    expect(taskHold(group, accept)?.text).toBe('等 T-12、T-13 完成以后开工。');
    prefs.lang = 'en';

    const solo = makeGroup('owner');
    expect(taskHold(solo, accept)).toBeUndefined();
    expect(taskHold(solo, { ...accept, req: undefined })).toBeUndefined();
  });

  it('returns no busy hold when the assignee row is missing', () => {
    const group = makeGroup('owner');
    expect(
      taskHold(group, task({ state: 'queued', assignee: 'gone', wait: wait('busy') })),
    ).toBeUndefined();
  });
});
