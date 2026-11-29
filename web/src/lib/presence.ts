// What is going on in a group right now, drawn from its cached rows alone: the AIs whose turn is
// running (contracts/rows.md section 2; flows/agent-turn.md B, steps 5 and 9). A turn of a task
// session names its task in the member row; a turn of a group session names none, and ends in
// what the AI posts to the main line.
import type { Group } from './groups.svelte';
import { t } from './prefs.svelte';
import type { AIMemberRow, TaskRow } from './proto';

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
