// Pure display derivations for TaskCard, reading only cached rows (contracts/rows.md section 4,
// contracts/task-machine.md section 1).
import type { Group } from './groups.svelte';
import { aiMembers, stalled } from './members';
import type { Kind } from './mounts.svelte';
import { t } from './prefs.svelte';
import type { MsgRow, TaskRow } from './proto';
import { systemText } from './system';

/** Highlight state of one segment in the two-step task bar. */
export type StepMark = 'done' | 'now' | 'wait' | 'fail' | undefined;

/** Visual model of the task status pill. */
export interface Badge {
  text: string;
  tone?: 'sky' | 'dawn' | 'ok' | 'danger';
  solid?: boolean;
  dot?: 'working' | 'paused' | 'takeover';
}

/** The two positions the card draws: work, done (contracts/task-machine.md section 1). */
const stepKeys = ['work', 'done'] as const;
const idleStates = new Set(['paused', 'cancelled']);

type CardWait = 'approval' | 'decision' | 'confirm';
const isCardWait = (kind: string): kind is CardWait =>
  ['approval', 'decision', 'confirm'].includes(kind);

function cardWaitBadge(group: Group, kind: CardWait, who?: string[]): Badge {
  if (who?.includes(group.home.me.user)) {
    return { text: t(`task.wait.${kind}.you`), tone: 'dawn', solid: true };
  }
  const person = who?.map((u) => group.personName(u)).find(Boolean);
  const text = person
    ? t(`task.wait.${kind}.who`).replace('{who}', person)
    : t(`task.wait.${kind}.other`);
  return { text };
}

/** Words `task.wait` for the status badge when an active wait is present. */
export function waitBadge(group: Group, wait: TaskRow['wait']): Badge | undefined {
  if (!wait) return undefined;
  if (wait.kind === 'secretary') return { text: t('task.wait.secretary') };
  return isCardWait(wait.kind) ? cardWaitBadge(group, wait.kind, wait.who) : undefined;
}

function failedBadge(task: TaskRow): Badge {
  const text =
    task.failures > 0
      ? t('task.badge.failed.count').replace('{n}', `${task.failures}`)
      : t('task.badge.failed');
  return { text, tone: 'danger', solid: true };
}

function finalBadge(task: TaskRow): Badge | undefined {
  if (task.state === 'done') return { text: t('task.badge.done'), tone: 'ok' };
  if (task.state === 'cancelled') return { text: t('task.badge.cancelled') };
  return task.state === 'failed' ? failedBadge(task) : undefined;
}

function activeBadge(group: Group, task: TaskRow): Badge {
  const failed = aiMembers(group).find((ai) => stalled(group, task, ai));
  if (failed) {
    return { text: t('task.badge.stalled').replace('{ai}', () => failed.name), tone: 'danger' };
  }
  const waiting = waitBadge(group, task.wait);
  if (waiting) return waiting;
  return { text: t('task.badge.active'), tone: 'sky', dot: 'working' };
}

function takenOver(group: Group, task: TaskRow): boolean {
  const assignee = group.member(task.assignee);
  return assignee?.kind === 'ai' && assignee.state === 'takeover' && assignee.task === task.id;
}

/** Selects the task's single status badge in the order of contracts/rows.md section 4. */
export function taskBadge(group: Group, task: TaskRow): Badge {
  const ended = finalBadge(task);
  if (ended) return ended;
  if (takenOver(group, task)) return { text: t('task.badge.takeover'), dot: 'takeover' };
  if (task.state === 'queued') return { text: t('task.badge.queued') };
  if (group.info?.paused) return { text: t('task.badge.group_paused'), dot: 'paused' };
  if (task.state === 'paused') return { text: t('task.badge.paused'), dot: 'paused' };
  return activeBadge(group, task);
}

function waitsOnViewer(group: Group, task: TaskRow): boolean {
  const { wait } = task;
  return wait !== null && isCardWait(wait.kind) && Boolean(wait.who?.includes(group.home.me.user));
}

function currentMark(group: Group, task: TaskRow): StepMark {
  if (task.state === 'failed') return 'fail';
  if (idleStates.has(task.state)) return undefined;
  if (group.info?.paused && !takenOver(group, task)) return undefined;
  return waitsOnViewer(group, task) ? 'wait' : 'now';
}

/** How the step a task stands at stands, for the step track in the chat's task line, in the
 *  order of `taskBadge`: only `now` is a step that moves; every other kind has the badge's words. */
export type TrackKind =
  | 'now'
  | 'you'
  | 'held'
  | 'stalled'
  | 'takeover'
  | 'paused'
  | 'fail'
  | 'cancelled'
  | 'queued'
  | 'done';

