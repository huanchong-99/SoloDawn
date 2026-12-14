import { describe, expect, it } from 'vitest';
import {
  atWork,
  cardsOf,
  find,
  groupsOf,
  may,
  meetingAction,
  needsYou,
  planCards,
  put,
  reqSet,
  sections,
  taskLine,
  veto,
  waitsFor,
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
const secId = 'qBSFMsr2hHYKOMblEA_kdA';

const row = <T extends p.Row = p.Row>(name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

const taskRow = (changes: Partial<p.TaskRow> = {}): p.TaskRow =>
  row<p.TaskRow>('row-task-req', {
    id: 'task-12',
    num: 12,
    title: 'Node: report path changes',
    assignee: atlasId,
    req: req3Id,
    branch: undefined,
    commit: undefined,
    wait: null,
    state: 'active',
    depends: [],
    ...changes,
  });

function makeGroup(viewerUser = alexUser, extra: p.Row[] = [], opts: { withInfo?: boolean } = {}) {
  const home = new Home({
    user: viewerUser,
    sign: async (payload: string) => ({ p: payload, k: 'dev-key', s: 'sig' }),
  });
  const group = new Group(home, g);
  const base: p.Row[] = [
    ...(opts.withInfo === false
      ? []
      : [row('row-group-repo', { id: g, secretary: secId, created: 1700000000000 })]),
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
      id: secId,
      user: alexUser,
      name: 'Secretary',
      secretary: true,
      host: 'h1',
      workspace: '/repo/s',
    }),
    row('row-req', { id: req3Id, num: 3, requester: alexId, cards: [] }),
    ...extra,
  ];
  group.apply(base);
  return { home, group };
}

describe('sections and synthetic General row', () => {
  it('builds the exact synthetic General row from group.info and falls back to created 0 without info', () => {
    const generalTask = taskRow({ id: 't-gen', num: 1, req: undefined });
    const { group } = makeGroup(alexUser, [generalTask]);
    expect(sections(group).general).toStrictEqual({
      r: 'req',
      id: g,
      seq: 0,
      pos: 0,
      g,
      num: 0,
      title: 'General',
      stage: 'open',
      requester: '',
      cards: [],
      meeting: null,
      cost: [],
      cap: 0,
      over: false,
      created: 1700000000000,
      archived: null,
    });

    const { group: noInfo } = makeGroup(alexUser, [generalTask], { withInfo: false });
    expect(sections(noInfo).general?.created).toBe(0);
  });

  it('excludes General req rows from both open and archived numbered sections', () => {
    const { group: openGen } = makeGroup(alexUser, [
      row('row-req', { id: g, num: 0, pos: 500, stage: 'open', title: 'General', requester: '' }),
    ]);
    expect(sections(openGen).open.map((r) => r.id)).toStrictEqual([req3Id]);

    const { group: archGen } = makeGroup(alexUser, [
      row('row-req', {
        id: g,
        num: 0,
        pos: 500,
        stage: 'archived',
        archived: 1700000001000,
        title: 'General',
        requester: '',
      }),
    ]);
    expect(sections(archGen).archived).toStrictEqual([]);
  });

  it('ignores gone task rows in section and task projections', () => {
    const { group } = makeGroup(alexUser, [{ r: 'task', id: 't-gone', seq: 900, g, gone: true }]);
    expect(sections(group).general).toBeUndefined();
    expect(groupsOf(group, req3Id)).toStrictEqual([]);
  });
});

