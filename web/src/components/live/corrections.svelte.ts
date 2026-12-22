// What the page says of the corrections of an AI's work (contracts/live.md section 6).
import { prefersReducedMotion } from 'svelte/motion';
import { asksToCorrect, corrects, type Confirm, type Correcting } from '../../lib/confirm';
import type { Group } from '../../lib/groups.svelte';
import { correction, type Correction, type Doc } from '../../lib/live.svelte';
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

/** The document that a way leads to, of those the AI wrote: the one that is corrected, and else
 *  the last one that it changed after the correction. */
export function docOf(group: Group, { msg, change }: Way, docs: Doc[]) {
  const { n = 0 } = stateOf(group, msg);
  const about = docs.find(({ path }) => path === msg.body.at.doc);
  if (!change) return about?.path;
  const after = (doc: Doc) => doc.versions.some((step) => step.n > msg.ts && step.n < n);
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
  return { ...far, over: !['asked', 'sent', 'got'].includes(far.s) };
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
  msgs.findLast((msg) => {
    const { s, n = 0 } = stateOf(group, msg);
    if (s === 'got') return version > n;
    return ['changed', 'stopped'].includes(s) && msg.ts < version && version <= n;
  });
