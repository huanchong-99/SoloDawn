<script lang="ts">
  // Invitations sent to this account, above the group list.
  import { accounts } from '../../lib/account';
  import { route } from '../../lib/route.svelte';
  import ReceivedCard from './ReceivedCard.svelte';

  const list = $derived(
    accounts.on && accounts.state.phase === 'in' && route.page === 'groups'
      ? accounts.state.received
      : [],
  );
</script>

{#each list as invite (invite.id)}
  <ReceivedCard {invite} />
{/each}
