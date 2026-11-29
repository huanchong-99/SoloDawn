// Group blackboard projections, task-to-board mapping, permissions and command payloads
// (planning/contracts/board.md sections 2 to 5, planning/plan.md section 14).
import { cardWaitsFor, newId, type Group, type Member } from './groups.svelte';
import type * as p from './proto';
import { folderOf } from './taskops';
import { hasSession } from './terminal.svelte';

/** The written kinds of a board entry. */
export type BoardKind = 'claim' | 'agreement' | 'blocked' | 'question' | 'decision';

/** The six display groups of a requirement section, in UI order. */
export type GroupKey = 'blocked' | 'questions' | 'decisions' | 'claims' | 'agreements' | 'done';

/** The group a task entry lands in under board.md section 3.1. */
export type TaskGroup = 'done' | 'claims' | 'blocked';

/** Visual tone for a task status pill on the board. */
export type TaskTone = 'ok' | 'danger' | 'dawn' | 'neutral';

/** Rendered mapping of one task row on the board (board.md section 3.1). */
export interface TaskLine {
  group: TaskGroup;
  status: 'open' | 'closed';
  words: string;
  header: string;
  line: string;
  tone: TaskTone;
}

/** One task row paired with its section 3.1 mapping. */
export interface TaskItem {
  task: p.TaskRow;
  view: TaskLine;
}

/** One non-empty display group inside a requirement section. */
export interface BoardGroup {
  key: GroupKey;
  count: number;
  tasks: TaskItem[];
  entries: p.BoardRow[];
  cards: p.MsgRow[];
  closedTasks: TaskItem[];
  closedEntries: p.BoardRow[];
  closedCount: number;
  unapproved: number;
}

/** Requirement sections of a group: numbered open requirements, optional General, and archived. */
export interface BoardSections {
  open: p.ReqRow[];
  general: p.ReqRow | undefined;
  archived: p.ReqRow[];
}

/** Plan and meeting cards of a requirement section. */
export interface PlanCards {
  waiting: p.MsgRow[];
  activeMeeting: p.MsgRow | undefined;
  confirmedBrief: p.MsgRow | undefined;
  earlier: p.MsgRow[];
}

/** Done and total task counts of one requirement. */
export interface TaskCounts {
  done: number;
  total: number;
}

/** Wake-up cost summary of one requirement. */
export interface ReqCost {
  rows: p.ReqRow['cost'];
  total: number;
  over: boolean;
}

/** Allowed actions for a viewer on one board entry (board.md section 5.2). */
export interface EntryPermissions {
  edit: boolean;
  close: boolean;
  approve: boolean;
  veto: boolean;
}

/** Arguments to create or update a written entry (`board put`). */
export interface PutInput {
  id?: string;
  req: string;
  kind: BoardKind;
  text: string;
  status?: 'open' | 'closed';
  refs?: string[];
  named?: string[];
  task?: string;
  what?: string;
  card?: string;
}

/** Editable fields for `req set`. */
export interface ReqSetInput {
  title?: string;
  cap?: number;
}

interface TaskStateMapping {
  group: TaskGroup;
  status: 'open' | 'closed';
  words: string;
  tone: TaskTone;
  fallback?: true;
}

interface ActiveWaitView {
  words: string;
  tone: TaskTone;
}

const groupOrder: readonly GroupKey[] = [
  'blocked',
  'questions',
  'decisions',
  'claims',
  'agreements',
  'done',
];

const kindToGroup: Record<string, GroupKey> = {
  blocked: 'blocked',
  question: 'questions',
  decision: 'decisions',
  claim: 'claims',
  agreement: 'agreements',
};

const cardWaits = new Set(['approval', 'decision', 'confirm']);

const reqId = (req: string | p.ReqRow) => (typeof req === 'string' ? req : req.id);
const shown = (row: p.Row) => !('gone' in row);
const isTask = (row: p.Row): row is p.TaskRow => row.r === 'task' && shown(row);
const isMsg = (row: p.Row): row is p.MsgRow => row.r === 'msg' && shown(row);
const isBoard = (row: p.Row): row is p.BoardRow => row.r === 'board' && shown(row);
const isOpenEntry = (entry: p.BoardRow) => entry.status === 'open' || entry.status === 'waiting';
const isClosedEntry = (entry: p.BoardRow) => entry.status === 'closed' || entry.status === 'vetoed';
const memberName = (group: Group, id: string | undefined): string =>
  id ? (group.member(id)?.name ?? id) : '';

