<script lang="ts">
  // On the official service every page but onboarding (where the login is) and an invitation
  // link waits until this browser is logged in and confirmed.
  import { accounts, gated } from '../../lib/account';
  import { href, route } from '../../lib/route.svelte';

  $effect(() => {
    if (gated(accounts.on, accounts.state.phase, route.page)) location.hash = href('onboarding');
  });
</script>
