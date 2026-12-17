// Groups that a load of the page or a new connection reads again are not progress of the guide.
import type { Home } from '../../lib/groups.svelte';
import type { Ctl } from '../../lib/proto';

/** Tells the guide when groups arrive rather than change. On every new connection a home reads
 *  each of its groups again (`Link.online`, lib/groups.svelte.ts): until each is read on it, and
 *  in the update in which the last one is, what the rows say was there before, not a step the
 *  person just did. The announcer (`createAnnouncer`, lib/guide.svelte.ts) tells the same of a
 *  computer whose `host.info` arrives. A home that cannot be reached changes nothing. */
export function createArrivals(homes: readonly Home[]) {
  // Per home, the connection on which every group of the home has been read.
  const read = new WeakMap<Home, Ctl>();

  /** Whether the groups of `home` arrive now; records the connection once they are all read. */
  const arriving = (home: Home) => {
    const ctl = home.ctl;
    if (!ctl || read.get(home) === ctl) return false;
    if (home.groups.every((group) => group.live)) read.set(home, ctl);
    return true;
  };

  for (const home of homes) arriving(home);
  return {
    /** Whether groups arrive in this update. Every home is looked at, so that each records its
     *  connection as soon as its groups are read. */
    next: (now: readonly Home[]) => now.map(arriving).includes(true),
  };
}