function allTasks(group: Group): p.TaskRow[] {
  return [...group.rows.values()].filter(isTask).sort((a, b) => a.num - b.num);
}

function allMsgs(group: Group): p.MsgRow[] {
  return [...group.rows.values()].filter(isMsg).sort((a, b) => a.pos - b.pos);
}

function tasksOf(group: Group, id: string): p.TaskRow[] {
  return allTasks(group).filter((task) => (id === group.g ? !task.req : task.req === id));
}

function reqRow(group: Group, id: string): p.ReqRow | undefined {
  return group.reqs.find((row) => row.id === id);
}

function generalRow(group: Group): p.ReqRow {
  return (
    reqRow(group, group.g) ?? {
      r: 'req',
      id: group.g,
      seq: 0,
      pos: 0,
      g: group.g,
      num: 0,
      title: 'General',
      stage: 'open',
      requester: '',
      cards: [],
      meeting: null,
      cost: [],
      cap: 0,
      over: false,
      created: group.info?.created ?? 0,
      archived: null,
    }
  );
}

const isNumberedOpen = (g: string) => (row: p.ReqRow) => row.id !== g && row.stage !== 'archived';
const isNumberedArchived = (g: string) => (row: p.ReqRow) =>
  row.id !== g && row.stage === 'archived';

/**
 * Open numbered requirements (newest first), General while it holds any entry or any task (its
 * finished tasks stay in its Done group until retention removes them), and archived requirements.
 */
export function sections(group: Group): BoardSections {
  const open = group.reqs.filter(isNumberedOpen(group.g));
  const archived = group.reqs.filter(isNumberedArchived(group.g));
  const hasGeneral = group.entries(group.g).length > 0 || allTasks(group).some((task) => !task.req);
  return { open, general: hasGeneral ? generalRow(group) : undefined, archived };
}

const fallbackTask = (
  group: TaskGroup,
  task: p.TaskRow,
  tone: TaskTone = 'neutral',
): TaskStateMapping => ({
  group,
  status: 'open',
  words: task.state,
  tone,
  fallback: true,
});

function acceptBase(group: Group, task: p.TaskRow): string | undefined {
  const row = task.req ? reqRow(group, task.req) : undefined;
  return row && row.num > 0 ? `REQ-${row.num} accepted` : undefined;
}

function doneBase(group: Group, task: p.TaskRow): string | undefined {
  if (task.accept) return acceptBase(group, task);
  return task.review ? `passed ${task.review.score} of ${task.pass}` : undefined;
}

function doneRefs(task: p.TaskRow): string {
  const refs: string[] = [];
  if (task.branch) refs.push(`branch ${task.branch}`);
  if (task.commit) refs.push(`commit ${task.commit}`);
  return refs.join(', ');
}

function doneTask(group: Group, task: p.TaskRow): TaskStateMapping {
  const base = doneBase(group, task);
  if (!base) return fallbackTask('done', task, 'ok');
  const refs = doneRefs(task);
  return {
    group: 'done',
    status: 'open',
    words: refs ? `${base} · ${refs}` : base,
    tone: 'ok',
  };
}

function cancelledTask(task: p.TaskRow): TaskStateMapping {
  const words =
    task.accept && task.review?.ok === false
      ? `not passed, ${task.review.score} of ${task.pass}`
      : 'cancelled';
  return { group: 'claims', status: 'closed', words, tone: 'neutral' };
}

function dependsWords(group: Group, task: p.TaskRow): string | undefined {
  if (task.accept) return 'waits for the other tasks';
  const pending = task.depends
    .flatMap((id) => group.task(id) ?? [])
    .filter((dep) => dep.state !== 'done')
    .sort((a, b) => a.num - b.num)
    .map((dep) => `T-${dep.num}`);
  return pending.length ? `waits for ${pending.join(', ')}` : undefined;
}

function busyWords(group: Group, task: p.TaskRow): string | undefined {
  const folder = folderOf(group, task);
  if (!folder) return undefined;
  const holder = allTasks(group).find(
    (other) => other.id !== task.id && hasSession(other) && folderOf(group, other) === folder,
  );
  if (!holder) return undefined;
  return `waits for the folder: T-${holder.num} ("${memberName(group, holder.assignee)}")`;
}