describe('taskLine edge cases', () => {
  it('renders an empty assignee name when assignee is empty string', () => {
    const { group } = makeGroup();
    const task = taskRow({ assignee: '' });
    expect(taskLine(group, task).header).toBe('T-12 "Node: report path changes" · ""');
  });

  it('falls back for busy queued tasks when folder is unknown, holder has no session, or active task is in another folder', () => {
    const unknownHolder = taskRow({
      id: 't-unk-act',
      num: 1,
      assignee: 'missing-ai',
      state: 'active',
    });
    const unknownBusy = taskRow({
      id: 't-unk-busy',
      num: 2,
      assignee: 'missing-ai',
      state: 'queued',
      wait: { kind: 'busy', since: 1 },
    });
    const { group: g1 } = makeGroup(alexUser, [unknownHolder, unknownBusy]);
    expect(taskLine(g1, unknownBusy).words).toBe('queued');

    const doneSameFolder = taskRow({
      id: 't-done',
      num: 3,
      assignee: atlasId,
      state: 'done',
    });
    const activeOtherFolder = taskRow({
      id: 't-other-folder',
      num: 4,
      assignee: birchId,
      state: 'active',
    });
    const queuedBusy = taskRow({
      id: 't-busy',
      num: 5,
      assignee: atlasId,
      state: 'queued',
      wait: { kind: 'busy', since: 1 },
    });
    const { group: g2 } = makeGroup(alexUser, [doneSameFolder, activeOtherFolder, queuedBusy]);
    expect(taskLine(g2, queuedBusy).words).toBe('queued');
  });

  it('does not treat a queued task with an unknown wait kind as busy even when another task holds its folder', () => {
    const holder = taskRow({ id: 't-hold', num: 1, assignee: atlasId, state: 'active' });
    const queuedOther = taskRow({
      id: 't-other-wait',
      num: 2,
      assignee: atlasId,
      state: 'queued',
      wait: null,
    });
    const { group } = makeGroup(alexUser, [holder, queuedOther]);
    expect(taskLine(group, queuedOther).words).toBe('queued');
  });
});

