import { describe, expect, it } from 'vitest';
import { Group, Home } from './groups.svelte';
import { goldens } from './mock';
import { prefs } from './prefs.svelte';
import {
  firstToOpen,
  flightOf,
  replying,
  replyingText,
  tasksInFlight,
  workersOn,
  workingText,
} from './presence';
import { decode, Row, type AIMemberRow, type TaskRow } from './proto';

const row = <T extends Row = Row>(name: string, changes: object = {}) =>
  ({ ...decode(Row, goldens[name]), ...changes }) as T;

const codex = '1PC8WineBrUQ-apCjx7tug';
const claude = 'LXCZmuGAXkvO-bSrOkuCfw';
const at = 1_763_600_000_000;

const ai = (changes: Partial<AIMemberRow> = {}) =>
  row<AIMemberRow>('row-member-ai', { state: 'waiting', task: undefined, since: at, ...changes });

function makeGroup(...extra: Row[]) {
  const owner = row<Extract<Row, { r: 'member'; kind: 'human' }>>('row-member-human');
  const home = new Home({ user: owner.user, sign: () => new Promise(() => {}) });
  const group = new Group(home, owner.g);
  group.apply([row('row-group'), owner, ...extra]);
  return { group, owner };
}

const task = (changes: Partial<TaskRow> = {}) =>
  row<TaskRow>('row-task', {
    state: 'active',
    step: 'work',
    review: undefined,
    wait: null,
    ...changes,
  });

