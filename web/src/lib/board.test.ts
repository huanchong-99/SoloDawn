import { beforeEach, describe, expect, it } from 'vitest';
import {
  archivable,
  atWork,
  cardsOf,
  costOf,
  find,
  groupsOf,
  label,
  may,
  meetingAction,
  needsYou,
  ok,
  planCards,
  put,
  reqArchive,
  reqSet,
  sections,
  taskCounts,
  taskLine,
  veto,
  waitsFor,
  type BoardKind,
} from './board';
import { Group, Home } from './groups.svelte';
import { goldens } from './mock';
import * as p from './proto';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const req3Id = 'w_e99TfEZyQ5LEQo5H4EwQ';
const req4Id = 'kPU732GUjZ710T7aQ6PQ_g';

const alexId = '4xq2Q8RPeg7IJLWdEZTWDQ';
const alexUser = 'akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs';
const bobId = 'bob-member-id-00000001';
const bobUser = 'bob-user-id-0000000001';
const carolId = 'carol-member-id-000001';
const carolUser = 'carol-user-id-00000001';

const atlasId = '1PC8WineBrUQ-apCjx7tug';
const birchId = 'LXCZmuGAXkvO-bSrOkuCfw';
const cedarId = 'cedar-ai-id-0000000001';
const secId = 'qBSFMsr2hHYKOMblEA_kdA';

