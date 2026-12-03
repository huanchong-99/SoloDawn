<script lang="ts">
  // The account of a person in a group, beside their name: "Google", "GitHub @kai-dev". None for
  // someone without one.
  import { accounts, shortLabel } from '../../lib/account';
  import ProviderMark from './ProviderMark.svelte';

  let { id }: { id: string } = $props();
  const known = $derived(accounts.on ? accounts.known(id) : undefined);
</script>

{#if known}
  <small class="account-tag">
    <ProviderMark provider={known.login.provider} size="sm" />{shortLabel(known.login)}
  </small>
{/if}

<style>
  /* A quiet line under the name, in the name's column of the member list: the provider's
     neutral mark and its short label. */
  .account-tag {
    grid-column: 2 / -1;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    justify-self: start;
    max-width: 100%;
    margin-top: -2px;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.4;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
