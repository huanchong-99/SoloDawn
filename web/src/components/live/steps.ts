// The steps of an AI's work as the lines of a page (planning/contracts/live.md section 2).
import { asksToCorrect } from '../../lib/confirm';
import type { Group } from '../../lib/groups.svelte';
import type { LiveStep } from '../../lib/live_shapes';
import { statusOf } from '../../lib/members';
import { t, type Key } from '../../lib/prefs.svelte';
import type { AIMemberRow, MsgRow } from '../../lib/proto';
import { dayOf } from '../../lib/when';
import type { Told } from './corrections.svelte';

/** What a line of actions is about: looking, changing files, or running commands. */
export type About = 'look' | 'edit' | 'run';

export type Line =
  | { k: 'say'; key: number; step: LiveStep }
  /** Actions of one sort in a row, with no words between them. */
  | { k: 'acts'; key: number; about: About; steps: LiveStep[] }
  /** A turn that failed. */
  | { k: 'stop'; key: number }
  /** The work goes on with another task, or on another day. */
  | { k: 'turn'; key: number; task?: string }
  /** What a person said is wrong. */
  | { k: 'told'; key: string; msg: Told['msg'] };

const about = ({ act }: LiveStep): About => (act === 'edit' || act === 'run' ? act : 'look');

/** Whether the work goes on with another task, or on another day. */
const turns = (last: LiveStep, step: LiveStep) =>
  last.task !== step.task || dayOf(last.n) !== dayOf(step.n);

/** Adds a step to the lines: as one of its own, or to the actions before it. */
function add(out: Line[], step: LiveStep) {
  const last = out.at(-1);
  if (step.k === 'say') out.push({ k: 'say', key: step.n, step });
  else if (step.k === 'act') {
    if (last?.k === 'acts' && last.about === about(step)) last.steps.push(step);
    else out.push({ k: 'acts', key: step.n, about: about(step), steps: [step] });
  } else if (step.k === 'end' && step.text === 'failed') out.push({ k: 'stop', key: step.n });
}

/** The lines that steps are drawn as, oldest first, with the corrections in their places. The key
 *  of a line is the number of its first step, so a line that more actions join stays the same, and
 *  that of a correction its message, so it stays the same wherever it stands. */
export function lines(steps: LiveStep[], corrections: Told[] = []) {
  const out: Line[] = [];
  const told = [...corrections];
  const tell = (here: Told[]) =>
    out.push(...here.map(({ msg }): Line => ({ k: 'told', key: msg.id, msg })));
  const before = (step: number) => told.splice(0, told.findLastIndex(({ n }) => n < step) + 1);
  let last: LiveStep | undefined;
  for (const step of steps) {
    tell(before(step.n));
    if (last && turns(last, step)) out.push({ k: 'turn', key: step.n - 0.5, task: step.task });
    last = step;
    add(out, step);
  }
  if (last) tell(before(last.n + 1));
  // A new stretch with nothing in it yet is not announced.
  while (out.at(-1)?.k === 'turn') out.pop();
  tell(told);
  return out;
}

/** The last part of a path. */
export const base = (path: string) => path.split(/[\\/]/).at(-1) || path;

/** What a document is called beside others: the last part of its path, and where that of another is
 *  the same, as much before it as tells them apart. */
export function called(path: string, paths: string[]) {
  const end = (of: string, parts: number) =>
    of
      .split(/(?<=\/)/)
      .slice(-parts)
      .join('');
  const others = paths.filter((other) => other !== path);
  let parts = 1;
  while (others.some((other) => end(other, parts) === end(path, parts))) parts += 1;
  return end(path, parts);
}

const of = (step: LiveStep) => {
  const text = step.text ?? '';
  return step.act === 'read' || step.act === 'edit' ? base(text) : text;
};

/** What was done, as one part of a sentence. An act that this client does not know is a tool. */
function said(act: string, steps: LiveStep[]) {
  const known = ['read', 'search', 'edit', 'run'].includes(act) ? act : 'other';
  const files = act === 'read' || act === 'edit';
  const n = files ? new Set(steps.map(({ text }) => text)).size : steps.length;
  return t(`live.act.${known}.${n === 1 ? 'one' : 'many'}` as Key)
    .replace('{n}', String(n))
    .replace('{what}', () => of(steps[0]));
}

/** A line of actions in words: "Read 3 files, searched 2 times". */
export function saying(steps: LiveStep[]) {
  const known = ({ act }: LiveStep) => (act === 'read' || act === 'search' ? act : 'other');
  const first = steps[0].act;
  if (first === 'edit' || first === 'run') return said(first, steps);
  return [...Map.groupBy(steps, known)]
    .map(([act, each]) => said(act, each))
    .map((part, i) => (i ? part[0].toLowerCase() + part.slice(1) : part))
    .join(t('live.act.join'));
}

/** The words of a step without the marks of Markdown, for one line. */
const plain = (text: string) => text.replace(/^[#>\s-]+|[*`]/g, '').split('\n')[0];

/** What an AI does now, in one line: that somebody's correction of it waits for the person; at work
 *  the last thing it said or did, else its status. */
export function nowLine(group: Group, ai: AIMemberRow, steps: LiveStep[]) {
  const asks = (msg: MsgRow) => asksToCorrect(group, msg)?.mentions[0] === ai.id;
  if (group.waiting.some(asks)) return { st: 'needyou', text: t('live.fix.asked.you') };
  const status = statusOf(group, ai);
  const last = steps.at(-1);
  // A turn that has just begun has said and done nothing yet: what is there is of the one before.
  if (ai.state !== 'working' || !last || ['msg', 'end'].includes(last.k)) return status;
  const text = last.k === 'say' ? plain(last.text!) : saying([{ act: 'edit', ...last }]);
  return { ...status, text };
}

/** The CLIs that tell what they do as they work. */
const telling = ['claude', 'codex', 'dsh'];
export const tells = ({ cli }: AIMemberRow) => telling.includes(cli);