// The kinds a task takes before it counts as active, in priority order: the first that holds wins.
const precedingKinds: [(group: Group, task: TaskRow) => unknown, TrackKind][] = [
  [(_, task) => task.state === 'failed', 'fail'],
  [(_, task) => task.state === 'done', 'done'],
  [(_, task) => task.state === 'cancelled', 'cancelled'],
  [takenOver, 'takeover'],
  [(_, task) => task.state === 'queued', 'queued'],
  [(group, task) => group.info?.paused || task.state === 'paused', 'paused'],
];

function trackKind(group: Group, task: TaskRow): TrackKind {
  return precedingKinds.find(([holds]) => holds(group, task))?.[1] ?? activeKind(group, task);
}

// An active task moves unless its AI's turn failed or it waits on a person (`activeBadge`).
function activeKind(group: Group, task: TaskRow): TrackKind {
  if (aiMembers(group).some((ai) => stalled(group, task, ai))) return 'stalled';
  if (waitBadge(group, task.wait)) return waitsOnViewer(group, task) ? 'you' : 'held';
  return 'now';
}

/** The words of the step track in the chat's task line: the step's place, then what is being
 *  done while the step moves, else the task's status. */
function stepLine(task: TaskRow, at: number, kind: TrackKind, status: string): string {
  if (task.state === 'queued' || task.state === 'done') {
    return t(`task.track.${task.state}`).replace('{status}', () => status);
  }
  const phase = kind === 'now' ? t('task.track.now.work') : status;
  return t('task.track.at')
    .replace('{n}', `${at + 1}`)
    .replace('{phase}', () => phase);
}

/** Computes the two-step bar segments, trailing step text, accessible summary, and the words
 *  and kind of the chat line's track. A done task has every segment done; a queued one, none. */
export function taskSteps(group: Group, task: TaskRow, status: string) {
  const at = task.state === 'done' ? stepKeys.length : 0;
  const cur = task.state === 'queued' ? undefined : currentMark(group, task);
  const items = stepKeys.map((key, i) => ({
    key,
    label: t(`task.step.${key}`),
    mark: (i < at ? 'done' : i === at && cur) || undefined,
  }));
  const kind = trackKind(group, task);
  const line = stepLine(task, at, kind, status);
  if (task.state === 'queued') {
    const aria = t('task.steps.queued').replace('{status}', status);
    return { items, summary: `${t('task.step.queued')} · 0 / 2`, aria, line, kind };
  }
  if (task.state === 'done') {
    const aria = t('task.steps.done').replace('{status}', status);
    return { items, summary: `${items[1].label} · 2 / 2`, aria, line, kind };
  }
  const step = items[at].label;
  const aria = t('task.steps.at')
    .replace('{n}', `${at + 1}`)
    .replace('{step}', step)
    .replace('{status}', status);
  return { items, summary: `${step} · ${at + 1} / 2`, aria, line, kind };
}

type SystemMsg = Extract<MsgRow, { kind: 'system' }>;

function systemPreview(group: Group, taskId: string, ts: number): string | undefined {
  const msg = group
    .thread(taskId)
    .findLast((m): m is SystemMsg => m.kind === 'system' && m.ts === ts);
  return msg ? systemText(group, msg).split('\n')[0] : undefined;
}

function threadLastText(
  group: Group,
  taskId: string,
  last: NonNullable<TaskRow['thread']['last']>,
): string {
  if (last.kind === 'system') {
    const sys = systemPreview(group, taskId, last.ts);
    if (sys !== undefined) return sys;
  }
  return last.text || t(`chat.kind.${last.kind as Kind}`);
}

/** Formats the collapsed thread preview line from `task.thread`. */
export function threadPreview(group: Group, task: TaskRow): string {
  const last = task.thread.last;
  if (!last) return task.thread.count === 0 ? t('task.thread.empty') : '';
  const who = last.by === 'system' ? t('chat.system') : group.nameOf(last.by);
  const said = threadLastText(group, task.id, last);
  return t('task.thread.last')
    .replace('{who}', () => who)
    .replace('{text}', () => said);
}

/** Role badge shown on secretary-added tasks. */
export interface TaskRoleBadge {
  kind: 'added';
  text: string;
}

/** Role badges for a task (`origin === 'added'`). */
export function taskKindBadges(_group: Group, task: TaskRow): TaskRoleBadge[] {
  return task.origin === 'added' ? [{ kind: 'added', text: t('task.badge.added') }] : [];
}

/** Branch and commit summary from a task's latest report, or undefined when neither is set. */
export function taskArtifact(
  task: TaskRow,
): { branch?: string; commit?: string; text: string } | undefined {
  const parts = [task.branch, task.commit].filter(Boolean);
  if (parts.length === 0) return undefined;
  return { branch: task.branch, commit: task.commit, text: parts.join(' · ') };
}
