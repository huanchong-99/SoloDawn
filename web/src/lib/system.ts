// What a notice of the home says (planning/contracts/messages.md 2.11), worded by its code: as a
// row of the chat, and in a notification.
import type { Group } from './groups.svelte';
import { prefs, t } from './prefs.svelte';
import type { MsgRow } from './proto';
import { href } from './route.svelte';
import { clockOn } from './when';

type SystemMsg = Extract<MsgRow, { kind: 'system' }>;
type Body = SystemMsg['body'];
type Wording<B> = (group: Group, body: B, ts: number) => string;

const who = (group: Group, id: string) => group.nameOf(id);
const join = (...items: (string | undefined)[]) => items.filter(Boolean).join(' · ');

/** The secretary's name, or the word for one while the group has none. */
export const secretaryName = (group: Group) =>
  group.member(group.info?.secretary)?.name ?? t('chat.secretary');

/** A requirement's number; of one that is not held, the start of its id. */
export function reqTag(group: Group, id: string) {
  const row = group.reqs.find((each) => each.id === id);
  return row ? `REQ-${row.num}` : id.slice(0, 7);
}

/** Board section link target for a system notice that names a requirement. */
export interface SystemLink {
  href: string;
  req: string;
  num?: number;
}

/** Board section link target for a system notice, when the notice names a requirement. */
export function systemLink(group: Group, { body }: SystemMsg): SystemLink | undefined {
  if (body.code !== 'req_over') return undefined;
  const row = group.reqs.find((each) => each.id === body.req);
  const target =
    row && row.num > 0
      ? href('board', { g: group.g, num: String(row.num) })
      : href('board', { g: group.g });
  return { href: target, req: body.req, num: row?.num };
}

/** A task's number; of one that is not held, the start of its id. */
export function taskTag(group: Group, id: string) {
  const row = group.task(id);
  return row ? `T-${row.num}` : id.slice(0, 7);
}

const turnKey = (reason: string) => (reason === 'crash' || reason === 'timeout' ? reason : 'stop');

/** The prose of the first line of an error's detail: what stands before a `{`, without the colon
 *  that led to it. What a provider answered in JSON is no sentence for a reader, so a line that
 *  is JSON alone gives nothing. */
function firstLine(text: string | undefined) {
  const line = text
    ?.split('\n')
    .map((each) => each.trim())
    .find(Boolean);
  return line?.split('{')[0].replace(/[:\s]+$/, '') || undefined;
}

/** The model that a failed turn's detail says the account cannot use, as the provider names it in
 *  quotes, an id without a space; undefined for any other failure. */
const refusedModel = (detail?: string) =>
  /model_not_found|model is not supported/.test(String(detail))
    ? /['`]([^'`\s]+)['`]/.exec(String(detail))?.[1]
    : undefined;

/** Whether a failed turn's detail says that the account of a prepaid service is empty. */
const noBalance = (detail?: string) =>
  /insufficient balance|credit balance is too low/i.test(String(detail));

function removed(group: Group, name: string, by: string | undefined) {
  if (by === undefined) return t('thread.sys.member_left').replace('{who}', () => name);
  return t('thread.sys.member_removed')
    .replace('{by}', () => who(group, by))
    .replace('{who}', () => name);
}

// `cap_reached` is postponed: it is named by its code.
const words: { [B in Body as B['code']]?: Wording<B> } = {
  task_failed: (group, { task }) =>
    t('thread.sys.task_failed.failures').replace('{task}', taskTag(group, task)),
  turn_interrupted: (group, { reason, ai, task, detail }) => {
    const model = refusedModel(detail);
    const cause = model ? 'model' : noBalance(detail) ? 'balance' : turnKey(reason);
    return join(
      t(`thread.sys.turn_interrupted.${cause}`)
        .replace('{ai}', () => who(group, ai))
        .replace('{model}', () => model!),
      task && taskTag(group, task),
      model ? undefined : firstLine(detail),
    );
  },
  login_invalid: (group, { ai, detail }) =>
    join(
      t('thread.sys.login_invalid').replace('{ai}', () => who(group, ai)),
      firstLine(detail),
    ),
  session_replaced: (group, { ai, task }) =>
    join(
      t('thread.sys.session_replaced').replace('{ai}', () => who(group, ai)),
      task && taskTag(group, task),
    ),
  rounds_limit: (group, { task, n }) =>
    t('thread.sys.rounds_limit').replace('{task}', taskTag(group, task)).replace('{n}', String(n)),
  preempted: (group, { task, by }) =>
    t('thread.sys.preempted')
      .replace('{task}', taskTag(group, task))
      .replace('{by}', () => who(group, by)),
  reassigned: (group, { task, by, from, to }) =>
    t('thread.sys.reassigned')
      .replace('{task}', taskTag(group, task))
      .replace('{by}', () => who(group, by))
      .replace('{from}', () => who(group, from))
      .replace('{to}', () => who(group, to)),
  rate_limited: (group, { ai, resets }, ts) =>
    t('thread.sys.rate_limited')
      .replace('{time}', clockOn(resets, ts, prefs.lang))
      .replace('{ai}', () => who(group, ai)),
  group_paused: (group, { by }) =>
    t('thread.sys.group_paused').replace('{by}', () => who(group, by)),
  group_resumed: (group, { by }) =>
    t('thread.sys.group_resumed').replace('{by}', () => who(group, by)),
  member_joined: (group, { by, member }) =>
    t('thread.sys.member_joined')
      .replace('{by}', () => who(group, by))
      .replace('{who}', () => who(group, member)),
  member_removed: (group, { name, by }) => removed(group, name, by),
  no_secretary: () => t('thread.sys.no_secretary'),
  task_done: (group, { task }) => t('thread.sys.task_done').replace('{task}', taskTag(group, task)),
  req_over: (group, { req, n, cap }) =>
    t('thread.sys.req_over')
      .replace('{req}', reqTag(group, req))
      .replace('{n}', String(n))
      .replace('{cap}', String(cap)),
};

/** A notice in the reader's language. */
export function systemText(group: Group, { body, ts }: SystemMsg) {
  const wording = words[body.code] as Wording<Body> | undefined;
  return wording ? wording(group, body, ts) : body.code;
}
