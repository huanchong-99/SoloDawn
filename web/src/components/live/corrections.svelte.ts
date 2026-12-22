// What the page says of the corrections of an AI's work (contracts/live.md section 6).
import { prefersReducedMotion } from 'svelte/motion';
import { asksToCorrect, corrects, type Confirm, type Correcting } from '../../lib/confirm';
import type { Group } from '../../lib/groups.svelte';
import { correction, type Correction, type Doc, type Work } from '../../lib/live.svelte';
import { t, type Key } from '../../lib/prefs.svelte';
import type { AIMemberRow, MsgRow } from '../../lib/proto';
import { href } from '../../lib/route.svelte';
import type { IconName } from '../Icon.svelte';

/** The corrections of an AI that the group holds, oldest first. */
export const correctionsOf = (group: Group, ai: string) =>
  group.main.filter(corrects).filter(({ mentions }) => mentions[0] === ai);

/** A main line in which a correction and the question put to the AI's owner are one entry. */
export const asOne = (group: Group, msgs: MsgRow[]) =>
  msgs.filter((msg) => !asksToCorrect(group, msg));

/** Whether an AI does what this person says only when its owner agrees
 *  (contracts/step-2/confirm.md section 2). */
export function needsWord({ me, home }: Group, { user, account, allow }: AIMemberRow) {
  const mine = me?.user ?? home.me.user;
  return user !== mine && !(account === 'api_key' && allow.includes(mine));
}

/** The yes of an owner whose AI somebody wants to correct. */
export const letsDo = (group: Group, { body }: Confirm) =>
  t('live.fix.yes').replace('{ai}', () => group.nameOf(body.ai));

/** The glyph of each state; an AI at work has a dot that breathes instead. */
const glyphs: Partial<Record<Correction['s'], IconName>> = {
  asked: 'clock',
  denied: 'x',
  expired: 'x',
  sent: 'send',
  changed: 'check',
  answered: 'chat',
  stopped: 'alert',
};

/** How far an AI is with a correction, in words. `you`: it waits for the person who reads this. */
export function saysFar(group: Group, { s, ai, card }: Correction) {
  const me = group.home.me.user;
  const you = s === 'asked' && card!.body.to.includes(me);
  const refused = s === 'denied' && (card!.state as { by?: string }).by === group.me?.id;
  const text = t(`live.fix.${s}${you || refused ? '.you' : ''}` as Key)
    .replace('{owner}', () => group.personName(card!.body.to[0]) ?? t('chat.gone'))
    .replace('{ai}', () => group.nameOf(ai));
  return { text, you, icon: you ? undefined : glyphs[s] };
}

/** Where a person asked to be taken in the live work: to the words of a correction, or to what the
 *  AI changed after it. */
export interface Way {
  msg: Correcting;
  change: boolean;
}
class Going {
  /** The way asked for, until the part of the page that shows the place has gone there. */
  to = $state.raw<Way>();
  /** The correction whose place is lit for a moment after that. */
  lit = $state.raw<string>();
}
export const going = new Going();

/** Which steps came of a correction, by their numbers: those after the AI got it, until the turn
 *  in which it did was over. Where the step that gave it is not held, the words that are corrected
 *  stand for it: they came before. */
function cameOf(group: Group, msg: Correcting) {
  const { from = msg.body.at.n, n, over } = stateOf(group, msg);
  return (step: number) => n !== undefined && step > from && !(over && step > n);
}

/** The document that a way leads to, of those the AI wrote: the one that is corrected, and else
 *  the last one that it changed after the correction. */
export function docOf(group: Group, { msg, change }: Way, docs: Doc[]) {
  const about = docs.find(({ path }) => path === msg.body.at.doc);
  if (!change) return about?.path;
  const came = cameOf(group, msg);
  const after = (doc: Doc) => doc.versions.some(({ n }) => came(n));
  return (about && after(about) ? about : docs.find(after))?.path;
}

/** The link that takes a person there, from wherever the correction is shown. */
export function leads(group: Group, msg: Correcting, change = false) {
  return {
    href: href('live', { g: group.g, ai: msg.mentions[0] }),
    onclick: () => void (going.to = { msg, change }),
  };
}

/** Goes to a place, and lights up the marks of the correction for a moment. */
export function arrive(msg: Correcting, place?: Element) {
  going.to = undefined;
  going.lit = msg.id;
  setTimeout(() => (going.lit = undefined), 1600);
  const behavior = prefersReducedMotion.current ? 'auto' : 'smooth';
  place?.scrollIntoView({ block: 'center', behavior });
}

/** How far a correction is, and whether it is over: nothing more comes of it by itself. */
export function stateOf(group: Group, msg: Correcting) {
  const far = correction(group, msg)!;
  return { ...far, over: !['asked', 'sent', 'got', 'changing'].includes(far.s) };
}

/** A correction, and the number of the step after which it stands in the process. */
export interface Told {
  msg: Correcting;
  n: number;
}

/** Where a turn that ended at a step, and whose beginning is not held, stands: before all steps that
 *  are, when it ended among them. */
const began = ({ steps, paging }: Work, n: number) =>
  paging.more && n <= (steps.at(-1)?.n ?? 0) ? 0 : n;

/** Where a correction stands in a work: where the AI got it, and until it does at the end. One that
 *  the AI will not get stands by the words it is about. Steps are compared with steps alone: the
 *  time of the message is that of another computer. */
function placeIn(work: Work, group: Group, msg: Correcting) {
  const { over, n, from } = stateOf(group, msg);
  if (n === undefined) return over ? msg.body.at.n : Infinity;
  return work.steps.find((step) => step.msg === msg.id)?.n ?? from ?? began(work, n);
}

/** The corrections in a work, of one task when it is that of one, but for those that stand among
 *  older steps than are held: they come with these. */
export function toldIn(group: Group, ai: string, work: Work, task?: string): Told[] {
  const first = work.paging.more ? (work.steps.at(0)?.n ?? 0) : 0;
  return correctionsOf(group, ai)
    .filter(({ re }) => !task || re === task)
    .map((msg) => ({ msg, n: placeIn(work, group, msg) }))
    .filter(({ n }) => n >= first)
    .sort((a, b) => a.n - b.n);
}

/** The corrections that a version of a document still shows: those that are not over, and those
 *  that were when no newer version had come. */
export const shownIn = (group: Group, msgs: Correcting[], path: string, version: number) =>
  msgs.filter((msg) => {
    const { over, n } = stateOf(group, msg);
    return msg.body.at.doc === path && !(over && version > (n ?? msg.body.at.n));
  });

/** The correction that a version of a document was written after: what its changes are for. */
export const causeOf = (group: Group, msgs: Correcting[], version: number) =>
  msgs.findLast((msg) => cameOf(group, msg)(version));
