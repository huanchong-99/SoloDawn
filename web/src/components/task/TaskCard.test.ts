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

it('draws the two steps under the task row and follows the task as it moves', () => {
  const { group, task } = mountTask({ state: 'active' });
  expect(one('.task > .task-row + .task-steps')).toBeTruthy();
  expect(marks()).toEqual(['now', null]);
  expect(one('.task-steps').getAttribute('aria-label')).toBe(
    'Progress: step 1 of 2, Work (In progress)',
  );
  expect(words().textContent?.trim()).toBe('Step 1 of 2 · Working');
  expect(words().getAttribute('data-at')).toBe('now');
  expect(words().querySelector('.live')).toBeTruthy();
  expect(one('.task-steps').hasAttribute('data-live')).toBe(true);

  prefs.lang = 'zh-CN';
  flushSync();
  expect(words().textContent?.trim()).toBe('第 1 / 2 步 · 执行中');
  prefs.lang = 'en';
  flushSync();

  group.apply([{ ...task, seq: task.seq + 1, state: 'paused' }]);
  flushSync();
  expect(marks()).toEqual([null, null]);
  expect(words().textContent?.trim()).toBe('Step 1 of 2 · Paused');
  expect(words().getAttribute('data-at')).toBe('paused');
  expect(words().querySelector('.live, svg')?.tagName.toLowerCase()).toBe('svg');

  group.apply([{ ...task, seq: task.seq + 2, state: 'done' }]);
  flushSync();
  expect(marks()).toEqual(['done', 'done']);
  expect(words().textContent?.trim()).toMatch(/^2 of 2 steps · Done/);
  expect(words().getAttribute('data-at')).toBe('done');
});

it('says a queued task has not started', () => {
  mountTask({ state: 'queued' });
  expect(marks()).toEqual([null, null]);
  expect(words().textContent?.trim()).toBe('0 of 2 steps · Queued');
  expect(words().getAttribute('data-at')).toBe('queued');
});

it('marks the step in dawn while the task waits for the person, and the accent when it moves on', () => {
  const { group, task } = mountTask({ state: 'active', wait: null });
  const me = group.home.me.user;
  group.apply([{ ...task, seq: task.seq + 1, wait: { kind: 'approval', who: [me], since: 1 } }]);
  flushSync();
  expect(marks()).toEqual(['wait', null]);
  expect(words().textContent?.trim()).toBe('Step 1 of 2 · Waiting for your approval');
  expect(words().getAttribute('data-at')).toBe('you');

  group.apply([{ ...task, seq: task.seq + 2, wait: null }]);
  flushSync();
  expect(marks()).toEqual(['now', null]);
});

it("links the row to the task's own card on the board", () => {
  const { group, task } = mountTask({ state: 'active' });
  expect(one<HTMLAnchorElement>('.task-row .board-link').getAttribute('href')).toBe(
    `#/groups/${encodeURIComponent(group.g)}/board?task=${encodeURIComponent(task.id)}`,
  );
});

// Which glyph each kind of step gets before the track's words: the live dot (and the sweep) only
// for a step that moves; a bell when it waits on the person; a cross when it ended.
it('gives each state of the step its glyph, and the live dot and the sweep only to a moving step', () => {
  const { group, task } = mountTask({ state: 'active', wait: null });
  const me = group.home.me.user;
  const worker = task.assignee;
  let seq = task.seq;
  const glyph = (changes: Partial<TaskRow>, rows: Row[] = []) => {
    group.apply([...rows, { ...task, seq: ++seq, ...changes }]);
    flushSync();
    const moving = words().querySelector('.live') !== null;
    expect(one('.task-steps').hasAttribute('data-live')).toBe(moving);
    expect(words().querySelector('svg') === null).toBe(moving);
    return [words().getAttribute('data-at'), words().getAttribute('data-glyph')];
  };

  expect(glyph({})).toEqual(['now', 'live']);
  expect(glyph({ wait: { kind: 'approval', who: [me], since: 1 } })).toEqual(['you', 'bell']);
  expect(glyph({ wait: { kind: 'confirm', who: ['someone'], since: 1 } })).toEqual([
    'held',
    'clock',
  ]);
  expect(glyph({ state: 'paused', wait: null })).toEqual(['paused', 'pause']);
  expect(glyph({ state: 'failed' })).toEqual(['fail', 'x']);
  expect(glyph({ state: 'cancelled' })).toEqual(['cancelled', 'x']);
  expect(glyph({ state: 'queued' })).toEqual(['queued', 'clock']);
  expect(glyph({ state: 'done' })).toEqual(['done', 'check']);

  const failedTurn = row('row-msg-system', {
    id: 'sys-failed',
    seq: 9000,
    pos: 9000,
    thread: task.id,
    body: { code: 'turn_interrupted', ai: worker, reason: 'crash', task: task.id },
  });
  const idleWorker = row('row-member-ai', {
    id: worker,
    name: 'Claude Code',
    cli: 'claude',
    seq: 9001,
    state: 'waiting',
  });
  expect(glyph({ state: 'active' }, [failedTurn, idleWorker])).toEqual(['stalled', 'alert']);
  expect(words().textContent?.trim()).toBe("Step 1 of 2 · Stuck · Claude Code's turn failed");

  const driven = row('row-member-ai', { id: worker, seq: 9002, state: 'takeover', task: task.id });
  expect(glyph({}, [driven])).toEqual(['takeover', 'terminal']);
});
