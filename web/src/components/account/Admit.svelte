<script lang="ts">
  // A computer of the account took this browser back by its own key (the recovery link of
  // `solodawn pair-browser`): once that pairing is ready, the browser is in, with no number to
  // confirm. Asked once; a failure is said in one line and lets a later change ask again.
  import { accounts } from '../../lib/account';
  import type { PairingSession } from '../../lib/onboard.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';

  let { session }: { session: Pick<PairingSession, 'role' | 'stage'> } = $props();
  const busy = new Busy();
  let asked = false;

  $effect(() => {
    if (asked || !accounts.on || accounts.state.phase === 'in') return;
    if (session.role !== 'b' || session.stage !== 'ready') return;
    asked = true;
    void busy.run(() => accounts.admitted()).then((done) => (asked = done));
  });
</script>

<Failed {busy} />