function queuedTask(group: Group, task: p.TaskRow): TaskStateMapping {
  const kind = task.wait?.kind;
  const words =
    kind === 'depends'
      ? dependsWords(group, task)
      : kind === 'busy'
        ? busyWords(group, task)
        : undefined;
  return words
    ? { group: 'blocked', status: 'open', words, tone: 'neutral' }
    : fallbackTask('blocked', task);
}

function pausedWords(group: Group, task: p.TaskRow): string | undefined {
  const wait = task.wait;
  if (wait?.kind === 'manual')
    return wait.by ? `paused by "${memberName(group, wait.by)}"` : undefined;
  if (wait?.kind === 'rounds') return `paused after ${group.info?.limits.rounds ?? 10} rounds`;
  if (wait?.kind === 'preempted') return 'interrupted by its owner';
  return undefined;
}

function pausedTask(group: Group, task: p.TaskRow): TaskStateMapping {
  const words = pausedWords(group, task);
  return words
    ? { group: 'blocked', status: 'open', words, tone: 'neutral' }
    : fallbackTask('blocked', task);
}

const currentPersonName = (group: Group, user: string) =>
  group.members.find((m) => m.kind === 'human' && m.user === user)?.name ?? user;

const formatWaitWho = (group: Group, who: string[]) =>
  who.map((user) => `"${currentPersonName(group, user)}"`).join(', ');

function cardWaitView(group: Group, kind: string, who: string[]): ActiveWaitView | undefined {
  if (who.length === 0) return undefined;
  const tone: TaskTone = who.includes(group.home.me.user) ? 'dawn' : 'neutral';
  return { words: `waits for ${formatWaitWho(group, who)} (${kind})`, tone };
}

function activeWait(
  group: Group,
  wait: NonNullable<p.TaskRow['wait']>,
): ActiveWaitView | undefined {
  if (wait.kind === 'reviewer') return { words: 'waits for a reviewer', tone: 'neutral' };
  if (!cardWaits.has(wait.kind)) return undefined;
  return cardWaitView(group, wait.kind, wait.who ?? []);
}

function workWords(group: Group, task: p.TaskRow): string {
  if (task.review?.ok !== false) return 'working';
  const limit = group.info?.limits.review_rounds ?? 5;
  return `sent back · ${task.review.score} of ${task.pass} · round ${task.review.failed} of ${limit}`;
}

function activeClaims(group: Group, task: p.TaskRow): TaskStateMapping {
  if (task.step === 'review' && task.reviewer) {
    return {
      group: 'claims',
      status: 'open',
      words: `submitted · in review by "${memberName(group, task.reviewer)}"`,
      tone: 'neutral',
    };
  }
  if (task.step === 'work') {
    return { group: 'claims', status: 'open', words: workWords(group, task), tone: 'neutral' };
  }
  return fallbackTask('claims', task);
}

function activeTask(group: Group, task: p.TaskRow): TaskStateMapping {
  if (task.wait !== null) {
    const wait = activeWait(group, task.wait);
    return wait ? { group: 'blocked', status: 'open', ...wait } : fallbackTask('blocked', task);
  }
  return activeClaims(group, task);
}

const taskMappers: Record<string, (group: Group, task: p.TaskRow) => TaskStateMapping> = {
  done: doneTask,
  cancelled: (_group, task) => cancelledTask(task),
  queued: queuedTask,
  failed: () => ({
    group: 'blocked',
    status: 'open',
    words: 'stopped; waits for a person',
    tone: 'danger',
  }),
  paused: pausedTask,
  active: activeTask,
};

function mapTaskState(group: Group, task: p.TaskRow): TaskStateMapping {
  const mapper = Object.hasOwn(taskMappers, task.state) ? taskMappers[task.state] : undefined;
  return mapper ? mapper(group, task) : fallbackTask('blocked', task);
}

