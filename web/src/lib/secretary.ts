import * as v from 'valibot';
import type * as p from './proto';

type Brief = Extract<p.MsgRow, { kind: 'brief' }>;
type BriefTask = Brief['body']['tasks'][number];

/** How a task's reviewer checks the work: reading the code, running the tests, or trying it in
 *  the person's own browser. */
export const checks = ['read', 'test', 'browser'] as const;

/** Whether a review method uses the person's own browser or screen, which needs their consent. */
export const needsConsent = (check: string | undefined) => check === 'browser';

/** The model, thinking level and review method of one task of a brief. */
export interface Choice {
  model: string;
  effort: string;
  check: string;
}

const Choices = v.pipe(
  v.string(),
  v.parseJson(),
  v.array(v.object({ model: v.string(), effort: v.string(), check: v.string() })),
);

export const hasChoice = (task: BriefTask) =>
  task.model !== undefined || task.effort !== undefined || task.check !== undefined;

const orEmpty = (text: string | undefined) => text ?? '';

export const choiceOf = (task: BriefTask): Choice => ({
  model: orEmpty(task.model),
  effort: orEmpty(task.effort),
  check: orEmpty(task.check),
});

/** Whether two choices are the same model, level and review method. */
export const sameChoice = (a: Choice, b: Choice) =>
  a.model === b.model && a.effort === b.effort && a.check === b.check;

/** The `arg` of the brief's `confirm`: every task's choice when the person changed any, else
 *  none, so that one confirmation applies them all. */
export function choicesArg(tasks: BriefTask[], choices: Choice[]): string | undefined {
  if (tasks.every((task, i) => sameChoice(choiceOf(task), choices[i]))) return undefined;
  return JSON.stringify(choices);
}

/** A signed `act` payload whose `arg` holds choices. */
const Signed = v.pipe(v.string(), v.parseJson(), v.object({ arg: Choices }));

/** The choices of a confirmed brief: those the person signed with `confirm`, or the secretary's
 *  when the person kept them. */
export function confirmedChoices(brief: Brief): Choice[] {
  const secretary = brief.body.tasks.map(choiceOf);
  if (brief.state.status !== 'confirmed') return secretary;
  const signed = v.safeParse(Signed, brief.state.act.p);
  return signed.success && signed.output.arg.length === secretary.length
    ? signed.output.arg
    : secretary;
}
