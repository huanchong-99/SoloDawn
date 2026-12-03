import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { all, closePage, one, show } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import { decode, Row, type MsgRow, type TaskRow } from '../../lib/proto';
import TaskCard from './TaskCard.svelte';

const row = <T extends Row = Row>(name: string, changes: object = {}) =>
  ({ ...decode(Row, goldens[name]), ...changes }) as T;

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

function mountTask(changes: Partial<TaskRow>) {
  const owner = row<Extract<Row, { r: 'member'; kind: 'human' }>>('row-member-human');
  const group = new Group(
    new Home({ user: owner.user, sign: () => new Promise(() => {}) }),
    owner.g,
  );
  const task = row<TaskRow>('row-task', changes);
  group.apply([row('row-group'), owner, row('row-member-ai'), task]);
  show(TaskCard, { group, msg: row<Extract<MsgRow, { kind: 'task' }>>('row-msg-task') });
  return { group, task };
}

const marks = () => all('.task-steps i').map((i) => i.getAttribute('data-s'));
const words = () => one('.task-steps + .step-words');

it('draws the three steps under the task row and follows the task as it moves', () => {
  const { group, task } = mountTask({ state: 'active', step: 'work', review: undefined });
  expect(one('.task > .task-row + .task-steps')).toBeTruthy();
  expect(marks()).toEqual(['now', null, null]);
  expect(one('.task-steps').getAttribute('aria-label')).toBe(
    'Progress: step 1 of 3, Work (In progress)',
  );
  expect(words().textContent?.trim()).toBe('Step 1 of 3 · Working');
  expect(words().getAttribute('data-at')).toBe('now');
  expect(words().querySelector('.live')).toBeTruthy();
  expect(one('.task-steps').hasAttribute('data-live')).toBe(true);

  group.apply([{ ...task, seq: task.seq + 1, step: 'review' }]);
  flushSync();
  expect(marks()).toEqual(['done', 'now', null]);
  expect(words().textContent?.trim()).toBe('Step 2 of 3 · In review');
  prefs.lang = 'zh-CN';
  flushSync();
  expect(words().textContent?.trim()).toBe('第 2 / 3 步 · 评审中');
  prefs.lang = 'en';
  flushSync();

  group.apply([{ ...task, seq: task.seq + 2, step: 'work' }]);
  flushSync();
  expect(marks()).toEqual(['now', null, null]);

  group.apply([{ ...task, seq: task.seq + 3, state: 'paused' }]);
  flushSync();
  expect(marks()).toEqual([null, null, null]);
  expect(words().textContent?.trim()).toBe('Step 1 of 3 · Paused');
  expect(words().getAttribute('data-at')).toBe('paused');
  expect(words().querySelector('.live, svg')?.tagName.toLowerCase()).toBe('svg');

  group.apply([{ ...task, seq: task.seq + 4, state: 'done' }]);
  flushSync();
  expect(marks()).toEqual(['done', 'done', 'done']);
  expect(words().textContent?.trim()).toMatch(/^3 of 3 steps · Done/);
  expect(words().getAttribute('data-at')).toBe('done');
});

it('says a queued task has not started', () => {
  mountTask({ state: 'queued', step: 'work' });
  expect(marks()).toEqual([null, null, null]);
  expect(words().textContent?.trim()).toBe('0 of 3 steps · Queued');
  expect(words().getAttribute('data-at')).toBe('queued');
});

it('marks the step in dawn while the task waits for the person, and the accent when it moves on', () => {
  const { group, task } = mountTask({ state: 'active', step: 'work', wait: null });
  const me = group.home.me.user;
  group.apply([{ ...task, seq: task.seq + 1, wait: { kind: 'approval', who: [me], since: 1 } }]);
  flushSync();
  expect(marks()).toEqual(['wait', null, null]);
  expect(words().textContent?.trim()).toBe('Step 1 of 3 · Waiting for your approval');
  expect(words().getAttribute('data-at')).toBe('you');

  group.apply([{ ...task, seq: task.seq + 2, wait: null }]);
  flushSync();
  expect(marks()).toEqual(['now', null, null]);
});

it("links the row to the task's own card on the board", () => {
  const { group, task } = mountTask({ state: 'active', step: 'work' });
  expect(one<HTMLAnchorElement>('.task-row a').getAttribute('href')).toBe(
    `#/groups/${encodeURIComponent(group.g)}/board?task=${encodeURIComponent(task.id)}`,
  );
});

// Which glyph each kind of step gets before the track's words: the live dot (and the sweep) only
// for a step that moves; a bell when it waits on the person; a cross when it ended.
it('gives each state of the step its glyph, and the live dot and the sweep only to a moving step', () => {
  const { group, task } = mountTask({ state: 'active', step: 'work', wait: null });
  const me = group.home.me.user;
  const reviewer = 'LXCZmuGAXkvO-bSrOkuCfw';
  let seq = task.seq;
  const glyph = (changes: Partial<TaskRow>, rows: Row[] = []) => {
    group.apply([...rows, { ...task, seq: ++seq, ...changes }]);
    flushSync();
    const moving = words().querySelector('.live') !== null;
    expect(one('.task-steps').hasAttribute('data-live')).toBe(moving);
    expect(words().querySelector('svg') === null).toBe(moving);
    return [words().getAttribute('data-at'), words().getAttribute('data-glyph')];
  };

  expect(glyph({ review: undefined })).toEqual(['now', 'live']);
  expect(glyph({ wait: { kind: 'approval', who: [me], since: 1 } })).toEqual(['you', 'bell']);
  expect(glyph({ wait: { kind: 'confirm', who: ['someone'], since: 1 } })).toEqual([
    'held',
    'clock',
  ]);
  expect(glyph({ step: 'review', wait: { kind: 'reviewer', since: 1 } })).toEqual([
    'held',
    'clock',
  ]);
  expect(glyph({ step: 'work', wait: null, stuck: { kind: 'review', n: 2, ask: true } })).toEqual([
    'stuck',
    'alert',
  ]);
  expect(glyph({ stuck: undefined, review: task.review })).toEqual(['rejected', 'refresh']);
  expect(words().textContent?.trim()).toBe('Step 1 of 3 · Sent back · round 1');
  expect(glyph({ state: 'paused' })).toEqual(['paused', 'pause']);
  expect(glyph({ state: 'failed' })).toEqual(['fail', 'x']);
  expect(glyph({ state: 'cancelled' })).toEqual(['cancelled', 'x']);
  expect(glyph({ state: 'queued', review: undefined })).toEqual(['queued', 'clock']);
  expect(glyph({ state: 'done' })).toEqual(['done', 'check']);

  const failedTurn = row('row-msg-system', {
    id: 'sys-failed',
    seq: 9000,
    pos: 9000,
    thread: task.id,
    body: { code: 'turn_interrupted', ai: reviewer, reason: 'crash', task: task.id },
  });
  const idleReviewer = row('row-member-ai', {
    id: reviewer,
    name: 'Claude Code',
    cli: 'claude',
    seq: 9001,
    state: 'waiting',
  });
  expect(glyph({ state: 'active', review: undefined }, [failedTurn, idleReviewer])).toEqual([
    'stalled',
    'alert',
  ]);
  expect(words().textContent?.trim()).toBe("Step 1 of 3 · Stuck · Claude Code's turn failed");

  const driven = row('row-member-ai', { seq: 9002, state: 'takeover', task: task.id });
  expect(glyph({}, [driven])).toEqual(['takeover', 'terminal']);
});
