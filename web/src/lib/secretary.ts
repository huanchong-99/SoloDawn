import * as v from 'valibot';
import type * as p from './proto';

type Brief = Extract<p.MsgRow, { kind: 'brief' }>;
type BriefTask = Brief['body']['tasks'][number];

/** The model and thinking level of one task of a brief. */
export interface Choice {
  model: string;
  effort: string;
}

const Choices = v.pipe(
  v.string(),
  v.parseJson(),
  v.array(v.object({ model: v.string(), effort: v.string() })),
);

export const hasChoice = (task: BriefTask) =>
  task.model !== undefined || task.effort !== undefined;

const orEmpty = (text: string | undefined) => text ?? '';

export const choiceOf = (task: BriefTask): Choice => ({
  model: orEmpty(task.model),
  effort: orEmpty(task.effort),
});

/** Whether two choices are the same model and level. */
export const sameChoice = (a: Choice, b: Choice) => a.model === b.model && a.effort === b.effort;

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