describe('cardsOf and planCards projections', () => {
  it('orders cards by ascending pos regardless of row insertion order', () => {
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object;
    const { group } = makeGroup(alexUser, [
      row('row-msg-brief-req', {
        id: 'b-30',
        pos: 30,
        body: { ...briefBody, req: req3Id },
      }),
      row('row-msg-brief-req', {
        id: 'b-10',
        pos: 10,
        body: { ...briefBody, req: req3Id },
      }),
      row('row-msg-brief-req', {
        id: 'b-20',
        pos: 20,
        body: { ...briefBody, req: req3Id },
      }),
    ]);
    expect(cardsOf(group, req3Id).map((c) => c.id)).toStrictEqual(['b-10', 'b-20', 'b-30']);
  });

  it('links briefs referenced via task.brief or req.cards and ignores non-plan messages with body.req', () => {
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-pending']).body as object;
    const reqOverBody = p.decode(p.MsgRow, goldens['row-msg-system-req_over']).body as object;
    const { group } = makeGroup(alexUser, [
      row('row-req', {
        id: req3Id,
        num: 3,
        seq: 999,
        requester: alexId,
        cards: ['b-from-req-cards'],
      }),
      taskRow({ id: 't-with-brief', num: 1, brief: 'b-from-task' }),
      row('row-msg-brief-pending', {
        id: 'b-from-task',
        pos: 10,
        body: { ...briefBody, req: undefined },
      }),
      row('row-msg-brief-pending', {
        id: 'b-from-req-cards',
        pos: 11,
        body: { ...briefBody, req: undefined },
      }),
      row('row-msg-system-req_over', {
        id: 'sys-req-over',
        pos: 12,
        body: { ...reqOverBody, req: req3Id },
      }),
      row('row-msg-confirm-pending', {
        id: 'conf-on-sys',
        pos: 13,
        thread: null,
        re: 'sys-req-over',
      }),
    ]);
    expect(cardsOf(group, req3Id).map((c) => c.id)).toStrictEqual([
      'b-from-task',
      'b-from-req-cards',
    ]);
  });

  it('matches decision by body.task with null thread and filters confirm cards strictly', () => {
    const decBody = p.decode(p.MsgRow, goldens['row-msg-decision-pending']).body as object;
    const { group } = makeGroup(alexUser, [
      taskRow({ id: 't-req3', num: 1, req: req3Id }),
      taskRow({ id: 't-req4', num: 2, req: req4Id }),
      row('row-msg-decision-pending', {
        id: 'dec-main',
        pos: 10,
        thread: null,
        body: { ...decBody, task: 't-req3' },
      }),
      row('row-msg-confirm-pending', {
        id: 'conf-other-thread',
        pos: 11,
        thread: 't-req4',
        re: null,
      }),
      row('row-msg-confirm-pending', {
        id: 'conf-missing-re',
        pos: 12,
        thread: null,
        re: 'no-such-msg',
      }),
      { r: 'msg', id: 'gone-call', seq: 900, g, gone: true },
      row('row-msg-confirm-pending', {
        id: 'conf-gone-re',
        pos: 13,
        thread: null,
        re: 'gone-call',
      }),
      row('row-msg-text', {
        id: 'text-in-task',
        pos: 14,
        thread: 't-req3',
      }),
      row('row-msg-confirm-pending', {
        id: 'conf-text-re',
        pos: 15,
        thread: null,
        re: 'text-in-task',
      }),
      row('row-msg-call-waiting', {
        id: 'call-other-task',
        pos: 16,
        thread: 't-req4',
      }),
      row('row-msg-confirm-pending', {
        id: 'conf-other-call',
        pos: 17,
        thread: null,
        re: 'call-other-task',
      }),
    ]);
    expect(cardsOf(group, req3Id).map((c) => c.id)).toStrictEqual(['dec-main']);
  });

  it('splits planCards accurately for waiting, started meetings, unconfirmed briefs, and non-plan ids', () => {
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object;
    const meetBody = p.decode(p.MsgRow, goldens['row-msg-meeting-started']).body as object;
    const { group } = makeGroup(alexUser, [
      row('row-req', {
        id: req3Id,
        num: 3,
        seq: 999,
        requester: alexId,
        cards: ['non-plan-text'],
        meeting: { card: 'm-live', attendees: [atlasId], rounds: 0, limit: 3 },
      }),
      row('row-msg-text', { id: 'non-plan-text', pos: 5 }),
      row('row-msg-meeting-started', {
        id: 'm-stale',
        pos: 10,
        body: { ...meetBody, req: req3Id },
      }),
      row('row-msg-meeting-started', {
        id: 'm-live',
        pos: 11,
        body: { ...meetBody, req: req3Id },
      }),
      row('row-msg-brief-req', {
        id: 'b-wait',
        pos: 12,
        body: { ...briefBody, req: req3Id },
      }),
      row('row-msg-brief-req', {
        id: 'b-other-req',
        pos: 13,
        body: { ...briefBody, req: req4Id },
      }),
    ]);
    const plan = planCards(group, req3Id);
    expect(plan.waiting.map((m) => m.id)).toStrictEqual(['b-wait']);
    expect(plan.activeMeeting?.id).toBe('m-live');
    expect(plan.confirmedBrief).toBeUndefined();
    expect(plan.earlier.map((m) => m.id)).toStrictEqual(['m-stale']);
  });

  it('finds a started meeting when req.meeting is null or the req row is absent', () => {
    const meetBody = p.decode(p.MsgRow, goldens['row-msg-meeting-started']).body as object;
    const { group } = makeGroup(alexUser, [
      row('row-req', { id: req3Id, num: 3, seq: 999, requester: alexId, meeting: null }),
      row('row-msg-meeting-started', {
        id: 'm-req3',
        pos: 10,
        body: { ...meetBody, req: req3Id },
      }),
      row('row-msg-meeting-started', {
        id: 'm-gen',
        pos: 11,
        body: { ...meetBody, req: g },
      }),
    ]);
    expect(planCards(group, req3Id).activeMeeting?.id).toBe('m-req3');
    expect(planCards(group, g).activeMeeting?.id).toBe('m-gen');
  });
});

