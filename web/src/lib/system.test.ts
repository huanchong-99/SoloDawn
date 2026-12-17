import { beforeEach, describe, expect, it } from 'vitest';
import { Group, Home } from './groups.svelte';
import { goldens } from './mock';
import { prefs } from './prefs.svelte';
import * as p from './proto';
import { secretaryName, systemLink, systemText, taskTag } from './system';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const task: string = JSON.parse(goldens['row-task']).id;
const codex: string = JSON.parse(goldens['row-member-ai']).id;
const ts = new Date(2026, 10, 22, 9, 58).getTime();

// A detail in the shape of the failed turn of 2026-11-29: the answer of a provider, as JSON.
const rawModel =
  '{"type":"error","status":400,"error":{"message":"The \'gpt-6-luna\' model is not supported with this account.","code":"model_not_found"}}';
const rawOverloaded = '{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}';

let group: Group;

const row = (name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as p.Row;
const said = (body: object) =>
  systemText(group, row('row-msg-system', { ts, body }) as Extract<p.MsgRow, { kind: 'system' }>);

beforeEach(() => {
  prefs.lang = 'en';
  const home = new Home({ user: 'u', sign: () => new Promise(() => {}) });
  group = new Group(home, g);
  group.apply([
    row('row-task', { num: 12 }),
    row('row-member-ai', { name: "Codex $& $'" }),
    row('row-member-human', { id: 'mina', name: "Mina $& $'" }),
  ]);
});

describe('systemText', () => {
  it.each([
    [
      { code: 'task_failed', task, reason: 'failures' },
      'Task T-12 stopped after repeated failures.',
    ],
    [
      { code: 'task_failed', task: 'DrtCn6htSBw', reason: 'failures' },
      'Task DrtCn6h stopped after repeated failures.',
    ],
    // A reason that this client does not know yet.
    [{ code: 'task_failed', task, reason: 'new' }, 'Task T-12 stopped after repeated failures.'],
    [{ code: 'turn_interrupted', ai: codex, reason: 'new' }, "Codex $& $''s turn was stopped."],
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', task, detail: 'signal 9' },
      "Codex $& $''s turn crashed. · T-12 · signal 9",
    ],
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        task,
        detail: '\n  API error 400  \nstack trace line 2',
      },
      "Codex $& $''s turn crashed. · T-12 · API error 400",
    ],
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', detail: '  \n   \n  ' },
      "Codex $& $''s turn crashed.",
    ],
    // What a provider answered in JSON is no sentence: the line keeps the prose before it.
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', task, detail: rawOverloaded },
      "Codex $& $''s turn crashed. · T-12",
    ],
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        detail: `API Error: 529 ${rawOverloaded}\nretry later`,
      },
      "Codex $& $''s turn crashed. · API Error: 529",
    ],
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        detail: `The API said: \t${rawOverloaded}`,
      },
      "Codex $& $''s turn crashed. · The API said",
    ],
    // A model the account cannot use is named, with what to do about it.
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', task, detail: rawModel },
      "Codex $& $' cannot use the model gpt-6-luna, so this turn did not run. Choose another model on its member card, then @ it again. · T-12",
    ],
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        detail:
          'The model `o9-$&` does not exist or you do not have access to it. (model_not_found)',
      },
      "Codex $& $' cannot use the model o9-$&, so this turn did not run. Choose another model on its member card, then @ it again.",
    ],
    // An apostrophe before the quoted model is no quote of one: a model's id has no space.
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        detail:
          '{"error":{"message":"The model you\'ve requested, \'gpt-6-luna\', does not exist","code":"model_not_found"}}',
      },
      "Codex $& $' cannot use the model gpt-6-luna, so this turn did not run. Choose another model on its member card, then @ it again.",
    ],
    // A refusal that names no model in quotes stays a crash, and its prose stays.
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', detail: 'model_not_found' },
      "Codex $& $''s turn crashed. · model_not_found",
    ],
    [
      { code: 'turn_interrupted', ai: codex, reason: 'crash', detail: "the 'x' folder is gone" },
      "Codex $& $''s turn crashed. · the 'x' folder is gone",
    ],
    // An empty account is said in words, with the service's own text after them.
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        task,
        detail: 'Internal error: turn failed: Insufficient Balance',
      },
      "The account Codex $& $' works with has no credit left, so this turn did not finish. Top it up, then @ the AI again. · T-12 · Internal error: turn failed: Insufficient Balance",
    ],
    [
      {
        code: 'turn_interrupted',
        ai: codex,
        reason: 'crash',
        detail: 'Credit balance is too low',
      },
      "The account Codex $& $' works with has no credit left, so this turn did not finish. Top it up, then @ the AI again. · Credit balance is too low",
    ],
    [{ code: 'turn_interrupted', ai: codex, reason: 'timeout' }, "Codex $& $''s turn timed out."],
    [
      { code: 'turn_interrupted', ai: codex, reason: 'stop', task },
      "Codex $& $''s turn was stopped. · T-12",
    ],
    [
      { code: 'login_invalid', ai: codex, detail: 'expired token' },
      "Codex $& $' has no working sign-in or API key. · expired token",
    ],
    [
      { code: 'login_invalid', ai: codex, detail: '\n  oauth expired \nplease run /login' },
      "Codex $& $' has no working sign-in or API key. · oauth expired",
    ],
    [
      { code: 'login_invalid', ai: codex, detail: '{"type":"error","status":401}' },
      "Codex $& $' has no working sign-in or API key.",
    ],
    [
      {
        code: 'login_invalid',
        ai: codex,
        detail: 'Failed to authenticate. API Error: 401 {"error":{"message":"expired"}}',
      },
      "Codex $& $' has no working sign-in or API key. · Failed to authenticate. API Error: 401",
    ],
    [{ code: 'login_invalid', ai: 'gone' }, 'Former member has no working sign-in or API key.'],
    [
      { code: 'session_replaced', ai: codex, task },
      "Codex $& $' started a new session from the task notes. · T-12",
    ],
    [
      { code: 'session_replaced', ai: codex },
      "Codex $& $' started a new session from the task notes.",
    ],
    [
      { code: 'rounds_limit', task, n: 10 },
      'T-12 is paused: the AIs went 10 rounds without a person. Reply in its thread to carry on.',
    ],
    [
      { code: 'preempted', task, by: 'mina' },
      "Mina $& $' jumped the queue. T-12 is paused and carries on afterwards.",
    ],
    [
      { code: 'reassigned', task, by: 'mina', from: 'gone', to: codex },
      "Mina $& $' handed T-12 from Former member to Codex $& $'.",
    ],
    [
      { code: 'rate_limited', ai: codex, resets: new Date(2026, 10, 22, 15).getTime() },
      "Codex $& $' is out of quota until 15:00, then carries on.",
    ],
    [
      { code: 'rate_limited', ai: codex, resets: new Date(2026, 10, 23, 3).getTime() },
      "Codex $& $' is out of quota until Nov 23, 03:00, then carries on.",
    ],
    [
      { code: 'group_paused', by: 'mina' },
      "Mina $& $' paused the group. All its AIs stop for now.",
    ],
    [{ code: 'group_resumed', by: 'mina' }, "Mina $& $' resumed the group. Its AIs carry on."],
    [
      { code: 'member_joined', member: 'mina', by: codex },
      "Mina $& $' joined, invited by Codex $& $'.",
    ],
    [
      { code: 'member_removed', user: 'u', name: "$& $'", by: 'mina' },
      "Mina $& $' removed $& $' from the group.",
    ],
    [{ code: 'member_removed', user: 'u', name: "$& $'" }, "$& $' left the group."],
    [{ code: 'no_secretary' }, 'This group has no secretary AI.'],
    [{ code: 'task_done', task }, 'T-12 is done'],
    [{ code: 'cap_reached', ai: codex, cap: 'day' }, 'cap_reached'],
  ])('words %j', (body, text) => expect(said(body)).toBe(text));

  it('is in the language of the reader', () => {
    prefs.lang = 'zh-CN';
    expect(said({ code: 'task_failed', task, reason: 'failures' })).toBe(
      '任务 T-12 连续失败，已停下。',
    );
  });
});

