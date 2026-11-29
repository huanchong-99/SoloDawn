// What the board view says and computes beyond the data layer of lib/board.ts: the words of a task
// line in the reader's language, the stage track, the diff of two versions, the room left in an
// entry, and what waits for this person (planning/contracts/board.md sections 2 and 3).
import { needsYou, sections, type TaskItem } from '../../lib/board';
import type { Group } from '../../lib/groups.svelte';
import { prefs, t } from '../../lib/prefs.svelte';
import { aiMembers, workingAis } from '../../lib/members';
import type { AIMemberRow, MsgRow, ReqRow, Row, TaskRow } from '../../lib/proto';
import { reqTag } from '../../lib/system';
import { taskBadge } from '../../lib/task';
import type { Key } from '../../messages/texts';

/** A text with its `{name}` places filled. */
export const fill = (key: Key, values: Record<string, string | number>) =>
  Object.entries(values).reduce(
    (text, [name, value]) => text.replaceAll(`{${name}}`, () => String(value)),
    t(key),
  );

/** The keys of the texts that have a form for one (`<key>.one`) and one for more (`<key>.many`). */
type Counted<K = Key> = K extends `${infer Base}.one` ? Base : never;

/** A text that counts `n`, in its form for one or for more, with `{n}` and its other places
 *  filled. */
export const counted = (key: Counted, n: number, values: Record<string, string | number> = {}) =>
  fill(`${key}.${n === 1 ? 'one' : 'many'}` as Key, { n, ...values });

type Review = NonNullable<TaskRow['review']>;
const score = (review: Review, pass: number) => ({ score: review.score, pass });
const nums = (group: Group, ids: string[]) =>
  ids
    .flatMap((id) => group.task(id) ?? [])
    .filter((dep) => dep.state !== 'done')
    .sort((a, b) => a.num - b.num)
    .map((dep) => `T-${dep.num}`)
    .join(', ');

function done(group: Group, task: TaskRow) {
  if (task.accept && task.req) return fill('board.task.accepted', { req: reqTag(group, task.req) });
  return task.review
    ? fill('board.task.passed', score(task.review, task.pass))
    : t('board.task.passed.plain');
}

function cancelled(_group: Group, task: TaskRow) {
  return task.accept && task.review?.ok === false
    ? fill('board.task.not_passed', score(task.review, task.pass))
    : t('board.task.cancelled');
}

// The task that holds the folder is named by the data layer's line: `T-9 ("Atlas")`.
function queued(group: Group, task: TaskRow, words: string) {
  if (task.wait?.kind === 'busy') {
    const holder = /T-\d+ \("(.*)"\)$/.exec(words);
    return holder
      ? fill('board.task.busy', { task: `${holder[0].split(' ')[0]} · ${holder[1]}` })
      : t('board.task.busy.free');
  }
  if (task.accept) return t('board.task.depends.all');
  const tasks = nums(group, task.depends);
  return tasks ? fill('board.task.depends', { tasks }) : t('board.task.depends.none');
}

function paused(group: Group, task: TaskRow) {
  const kind = task.wait?.kind;
  if (kind === 'manual')
    return fill('board.task.paused.manual', { who: group.nameOf(task.wait!.by) });
  if (kind === 'rounds')
    return fill('board.task.paused.rounds', { n: group.info?.limits.rounds ?? 10 });
  if (kind === 'preempted') return t('board.task.paused.preempted');
  return t('board.task.paused');
}

function waiting(group: Group, wait: NonNullable<TaskRow['wait']>) {
  if (wait.kind === 'reviewer') return t('board.task.reviewer');
  const who = wait.who ?? [];
  if (!who.length) return t('board.task.waits.someone');
  if (who.includes(group.home.me.user)) return t('board.task.waits.you');
  return fill('board.task.waits', {
    who: who.map((user) => group.personName(user) ?? user).join(', '),
  });
}

function active(group: Group, task: TaskRow) {
  if (task.wait) return waiting(group, task.wait);
  if (task.step === 'review')
    return fill('board.task.review', { who: group.nameOf(task.reviewer) });
  if (task.review?.ok === false) {
    const limit = group.info?.limits.review_rounds ?? 5;
    const n = task.review.failed;
    return fill('board.task.sent_back', { ...score(task.review, task.pass), n, limit });
  }
  return t('board.task.working');
}

