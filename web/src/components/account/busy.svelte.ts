// What an account screen is doing: whether a call to the server is under way, and what became of
// the last one that failed. A call always ends, so that a refused or lost answer never leaves a
// button disabled for good.
import { InviteCancelled, InviteUnavailable, LastDevice } from '../../lib/account';
import type { Key } from '../../lib/prefs.svelte';

/** What a call says of a refusal, by its code; any other failure has the general words. */
export type Words = Readonly<Record<string, Key>>;

function failureKey(error: unknown, words: Words): Key | undefined {
  if (error instanceof InviteCancelled) return undefined;
  if (error instanceof LastDevice) return 'account.devices.last';
  if (error instanceof InviteUnavailable) return 'account.received.unavailable';
  return words[(error as { code?: string }).code!] ?? 'account.failed';
}

export class Busy {
  on = $state(false);
  /** The words of the last failure, until the next call. */
  failed = $state<Key>();

  /** Runs `work`, whose refusals `words` says; true when it did not throw. */
  async run(work: () => Promise<unknown>, words: Words = {}) {
    this.on = true;
    this.failed = undefined;
    try {
      await work();
      return true;
    } catch (error) {
      this.failed = failureKey(error, words);
      return false;
    } finally {
      this.on = false;
    }
  }
}