/** Maps one task row to its board group, words and pill tone (board.md section 3.1). */
export function taskLine(group: Group, task: p.TaskRow): TaskLine {
  const mapped = mapTaskState(group, task);
  if (mapped.fallback) {
    const header = `T-${task.num} ${task.title}`;
    return {
      group: mapped.group,
      status: mapped.status,
      words: mapped.words,
      tone: mapped.tone,
      header,
      line: `${header} · ${mapped.words}`,
    };
  }
  const assignee = memberName(group, task.assignee);
  const reviewer = task.reviewer ? `, review "${memberName(group, task.reviewer)}"` : '';
  const header = `T-${task.num} "${task.title}" · "${assignee}"${reviewer}`;
  return {
    group: mapped.group,
    status: mapped.status,
    words: mapped.words,
    tone: mapped.tone,
    header,
    line: `${header} · ${mapped.words}`,
  };
}

const isReqCardMsg = (id: string) => (msg: p.MsgRow) =>
  (msg.kind === 'brief' || msg.kind === 'meeting') && msg.body.req === id;

function addTaskBriefs(ids: Set<string>, tasks: p.TaskRow[]) {
  for (const task of tasks) if (task.brief) ids.add(task.brief);
}

function reqCardIds(group: Group, id: string, msgs: p.MsgRow[], tasks: p.TaskRow[]): Set<string> {
  const ids = new Set(reqRow(group, id)?.cards ?? []);
  addTaskBriefs(ids, tasks);
  for (const msg of msgs.filter(isReqCardMsg(id))) ids.add(msg.id);
  return ids;
}

function isCallOfTask(group: Group, msgId: string, taskIds: Set<string>): boolean {
  const row = group.rows.get(`msg ${msgId}`);
  return Boolean(row && isMsg(row) && row.kind === 'call' && row.thread && taskIds.has(row.thread));
}

function decisionMatches(msg: Extract<p.MsgRow, { kind: 'decision' }>, taskIds: Set<string>) {
  const task = msg.body.task ?? msg.thread ?? undefined;
  return Boolean(task && taskIds.has(task));
}

function reTargetsTask(
  group: Group,
  re: string,
  taskIds: Set<string>,
  cardIds: Set<string>,
): boolean {
  return taskIds.has(re) || cardIds.has(re) || isCallOfTask(group, re, taskIds);
}

function confirmMatches(
  group: Group,
  msg: Extract<p.MsgRow, { kind: 'confirm' }>,
  taskIds: Set<string>,
  cardIds: Set<string>,
): boolean {
  if (msg.thread && taskIds.has(msg.thread)) return true;
  return Boolean(msg.re && reTargetsTask(group, msg.re, taskIds, cardIds));
}

function taskCardMatches(
  group: Group,
  msg: p.MsgRow,
  taskIds: Set<string>,
  cardIds: Set<string>,
): boolean {
  if (msg.kind === 'approval') return taskIds.has(msg.body.task);
  if (msg.kind === 'decision') return decisionMatches(msg, taskIds);
  if (msg.kind === 'confirm') return confirmMatches(group, msg, taskIds, cardIds);
  return false;
}

/** Pending cards of a requirement: its brief/meeting cards and its tasks' pending decision,
 *  approval and confirm cards, oldest first. */
export function cardsOf(group: Group, req: string | p.ReqRow): p.MsgRow[] {
  const id = reqId(req);
  const msgs = allMsgs(group);
  const tasks = tasksOf(group, id);
  const taskIds = new Set(tasks.map((task) => task.id));
  const cardIds = reqCardIds(group, id, msgs, tasks);
  return msgs.filter((msg) => {
    if (msg.state?.status !== 'pending') return false;
    if (msg.kind === 'brief' || msg.kind === 'meeting') return cardIds.has(msg.id);
    return taskCardMatches(group, msg, taskIds, cardIds);
  });
}

const isStartedMeeting = (row: p.ReqRow | undefined) => (msg: p.MsgRow) =>
  msg.kind === 'meeting' &&
  msg.state?.status === 'started' &&
  (!row?.meeting || msg.id === row.meeting.card);

const isConfirmedBrief = (msg: p.MsgRow) =>
  msg.kind === 'brief' && msg.state?.status === 'confirmed';