const byState: Record<string, (group: Group, task: TaskRow, words: string) => string> = {
  done,
  cancelled,
  queued,
  failed: () => t('board.task.failed'),
  paused,
  active,
};

// A task at work in a paused group runs no turn (board.md 13): its card's badge says the group
// is paused, and so does its line, where 3.1 would say that it runs. A wait it has is still true.
const held = (group: Group, task: TaskRow) =>
  task.state === 'active' && !task.wait && taskBadge(group, task).dot === 'paused';

/**
 * The words of a task line (board.md 3.1) in the reader's language. In English they are the data
 * layer's, which are the contract's (`passed 94 of 90`, `paused by "Alex"`), so the host and the
 * browser say one thing. Where the table has no line (the data layer then says the bare state) and
 * in Chinese, they are this view's own; and so is the line of a task that the group's pause holds.
 */
export function taskWords(group: Group, item: TaskItem): string {
  return held(group, item.task) ? t('board.task.group_paused') : lineWords(group, item);
}

function lineWords(group: Group, { task, view }: TaskItem): string {
  if (prefs.lang === 'en' && view.words !== task.state) return view.words;
  return byState[task.state]?.(group, task, view.words) ?? task.state;
}

/** How one segment of the stage track is drawn. */
export type StageMark = 'done' | 'now' | 'skip' | undefined;

const steps = ['meeting', 'plan', 'work', 'accept', 'archive'] as const;
const stageAt: Record<string, number> = {
  offered: 0,
  meeting: 0,
  planning: 1,
  working: 2,
  ready: 3,
  accepting: 3,
  accepted: 4,
  archived: 5,
};

/** Whether the requirement's meeting was skipped: one of its meeting cards says so. */
function skipped(group: Group, req: ReqRow) {
  return req.cards.some((id) => {
    const msg = group.rows.get(`msg ${id}`) as MsgRow | undefined;
    return msg?.kind === 'meeting' && msg.state?.status === 'skipped';
  });
}

/** The five steps of a requirement: done, current, later, or a meeting that was not held. */
export function stageTrack(group: Group, req: ReqRow) {
  const at = stageAt[req.stage] ?? 0;
  const notHeld = at > 0 && skipped(group, req);
  return steps.map((key, i) => ({ key, mark: markOf(i, at, notHeld) }));
}

function markOf(i: number, at: number, notHeld: boolean): StageMark {
  if (i === 0 && notHeld) return 'skip';
  if (at > i) return 'done';
  return i === at ? 'now' : undefined;
}

/** The tone of a stage pill: the accent while something runs, ok when accepted. */
export function stageTone(stage: string) {
  if (['meeting', 'working', 'accepting'].includes(stage)) return 'sky';
  return stage === 'accepted' ? 'ok' : undefined;
}

/** The stage in words; General has none. */
export const stageWord = (stage: string) =>
  stage in stageAt ? t(`board.stage.${stage as 'working'}`) : '';

/** One run of a word diff: kept, added in the newer version, or removed from the older. */
export interface Piece {
  text: string;
  op: 'same' | 'add' | 'del';
}