const row = <T extends p.Row = p.Row>(name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

const sent: string[] = [];

function makeGroup(viewerUser = alexUser, extra: p.Row[] = []) {
  const home = new Home({
    user: viewerUser,
    sign: async (payload: string) => {
      sent.push(payload);
      return { p: payload, k: 'dev-key', s: 'sig' };
    },
  });
  const group = new Group(home, g);
  group.apply([
    row('row-group-repo', { id: g, secretary: secId }),
    row('row-member-human', { id: alexId, user: alexUser, name: 'Alex', role: 'owner' }),
    row('row-member-human', { id: bobId, user: bobUser, name: 'Bob', role: 'member' }),
    row('row-member-human', { id: carolId, user: carolUser, name: 'Carol', role: 'admin' }),
    row('row-member-ai', {
      id: atlasId,
      user: alexUser,
      name: 'Atlas',
      host: 'h1',
      workspace: '/repo/a',
    }),
    row('row-member-ai', {
      id: birchId,
      user: bobUser,
      name: 'Birch',
      host: 'h1',
      workspace: '/repo/b',
    }),
    row('row-member-ai', {
      id: cedarId,
      user: bobUser,
      name: 'Cedar',
      host: 'h1',
      workspace: '/repo/c',
    }),
    row('row-member-ai', {
      id: secId,
      user: alexUser,
      name: 'Secretary',
      secretary: true,
      host: 'h1',
      workspace: '/repo/s',
    }),
    row('row-req', { id: req3Id, num: 3, requester: alexId }),
    ...extra,
  ]);
  return { home, group };
}

const taskRow = (changes: Partial<p.TaskRow> = {}): p.TaskRow =>
  row<p.TaskRow>('row-task-req', {
    id: 'task-12',
    num: 12,
    title: 'Node: report path changes',
    assignee: atlasId,
    reviewer: birchId,
    pass: 90,
    req: req3Id,
    branch: undefined,
    commit: undefined,
    review: undefined,
    wait: null,
    state: 'active',
    step: 'work',
    depends: [],
    ...changes,
  });

const reviewObj = (changes: Partial<NonNullable<p.TaskRow['review']>> = {}) => ({
  round: 1,
  failed: 0,
  score: 94,
  ok: true,
  by: birchId,
  report: 'rep-1',
  at: 1763600600000,
  ...changes,
});

beforeEach(() => {
  sent.length = 0;
});

describe('taskLine mapping (board.md section 3.1, M1–M23)', () => {
  const defaultHeader = 'T-12 "Node: report path changes" · "Atlas", review "Birch"';

  interface MappingCase {
    id: string;
    patch: Partial<p.TaskRow>;
    extra?: () => p.Row[];
    group: string;
    status: string;
    words: string;
    tone: string;
    header?: string;
  }

  const mappingCases: MappingCase[] = [
    {
      id: 'M1',
      patch: { state: 'done', review: reviewObj({ score: 94, ok: true }) },
      group: 'done',
      status: 'open',
      words: 'passed 94 of 90',
      tone: 'ok',
    },
    {
      id: 'M2',
      patch: {
        state: 'done',
        review: reviewObj({ score: 94, ok: true }),
        branch: 't11-proto',
        commit: '9f2c1ab',
      },
      group: 'done',
      status: 'open',
      words: 'passed 94 of 90 · branch t11-proto, commit 9f2c1ab',
      tone: 'ok',
    },
    {
      id: 'M3',
      patch: { state: 'done', accept: true, review: reviewObj({ score: 94, ok: true }) },
      group: 'done',
      status: 'open',
      words: 'REQ-3 accepted',
      tone: 'ok',
    },
    {
      id: 'M4',
      patch: { state: 'cancelled', review: undefined },
      group: 'claims',
      status: 'closed',
      words: 'cancelled',
      tone: 'neutral',
    },
    {
      id: 'M5',
      patch: { state: 'cancelled', accept: true, review: reviewObj({ score: 62, ok: false }) },
      group: 'claims',
      status: 'closed',
      words: 'not passed, 62 of 90',
      tone: 'neutral',
    },
    {
      id: 'M6',
      patch: { state: 'cancelled', review: reviewObj({ score: 62, ok: false }) },
      group: 'claims',
      status: 'closed',
      words: 'cancelled',
      tone: 'neutral',
    },
    {
      id: 'M7',
      patch: {
        state: 'queued',
        wait: { kind: 'depends', since: 1 },
        depends: ['t-9', 't-11', 't-10'],
      },
      extra: () => [
        taskRow({ id: 't-9', num: 9, state: 'done', assignee: atlasId, review: reviewObj() }),
        taskRow({ id: 't-10', num: 10, state: 'queued', assignee: cedarId }),
        taskRow({ id: 't-11', num: 11, state: 'active', assignee: cedarId }),
      ],
      group: 'blocked',
      status: 'open',
      words: 'waits for T-10, T-11',
      tone: 'neutral',
    },
    {
      id: 'M8',
      patch: { state: 'queued', wait: { kind: 'depends', since: 1 }, accept: true },
      group: 'blocked',
      status: 'open',
      words: 'waits for the other tasks',
      tone: 'neutral',
    },
    {
      id: 'M9',
      patch: { state: 'queued', wait: { kind: 'busy', since: 1 } },
      extra: () => [taskRow({ id: 't-9', seq: 999, num: 9, state: 'active', assignee: atlasId })],
      group: 'blocked',
      status: 'open',
      words: 'waits for the folder: T-9 ("Atlas")',
      tone: 'neutral',
    },
    {
      id: 'M10',
      patch: { state: 'failed' },
      group: 'blocked',
      status: 'open',
      words: 'stopped; waits for a person',
      tone: 'danger',
    },
    {
      id: 'M11',
      patch: { state: 'paused', wait: { kind: 'manual', by: alexId, since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'paused by "Alex"',
      tone: 'neutral',
    },
    {
      id: 'M12',
      patch: { state: 'paused', wait: { kind: 'rounds', since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'paused after 10 rounds',
      tone: 'neutral',
    },
    {
      id: 'M13',
      patch: { state: 'paused', wait: { kind: 'preempted', since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'interrupted by its owner',
      tone: 'neutral',
    },
    {
      id: 'M14',
      patch: { state: 'active', wait: { kind: 'approval', who: [alexUser], since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'waits for "Alex" (approval)',
      tone: 'dawn',
    },
    {
      id: 'M15',
      patch: { state: 'active', wait: { kind: 'decision', who: [alexUser, bobUser], since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'waits for "Alex", "Bob" (decision)',
      tone: 'dawn',
    },
    {
      id: 'M16',
      patch: { state: 'active', wait: { kind: 'confirm', who: [bobUser], since: 1 } },
      group: 'blocked',
      status: 'open',
      words: 'waits for "Bob" (confirm)',
      tone: 'neutral',
    },
    {
      id: 'M17',
      patch: {
        state: 'active',
        step: 'review',
        reviewer: undefined,
        wait: { kind: 'reviewer', since: 1 },
      },
      group: 'blocked',
      status: 'open',
      words: 'waits for a reviewer',
      tone: 'neutral',
      header: 'T-12 "Node: report path changes" · "Atlas"',
    },
    {
      id: 'M18',
      patch: { state: 'active', step: 'review', wait: null },
      group: 'claims',
      status: 'open',
      words: 'submitted · in review by "Birch"',
      tone: 'neutral',
    },
    {
      id: 'M19',
      patch: {
        state: 'active',
        step: 'work',
        review: reviewObj({ score: 62, ok: false, failed: 2 }),
      },
      group: 'claims',
      status: 'open',
      words: 'sent back · 62 of 90 · round 2 of 5',
      tone: 'neutral',
    },
    {
      id: 'M20',
      patch: { state: 'active', step: 'work', review: undefined },
      group: 'claims',
      status: 'open',
      words: 'working',
      tone: 'neutral',
    },
    {
      id: 'M21',
      patch: {
        state: 'active',
        step: 'work',
        review: reviewObj({ score: 62, ok: false, failed: 1 }),
        wait: { kind: 'approval', who: [alexUser], since: 1 },
      },
      group: 'blocked',
      status: 'open',
      words: 'waits for "Alex" (approval)',
      tone: 'dawn',
    },
    {
      id: 'M22',
      patch: { state: 'active', step: 'work', req: undefined },
      group: 'claims',
      status: 'open',
      words: 'working',
      tone: 'neutral',
    },
    {
      id: 'M23',
      patch: { state: 'active', step: 'work', reviewer: undefined },
      group: 'claims',
      status: 'open',
      words: 'working',
      tone: 'neutral',
      header: 'T-12 "Node: report path changes" · "Atlas"',
    },
  ];

  it.each(mappingCases)(
    'matches $id word-for-word',
    ({ patch, extra, group: gKey, status, words, tone, header }) => {
      const { group } = makeGroup(alexUser, extra ? extra() : []);
      const expectedHeader = header ?? defaultHeader;
      expect(taskLine(group, taskRow(patch))).toEqual({
        group: gKey,
        status,
        words,
        tone,
        header: expectedHeader,
        line: `${expectedHeader} · ${words}`,
      });
    },
  );

  const outsideCases: Array<{
    label: string;
    patch: Partial<p.TaskRow>;
    extra?: () => p.Row[];
    group: string;
    tone: string;
  }> = [
    {
      label: 'queued+depends with all deps done',
      patch: {
        state: 'queued',
        wait: { kind: 'depends', since: 1 },
        depends: ['t-9'],
        accept: undefined,
      },
      extra: () => [taskRow({ id: 't-9', num: 9, state: 'done', review: reviewObj() })],
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'queued+depends with empty depends',
      patch: {
        state: 'queued',
        wait: { kind: 'depends', since: 1 },
        depends: [],
        accept: undefined,
      },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'done without review',
      patch: { state: 'done', accept: undefined, review: undefined },
      group: 'done',
      tone: 'ok',
    },
    {
      label: 'done+accept with missing req row',
      patch: { state: 'done', accept: true, req: 'missing-req' },
      group: 'done',
      tone: 'ok',
    },
    {
      label: 'done+accept with General req (num 0)',
      patch: { state: 'done', accept: true, req: g },
      extra: () => [row('row-req', { id: g, num: 0, title: 'General', requester: '' })],
      group: 'done',
      tone: 'ok',
    },
    {
      label: 'done+accept without req',
      patch: { state: 'done', accept: true, req: undefined },
      group: 'done',
      tone: 'ok',
    },
    {
      label: 'paused with null wait',
      patch: { state: 'paused', wait: null },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'paused with unknown wait kind',
      patch: { state: 'paused', wait: { kind: 'other', since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'paused manual without by',
      patch: { state: 'paused', wait: { kind: 'manual', since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'active card wait with empty who',
      patch: { state: 'active', wait: { kind: 'approval', who: [], since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'active card wait with missing who',
      patch: { state: 'active', wait: { kind: 'decision', since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'active with unknown wait kind',
      patch: { state: 'active', wait: { kind: 'custom', who: [alexUser], since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'queued with null wait',
      patch: { state: 'queued', wait: null },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'queued with unknown wait kind',
      patch: { state: 'queued', wait: { kind: 'other', since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'queued+busy with no running folder holder',
      patch: { state: 'queued', wait: { kind: 'busy', since: 1 } },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'queued+busy with missing assignee',
      patch: { state: 'queued', wait: { kind: 'busy', since: 1 }, assignee: 'gone' },
      group: 'blocked',
      tone: 'neutral',
    },
    {
      label: 'active+review without reviewer',
      patch: { state: 'active', step: 'review', reviewer: undefined, wait: null },
      group: 'claims',
      tone: 'neutral',
    },
    {
      label: 'active with unknown step',
      patch: { state: 'active', step: 'other', wait: null },
      group: 'claims',
      tone: 'neutral',
    },
    {
      label: 'unknown task state',
      patch: { state: 'stalled' },
      group: 'blocked',
      tone: 'neutral',
    },
  ];

  it.each(outsideCases)(
    'falls back to T-<n> <title> · <state> for $label',
    ({ patch, extra, group: gKey, tone }) => {
      const { group } = makeGroup(alexUser, extra ? extra() : []);
      const rowData = taskRow(patch);
      expect(taskLine(group, rowData)).toEqual({
        group: gKey,
        status: 'open',
        words: rowData.state,
        tone,
        header: 'T-12 Node: report path changes',
        line: `T-12 Node: report path changes · ${rowData.state}`,
      });
    },
  );

  it('handles single git ref, non-default limits, departed member raw ids and raw quotes', () => {
    const { group } = makeGroup(alexUser, [
      row('row-member-ai', { id: 'quoted-ai', user: alexUser, name: 'Atlas "1"', seq: 995 }),
    ]);
    const info = group.info!;
    group.apply([
      {
        ...info,
        seq: info.seq + 10,
        limits: { ...info.limits, rounds: 15, review_rounds: 3 },
      },
    ]);

    expect(
      taskLine(group, taskRow({ state: 'done', review: reviewObj({ score: 91 }), branch: 'b1' }))
        .words,
    ).toBe('passed 91 of 90 · branch b1');
    expect(
      taskLine(
        group,
        taskRow({ state: 'done', review: reviewObj({ score: 91 }), commit: 'abc1234' }),
      ).words,
    ).toBe('passed 91 of 90 · commit abc1234');
    expect(
      taskLine(group, taskRow({ state: 'paused', wait: { kind: 'rounds', since: 1 } })).words,
    ).toBe('paused after 15 rounds');
    expect(
      taskLine(
        group,
        taskRow({
          state: 'active',
          step: 'work',
          review: reviewObj({ score: 70, ok: false, failed: 2 }),
        }),
      ).words,
    ).toBe('sent back · 70 of 90 · round 2 of 3');

    // Departed members use raw memberId (never "Former member") and raw quotes are not escaped.
    expect(
      taskLine(
        group,
        taskRow({
          title: 'Fix "main" view',
          assignee: 'quoted-ai',
          reviewer: 'gone-rev',
          state: 'active',
          step: 'review',
        }),
      ).line,
    ).toBe(
      'T-12 "Fix "main" view" · "Atlas "1"", review "gone-rev" · submitted · in review by "gone-rev"',
    );
    expect(
      taskLine(
        group,
        taskRow({
          assignee: 'gone-assignee',
          reviewer: undefined,
          state: 'paused',
          wait: { kind: 'manual', by: 'gone-human', since: 1 },
        }),
      ).line,
    ).toBe('T-12 "Node: report path changes" · "gone-assignee" · paused by "gone-human"');
    expect(
      taskLine(
        group,
        taskRow({
          state: 'active',
          wait: { kind: 'confirm', who: ['gone-user'], since: 1 },
        }),
      ).words,
    ).toBe('waits for "gone-user" (confirm)');

    // A person who joined and later left still exists in `#former`, yet wait words must show raw user id.
    group.apply([
      row('row-member-human', {
        id: 'former-bob',
        user: 'user-bob',
        name: 'Former Bob',
        role: 'member',
        seq: 996,
      }),
    ]);
    group.apply([{ r: 'member', id: 'former-bob', seq: 997, gone: true }]);
    expect(group.personName('user-bob')).toBe('Former Bob');
    expect(
      taskLine(
        group,
        taskRow({
          state: 'active',
          wait: { kind: 'decision', who: ['user-bob'], since: 1 },
        }),
      ).words,
    ).toBe('waits for "user-bob" (decision)');
  });
});

describe('may permissions (board.md section 5.2 and 4.1)', () => {
  const boardEntry = (changes: Partial<p.BoardRow> = {}): p.BoardRow =>
    row<p.BoardRow>('row-board-decision', {
      id: 'entry-1',
      req: req3Id,
      kind: 'decision',
      status: 'open',
      by: atlasId,
      ok: null,
      veto: undefined,
      ...changes,
    });

  it('covers every row of board.md section 5.2 across entry kinds and states', () => {
    const { group } = makeGroup();
    const alex = group.member(alexId) as p.HumanMemberRow;
    const bob = group.member(bobId) as p.HumanMemberRow;
    const carol = group.member(carolId) as p.HumanMemberRow;
    const atlas = group.member(atlasId) as p.AIMemberRow;
    const birch = group.member(birchId) as p.AIMemberRow;
    const secretary = group.member(secId) as p.AIMemberRow;

    // Decision by Birch (owned by Bob), unapproved.
    const byBirch = boardEntry({ by: birchId, ok: null });
    expect(may(byBirch, bob, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: true,
    });
    expect(may(byBirch, carol, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: true,
    });
    expect(may(byBirch, alex, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: true,
    });

    // Decision by Atlas (owned by Alex), viewed by Bob ("any other person").
    const byAtlas = boardEntry({ by: atlasId, ok: null });
    expect(may(byAtlas, bob, group)).toEqual({
      edit: false,
      close: false,
      approve: true,
      veto: true,
    });

    // Question written by Bob ("the entry's author", non-admin).
    const bobsQuestion = boardEntry({ kind: 'question', by: bobId, ok: null });
    expect(may(bobsQuestion, bob, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: false,
    });
    // Admin on Bob's question: may edit/close/veto, cannot approve an unvetoed question.
    expect(may(bobsQuestion, carol, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: true,
    });

    // Non-author non-admin on an unvetoed claim: may veto only.
    const atlasClaim = boardEntry({ kind: 'claim', by: atlasId, what: 'x.go', ok: null });
    expect(may(atlasClaim, bob, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: true,
    });
    expect(may(atlasClaim, alex, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: true,
    });

    // Secretary and working AIs.
    expect(may(byBirch, secretary, group)).toEqual({
      edit: false,
      close: true,
      approve: false,
      veto: false,
    });
    expect(may(byAtlas, atlas, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: false,
    });
    expect(may(byAtlas, birch, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });

    // Approved entry: AI (even secretary or author) may neither edit nor close; already-approving person has approve false.
    const approvedByAlex = boardEntry({ by: atlasId, ok: { by: alexId, at: 100 } });
    expect(may(approvedByAlex, secretary, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });
    expect(may(approvedByAlex, atlas, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });
    expect(may(approvedByAlex, alex, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: true,
    });
    expect(may(approvedByAlex, bob, group)).toEqual({
      edit: false,
      close: false,
      approve: true,
      veto: true,
    });
    expect(may(approvedByAlex, carol, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: true,
    });

    // Vetoed agreement/decision vs vetoed claim/question/blocked.
    const vetoedAgreement = boardEntry({
      kind: 'agreement',
      by: atlasId,
      status: 'vetoed',
      ok: null,
      veto: { by: bobId, at: 200, text: 'no' },
    });
    expect(may(vetoedAgreement, bob, group)).toEqual({
      edit: false,
      close: false,
      approve: true,
      veto: false,
    });
    expect(may(vetoedAgreement, carol, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: false,
    });
    expect(may(vetoedAgreement, secretary, group)).toEqual({
      edit: false,
      close: true,
      approve: false,
      veto: false,
    });
    const secretaryVetoed = boardEntry({
      kind: 'agreement',
      by: secId,
      status: 'vetoed',
      ok: null,
      veto: { by: bobId, at: 200 },
    });
    expect(may(secretaryVetoed, secretary, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: false,
    });

    const otherHuman = row<p.HumanMemberRow>('row-member-human', {
      id: 'dan',
      user: 'dan-u',
      name: 'Dan',
      role: 'member',
    });
    group.apply([otherHuman]);
    // Non-vetoer non-admin may approve a vetoed agreement unless they wrote it.
    expect(may(vetoedAgreement, otherHuman, group)).toEqual({
      edit: false,
      close: false,
      approve: true,
      veto: false,
    });
    expect(may({ ...vetoedAgreement, by: otherHuman.id }, otherHuman, group)).toEqual({
      edit: true,
      close: true,
      approve: false,
      veto: false,
    });

    const vetoedClaim = boardEntry({
      kind: 'claim',
      by: atlasId,
      status: 'vetoed',
      what: 'x.go',
      veto: { by: bobId, at: 200 },
    });
    expect(may(vetoedClaim, bob, group)).toEqual({
      edit: false,
      close: false,
      approve: true,
      veto: false,
    });
    expect(may(vetoedClaim, carol, group)).toEqual({
      edit: true,
      close: true,
      approve: true,
      veto: false,
    });
    expect(may(vetoedClaim, otherHuman, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });

    // Closed entry, archived requirement, and non-member viewer.
    expect(may(boardEntry({ status: 'closed' }), alex, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });
    expect(may(byAtlas, undefined, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });

    group.apply([
      row('row-req', { id: req3Id, seq: 999, stage: 'archived', archived: 1763602000000 }),
    ]);
    expect(may(byAtlas, alex, group)).toEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });
  });
});

describe('sections, groupsOf, cardsOf, needsYou, waitsFor, atWork, label, find', () => {
  it('orders open and archived requirements and shows General while it holds anything', () => {
    const { group } = makeGroup(alexUser, [
      row('row-req', { id: req4Id, num: 4, pos: 955, stage: 'offered', title: 'Export CSV' }),
      row('row-req', {
        id: 'req-1',
        num: 1,
        pos: 700,
        stage: 'archived',
        title: 'Dark icons',
        archived: 100,
      }),
      row('row-req', {
        id: 'req-2',
        num: 2,
        pos: 800,
        stage: 'archived',
        title: 'Old sync',
        archived: 200,
      }),
    ]);

    let s = sections(group);
    expect(s.open.map((r) => r.num)).toEqual([4, 3]);
    expect(s.archived.map((r) => r.num)).toEqual([2, 1]);
    expect(s.general).toBeUndefined();

    // A finished task alone keeps General, so its card, report and thread stay reachable.
    const { group: doneOnly } = makeGroup(alexUser, [
      taskRow({ id: 'g-done', num: 20, req: undefined, state: 'done', review: reviewObj() }),
    ]);
    expect(sections(doneOnly).general).toMatchObject({ id: g, num: 0, title: 'General' });
    const { group: cancelledOnly } = makeGroup(alexUser, [
      taskRow({ id: 'g-cancel', num: 22, req: undefined, state: 'cancelled' }),
    ]);
    expect(sections(cancelledOnly).general).toMatchObject({ id: g, num: 0 });

    // A closed entry alone keeps General as well.
    const { group: closedOnly } = makeGroup(alexUser, [
      row('row-board-claim', { id: 'g-closed', req: g, pos: 960, status: 'closed' }),
    ]);
    expect(sections(closedOnly).general).toMatchObject({ id: g, num: 0 });

    // A finished task of a numbered requirement does not show General.
    group.apply([taskRow({ id: 'r-done', num: 23, req: req4Id, state: 'done' })]);
    expect(sections(group).general).toBeUndefined();

    // An open entry alone (or a waiting entry alone), with no open task, activates General.
    const { group: openEntryGroup } = makeGroup(alexUser, [
      row('row-board-question', { id: 'g-only-open', req: g, pos: 961, status: 'open' }),
    ]);
    expect(sections(openEntryGroup).general).toMatchObject({ id: g, num: 0, title: 'General' });
    const { group: waitingEntryGroup } = makeGroup(alexUser, [
      row('row-board-claim-waiting', { id: 'g-only-wait', req: g, pos: 962, status: 'waiting' }),
    ]);
    expect(sections(waitingEntryGroup).general).toMatchObject({ id: g, num: 0, title: 'General' });

    // Active task without req activates synthesized General.
    group.apply([taskRow({ id: 'g-open', num: 21, req: undefined, state: 'active' })]);
    s = sections(group);
    expect(s.general).toMatchObject({ id: g, num: 0, title: 'General', stage: 'open' });

    // Real General ReqRow is preferred when present.
    group.apply([
      row('row-req', { id: g, num: 0, pos: 970, stage: 'open', title: 'General', requester: '' }),
      row('row-board-question', { id: 'g-q', req: g, pos: 975, status: 'open' }),
    ]);
    expect(sections(group).general?.pos).toBe(970);
  });

  it('projects A12.71–A12.73 groups, cards, needsYou, waitsFor and atWork accurately', () => {
    const { group } = makeGroup(alexUser, [
      row('row-req', {
        id: req3Id,
        seq: 950,
        num: 3,
        cards: ['meet-3', 'brief-3'],
        cost: [
          { ai: atlasId, meet: 0, work: 20 },
          { ai: birchId, meet: 0, work: 17 },
        ],
      }),
      row('row-req', {
        id: req4Id,
        num: 4,
        pos: 955,
        stage: 'offered',
        cards: ['meet-4'],
        requester: alexId,
      }),
      row('row-msg-meeting-ended', {
        id: 'meet-3',
        pos: 780,
        body: { req: req3Id, title: 'Conn', topic: 'T', attendees: [atlasId], requester: alexId },
      }),
      row('row-msg-brief-confirmed', {
        id: 'brief-3',
        pos: 790,
        body: { ...(p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object), req: req3Id },
      }),
      row('row-msg-meeting-pending', {
        id: 'meet-4',
        pos: 956,
        body: {
          req: req4Id,
          title: 'Export CSV',
          topic: 'T',
          attendees: [atlasId],
          requester: alexId,
        },
      }),
      taskRow({
        id: 't11',
        num: 11,
        state: 'done',
        branch: 't11-proto',
        commit: '9f2c1ab',
        review: reviewObj({ score: 94 }),
      }),
      taskRow({
        id: 't12',
        num: 12,
        state: 'active',
        step: 'work',
        assignee: atlasId,
        reviewer: birchId,
        review: reviewObj({ score: 62, ok: false, failed: 2 }),
      }),
      taskRow({
        id: 't13',
        num: 13,
        state: 'queued',
        assignee: birchId,
        wait: { kind: 'depends', since: 1 },
        depends: ['t12'],
      }),
      taskRow({
        id: 't14',
        num: 14,
        state: 'active',
        assignee: cedarId,
        wait: { kind: 'approval', who: [bobUser], since: 1 },
      }),
      taskRow({ id: 't15', num: 15, state: 'cancelled', assignee: cedarId }),
      row('row-msg-decision-pending', {
        id: 'dec-t12',
        pos: 850,
        thread: 't12',
        body: {
          ...(p.decode(p.MsgRow, goldens['row-msg-decision-pending']).body as object),
          task: 't12',
          to: [alexUser],
        },
      }),
      row('row-msg-approval-pending', {
        id: 'app-t14',
        pos: 851,
        thread: 't14',
        body: {
          ...(p.decode(p.MsgRow, goldens['row-msg-approval-pending']).body as object),
          task: 't14',
          approvers: [bobUser],
        },
      }),
      row('row-msg-confirm-pending', {
        id: 'cfm-t12',
        pos: 852,
        re: 'brief-3',
        body: { what: 'direct', ai: cedarId, to: [bobUser] },
      }),
      row('row-board-claim', {
        id: 'e812',
        pos: 812,
        req: req3Id,
        status: 'open',
        what: 'internal/conn/switch.go',
      }),
      row('row-board-claim-waiting', {
        id: 'e813',
        pos: 813,
        req: req3Id,
        status: 'waiting',
        what: 'internal/conn/switch.go',
        wait: 'e812',
      }),
      row('row-board-blocked', {
        id: 'e820',
        pos: 820,
        req: req3Id,
        status: 'open',
        refs: ['e812'],
      }),
      row('row-board-question', {
        id: 'e822',
        pos: 822,
        req: req3Id,
        status: 'open',
        to: [atlasId],
      }),
      row('row-board-agreement', {
        id: 'e825',
        pos: 825,
        req: req3Id,
        status: 'open',
        ok: { by: alexId, at: 100 },
      }),
      row('row-board-decision', { id: 'e830', pos: 830, req: req3Id, status: 'open', ok: null }),
      row('row-board-vetoed', { id: 'e832', pos: 832, req: req3Id, status: 'vetoed', ok: null }),
    ]);

    const groups = groupsOf(group, req3Id);
    expect(groups.map((item) => [item.key, item.count, item.closedCount])).toEqual([
      ['blocked', 3, 0],
      ['questions', 1, 0],
      ['decisions', 4, 1],
      ['claims', 3, 1],
      ['agreements', 1, 0],
      ['done', 1, 0],
    ]);
    const blocked = groups.find((item) => item.key === 'blocked')!;
    expect(blocked.tasks.map((item) => item.task.num)).toEqual([13, 14]);
    expect(blocked.entries.map((entry) => entry.id)).toEqual(['e820']);

    const decisions = groups.find((item) => item.key === 'decisions')!;
    expect(decisions.unapproved).toBe(1);
    expect(decisions.cards.map((card) => card.id)).toEqual(['dec-t12', 'app-t14', 'cfm-t12']);
    expect(decisions.closedEntries.map((entry) => entry.id)).toEqual(['e832']);

    const claims = groups.find((item) => item.key === 'claims')!;
    expect(claims.tasks.map((item) => item.task.num)).toEqual([12]);
    expect(claims.entries.map((entry) => entry.id)).toEqual(['e812', 'e813']);
    expect(claims.closedTasks.map((item) => item.task.num)).toEqual([15]);

    expect(cardsOf(group, req3Id).map((card) => card.id)).toEqual([
      'dec-t12',
      'app-t14',
      'cfm-t12',
    ]);
    expect(cardsOf(group, req4Id).map((card) => card.id)).toEqual(['meet-4']);

    expect(needsYou(group, req3Id).map((card) => card.id)).toEqual(['dec-t12']);
    expect(needsYou(group, req4Id).map((card) => card.id)).toEqual(['meet-4']);
    const bob = group.member(bobId) as p.HumanMemberRow;
    expect(needsYou(group, req3Id, bob).map((card) => card.id)).toEqual(['app-t14', 'cfm-t12']);
    expect(needsYou(group, req4Id, bob)).toEqual([]);

    expect(waitsFor(group, req3Id)).toEqual(['Bob']);
    expect(atWork(group, req3Id).map((ai) => ai.name)).toEqual(['Atlas']);
    expect(taskCounts(group, req3Id)).toEqual({ done: 1, total: 5 });
    expect(costOf(group.reqs.find((r) => r.id === req3Id)!)).toMatchObject({
      total: 37,
      over: false,
    });

    const plan = planCards(group, req3Id);
    expect(plan.confirmedBrief?.id).toBe('brief-3');
    expect(plan.earlier.map((card) => card.id)).toEqual(['meet-3']);

    // label and find across E-pos, T-num, REQ-num, and raw ids.
    const e812 = find(group, 'E-812') as p.BoardRow;
    const t12 = find(group, 't12') as p.TaskRow;
    const req3 = find(group, 'REQ-3') as p.ReqRow;
    expect(label(e812)).toBe('E-812');
    expect(label(t12)).toBe('T-12');
    expect(label(req3)).toBe('REQ-3');
    expect(label(generalRowSample(group))).toBe('General');
    expect(find(group, 'e812')).toBe(e812);
    expect(find(group, 'T-12')).toBe(t12);
    expect(find(group, req3Id)).toBe(req3);
    expect(find(group, 'E-9999')).toBeUndefined();

    // Extra entries support archived sections in groupsOf and find.
    const archivedEntry = row<p.BoardRow>('row-board-agreement', {
      id: 'arch-1',
      pos: 410,
      req: 'req-arch',
    });
    group.apply([row('row-req', { id: 'req-arch', num: 1, stage: 'archived', archived: 100 })]);
    expect(groupsOf(group, 'req-arch', { entries: [archivedEntry] })[0].entries).toEqual([
      archivedEntry,
    ]);
    expect(find(group, 'E-410', [archivedEntry])).toBe(archivedEntry);
    expect(find(group, 'arch-1', [archivedEntry])).toBe(archivedEntry);
  });

  it('includes pending briefs matching body.req even before joining req.cards and confirms linked calls', () => {
    const { group } = makeGroup(bobUser, [
      row('row-req', { id: req3Id, num: 3, cards: [], requester: bobId }),
      row('row-msg-brief-req', {
        id: 'pending-brief',
        pos: 910,
        body: {
          ...(p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object),
          requester: bobId,
          req: req3Id,
        },
      }),
      taskRow({ id: 't1', num: 1, brief: undefined, req: req3Id }),
      row('row-msg-call-waiting', { id: 'call-1', thread: 't1', pos: 911 }),
      row('row-msg-confirm-pending', {
        id: 'cfm-call',
        pos: 912,
        re: 'call-1',
        body: { what: 'ask', ai: atlasId, to: [alexUser] },
      }),
    ]);

    expect(cardsOf(group, req3Id).map((c) => c.id)).toEqual(['pending-brief', 'cfm-call']);
    expect(needsYou(group, req3Id).map((c) => c.id)).toEqual(['pending-brief']);
    expect(needsYou(group, req3Id, null)).toEqual([]);
    const { group: strangerGroup } = makeGroup('stranger-user', [
      row('row-req', { id: req3Id, num: 3, cards: [], requester: bobId }),
      row('row-msg-brief-req', {
        id: 'pending-brief-2',
        pos: 910,
        body: {
          ...(p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object),
          requester: bobId,
          req: req3Id,
        },
      }),
    ]);
    expect(needsYou(strangerGroup, req3Id)).toEqual([]);
    expect(waitsFor(group, req3Id)).toEqual(['Alex']);
    expect(planCards(group, req3Id).waiting.map((c) => c.id)).toEqual(['pending-brief']);

    // Departed requester falls back cleanly in waitsFor, and started meeting shows in activeMeeting.
    const { group: startedGroup } = makeGroup(alexUser, [
      row('row-req', {
        id: req4Id,
        num: 4,
        stage: 'meeting',
        cards: ['meet-started'],
        meeting: { card: 'meet-started', topic: 'T', attendees: [atlasId], round: 1, rounds: 3 },
      }),
      row('row-msg-meeting-started', {
        id: 'meet-started',
        pos: 915,
        body: {
          req: req4Id,
          title: 'Design',
          topic: 'T',
          attendees: [atlasId],
          requester: 'gone-r',
        },
      }),
      row('row-msg-brief-req', {
        id: 'pending-gone-req',
        pos: 916,
        body: {
          ...(p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object),
          requester: 'gone-r',
          req: req4Id,
        },
      }),
    ]);
    expect(planCards(startedGroup, req4Id).activeMeeting?.id).toBe('meet-started');
    expect(waitsFor(startedGroup, req4Id)).toEqual(['Former member']);

    // A group with only closed entries stays visible for "Closed (n)"; empty groups are dropped.
    const { group: closedOnly } = makeGroup(alexUser, [
      row('row-board-blocked', { id: 'b-closed', pos: 801, req: req3Id, status: 'closed' }),
    ]);
    expect(
      groupsOf(closedOnly, req3Id).map((item) => [item.key, item.count, item.closedCount]),
    ).toEqual([['blocked', 0, 1]]);
    expect(find(closedOnly, 'gone-id')).toBeUndefined();
    expect(find(closedOnly, 'REQ-99')).toBeUndefined();
    expect(find(closedOnly, 'T-99')).toBeUndefined();
  });
});

function generalRowSample(group: Group): p.ReqRow {
  group.apply([taskRow({ id: 'g-t', num: 50, req: undefined, state: 'active' })]);
  return sections(group).general!;
}

describe('archivable (board.md section 7.6)', () => {
  const req4 = (cards: string[] = []) =>
    row('row-req', { id: req4Id, num: 4, pos: 4000, requester: alexId, cards });
  const meeting = (status: 'pending' | 'skipped') =>
    row(`row-msg-meeting-${status}`, {
      id: 'meet-4',
      pos: 920,
      body: {
        ...(p.decode(p.MsgRow, goldens[`row-msg-meeting-${status}`]).body as object),
        req: req4Id,
      },
    });

  it('offers the archive once every task is final and no meeting card waits', () => {
    const task = (num: number, state: string) =>
      taskRow({ id: `t${num}`, num, req: req4Id, state: state as p.TaskRow['state'] });
    const of = (...rows: p.Row[]) => archivable(makeGroup(alexUser, rows).group, req4Id);
    expect(of(req4(), task(1, 'done'), task(2, 'active'))).toBe(false);
    expect(of(req4(), task(1, 'done'), task(2, 'queued'))).toBe(false);
    expect(of(req4(['meet-4']), meeting('pending'), task(1, 'done'))).toBe(false);
    expect(of(req4(['meet-4']), meeting('skipped'), task(1, 'done'), task(2, 'cancelled'))).toBe(
      true,
    );
    expect(of(req4())).toBe(true);
    const brief = row('row-msg-brief-req', {
      id: 'brief-4',
      pos: 921,
      body: { ...(p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object), req: req4Id },
    });
    expect(of(req4(['brief-4']), brief, task(1, 'done'))).toBe(true);
  });
});

describe('board and req command payload constructors', () => {
  const wrap = (payload: object) =>
    JSON.stringify({ ...payload, n: 'otjIPyx1sPuVAPYRNdRq9w', ts: 1763600100000 });

  it('builds valid wire payloads for put, ok, veto, reqSet, reqArchive and meetingAction', () => {
    const putPayload = put(g, {
      id: '4YuzcPL24dPeYI3-P46eQA',
      req: req3Id,
      kind: 'claim' as BoardKind,
      text: 'Emit a path event on every switch.',
      named: [atlasId, birchId],
      task: 'DrtCn6htSBwmMPrFPbHJHA',
      what: 'internal/conn/switch.go',
      card: 'D9kkNiEX0DZi8OhuWAqwHA',
    });
    expect(putPayload).not.toHaveProperty('to');
    expect(p.decode(p.BoardPut, wrap(putPayload))).toMatchObject({
      t: 'board',
      op: 'put',
      status: 'open',
      refs: [],
      named: [atlasId, birchId],
      what: 'internal/conn/switch.go',
      card: 'D9kkNiEX0DZi8OhuWAqwHA',
    });

    const defaultPut = put(g, {
      req: req3Id,
      kind: 'question',
      text: 'Which fields?',
    });
    expect(defaultPut).not.toHaveProperty('to');
    expect(defaultPut.id).toMatch(/^[A-Za-z0-9_-]{21}[AQgw]$/);
    expect(p.decode(p.BoardPut, wrap(defaultPut))).toMatchObject({
      named: [],
      status: 'open',
      refs: [],
    });

    expect(p.decode(p.BoardCommand, wrap(ok(g, 'Qqma4ORmx2x8hsnZpGmJiA')))).toMatchObject({
      op: 'ok',
      id: 'Qqma4ORmx2x8hsnZpGmJiA',
    });

    const vetoWithReason = veto(g, 'SVsOZubHNd4_SZxIlhYB4w', '  Too hidden  ');
    expect(p.decode(p.BoardVeto, wrap(vetoWithReason))).toMatchObject({
      op: 'veto',
      text: 'Too hidden',
    });
    expect(veto(g, 'SVsOZubHNd4_SZxIlhYB4w', '   ')).not.toHaveProperty('text');

    expect(p.decode(p.ReqSet, wrap(reqSet(g, req3Id, { cap: 300 })))).toMatchObject({
      op: 'set',
      cap: 300,
    });
    const setTitle = p.decode(p.ReqSet, wrap(reqSet(g, req3Id, { title: 'Export CSV' })));
    expect(setTitle).toMatchObject({ op: 'set', title: 'Export CSV' });
    expect(setTitle).not.toHaveProperty('cap');

    expect(
      p.decode(p.ReqArchive, wrap(reqArchive(g, req3Id, ['0dCNuUaePpCdy5onb6L8QQ']))),
    ).toMatchObject({
      op: 'archive',
      keep: ['0dCNuUaePpCdy5onb6L8QQ'],
    });
    expect(p.decode(p.ReqArchive, wrap(reqArchive(g, req3Id)))).toMatchObject({
      op: 'archive',
      keep: [],
    });

    expect(
      p.decode(
        p.Act,
        wrap(meetingAction(g, 'D9kkNiEX0DZi8OhuWAqwHA', 'start', [atlasId, birchId])),
      ),
    ).toMatchObject({
      action: 'start',
      arg: `${atlasId},${birchId}`,
    });
    expect(
      p.decode(p.Act, wrap(meetingAction(g, 'D9kkNiEX0DZi8OhuWAqwHA', 'start'))),
    ).not.toHaveProperty('arg');
    expect(
      p.decode(p.Act, wrap(meetingAction(g, 'D9kkNiEX0DZi8OhuWAqwHA', 'skip'))),
    ).not.toHaveProperty('arg');
  });
});