/** Plan and meeting cards of a requirement section, split for the Plan block. */
export function planCards(group: Group, req: string | p.ReqRow): PlanCards {
  const id = reqId(req);
  const row = reqRow(group, id);
  const msgs = allMsgs(group);
  const cardIds = reqCardIds(group, id, msgs, tasksOf(group, id));
  const cards = msgs.filter(
    (msg) => (msg.kind === 'brief' || msg.kind === 'meeting') && cardIds.has(msg.id),
  );
  const waiting = cards.filter((msg) => msg.state?.status === 'pending');
  const activeMeeting = cards.find(isStartedMeeting(row));
  const confirmedBrief = cards.findLast(isConfirmedBrief);
  const shownNow = new Set(waiting.map((msg) => msg.id));
  if (activeMeeting) shownNow.add(activeMeeting.id);
  if (confirmedBrief) shownNow.add(confirmedBrief.id);
  const earlier = cards.filter((msg) => !shownNow.has(msg.id));
  return { waiting, activeMeeting, confirmedBrief, earlier };
}

/** Pending cards of a requirement that wait for `me` (defaults to `group.me`; pass `null` for none). */
export function needsYou(
  group: Group,
  req: string | p.ReqRow,
  me?: p.HumanMemberRow | null,
): p.MsgRow[] {
  if (me === null) return [];
  const viewer = me === undefined ? group.me : me;
  const user = me ? me.user : group.home.me.user;
  return cardsOf(group, req).filter((msg) => cardWaitsFor(msg, user, viewer));
}

function addUserWait(seen: Map<string, string>, group: Group, userId: string) {
  if (userId === group.home.me.user) return;
  const name = group.personName(userId);
  if (name && !seen.has(`u:${userId}`)) seen.set(`u:${userId}`, name);
}

function addRequesterWait(seen: Map<string, string>, group: Group, memberId: string) {
  const member = group.member(memberId);
  if (!member) {
    if (!seen.has(`m:${memberId}`)) seen.set(`m:${memberId}`, group.nameOf(memberId));
    return;
  }
  if (member.user !== group.home.me.user && !seen.has(`u:${member.user}`)) {
    seen.set(`u:${member.user}`, member.name);
  }
}

function cardWaitUsers(card: p.MsgRow): string[] {
  if (card.kind === 'approval') return card.body.approvers;
  if (card.kind === 'decision' || card.kind === 'confirm') return card.body.to;
  return [];
}

function addCardWait(seen: Map<string, string>, group: Group, card: p.MsgRow) {
  if (card.kind === 'brief' || card.kind === 'meeting') {
    return addRequesterWait(seen, group, card.body.requester);
  }
  for (const user of cardWaitUsers(card)) addUserWait(seen, group, user);
}

function addTaskWait(seen: Map<string, string>, group: Group, task: p.TaskRow) {
  if (task.state !== 'active' || !task.wait || !cardWaits.has(task.wait.kind)) return;
  if (task.wait.who) {
    for (const user of task.wait.who) addUserWait(seen, group, user);
  }
}

/** Distinct display names of other people named in pending cards or active task waits of `req`. */
export function waitsFor(group: Group, req: string | p.ReqRow): string[] {
  const id = reqId(req);
  const seen = new Map<string, string>();
  for (const card of cardsOf(group, id)) addCardWait(seen, group, card);
  for (const task of tasksOf(group, id)) addTaskWait(seen, group, task);
  return [...seen.values()];
}

/** Distinct assignee AIs of tasks under Claims in `req`, ordered by task number. */
export function atWork(group: Group, req: string | p.ReqRow): p.AIMemberRow[] {
  const id = reqId(req);
  const seen = new Map<string, p.AIMemberRow>();
  for (const task of tasksOf(group, id)) {
    const view = taskLine(group, task);
    if (view.group !== 'claims' || view.status !== 'open') continue;
    const member = group.member(task.assignee);
    if (member?.kind === 'ai' && !seen.has(member.id)) seen.set(member.id, member);
  }
  return [...seen.values()];
}

const isApprovalKind = (entry: p.BoardRow) =>
  entry.kind === 'agreement' || entry.kind === 'decision';

const needsApproval = (entry: p.BoardRow) => isApprovalKind(entry) && entry.ok === null;

