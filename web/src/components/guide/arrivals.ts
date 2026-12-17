// Groups that a load of the page or a new connection reads again are not progress of the guide.
import type { Home } from '../../lib/groups.svelte';
import type { Ctl } from '../../lib/proto';

/** Tells the guide when groups arrive rather than change. On every new connection a home reads
 *  each of its groups again (`Link.online`, lib/groups.svelte.ts): until no read of them waits for
 *  its answer, and in the update in which the last one is answered, what the rows say was there
 *  before, not a step the person just did. A read that was refused or broke off has ended too, and
 *  a group that is not being read holds nothing new: neither keeps the home arriving. The
 *  announcer (`createAnnouncer`, lib/guide.svelte.ts) tells the same of a computer whose
 *  `host.info` arrives. A home that cannot be reached changes nothing. */
export function createArrivals(homes: readonly Home[]) {
  // Per home, the connection on which no read of its groups waits any longer.
  const read = new WeakMap<Home, Ctl>();

  /** Whether the groups of `home` arrive now; records the connection once none is being read. */
  const arriving = (home: Home) => {
    const ctl = home.ctl;
    if (!ctl || read.get(home) === ctl) return false;
    if (!home.groups.some((group) => group.reading)) read.set(home, ctl);
    return true;
  };

  for (const home of homes) arriving(home);
  return {
    /** Whether groups arrive in this update. Every home is looked at, so that each records its
     *  connection as soon as no read of its groups waits. */
    next: (now: readonly Home[]) => now.map(arriving).includes(true),
  };
}
