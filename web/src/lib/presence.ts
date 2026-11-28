// What is going on in a group right now, drawn from its cached rows alone: the tasks in flight
// (contracts/rows.md section 4) and the AIs whose turn is running (section 2; flows/agent-turn.md
// B, steps 5 and 9). A turn of a task session names its task in the member row; a turn of a group
// session names none, and ends in what the AI posts to the main line.
import type { Group } from './groups.svelte';
import { t } from './prefs.svelte';
import type { AIMemberRow, TaskRow } from './proto';
import { taskBadge, taskSteps, type StepMark } from './task';

const final = new Set(['done', 'cancelled']);

/** The tasks that are not final (queued, active, paused or stopped), by number, and the task
 *  `keep` whatever its state: the one a person is looking at stays while they do. A task whose
 *  row the home removed is none of them. */
export function tasksInFlight(group: Group, keep?: string): TaskRow[] {
  return [...group.rows.values()]
    .flatMap((row) => (row.r === 'task' ? (group.task(row.id) ?? []) : []))
    .filter((task) => task.id === keep || !final.has(task.state))
    .sort((a, b) => a.num - b.num);
}

const turns = (group: Group) =>
  group.members.filter((m): m is AIMemberRow => m.kind === 'ai' && m.state === 'working');

/** The AIs whose turn in the group session is running: each is about to answer in the main
 *  line. The secretary comes first, then the longest at it. */
export function replying(group: Group): AIMemberRow[] {
  return turns(group)
    .filter((ai) => ai.task === undefined)
    .sort((a, b) => Number(b.secretary) - Number(a.secretary) || a.since - b.since);
}

/** The AIs whose turn on `task` is running: its assignee, then its reviewer. */
export const workersOn = (group: Group, task: TaskRow): AIMemberRow[] =>
  turns(group)
    .filter((ai) => ai.task === task.id)
    .sort((a, b) => Number(b.id === task.assignee) - Number(a.id === task.assignee));

const minutes = (since: number, now: number) => Math.floor((now - since) / 60_000);

function names(ais: readonly AIMemberRow[]): string {
  const [first, second] = ais;
  if (ais.length === 1) return t('chat.replying.one').replace('{name}', () => first.name);
  if (ais.length === 2) {
    return t('chat.replying.two')
      .replace('{a}', () => first.name)
      .replace('{b}', () => second.name);
  }
  return t('chat.replying.many')
    .replace('{name}', () => first.name)
    .replace('{n}', String(ais.length - 1));
}

/** "Secretary is replying", and for how long once the longest of them has been at it a minute. */
export function replyingText(ais: readonly AIMemberRow[], now: number): string {
  const mins = minutes(Math.min(...ais.map((ai) => ai.since)), now);
  const said = names(ais);
  return mins >= 1 ? `${said}${t('chat.replying.since').replace('{n}', String(mins))}` : said;
}

/** "Codex is working", and for how long after a minute: the line of a turn on a task. */
export function workingText(ai: AIMemberRow, now: number): string {
  const mins = minutes(ai.since, now);
  const key = mins >= 1 ? 'thread.working.since' : 'thread.working';
  return t(key)
    .replace('{name}', () => ai.name)
    .replace('{n}', String(mins));
}

/** The glyph of a task in the strip, one of the state glyphs of the design (`.st`). */
export type Pulse = 'working' | 'needyou' | 'waiting' | 'paused' | 'takeover' | 'down';

/** A task as the strip draws it: its glyph, its three steps, and its state in words. */
export interface Flight {
  task: TaskRow;
  pulse: Pulse;
  steps: StepMark[];
  /** "T-12 Show connection path: In progress, Codex is working". */
  label: string;
}

function pulseOf(group: Group, task: TaskRow, busy: boolean): Pulse {
  const badge = taskBadge(group, task);
  if (badge.dot === 'paused' || badge.dot === 'takeover') return badge.dot;
  if (badge.tone === 'dawn') return 'needyou';
  if (busy) return 'working';
  return task.state === 'failed' ? 'down' : 'waiting';
}

/** What the strip shows of `task`. A task that waits for a person says so before anything else;
 *  it breathes only while a turn on it is running, so one that is active between two turns is
 *  drawn as waiting. */
export function flightOf(group: Group, task: TaskRow, now: number): Flight {
  const workers = workersOn(group, task);
  const status = taskBadge(group, task).text;
  const said = [status, ...workers.map((ai) => workingText(ai, now))].join(t('task.strip.sep'));
  return {
    task,
    pulse: pulseOf(group, task, workers.length > 0),
    steps: taskSteps(group, task, status).items.map((step) => step.mark),
    label: t('task.strip.chip')
      .replace('{task}', `T-${task.num}`)
      .replace('{title}', () => task.title)
      .replace('{status}', () => said),
  };
}

const urgency: Record<Pulse, number> = {
  needyou: 0,
  down: 1,
  working: 2,
  takeover: 3,
  paused: 4,
  waiting: 5,
};

/** The task the strip opens when none is named: one that needs the person, else one that has
 *  stopped, else one being worked on, else the first. */
export function firstToOpen(flights: readonly Flight[]): TaskRow | undefined {
  return [...flights].sort((a, b) => urgency[a.pulse] - urgency[b.pulse])[0]?.task;
}