function buildBoardGroup(
  key: GroupKey,
  allTaskItems: TaskItem[],
  allEntries: p.BoardRow[],
  taskCards: p.MsgRow[],
): BoardGroup {
  const groupTasks = allTaskItems.filter((item) => item.view.group === key);
  const tasks = groupTasks.filter((item) => item.view.status === 'open');
  const closedTasks = groupTasks.filter((item) => item.view.status === 'closed');
  const groupEntries = allEntries.filter((entry) => kindToGroup[entry.kind] === key);
  const entries = groupEntries.filter(isOpenEntry);
  const closedEntries = groupEntries.filter(isClosedEntry);
  const cards = key === 'decisions' ? taskCards : [];
  return {
    key,
    count: tasks.length + entries.length + cards.length,
    tasks,
    entries,
    cards,
    closedTasks,
    closedEntries,
    closedCount: closedTasks.length + closedEntries.length,
    unapproved: entries.filter(needsApproval).length,
  };
}

/** Groups the tasks, written entries and pending task cards of `req` into the six board groups. */
export function groupsOf(
  group: Group,
  req: string | p.ReqRow,
  opts?: { entries?: readonly p.BoardRow[] },
): BoardGroup[] {
  const id = reqId(req);
  const tasks = tasksOf(group, id).map((task) => ({ task, view: taskLine(group, task) }));
  const entries = [...(opts?.entries ?? group.entries(id))].sort((a, b) => a.pos - b.pos);
  const taskCards = cardsOf(group, id).filter(
    (msg) => msg.kind !== 'brief' && msg.kind !== 'meeting',
  );
  return groupOrder
    .map((key) => buildBoardGroup(key, tasks, entries, taskCards))
    .filter((item) => item.count > 0 || item.closedCount > 0);
}

/** Done and total task counts of one requirement. */
export function taskCounts(group: Group, req: string | p.ReqRow): TaskCounts {
  const tasks = tasksOf(group, reqId(req));
  return { done: tasks.filter((task) => task.state === 'done').length, total: tasks.length };
}

/** Whether a person may archive the requirement now (board.md 7.6): every task of it is final
 *  and none of its meeting cards is pending. */
export function archivable(group: Group, req: string | p.ReqRow): boolean {
  const id = reqId(req);
  const final = tasksOf(group, id).every(
    (task) => task.state === 'done' || task.state === 'cancelled',
  );
  return final && !cardsOf(group, id).some((msg) => msg.kind === 'meeting');
}

/** Wake-up cost summary of one requirement. */
export function costOf(req: p.ReqRow): ReqCost {
  const total = req.cost.reduce((sum, item) => sum + item.meet + item.work, 0);
  return { rows: req.cost, total, over: req.over };
}

const noRights: EntryPermissions = { edit: false, close: false, approve: false, veto: false };
const isAdminMember = (me: p.HumanMemberRow) => me.role === 'owner' || me.role === 'admin';

function isAiOwner(group: Group, entry: p.BoardRow, user: string): boolean {
  const writer = group.member(entry.by);
  return writer?.kind === 'ai' && writer.user === user;
}

function mayAI(entry: p.BoardRow, me: p.AIMemberRow, group: Group): EntryPermissions {
  if (entry.ok !== null) return noRights;
  const author = entry.by === me.id;
  const secretary = me.secretary || group.info?.secretary === me.id;
  return { edit: author, close: author || secretary, approve: false, veto: false };
}

function canApproveVetoed(entry: p.BoardRow, me: p.HumanMemberRow, canAct: boolean): boolean {
  return isApprovalKind(entry) ? canAct : isAdminMember(me) || entry.veto?.by === me.id;
}

function canApprove(entry: p.BoardRow, me: p.HumanMemberRow, canAct: boolean): boolean {
  if (entry.status === 'vetoed') return canApproveVetoed(entry, me, canAct);
  return isApprovalKind(entry) && canAct && entry.ok?.by !== me.id;
}

function mayPerson(entry: p.BoardRow, me: p.HumanMemberRow, group: Group): EntryPermissions {
  const admin = isAdminMember(me);
  const author = entry.by === me.id;
  const mayChange = admin || author || isAiOwner(group, entry, me.user);
  const canAct = admin || !author;
  return {
    edit: mayChange,
    close: mayChange,
    approve: canApprove(entry, me, canAct),
    veto: entry.status !== 'vetoed' && canAct,
  };
}

/** What `me` may do to a written board entry (board.md sections 4.1 and 5.2). */
export function may(entry: p.BoardRow, me: Member | undefined, group: Group): EntryPermissions {
  if (!me || entry.status === 'closed' || reqRow(group, entry.req)?.stage === 'archived') {
    return noRights;
  }
  return me.kind === 'ai' ? mayAI(entry, me, group) : mayPerson(entry, me, group);
}

