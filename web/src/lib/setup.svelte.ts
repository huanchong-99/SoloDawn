// External AI names queued in the create-group dialog so their setup opens as soon as the new
// group's chat mounts (`PendingSetup.svelte`).

const queued = $state<Record<string, string[]>>({});

/** Records the external AI names added while creating group `g`; an empty list stores nothing. */
export function queueSetup(g: string, names: readonly string[]) {
  if (!names.length) return;
  queued[g] = [...names];
}

/** Returns and clears the queued external AI names for group `g`. */
export function takeSetup(g: string): string[] {
  const names = queued[g] ?? [];
  delete queued[g];
  return names;
}
