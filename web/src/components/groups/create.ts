// What the create-group dialog works out beside its form: how many AIs a computer may still take,
// whether the chosen AIs are on more than one computer, and the shared repository of such a group.
import type { Home } from '../../lib/groups.svelte';
import { preference } from '../../lib/prefs.svelte';

/** Whether `home` already runs as many of the chosen AIs as it may run at once: `max`, the
 *  `max_open` of its `host.info`. External AIs run elsewhere and are not counted. */
export const full = (
  chosen: readonly { home: Home; external: boolean }[],
  home: Home,
  max: number,
): boolean => chosen.filter((ai) => ai.home === home && !ai.external).length >= max;

/** Whether the chosen AIs are on two or more computers. */
export const crossComputer = (chosen: readonly { home: Home }[]): boolean =>
  new Set(chosen.map((ai) => ai.home)).size > 1;

/** Whether this browser created a group across computers before: after the first, the dialog
 *  shows only the field and a one-line hint. */
export const crossGuide = preference('cross-group-guide', ['new', 'seen'], 'new');

/** Sets the shared repository of the group `g` that `home` just made (`group set`): the refusal
 *  code, or an empty string. */
export async function shareRepo(home: Home, g: string, repo: string): Promise<string> {
  const answer = await home.command({ t: 'group', g, op: 'set', repo });
  return answer.err ? answer.err.code : '';
}