describe('needsYou, waitsFor, and atWork', () => {
  it('returns empty from needsYou when me is explicitly null', () => {
    const decBody = p.decode(p.MsgRow, goldens['row-msg-decision-pending']).body as object;
    const { group } = makeGroup(alexUser, [
      taskRow({ id: 't-1', num: 1 }),
      row('row-msg-decision-pending', {
        id: 'dec-me',
        pos: 10,
        thread: 't-1',
        body: { ...decBody, task: 't-1', to: [alexUser] },
      }),
    ]);
    expect(needsYou(group, req3Id)).toHaveLength(1);
    expect(needsYou(group, req3Id, null)).toStrictEqual([]);
  });

  it('collects distinct waitsFor names across approvals, decisions, briefs, meetings, unknown users/requesters, and active task waits', () => {
    const appBody = p.decode(p.MsgRow, goldens['row-msg-approval-pending']).body as object;
    const decBody = p.decode(p.MsgRow, goldens['row-msg-decision-pending']).body as object;
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object;
    const meetBody = p.decode(p.MsgRow, goldens['row-msg-meeting-pending']).body as object;

    const { group } = makeGroup(alexUser, [
      taskRow({ id: 't-1', num: 1 }),
      row('row-msg-approval-pending', {
        id: 'app-1',
        pos: 10,
        body: { ...appBody, task: 't-1', approvers: [bobUser, 'unknown-user'] },
      }),
      row('row-msg-decision-pending', {
        id: 'dec-1',
        pos: 11,
        thread: 't-1',
        body: { ...decBody, task: 't-1', to: [carolUser] },
      }),
      row('row-msg-meeting-pending', {
        id: 'meet-1',
        pos: 12,
        body: { ...meetBody, req: req3Id, requester: bobId },
      }),
      row('row-msg-brief-req', {
        id: 'brief-carol',
        pos: 13,
        body: { ...briefBody, req: req3Id, requester: carolId },
      }),
      row('row-msg-brief-req', {
        id: 'brief-gone-1',
        pos: 14,
        body: { ...briefBody, req: req3Id, requester: 'missing-member-1' },
      }),
      row('row-msg-brief-req', {
        id: 'brief-gone-2',
        pos: 15,
        body: { ...briefBody, req: req3Id, requester: 'missing-member-2' },
      }),
    ]);
    expect(waitsFor(group, req3Id)).toStrictEqual([
      'Bob',
      'Carol',
      'Former member',
      'Former member',
    ]);
  });

  it('keeps distinct human requesters separate when no task cards exist', () => {
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object;
    const meetBody = p.decode(p.MsgRow, goldens['row-msg-meeting-pending']).body as object;
    const { group } = makeGroup(alexUser, [
      row('row-msg-brief-req', {
        id: 'b-bob',
        pos: 10,
        body: { ...briefBody, req: req3Id, requester: bobId },
      }),
      row('row-msg-meeting-pending', {
        id: 'm-carol',
        pos: 11,
        body: { ...meetBody, req: req3Id, requester: carolId },
      }),
    ]);
    expect(waitsFor(group, req3Id)).toStrictEqual(['Bob', 'Carol']);
  });

  it('reads active task card waits and ignores non-active or who-less task waits', () => {
    const { group } = makeGroup(alexUser, [
      taskRow({
        id: 't-active-wait',
        num: 1,
        state: 'active',
        wait: { kind: 'approval', who: [bobUser], since: 1 },
      }),
      taskRow({
        id: 't-active-no-who',
        num: 2,
        state: 'active',
        wait: { kind: 'decision', since: 1 },
      }),
      taskRow({
        id: 't-paused-wait',
        num: 3,
        state: 'paused',
        wait: { kind: 'approval', who: [carolUser], since: 1 },
      }),
    ]);
    expect(waitsFor(group, req3Id)).toStrictEqual(['Bob']);
  });

  it('orders atWork by ascending task number and ignores human or missing assignees', () => {
    const { group } = makeGroup(alexUser, [
      taskRow({ id: 't-30', num: 30, assignee: birchId, state: 'active' }),
      taskRow({ id: 't-10', num: 10, assignee: atlasId, state: 'active' }),
      taskRow({ id: 't-20', num: 20, assignee: bobId, state: 'active' }),
      taskRow({ id: 't-25', num: 25, assignee: 'missing-ai', state: 'active' }),
    ]);
    expect(atWork(group, req3Id).map((m) => m.id)).toStrictEqual([atlasId, birchId]);
  });
});