describe('what is going on in a group', () => {
  prefs.lang = 'en';

  it('lists the tasks that are not final by number, and keeps the one being looked at (T18)', () => {
    const { group } = makeGroup(
      task({ id: 't-queued', num: 15, state: 'queued' }),
      task({ id: 't-active', num: 12 }),
      row('row-msg-text', { id: 't-active' }),
      task({ id: 't-paused', num: 13, state: 'paused' }),
      task({ id: 't-failed', num: 14, state: 'failed' }),
      task({ id: 't-done', num: 10, state: 'done' }),
      task({ id: 't-cancelled', num: 11, state: 'cancelled' }),
    );
    expect(tasksInFlight(group).map((t) => t.num)).toEqual([12, 13, 14, 15]);
    expect(tasksInFlight(group, 't-done').map((t) => t.num)).toEqual([10, 12, 13, 14, 15]);
    expect(tasksInFlight(group, 'gone').map((t) => t.num)).toEqual([12, 13, 14, 15]);
    expect(tasksInFlight(makeGroup().group)).toEqual([]);
    // A row the home removed is only its marker: it is no task any more, kept or not.
    group.apply([{ r: 'task', id: 't-active', seq: 9_000_000, gone: true } as Row]);
    expect(tasksInFlight(group).map((t) => t.num)).toEqual([13, 14, 15]);
    expect(tasksInFlight(group, 't-active').map((t) => t.num)).toEqual([13, 14, 15]);
  });

  it('finds who is replying in the main line: AIs at work on no task, the secretary first (T10)', () => {
    const { group } = makeGroup(
      row('row-member-human', { id: 'human-working', state: 'working' }) as unknown as Row,
      ai({ id: codex, name: 'Codex', state: 'working', since: at - 5000 }),
      ai({ id: claude, name: 'Claude Code', cli: 'claude', state: 'working', task: 't-active' }),
      ai({ id: 'sec', name: 'Secretary', secretary: true, state: 'working', since: at }),
      ai({ id: 'idle', name: 'Idle', state: 'waiting' }),
      ai({ id: 'early', name: 'Early', state: 'working', since: at - 9000 }),
      ai({ id: 'paused', name: 'Paused', state: 'paused' }),
    );
    expect(replying(group).map((each) => each.name)).toEqual(['Secretary', 'Early', 'Codex']);
    expect(replying(makeGroup(ai()).group)).toEqual([]);
  });

  it('finds the AIs whose turn on a task runs: its assignee or its reviewer', () => {
    const active = task({ id: 't-active' });
    const { group } = makeGroup(
      active,
      ai({ id: codex, name: 'Codex', state: 'working', task: 't-active' }),
      ai({ id: claude, name: 'Claude Code', state: 'working', task: 't-other' }),
      ai({ id: 'wait', name: 'Waits', state: 'waiting', task: 't-active' }),
      ai({ id: 'main', name: 'Main', state: 'working' }),
    );
    expect(workersOn(group, active).map((each) => each.name)).toEqual(['Codex']);
    // The assignee comes before the reviewer, whatever their names.
    const both = task({ id: 't-other', assignee: codex, reviewer: claude });
    group.apply([
      ai({ id: codex, name: 'Codex', seq: 9_000_000, state: 'working', task: 't-other' }),
    ]);
    expect(workersOn(group, both).map((each) => each.name)).toEqual(['Codex', 'Claude Code']);
    expect(workersOn(group, { ...both, assignee: claude, reviewer: codex })[0].name).toBe(
      'Claude Code',
    );
    expect(workersOn(group, task({ id: 't-none' }))).toEqual([]);

    // Preserve order of multiple non-assignees and of assignees ahead of multiple non-assignees.
    const dupGroup = {
      members: [
        ai({ id: codex, name: 'A0', state: 'working', task: 't-dup' }),
        ai({ id: 'f1', name: 'A1', state: 'working', task: 't-dup' }),
        ai({ id: codex, name: 'A2', state: 'working', task: 't-dup' }),
        ai({ id: 'f3', name: 'A3', state: 'working', task: 't-dup' }),
        ai({ id: 'f4', name: 'A4', state: 'working', task: 't-dup' }),
        ai({ id: codex, name: 'A5', state: 'working', task: 't-dup' }),
      ],
    } as unknown as Group;
    expect(
      workersOn(dupGroup, task({ id: 't-dup', assignee: 'other' })).map((m) => m.name),
    ).toEqual(['A0', 'A1', 'A2', 'A3', 'A4', 'A5']);
    expect(workersOn(dupGroup, task({ id: 't-dup', assignee: codex })).map((m) => m.name)).toEqual([
      'A0',
      'A2',
      'A5',
      'A1',
      'A3',
      'A4',
    ]);
  });

  it('says who is replying, and for how long after a minute', () => {
    const one = ai({ name: 'Secretary' });
    const two = ai({ name: 'Codex', since: at - 120_000 });
    const three = ai({ name: 'Claude Code' });
    expect(replyingText([one], at + 59_999)).toBe('Secretary is replying');
    expect(replyingText([one], at + 60_000)).toBe('Secretary is replying · 1 min');
    // The longest at it sets the time.
    expect(replyingText([one, two], at)).toBe('Secretary and Codex are replying · 2 min');
    expect(replyingText([one, three], at)).toBe('Secretary and Claude Code are replying');
    expect(replyingText([one, two, three], at + 60_000)).toBe(
      'Secretary and 2 other AIs are replying · 3 min',
    );
    // A name is taken as it is, also when it holds a replacement pattern.
    expect(replyingText([ai({ name: '$&' }), ai({ name: '$1' })], at)).toBe(
      '$& and $1 are replying',
    );
    expect(replyingText([ai({ name: '$&' })], at)).toBe('$& is replying');

    prefs.lang = 'zh-CN';
    expect(replyingText([one], at)).toBe('Secretary 正在回复');
    expect(replyingText([one, two], at)).toBe('Secretary、Codex 正在回复 · 2 分钟');
    expect(replyingText([one, two, three], at)).toBe('Secretary 和另外 2 个 AI 正在回复 · 2 分钟');
    prefs.lang = 'en';
  });

  it('says who works on a task, and for how long after a minute', () => {
    expect(workingText(ai({ name: 'Codex' }), at + 59_999)).toBe('Codex is working');
    expect(workingText(ai({ name: 'Codex' }), at + 60_000)).toBe('Codex is working · 1 min');
    expect(workingText(ai({ name: 'Codex' }), at + 6 * 60_000)).toBe('Codex is working · 6 min');
    expect(workingText(ai({ name: '$&' }), at)).toBe('$& is working');
  });

  it('draws a task of the strip: its glyph, its steps and its state in words', () => {
    const working = ai({ id: codex, name: 'Codex', state: 'working', task: 't-1' });
    const { group, owner } = makeGroup(working, ai({ id: claude, name: 'Claude Code' }));
    const flight = (changes: Partial<TaskRow>) =>
      flightOf(group, task({ id: 't-2', title: 'Show path', ...changes }), at);

    // A turn on it runs: it breathes, and says who is at it.
    expect(flightOf(group, task({ id: 't-1', title: 'Show path' }), at + 120_000)).toMatchObject({
      pulse: 'working',
      steps: ['now', undefined, undefined],
      label: 'T-12 Show path: In progress, Codex is working · 2 min',
    });
    // Active between two turns: nothing breathes.
    expect(flight({})).toMatchObject({ pulse: 'waiting', label: 'T-12 Show path: In progress' });
    expect(flight({ step: 'review' })).toMatchObject({ steps: ['done', 'now', undefined] });
    expect(flight({ state: 'queued' })).toMatchObject({
      pulse: 'waiting',
      steps: [undefined, undefined, undefined],
      label: 'T-12 Show path: Queued',
    });
    expect(flight({ state: 'paused' })).toMatchObject({ pulse: 'paused' });
    expect(flight({ state: 'failed', failures: 3 })).toMatchObject({
      pulse: 'down',
      steps: ['fail', undefined, undefined],
      label: 'T-12 Show path: Stopped after 3 failures',
    });
    // Waiting for the reader comes before the turn that runs meanwhile.
    const mine = { kind: 'approval', who: [owner.user], since: at };
    expect(flightOf(group, task({ id: 't-1', wait: mine }), at)).toMatchObject({
      pulse: 'needyou',
      steps: ['wait', undefined, undefined],
    });
    expect(flight({ wait: { kind: 'approval', who: ['other'], since: at } })).toMatchObject({
      pulse: 'waiting',
    });
    // A title is taken as it is.
    expect(flight({ title: '$& $1' }).label).toBe('T-12 $& $1: In progress');

    group.apply([{ ...working, seq: working.seq + 1, state: 'takeover', task: 't-2' }]);
    expect(flight({ assignee: codex })).toMatchObject({ pulse: 'takeover' });
    const info = row('row-group');
    group.apply([{ ...info, seq: info.seq + 1, paused: { by: owner.id, at } } as Row]);
    expect(flightOf(group, task({ id: 't-1' }), at)).toMatchObject({ pulse: 'paused' });
  });

  it('opens first the task that needs the person, then one that stopped, then one at work', () => {
    const flight = (id: string, pulse: ReturnType<typeof flightOf>['pulse']) => ({
      task: task({ id }),
      pulse,
      steps: [],
      label: id,
    });
    const all = [
      flight('waiting', 'waiting'),
      flight('paused', 'paused'),
      flight('takeover', 'takeover'),
      flight('working', 'working'),
      flight('down', 'down'),
      flight('needyou', 'needyou'),
    ];
    const order: string[] = [];
    for (let rest = all; rest.length; rest = rest.filter((f) => f.task.id !== order.at(-1))) {
      order.push(firstToOpen(rest)!.id);
    }
    expect(order).toEqual(['needyou', 'down', 'working', 'takeover', 'paused', 'waiting']);
    // Among equals, the first.
    expect(firstToOpen([flight('a', 'waiting'), flight('b', 'waiting')])!.id).toBe('a');
    expect(firstToOpen([])).toBeUndefined();
  });
});
