<script lang="ts">
  // The failure of an account call, in one line under its actions.
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import type { Busy } from './busy.svelte';

  let { busy }: { busy: Busy } = $props();
</script>

{#if busy.failed}
  <p class="failed" role="alert"><Icon name="alert" sm /><span>{t(busy.failed)}</span></p>
{/if}

<style>
  .failed {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--danger);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
</style>