describe('groupsOf sorting, unapproved counts, and plan card filtering', () => {
  it('sorts tasks by num, sorts opts.entries by pos, computes unapproved only for unapproved agreements/decisions, and excludes brief/meeting cards', () => {
    const briefBody = p.decode(p.MsgRow, goldens['row-msg-brief-req']).body as object;
    const meetBody = p.decode(p.MsgRow, goldens['row-msg-meeting-pending']).body as object;
    const { group } = makeGroup(alexUser, [
      taskRow({ id: 't-30', num: 30, state: 'active' }),
      taskRow({ id: 't-10', num: 10, state: 'active' }),
      taskRow({ id: 't-20', num: 20, state: 'active' }),
      row('row-msg-brief-req', {
        id: 'b-pending',
        pos: 10,
        body: { ...briefBody, req: req3Id },
      }),
      row('row-msg-meeting-pending', {
        id: 'm-pending',
        pos: 11,
        body: { ...meetBody, req: req3Id },
      }),
    ]);

    const entries: p.BoardRow[] = [
      row<p.BoardRow>('row-board-claim', {
        id: 'c-30',
        pos: 30,
        req: req3Id,
        status: 'open',
        ok: null,
      }),
      row<p.BoardRow>('row-board-claim', {
        id: 'c-10',
        pos: 10,
        req: req3Id,
        status: 'open',
        ok: null,
      }),
      row<p.BoardRow>('row-board-claim', {
        id: 'c-20',
        pos: 20,
        req: req3Id,
        status: 'open',
        ok: null,
      }),
      row<p.BoardRow>('row-board-agreement', {
        id: 'a-ok',
        pos: 40,
        req: req3Id,
        status: 'open',
        ok: { by: alexId, at: 1 },
      }),
      row<p.BoardRow>('row-board-agreement', {
        id: 'a-wait',
        pos: 41,
        req: req3Id,
        status: 'open',
        ok: null,
      }),
    ];

    const groups = groupsOf(group, req3Id, { entries });
    const claims = groups.find((item) => item.key === 'claims');
    const agreements = groups.find((item) => item.key === 'agreements');
    const decisions = groups.find((item) => item.key === 'decisions');

    expect(claims?.tasks.map((t) => t.task.num)).toStrictEqual([10, 20, 30]);
    expect(claims?.entries.map((e) => e.pos)).toStrictEqual([10, 20, 30]);
    expect(claims?.unapproved).toBe(0);
    expect(agreements?.unapproved).toBe(1);
    expect(decisions).toBeUndefined();
  });
});

describe('may permission edge cases', () => {
  it('handles entries written by an unknown member and entries in General with no req row', () => {
    const { group } = makeGroup();
    const bob = group.member(bobId)!;
    const alex = group.member(alexId)!;

    const ghostEntry = row<p.BoardRow>('row-board-claim', {
      id: 'e-ghost',
      req: req3Id,
      by: 'missing-writer',
      status: 'open',
      ok: null,
    });
    expect(may(ghostEntry, bob, group)).toStrictEqual({
      edit: false,
      close: false,
      approve: false,
      veto: true,
    });

    const generalEntry = row<p.BoardRow>('row-board-claim', {
      id: 'e-general',
      req: g,
      by: bobId,
      status: 'open',
      ok: null,
    });
    expect(may(generalEntry, alex, group).edit).toBe(true);
  });

  it('recognizes group.info.secretary for AI close permission and tolerates missing group.info', () => {
    const { group } = makeGroup(alexUser, [
      row('row-group-repo', { id: g, seq: 999, secretary: atlasId }),
    ]);
    const atlas = group.member(atlasId)!;
    const otherEntry = row<p.BoardRow>('row-board-claim', {
      id: 'e-other',
      req: req3Id,
      by: bobId,
      status: 'open',
      ok: null,
    });
    expect(may(otherEntry, atlas, group)).toStrictEqual({
      edit: false,
      close: true,
      approve: false,
      veto: false,
    });

    const { group: noInfo } = makeGroup(alexUser, [], { withInfo: false });
    expect(may(otherEntry, noInfo.member(atlasId)!, noInfo)).toStrictEqual({
      edit: false,
      close: false,
      approve: false,
      veto: false,
    });
  });

  it('handles vetoed non-approval entries when entry.veto is null', () => {
    const { group } = makeGroup();
    const bob = group.member(bobId)!;
    const vetoedClaim = row<p.BoardRow>('row-board-claim', {
      id: 'e-vetoed-null',
      req: req3Id,
      by: alexId,
      status: 'vetoed',
      ok: null,
      veto: null,
    });
    expect(may(vetoedClaim, bob, group).approve).toBe(false);
  });
});

