<script lang="ts">
  import type { Candidate, Draft } from '../../lib/members';
  import { accountLabel, accounts } from '../../lib/onboard.svelte';
  import { t } from '../../lib/prefs.svelte';

  let { candidate, draft = $bindable() }: { candidate: Candidate | undefined; draft: Draft } =
    $props();
</script>

{#if candidate?.agent === 'external'}
  <label class="field">
    <span>{t('member.account')}</span>
    <select class="input" bind:value={draft.account} required>
      <option value="" disabled selected>{t('external.account.choose')}</option>
      {#each accounts as account (account)}
        <option value={account}>{accountLabel(account)}</option>
      {/each}
    </select>
  </label>
  <label class="field">
    <span>{t('external.tool.label')}</span>
    <input class="input" bind:value={draft.tool} pattern={'[^\\p{Cc}]{0,32}'} />
    <small class="hint">{t('external.tool.hint')}</small>
  </label>
{/if}
