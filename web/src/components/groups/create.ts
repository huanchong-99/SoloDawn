// What the create-group dialog works out beside its form: whether more AIs are chosen on a computer
// than it runs at once, whether the chosen AIs are on more than one computer, and the shared
// repository of such a group.
import type { Home } from '../../lib/groups.svelte';
import { preference } from '../../lib/prefs.svelte';

/** Whether more of the chosen AIs are on `home` than it runs at once: `max`, the `max_open` of its
 *  `host.info`, counts the sessions open at the same time on the whole computer, not the members
 *  it may have. The others sleep and wake in turn, so this only informs; it never blocks a choice.
 *  External AIs run elsewhere and are not counted; a computer that names no `max` has no limit. */
export const overLimit = (
  chosen: readonly { home: Home; external: boolean }[],
  home: Home,
  max: number | undefined,
): boolean =>
  max !== undefined && chosen.filter((ai) => ai.home === home && !ai.external).length > max;

/** Whether the chosen AIs are on two or more computers. */
export const crossComputer = (chosen: readonly { home: Home }[]): boolean =>
  new Set(chosen.map((ai) => ai.home)).size > 1;

/** The computers the chosen AIs are on, each once (two computers may share a name), in the order
 *  they were chosen. */
export function computersOf(
  chosen: readonly ({ device: string; hostName: string } | undefined)[],
): { device: string; name: string }[] {
  const seen = new Map<string, string>();
  for (const ai of chosen) if (ai && !seen.has(ai.device)) seen.set(ai.device, ai.hostName);
  return [...seen].map(([device, name]) => ({ device, name }));
}

/** `text` around its one `{mark}`: what stands before it and what after, so that a page can set
 *  something of its own in between. Without the mark, all of it stands before. */
export function split(text: string, mark: string): [string, string] {
  const at = text.indexOf(mark);
  return at < 0 ? [text, ''] : [text.slice(0, at), text.slice(at + mark.length)];
}

/** Whether this browser created a group across computers before: after the first, the dialog
 *  shows only the field and a one-line hint. */
export const crossGuide = preference('cross-group-guide', ['new', 'seen'], 'new');

/** Sets the shared repository of the group `g` that `home` just made (`group set`): the refusal
 *  code, or an empty string. */
export async function shareRepo(home: Home, g: string, repo: string): Promise<string> {
  const answer = await home.command({ t: 'group', g, op: 'set', repo });
  return answer.err ? answer.err.code : '';
}