describe('find resolution and regex boundaries', () => {
  it('ignores non-board rows sharing a pos and gone board rows by id', () => {
    const { group } = makeGroup(alexUser, [
      row('row-msg-text', { id: 'msg-pos-7', pos: 7 }),
      { r: 'board', id: 'board-gone', seq: 900, g, gone: true },
    ]);
    expect(find(group, 'E-7')).toBeUndefined();
    expect(find(group, 'board-gone')).toBeUndefined();
  });

  it('matches the right entry in extra by pos and by id instead of returning the first element', () => {
    const { group } = makeGroup();
    const e1 = row<p.BoardRow>('row-board-claim', { id: 'extra-1', pos: 1, req: req3Id });
    const e2 = row<p.BoardRow>('row-board-claim', { id: 'extra-2', pos: 99, req: req3Id });
    expect(find(group, 'E-99', [e1, e2])?.id).toBe('extra-2');
    expect(find(group, 'extra-2', [e1, e2])?.id).toBe('extra-2');
  });

  it('enforces full-string anchors on E-, T-, and REQ- references and supports multi-digit REQ numbers', () => {
    const { group } = makeGroup(alexUser, [
      row('row-board-claim', { id: 'e-1', pos: 1, req: req3Id }),
      taskRow({ id: 't-12', num: 12 }),
      row('row-req', { id: 'req-12', num: 12, pos: 999, requester: alexId }),
    ]);

    expect(find(group, 'XE-1')).toBeUndefined();
    expect(find(group, 'E-1X')).toBeUndefined();
    expect(find(group, 'XT-12')).toBeUndefined();
    expect(find(group, 'T-12X')).toBeUndefined();
    expect(find(group, 'XREQ-3')).toBeUndefined();
    expect(find(group, 'REQ-3X')).toBeUndefined();
    expect(find(group, 'REQ-12')?.id).toBe('req-12');
  });
});

describe('command payload optional fields', () => {
  it('omits undefined optional keys from put, veto, reqSet, and non-start meetingAction', () => {
    const plainPut = put(g, { id: 'e-1', req: req3Id, kind: 'claim', text: 'Working' });
    expect('task' in plainPut).toBe(false);
    expect('what' in plainPut).toBe(false);
    expect('card' in plainPut).toBe(false);

    const withTask = put(g, {
      id: 'e-2',
      req: req3Id,
      kind: 'blocked',
      text: 'Blocked',
      task: 't-12',
    });
    expect(withTask.task).toBe('t-12');

    expect(veto(g, 'e-1')).toStrictEqual({ t: 'board', g, op: 'veto', id: 'e-1' });

    const capOnly = reqSet(g, req3Id, { cap: 5 });
    expect('title' in capOnly).toBe(false);
    expect(capOnly.cap).toBe(5);

    const titleOnly = reqSet(g, req3Id, { title: 'Renamed' });
    expect('cap' in titleOnly).toBe(false);
    expect(titleOnly.title).toBe('Renamed');

    const skipped = meetingAction(g, 'm-1', 'skip', [atlasId]);
    expect('arg' in skipped).toBe(false);
  });
});
