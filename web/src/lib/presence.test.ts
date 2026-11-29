import { describe, expect, it } from 'vitest';
import { Group, Home } from './groups.svelte';
import { goldens } from './mock';
import { prefs } from './prefs.svelte';
import { replying, replyingText, workersOn, workingText } from './presence';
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
});
