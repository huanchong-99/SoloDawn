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

it('draws the three steps under the task row and follows the task as it moves', () => {
  const { group, task } = mountTask({ state: 'active', step: 'work' });
  expect(one('.task > .task-row + .task-steps')).toBeTruthy();
  expect(marks()).toEqual(['now', null, null]);
  expect(one('.task-steps').getAttribute('aria-label')).toBe(
    'Progress: step 1 of 3, Work (Sent back · round 1)',
  );

  group.apply([{ ...task, seq: task.seq + 1, step: 'review' }]);
  flushSync();
  expect(marks()).toEqual(['done', 'now', null]);

  group.apply([{ ...task, seq: task.seq + 2, step: 'work' }]);
  flushSync();
  expect(marks()).toEqual(['now', null, null]);

  group.apply([{ ...task, seq: task.seq + 3, state: 'paused' }]);
  flushSync();
  expect(marks()).toEqual([null, null, null]);

  group.apply([{ ...task, seq: task.seq + 4, state: 'done' }]);
  flushSync();
  expect(marks()).toEqual(['done', 'done', 'done']);
});

it('marks the step in dawn while the task waits for the person, and the accent when it moves on', () => {
  const { group, task } = mountTask({ state: 'active', step: 'work', wait: null });
  const me = group.home.me.user;
  group.apply([{ ...task, seq: task.seq + 1, wait: { kind: 'approval', who: [me], since: 1 } }]);
  flushSync();
  expect(marks()).toEqual(['wait', null, null]);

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