// The length of the longest common run of words from each pair of starts.
function common(a: string[], b: string[]) {
  const lcs = [...a, ''].map(() => new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  return lcs;
}

function step(a: string[], b: string[], lcs: number[][], i: number, j: number): Piece['op'] {
  if (i === a.length) return 'add';
  if (j === b.length) return 'del';
  if (a[i] === b[j]) return 'same';
  return lcs[i + 1][j] >= lcs[i][j + 1] ? 'del' : 'add';
}

// Words end after a space; each Chinese character (the CJK ideographs) is a word of its own.
const words = /(?<=\s)|(?=[\u3400-\u9fff])|(?<=[\u3400-\u9fff])/;

/** The words that went from `before` and came in `after`, in order (a longest common
 *  subsequence of words; spaces stay with the word before them). */
export function diffWords(before: string, after: string): Piece[] {
  const a = before.split(words);
  const b = after.split(words);
  const lcs = common(a, b);
  const out: Piece[] = [];
  for (let i = 0, j = 0; i < a.length || j < b.length;) {
    const op = step(a, b, lcs, i, j);
    append(out, op === 'add' ? b[j] : a[i], op);
    i += Number(op !== 'add');
    j += Number(op !== 'del');
  }
  return out;
}

// A run continues while the words keep the same mark.
function append(out: Piece[], text: string, op: Piece['op']) {
  const last = out.at(-1);
  if (last?.op === op) last.text += text;
  else out.push({ text, op });
}

const bytes = new TextEncoder();

/** The length of a text in UTF-8 bytes, which the home's limits count (board.md 2.3). */
export const bytesOf = (text: string) => bytes.encode(text).length;

/** The room left in an entry's text: 1,200 bytes for an agreement or a decision, 600 else. */
export function roomLeft(kind: string, text: string) {
  const limit = kind === 'agreement' || kind === 'decision' ? 1200 : 600;
  return limit - bytesOf(text);
}

/** The lines an entry's text may have (board.md 13). */
const maxLines = 6;

/** What the counter of an entry's text says, and whether the text is over a limit: its lines
 *  above 6 as the home counts them in what is sent (the trimmed text), else the bytes over or
 *  left. */
export function room(kind: string, text: string) {
  const left = roomLeft(kind, text);
  const lines = text.trim().split('\n').length;
  if (lines > maxLines)
    return { words: fill('board.form.lines', { n: lines, max: maxLines }), over: true };
  if (left < 0) return { words: fill('board.form.over', { n: -left }), over: true };
  return { words: fill('board.form.left', { n: left }), over: false };
}

/** A long path in the middle shortened, so that its start and its file stay in sight. */
export function shorten(text: string, max = 32) {
  if (text.length <= max) return text;
  const keep = max - 1;
  return `${text.slice(0, Math.ceil(keep / 2))}…${text.slice(text.length - Math.floor(keep / 2))}`;
}

/** The requirements of the board that are not archived: numbered ones, then General. */
export function liveReqs(group: Group): ReqRow[] {
  const { open, general } = sections(group);
  return general ? [...open, general] : open;
}

/** The cards on the board that wait for this person. */
export const boardNeeds = (group: Group): MsgRow[] =>
  liveReqs(group).flatMap((req) => needsYou(group, req));

const worded = ['bad_request', 'conflict', 'forbidden', 'not_found', 'limit', 'lost'] as const;

/** A refusal of a change of the board in the reader's words, by its code: the home's own message
 *  is English for the log. A code without words of its own is named. */
export function refusalOf(answer: { err?: { code: string; msg: string } }) {
  const code = answer.err?.code;
  if (!code) return '';
  const known = worded.find((each) => each === code);
  return known ? t(`board.refused.${known}`) : `${t('chat.error.other')} ${code}`;
}

/** What the live region says of a card that newly waits for this person. */
export function needWords(group: Group, req: ReqRow, msg: MsgRow) {
  const kind = ['brief', 'meeting', 'decision', 'approval', 'confirm'].includes(msg.kind)
    ? (msg.kind as 'brief')
    : 'decision';
  return fill(`board.need.${kind}`, { req: req.num > 0 ? `REQ-${req.num}` : t('board.general') });
}

const isTask = (row: Row): row is TaskRow => row.r === 'task' && !('gone' in row);

// The members a requirement's tasks and its meeting name; General holds the tasks without one.
function partIds(group: Group, req: string) {
  const mine = (task: TaskRow) => (req === group.g ? !task.req : task.req === req);
  const tasks = [...group.rows.values()].filter(isTask).filter(mine);
  const meeting = group.reqs.find((row) => row.id === req)?.meeting?.attendees ?? [];
  return new Set([...tasks.flatMap((task) => [task.assignee, task.reviewer]), ...meeting]);
}

/** The AIs that take part in a requirement: the secretary, which takes part in every one
 *  (board.md 5.4), then the assignees and reviewers of its tasks and the attendees of its meeting;
 *  with none of them yet, the group's working AIs. */
export function partAis(group: Group, req: string): AIMemberRow[] {
  const ids = partIds(group, req);
  const working = workingAis(group);
  const part = working.filter((ai) => ids.has(ai.id));
  const secretary = aiMembers(group).filter((ai) => !working.includes(ai));
  return [...secretary, ...(part.length ? part : working)];
}
