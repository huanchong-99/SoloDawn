<script lang="ts">
  // The account of a person in a group, beside their name: "Google", "GitHub @kai-dev". None for
  // someone without one.
  import { accounts, shortLabel } from '../../lib/account';

  let { id }: { id: string } = $props();
  const known = $derived(accounts.on ? accounts.known(id) : undefined);
</script>

{#if known}
  <!-- design-pass: small account label beside a person's avatar -->
  <small class="muted account-tag">{shortLabel(known.login)}</small>
{/if}
