import { beforeEach, describe, expect, it } from 'vitest';
import { taskLine } from '../../lib/board';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import {
  blockTargets,
  boardNeeds,
  bytesOf,
  counted,
  refusalOf,
  diffWords,
  fill,
  liveReqs,
  needWords,
  partAis,
  room,
  roomLeft,
  shorten,
  stageTone,
  stageTrack,
  stageWord,
  taskWords,
} from './view';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const req3 = 'req-3';
const alex = { id: 'alex-member', user: 'alex-user' };
const bob = { id: 'bob-member', user: 'bob-user' };

const row = <T extends p.Row = p.Row>(name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

const ai = (id: string, name: string, changes: object = {}) =>
  row('row-member-ai', {
    id,
    name,
    user: alex.user,
    host: 'h1',
    workspace: `/w/${id}`,
    ...changes,
  });

function makeGroup(rows: p.Row[] = []) {
  const group = new Group(
    new Home({ user: alex.user, sign: async (p) => ({ p, k: 'k', s: 's' }) }),
    g,
  );
  group.apply([
    row('row-group', { id: g, secretary: 'sec' }),
    row('row-member-human', { id: alex.id, user: alex.user, name: 'Alex', role: 'owner' }),
    row('row-member-human', { id: bob.id, user: bob.user, name: 'Bob', role: 'member' }),
    ai('atlas', 'Atlas'),
    ai('birch', 'Birch', { workspace: '/w/atlas' }),
    ai('cedar', 'Cedar'),
    ai('sec', 'Secretary', { secretary: true }),
    row('row-req', { id: req3, num: 3, requester: alex.id, cards: [] }),
    ...rows,
  ]);
  return group;
}

const task = (changes: Partial<p.TaskRow> = {}) =>
  row<p.TaskRow>('row-task-req', {
    id: 't12',
    num: 12,
    req: req3,
    assignee: 'atlas',
    reviewer: 'birch',
    pass: 90,
    state: 'active',
    step: 'work',
    wait: null,
    review: undefined,
    depends: [],
    accept: undefined,
    branch: undefined,
    commit: undefined,
    ...changes,
  });

const review = (score: number, ok: boolean, failed = 0) => ({
  round: 1,
  failed,
  score,
  ok,
  by: 'birch',
  report: 'r',
  at: 1,
});

const words = (group: Group, id = 't12') => {
  const held = group.task(id)!;
  return taskWords(group, { task: held, view: taskLine(group, held) });
};

beforeEach(() => {
  prefs.lang = 'en';
});

describe('taskWords: the line of 3.1 in the reader’s words', () => {
  it.each([
    [
      'passed, with the score over the pass mark',
      { state: 'done', review: review(94, true) },
      'passed 94 of 90',
    ],
    ['an acceptance task done', { state: 'done', accept: true }, 'REQ-3 accepted'],
    ['done without a review', { state: 'done' }, 'passed'],
    [
      'waiting for a card nobody is named on',
      { wait: { kind: 'approval', since: 1 } },
      'waits for a person',
    ],
    [
      'waiting for a card with an empty list',
      { wait: { kind: 'decision', since: 1, who: [] } },
      'waits for a person',
    ],
    ['cancelled', { state: 'cancelled' }, 'cancelled'],
    [
      'a failed acceptance',
      { state: 'cancelled', accept: true, review: review(62, false) },
      'not passed, 62 of 90',
    ],
    [
      'a cancelled acceptance that passed',
      { state: 'cancelled', accept: true, review: review(95, true) },
      'cancelled',
    ],
    [
      'a cancelled task with a failed review',
      { state: 'cancelled', review: review(62, false) },
      'cancelled',
    ],
    ['stopped', { state: 'failed' }, 'stopped; waits for a person'],
    [
      'an acceptance task behind the others',
      { state: 'queued', accept: true, wait: { kind: 'depends', since: 1 } },
      'waits for the other tasks',
    ],
    [
      'paused by a person',
      { state: 'paused', wait: { kind: 'manual', since: 1, by: bob.id } },
      'paused by "Bob"',
    ],
    [
      'paused after the rounds',
      { state: 'paused', wait: { kind: 'rounds', since: 1 } },
      'paused after 10 rounds',
    ],
    [
      'interrupted',
      { state: 'paused', wait: { kind: 'preempted', since: 1 } },
      'interrupted by its owner',
    ],
    ['paused without a wait', { state: 'paused', wait: null }, 'paused'],
    ['waiting for a reviewer', { wait: { kind: 'reviewer', since: 1 } }, 'waits for a reviewer'],
    [
      'waiting for another person',
      { wait: { kind: 'approval', since: 1, who: [bob.user] } },
      'waits for "Bob" (approval)',
    ],
    [
      'waiting for the reader among others',
      { wait: { kind: 'decision', since: 1, who: [bob.user, alex.user] } },
      'waits for "Bob", "Alex" (decision)',
    ],
    [
      'waiting for a person not held',
      { wait: { kind: 'confirm', since: 1, who: ['gone-user'] } },
      'waits for "gone-user" (confirm)',
    ],
    ['in review', { step: 'review' }, 'submitted · in review by "Birch"'],
    ['sent back', { review: review(62, false, 2) }, 'sent back · 62 of 90 · round 2 of 5'],
    ['working after a passed review', { review: review(95, true) }, 'working'],
    ['working', {}, 'working'],
    ['a state the table has no line for', { state: 'odd' }, 'odd'],
  ] as const)('%s', (_name, changes, expected) => {
    expect(words(makeGroup([task(changes as Partial<p.TaskRow>)]))).toBe(expected);
  });

  it('says that the group is paused where a task at work would run, and keeps every wait', () => {
    const pause = (rows: p.Row[]) => {
      const group = makeGroup(rows);
      group.apply([
        row('row-group', { id: g, seq: 99, secretary: 'sec', paused: { by: alex.id, at: 1 } }),
      ]);
      return group;
    };
    expect(words(pause([task()]))).toBe('group paused');
    expect(words(pause([task({ step: 'review' })]))).toBe('group paused');
    expect(words(pause([task({ review: review(62, false, 2) })]))).toBe('group paused');
    const approval = { kind: 'approval', since: 1, who: [bob.user] };
    expect(words(pause([task({ wait: approval })]))).toBe('waits for "Bob" (approval)');
    expect(words(pause([task({ state: 'failed' })]))).toBe('stopped; waits for a person');
    const busy = task({ state: 'queued', wait: { kind: 'busy', since: 1 } });
    expect(words(pause([busy]))).toBe('waits for the folder');
    const takeover = ai('atlas', 'Atlas', { seq: 999, state: 'takeover', task: 't12' });
    expect(words(pause([task(), takeover]))).toBe('working');
    prefs.lang = 'zh-CN';
    expect(words(pause([task()]))).toBe('群已暂停');
  });

  it('names the open tasks a queued task depends on, lowest first', () => {
    const group = makeGroup([
      task({ id: 't9', num: 9, state: 'done' }),
      task({ id: 't11', num: 11 }),
      task({ id: 't10', num: 10, state: 'queued' }),
      task({
        state: 'queued',
        depends: ['t11', 't9', 'gone', 't10'],
        wait: { kind: 'depends', since: 1 },
      }),
    ]);
    expect(words(group)).toBe('waits for T-10, T-11');
  });

  it('says it waits for its dependencies when every one is done', () => {
    const group = makeGroup([
      task({ id: 't9', num: 9, state: 'done' }),
      task({ state: 'queued', depends: ['t9'], wait: { kind: 'depends', since: 1 } }),
    ]);
    expect(words(group)).toBe('waits for dependencies');
  });

  it('names the task that holds the folder, and says only that it waits without one', () => {
    const busy = { state: 'queued', wait: { kind: 'busy', since: 1 } } as const;
    const holder = task({
      id: 't9',
      num: 9,
      assignee: 'birch',
      report: 'r',
      stats: { started: 1, ended: null },
    });
    expect(words(makeGroup([holder, task(busy)]))).toBe('waits for the folder: T-9 ("Birch")');
    expect(words(makeGroup([task(busy)]))).toBe('waits for the folder');
  });

  it('counts rounds by the defaults while the group row is not held', () => {
    const group = makeGroup([task({ state: 'paused', wait: { kind: 'rounds', since: 1 } })]);
    group.rows.delete(`group ${g}`);
    expect(words(group)).toBe('paused after 10 rounds');
    const sent = makeGroup([task({ review: review(62, false, 2) })]);
    sent.rows.delete(`group ${g}`);
    expect(words(sent)).toBe('sent back · 62 of 90 · round 2 of 5');
  });

  it('speaks Chinese to a Chinese reader', () => {
    prefs.lang = 'zh-CN';
    expect(words(makeGroup([task({ review: review(62, false, 2) })]))).toBe(
      '打回 · 62 / 90 · 第 2 / 5 轮',
    );
    const asks = { kind: 'decision', since: 1, who: [bob.user, alex.user] };
    expect(words(makeGroup([task({ wait: asks })]))).toBe('等你');
    const others = { kind: 'approval', since: 1, who: [bob.user, 'gone-user'] };
    expect(words(makeGroup([task({ wait: others })]))).toBe('等 Bob, gone-user');
    expect(words(makeGroup([task({ state: 'done', review: review(94, true) })]))).toBe(
      '通过 94 / 90',
    );
  });

  // board.md 3.1 "Cases": the host and the browser run the same table, so an English line says
  // the contract's words exactly. T-12 of REQ-3, Atlas on it, Birch reviewing, pass 90.
  const atlasHolder = { id: 't9', num: 9, state: 'active', assignee: 'atlas' } as const;
  it.each([
    ['M1', { state: 'done', review: review(94, true) }, [], 'passed 94 of 90'],
    [
      'M2',
      { state: 'done', review: review(94, true), branch: 't11-proto', commit: '9f2c1ab' },
      [],
      'passed 94 of 90 · branch t11-proto, commit 9f2c1ab',
    ],
    ['M3', { state: 'done', accept: true }, [], 'REQ-3 accepted'],
    ['M4', { state: 'cancelled' }, [], 'cancelled'],
    [
      'M5',
      { state: 'cancelled', accept: true, review: review(62, false) },
      [],
      'not passed, 62 of 90',
    ],
    ['M6', { state: 'cancelled', review: review(62, false) }, [], 'cancelled'],
    [
      'M7',
      { state: 'queued', depends: ['t9', 't11', 't10'], wait: { kind: 'depends', since: 1 } },
      [
        { id: 't9', num: 9, state: 'done' },
        { id: 't11', num: 11, state: 'active' },
        { id: 't10', num: 10, state: 'queued' },
      ],
      'waits for T-10, T-11',
    ],
    [
      'M8',
      { state: 'queued', accept: true, wait: { kind: 'depends', since: 1 } },
      [],
      'waits for the other tasks',
    ],
    [
      'M9',
      { state: 'queued', wait: { kind: 'busy', since: 1 } },
      [atlasHolder],
      'waits for the folder: T-9 ("Atlas")',
    ],
    ['M10', { state: 'failed' }, [], 'stopped; waits for a person'],
    [
      'M11',
      { state: 'paused', wait: { kind: 'manual', since: 1, by: alex.id } },
      [],
      'paused by "Alex"',
    ],
    ['M12', { state: 'paused', wait: { kind: 'rounds', since: 1 } }, [], 'paused after 10 rounds'],
    [
      'M13',
      { state: 'paused', wait: { kind: 'preempted', since: 1 } },
      [],
      'interrupted by its owner',
    ],
    [
      'M14',
      { wait: { kind: 'approval', since: 1, who: [alex.user] } },
      [],
      'waits for "Alex" (approval)',
    ],
    [
      'M15',
      { wait: { kind: 'decision', since: 1, who: [alex.user, bob.user] } },
      [],
      'waits for "Alex", "Bob" (decision)',
    ],
    [
      'M16',
      { wait: { kind: 'confirm', since: 1, who: [bob.user] } },
      [],
      'waits for "Bob" (confirm)',
    ],
    [
      'M17',
      { step: 'review', reviewer: undefined, wait: { kind: 'reviewer', since: 1 } },
      [],
      'waits for a reviewer',
    ],
    ['M18', { step: 'review' }, [], 'submitted · in review by "Birch"'],
    ['M19', { review: review(62, false, 2) }, [], 'sent back · 62 of 90 · round 2 of 5'],
    ['M20', {}, [], 'working'],
    [
      'M21',
      { review: review(62, false, 1), wait: { kind: 'approval', since: 1, who: [alex.user] } },
      [],
      'waits for "Alex" (approval)',
    ],
    ['M22', { req: undefined }, [], 'working'],
    ['M23', { reviewer: undefined }, [], 'working'],
  ] as const)('says the words of case %s in English', (_case, changes, others, expected) => {
    const group = makeGroup([
      ...others.map((other) => task(other as Partial<p.TaskRow>)),
      task(changes as Partial<p.TaskRow>),
    ]);
    expect(words(group)).toBe(expected);
  });
});

describe('the stage track', () => {
  const marks = (group: Group, stage: string) =>
    stageTrack(group, { ...group.reqs[0], stage })
      .map((step) => step.mark ?? '-')
      .join(' ');

  it('marks the steps before the stage done and the stage current', () => {
    const group = makeGroup();
    expect(marks(group, 'offered')).toBe('now - - - -');
    expect(marks(group, 'meeting')).toBe('now - - - -');
    expect(marks(group, 'planning')).toBe('done now - - -');
    expect(marks(group, 'working')).toBe('done done now - -');
    expect(marks(group, 'ready')).toBe('done done done now -');
    expect(marks(group, 'accepting')).toBe('done done done now -');
    expect(marks(group, 'accepted')).toBe('done done done done now');
    expect(marks(group, 'archived')).toBe('done done done done done');
    expect(marks(group, 'open')).toBe('now - - - -');
  });

  it('draws a skipped meeting hollow once the stage has passed it', () => {
    const skipped = row('row-msg-meeting-skipped', { id: 'm1' });
    const group = makeGroup([skipped]);
    const req = { ...group.reqs[0], cards: ['m1'] };
    expect(stageTrack(group, { ...req, stage: 'planning' })[0].mark).toBe('skip');
    expect(stageTrack(group, { ...req, stage: 'offered' })[0].mark).toBe('now');
    const held = makeGroup([row('row-msg-meeting-ended', { id: 'm1' })]);
    expect(stageTrack(held, { ...req, stage: 'planning' })[0].mark).toBe('done');
  });

  it('gives the accent to what runs, ok to what is accepted, and words to every stage', () => {
    expect(['meeting', 'working', 'accepting'].map(stageTone)).toEqual(['sky', 'sky', 'sky']);
    expect(stageTone('accepted')).toBe('ok');
    expect(stageTone('planning')).toBeUndefined();
    expect(stageWord('working')).toBe('Working');
    expect(stageWord('open')).toBe('');
  });
});

describe('diffWords', () => {
  const show = (a: string, b: string) => {
    const pieces = diffWords(a, b);
    const before = pieces
      .filter(({ op }) => op !== 'add')
      .map(({ text }) => text)
      .join('');
    const after = pieces
      .filter(({ op }) => op !== 'del')
      .map(({ text }) => text)
      .join('');
    expect(before).toBe(a);
    expect(after).toBe(b);
    return pieces
      .map(({ text, op }) => (op === 'same' ? text : `${op === 'add' ? '+' : '-'}[${text}]`))
      .join('');
  };

  it('keeps the words both have and marks what came and what went', () => {
    expect(show('use fields path and rtt.', 'use fields path, rtt_ms, since.')).toBe(
      'use fields -[path and rtt.]+[path, rtt_ms, since.]',
    );
    expect(show('a b', 'a b c')).toBe('a b+[ c]');
    expect(show('a b c', 'a c')).toBe('a -[b ]c');
    expect(show('same', 'same')).toBe('same');
    expect(show('x y', 'x ')).toBe('x -[y]');
  });

  it('does not re-diff unchanged trailing words or lines when text is appended or edited at line end', () => {
    expect(
      show('Files use lowercase names.', 'Files use lowercase names. Use .txt and .md only.'),
    ).toBe('Files use lowercase names.+[ Use .txt and .md only.]');
    expect(show('Line 1\nLine 2', 'Line 1\nLine 2\nLine 3')).toBe('Line 1\nLine 2+[\nLine 3]');
    expect(show('Alpha one\nBeta two', 'Alpha two\nBeta two')).toBe('Alpha -[one]+[two]\nBeta two');
  });

  it('puts what went before what came when both are as long', () => {
    expect(show('x', 'y')).toBe('-[x]+[y]');
    expect(show('a x b', 'a y b')).toBe('a -[x ]+[y ]b');
  });

  it('takes each Chinese character as a word', () => {
    expect(show('路径事件带字段', '路径事件用字段')).toBe('路径事件-[带]+[用]字段');
  });
});

describe('small helpers', () => {
  it('counts the room left in bytes, 1,200 for an agreement or a decision', () => {
    expect(roomLeft('question', '')).toBe(600);
    expect(roomLeft('claim', 'ab')).toBe(598);
    expect(roomLeft('claim', '  ab \n')).toBe(598);
    expect(roomLeft('agreement', '')).toBe(1200);
    expect(roomLeft('decision', '字')).toBe(1197);
  });

  it('says the room of a text without a negative count, and a text over 6 lines is over', () => {
    expect(room('question', 'ab')).toEqual({ words: '598 left', over: false });
    expect(room('question', `  ${'a'.repeat(600)}\n`)).toEqual({ words: '0 left', over: false });
    expect(room('question', 'a'.repeat(601))).toEqual({ words: '1 over', over: true });
    expect(room('question', '1\n2\n3\n4\n5\n6\n')).toEqual({ words: '589 left', over: false });
    expect(room('question', '1\n2\n3\n4\n5\n6\n7')).toEqual({
      words: '7 lines, at most 6',
      over: true,
    });
    prefs.lang = 'zh-CN';
    expect(room('claim', 'a'.repeat(602)).words).toBe('超出 2');
    expect(room('claim', '1\n2\n3\n4\n5\n6\n7').words).toBe('7 行，最多 6 行');
  });

  it('counts in the form for one or for more', () => {
    expect(counted('board.wakes', 1)).toBe('1 wake-up');
    expect(counted('board.wakes', 16)).toBe('16 wake-ups');
    expect(counted('board.plan.tasks', 1)).toBe('1 task');
    expect(counted('board.plan.criteria', 1)).toBe('1 criterion');
    expect(counted('board.tasks', 1, { done: 0 })).toBe('0/1 task');
    expect(counted('board.you', 1)).toBe('1 needs you');
    expect(counted('board.needs', 2)).toBe('2 need you');
    prefs.lang = 'zh-CN';
    expect(counted('board.wakes', 16)).toBe('16 次唤醒');
  });

  it('shortens a long path in its middle', () => {
    expect(shorten('a'.repeat(32))).toBe('a'.repeat(32));
    expect(shorten('internal/conn/switch.go', 10)).toBe('inter…h.go');
    expect(shorten('abcdefghijk', 10)).toBe('abcde…hijk');
  });

  it("counts bytes, and words a refusal by its code, not by the home's message", () => {
    expect(bytesOf('ab字')).toBe(5);
    const msg = 'the lines of the text: 7, above the limit of 6';
    expect(refusalOf({ err: { code: 'bad_request', msg } })).toBe(
      'The home did not take it: something in it is too long or not allowed.',
    );
    const pending = { code: 'conflict', msg: 'the requirement has a pending meeting card' };
    expect(refusalOf({ err: pending })).toBe(
      'Not possible now: the board is not in a state that allows it. It may have changed meanwhile.',
    );
    expect(refusalOf({ err: { code: 'paused', msg: 'x' } })).toBe(
      'Not sent. The home answered: paused',
    );
    expect(refusalOf({})).toBe('');
    prefs.lang = 'zh-CN';
    expect(refusalOf({ err: { code: 'forbidden', msg: 'only a person approves' } })).toBe(
      '你在这里没有这个权限。',
    );
  });

  it('fills every place of a text', () => {
    expect(fill('board.tasks.many', { done: 1, n: '$&4' })).toBe('1/$&4 tasks');
  });

  it('lists the requirements that are not archived, General last when it has work', () => {
    const group = makeGroup([
      row('row-req', { id: 'req-4', num: 4, pos: 2000, stage: 'offered', cards: [] }),
      row('row-req', { id: 'req-1', num: 1, pos: 10, stage: 'archived', cards: [] }),
      task({ id: 'tg', num: 2, req: undefined }),
    ]);
    expect(liveReqs(group).map((req) => req.num)).toEqual([4, 3, 0]);
    expect(liveReqs(makeGroup()).map((req) => req.num)).toEqual([3]);
  });

  it('counts the cards on the board that wait for this person', () => {
    const meeting = row('row-msg-meeting-pending', {
      id: 'meet',
      body: { ...row<p.MsgRow>('row-msg-meeting-pending').body, req: req3, requester: alex.id },
    });
    const group = makeGroup([meeting]);
    expect(boardNeeds(group).map((msg) => msg.id)).toEqual(['meet']);
    expect(needWords(group, group.reqs[0], boardNeeds(group)[0])).toBe(
      'REQ-3: the meeting waits for you',
    );
    const card = (kind: string) => ({ ...row<p.MsgRow>('row-msg-text'), kind }) as p.MsgRow;
    expect(needWords(group, group.reqs[0], card('brief'))).toBe('REQ-3: the plan waits for you');
    expect(needWords(group, group.reqs[0], card('approval'))).toBe(
      'REQ-3: an approval waits for you',
    );
    expect(needWords(group, group.reqs[0], card('confirm'))).toBe(
      'REQ-3: a confirmation waits for you',
    );
    expect(needWords(group, group.reqs[0], card('decision'))).toBe(
      'REQ-3: a decision waits for you',
    );
    const general = { ...group.reqs[0], num: 0 };
    const text = row<p.MsgRow>('row-msg-text');
    expect(needWords(group, general, text)).toBe('General: a decision waits for you');
  });

  it('names the secretary and the AIs that take part, else every working AI', () => {
    const group = makeGroup([
      task({ assignee: 'atlas', reviewer: 'birch' }),
      task({ id: 'other', num: 13, req: 'req-9', assignee: 'cedar' }),
    ]);
    const names = (req: string, of = group) => partAis(of, req).map((each) => each.name);
    expect(names(req3)).toEqual(['Secretary', 'Atlas', 'Birch']);
    expect(names('req-5')).toEqual(['Secretary', 'Atlas', 'Birch', 'Cedar']);
    const general = makeGroup([task({ req: undefined, assignee: 'cedar', reviewer: 'atlas' })]);
    expect(names(g, general)).toEqual(['Secretary', 'Atlas', 'Cedar']);
    const met = makeGroup([
      row('row-req', {
        id: 'req-6',
        num: 6,
        pos: 3000,
        cards: [],
        meeting: { card: 'm', attendees: ['birch'], round: 1, at: 'birch', ready: [], since: 1 },
      }),
    ]);
    expect(names('req-6', met)).toEqual(['Secretary', 'Birch']);
  });

  it('lists unsettled tasks and entries for a blocked entry, current section first, and keeps existing refs', () => {
    const entry = (changes: Partial<p.BoardRow>) =>
      row<p.BoardRow>('row-board-question', {
        id: 'e1',
        pos: 10,
        req: req3,
        kind: 'question',
        status: 'open',
        text: 'Open question\nsecond line',
        what: undefined,
        refs: [],
        ...changes,
      });
    const current = entry({
      id: 'e-self',
      pos: 15,
      kind: 'blocked',
      text: 'Self',
      refs: ['t-done', 'e-closed', 'missing-ref-id'],
    });
    const group = makeGroup([
      row('row-req', { id: 'req-4', num: 4, pos: 2000, stage: 'working', cards: [] }),
      row('row-req', { id: 'req-1', num: 1, pos: 10, stage: 'archived', cards: [] }),
      task({ id: 't-open', num: 12, req: req3, title: 'Build path switch', state: 'active' }),
      task({ id: 't-done', num: 11, req: req3, title: 'Finished task', state: 'done' }),
      task({ id: 't-cancel', num: 13, req: req3, title: 'Dropped task', state: 'cancelled' }),
      task({ id: 't-other', num: 20, req: 'req-4', title: 'Other req task', state: 'queued' }),
      entry({
        id: 'e-claim',
        pos: 8,
        req: req3,
        kind: 'claim',
        what: 'internal/conn/switch.go',
        text: 'Taking switch',
      }),
      entry({
        id: 'e-q',
        pos: 12,
        req: req3,
        kind: 'question',
        text: 'Does this cover relay fallback over long paths?\nMore detail',
      }),
      entry({
        id: 'e-space',
        pos: 12.5,
        req: req3,
        kind: 'question',
        text: 'Cannot wire the event       until ready',
      }),
      entry({ id: 'e-dec', pos: 13, req: req3, kind: 'decision', text: 'Already decided' }),
      entry({
        id: 'e-closed',
        pos: 14,
        req: req3,
        kind: 'question',
        status: 'closed',
        text: 'Done',
      }),
      current,
      entry({ id: 'e-other', pos: 25, req: 'req-4', kind: 'agreement', text: 'Other agreement' }),
      entry({ id: 'e-arch', pos: 3, req: 'req-1', kind: 'question', text: 'Archived question' }),
    ]);

    expect(blockTargets(group, req3)).toEqual([
      { id: 't-open', tag: 'T-12', summary: 'Build path switch' },
      { id: 'e-claim', tag: 'E-8', summary: 'internal/conn/switch.go' },
      { id: 'e-q', tag: 'E-12', summary: 'Does this cover relay fallb…' },
      { id: 'e-space', tag: 'E-12.5', summary: 'Cannot wire the event…' },
      { id: 'e-self', tag: 'E-15', summary: 'Self' },
      { id: 't-other', tag: 'T-20', summary: 'Other req task' },
      { id: 'e-other', tag: 'E-25', summary: 'Other agreement' },
    ]);

    // Editing `current` excludes itself and keeps already-selected refs even when settled or missing.
    expect(blockTargets(group, req3, current)).toEqual([
      { id: 't-open', tag: 'T-12', summary: 'Build path switch' },
      { id: 'e-claim', tag: 'E-8', summary: 'internal/conn/switch.go' },
      { id: 'e-q', tag: 'E-12', summary: 'Does this cover relay fallb…' },
      { id: 'e-space', tag: 'E-12.5', summary: 'Cannot wire the event…' },
      { id: 't-other', tag: 'T-20', summary: 'Other req task' },
      { id: 'e-other', tag: 'E-25', summary: 'Other agreement' },
      { id: 't-done', tag: 'T-11', summary: 'Finished task' },
      { id: 'e-closed', tag: 'E-14', summary: 'Done' },
      { id: 'missing-ref-id', tag: 'missing', summary: '' },
    ]);
  });
});
