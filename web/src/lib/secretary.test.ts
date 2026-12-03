import { describe, expect, it } from 'vitest';
import { goldens } from './mock';
import * as p from './proto';
import {
  checks,
  choiceOf,
  choicesArg,
  confirmedChoices,
  hasChoice,
  needsConsent,
} from './secretary';

type Brief = Extract<p.MsgRow, { kind: 'brief' }>;

const brief = (name: string) => p.decode(p.MsgRow, goldens[name]) as Brief;
const pending = brief('row-msg-brief-pending');
const [task] = pending.body.tasks;
const chosen = { ...task, model: 'sonnet', effort: 'medium', check: 'browser' };

const confirmed = (arg: unknown): Brief => {
  const base = brief('row-msg-brief-confirmed');
  const payload = JSON.stringify({ t: 'act', ...(arg === undefined ? {} : { arg }) });
  const state = base.state.status === 'confirmed' ? base.state : undefined;
  return {
    ...base,
    body: { ...base.body, tasks: [chosen] },
    state: { ...state!, act: { ...state!.act, p: payload } },
  };
};

describe('secretary choices', () => {
  it('names the review methods and marks only the browser as needing consent', () => {
    expect(checks).toEqual(['read', 'test', 'browser']);
    expect([...checks, undefined, ''].map(needsConsent)).toEqual([
      false,
      false,
      true,
      false,
      false,
    ]);
  });

  it('reads a task choice, empty where the secretary gave none', () => {
    expect(hasChoice(task)).toBe(false);
    expect(choiceOf(task)).toEqual({ model: '', effort: '', check: '' });
    for (const field of ['model', 'effort', 'check'])
      expect(hasChoice({ ...task, [field]: '' })).toBe(true);
    expect(choiceOf(chosen)).toEqual({ model: 'sonnet', effort: 'medium', check: 'browser' });
  });

  it('sends every choice once any differs, and nothing when all are kept', () => {
    const other = { ...chosen, title: 'Other' };
    const kept = [choiceOf(chosen), choiceOf(other)];
    expect(choicesArg([chosen, other], kept)).toBeUndefined();
    const changed = [kept[0], { ...kept[1], effort: 'high' }];
    expect(choicesArg([chosen, other], changed)).toBe(JSON.stringify(changed));
    for (const field of ['model', 'check'])
      expect(choicesArg([chosen], [{ ...kept[0], [field]: 'x' }])).toBeDefined();
  });

  it('shows the signed choices of a confirmed brief, else the secretary ones', () => {
    const signed = [{ model: 'opus', effort: 'high', check: 'test' }];
    expect(confirmedChoices(confirmed(JSON.stringify(signed)))).toEqual(signed);
    const secretary = [choiceOf(chosen)];
    expect(confirmedChoices(confirmed(undefined))).toEqual(secretary);
    expect(confirmedChoices(confirmed('not json'))).toEqual(secretary);
    expect(confirmedChoices(confirmed(JSON.stringify([...signed, ...signed])))).toEqual(secretary);
    expect(confirmedChoices(confirmed(JSON.stringify([{ model: 'opus' }])))).toEqual(secretary);
    expect(confirmedChoices({ ...pending, body: { ...pending.body, tasks: [chosen] } })).toEqual(
      secretary,
    );
  });

  it.each(['{not json', 'null', '"text"'])(
    "keeps the secretary's choices when the signed payload %j cannot be read",
    (payload) => {
      const base = confirmed(undefined);
      const state = base.state.status === 'confirmed' ? base.state : undefined;
      const unread = { ...base, state: { ...state!, act: { ...state!.act, p: payload } } };
      expect(confirmedChoices(unread)).toEqual([choiceOf(chosen)]);
    },
  );
});