/** Canonical board reference label for an entry (`E-<pos>`), task (`T-<num>`), or requirement. */
export function label(item: p.BoardRow | p.TaskRow | p.ReqRow): string {
  if (item.r === 'board') return `E-${item.pos}`;
  if (item.r === 'task') return `T-${item.num}`;
  return item.num > 0 ? `REQ-${item.num}` : 'General';
}

const findEntryByPos = (group: Group, pos: number, extra?: readonly p.BoardRow[]) =>
  [...group.rows.values()].find((row): row is p.BoardRow => isBoard(row) && row.pos === pos) ??
  extra?.find((row) => row.pos === pos);

function findById(
  group: Group,
  id: string,
  extra?: readonly p.BoardRow[],
): p.BoardRow | p.TaskRow | p.ReqRow | undefined {
  const task = group.task(id);
  if (task) return task;
  const board = group.rows.get(`board ${id}`);
  if (board && isBoard(board)) return board;
  return extra?.find((row) => row.id === id) ?? reqRow(group, id);
}

/** Resolves a board reference (`E-<pos>`, `T-<num>`, `REQ-<num>`) or row id to its cached row. */
export function find(
  group: Group,
  ref: string,
  extra?: readonly p.BoardRow[],
): p.BoardRow | p.TaskRow | p.ReqRow | undefined {
  const e = /^E-(\d+)$/i.exec(ref);
  if (e) return findEntryByPos(group, Number(e[1]), extra);
  const t = /^T-(\d+)$/i.exec(ref);
  if (t) return allTasks(group).find((row) => row.num === Number(t[1]));
  const r = /^REQ-(\d+)$/i.exec(ref);
  if (r) return group.reqs.find((row) => row.num === Number(r[1]));
  return findById(group, ref, extra);
}

type PutOptionals = Partial<Pick<PutInput, 'task' | 'what' | 'card'>>;

function putOptionals(input: PutInput): PutOptionals {
  const out: PutOptionals = {};
  if (input.task !== undefined) out.task = input.task;
  if (input.what !== undefined) out.what = input.what;
  if (input.card !== undefined) out.card = input.card;
  return out;
}

const putMeta = (input: PutInput) => ({
  status: input.status ?? ('open' as const),
  refs: input.refs ?? [],
});

/** Builds a `board put` command payload for `group.home.command`. */
export function put(g: string, input: PutInput) {
  return {
    t: 'board' as const,
    g,
    op: 'put' as const,
    id: input.id ?? newId(),
    req: input.req,
    kind: input.kind,
    text: input.text,
    ...putMeta(input),
    named: input.named ?? [],
    ...putOptionals(input),
  };
}

/** Builds a `board ok` command payload for `group.home.command`. */
export const ok = (g: string, id: string) => ({
  t: 'board' as const,
  g,
  op: 'ok' as const,
  id,
});

/** Builds a `board veto` command payload for `group.home.command`. */
export function veto(g: string, id: string, text?: string) {
  const trimmed = text?.trim();
  return {
    t: 'board' as const,
    g,
    op: 'veto' as const,
    id,
    ...(trimmed ? { text: trimmed } : {}),
  };
}

/** Builds a `req set` command payload for `group.home.command`. */
export function reqSet(g: string, id: string, fields: ReqSetInput) {
  return {
    t: 'req' as const,
    g,
    op: 'set' as const,
    id,
    ...(fields.title !== undefined ? { title: fields.title } : {}),
    ...(fields.cap !== undefined ? { cap: fields.cap } : {}),
  };
}

/** Builds a `req archive` command payload for `group.home.command`. */
export const reqArchive = (g: string, id: string, keep: string[] = []) => ({
  t: 'req' as const,
  g,
  op: 'archive' as const,
  id,
  keep,
});

/** Builds an `act` payload (`start`, `skip`, or `stop`) on a meeting card. */
export function meetingAction(
  g: string,
  msg: string,
  action: 'start' | 'skip' | 'stop',
  attendees?: string[],
) {
  return {
    t: 'act' as const,
    g,
    msg,
    action,
    ...(action === 'start' && attendees !== undefined ? { arg: attendees.join(',') } : {}),
  };
}