describe('taskTag', () => {
  it('is the number of a task that is held, and else the start of its id', () => {
    expect(taskTag(group, task)).toBe('T-12');
    expect(taskTag(group, 'DrtCn6htSBw')).toBe('DrtCn6h');
  });
});

describe('secretaryName', () => {
  it('is the name of the secretary, or the word for one while the group has none', () => {
    expect(secretaryName(group)).toBe('Secretary AI');
    group.apply([row('row-group', { id: g, secretary: codex })]);
    expect(secretaryName(group)).toBe("Codex $& $'");
  });
});

describe('req_over system notice and link target', () => {
  const reqId = 'w_e99TfEZyQ5LEQo5H4EwQ';

  it('formats req_over and resolves its board section link when held or absent', () => {
    const notice = row('row-msg-system-req_over', { ts }) as Extract<p.MsgRow, { kind: 'system' }>;
    // Another requirement is held, not the one the notice names.
    group.apply([row('row-req', { id: 'general', num: 0 })]);
    expect(systemText(group, notice)).toBe('w_e99Tf has used 200 of 200 wake-ups');
    expect(systemLink(group, notice)).toEqual({
      href: `#/groups/${g}/board`,
      req: reqId,
      num: undefined,
    });

    group.apply([row('row-req', { id: reqId, num: 3 })]);
    expect(systemText(group, notice)).toBe('REQ-3 has used 200 of 200 wake-ups');
    expect(systemLink(group, notice)).toEqual({
      href: `#/groups/${g}/board/3`,
      req: reqId,
      num: 3,
    });

    // General has the number 0, and no page of its own on the board.
    const ofGeneral = { ...notice, body: { ...notice.body, req: 'general' } } as typeof notice;
    expect(systemLink(group, ofGeneral)).toEqual({
      href: `#/groups/${g}/board`,
      req: 'general',
      num: 0,
    });

    prefs.lang = 'zh-CN';
    expect(systemText(group, notice)).toBe('REQ-3 已用 200 / 200 次唤醒');
    prefs.lang = 'en';

    const otherNotice = row('row-msg-system', { ts, body: { code: 'no_secretary' } }) as Extract<
      p.MsgRow,
      { kind: 'system' }
    >;
    expect(systemLink(group, otherNotice)).toBeUndefined();
  });
});
