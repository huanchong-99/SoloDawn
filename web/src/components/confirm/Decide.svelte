<script lang="ts">
  import type { Confirm } from '../../lib/confirm';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';

  /** The two answers of the person whom a confirm card asks. */
  let { group, msg, yes, no }: { group: Group; msg: Confirm; yes: string; no: string } = $props();
  let foot = $state<HTMLElement>();
  let busy = $state(false);
  let failed = $state('');

  // The buttons go with the answer, so the focus moves to what they stand in.
  async function decide(action: 'confirm' | 'deny') {
    const card = foot!.closest<HTMLElement>('section, article')!;
    card.tabIndex = -1;
    card.focus({ preventScroll: true });
    busy = true;
    failed = '';
    const answer = await group.home.command({ t: 'act', g: group.g, msg: msg.id, action });
    busy = false;
    if (answer.err) failed = answer.err.code;
  }
</script>

<footer class="card-foot" bind:this={foot}>
  <button
    type="button"
    class="btn btn-dawn"
    disabled={busy || !group.home.ctl}
    onclick={() => decide('confirm')}
  >
    <Icon name="check" sm /><span>{yes}</span>
  </button>
  <button
    type="button"
    class="btn"
    disabled={busy || !group.home.ctl}
    onclick={() => decide('deny')}
  >
    {no}
  </button>
  {#if !group.home.ctl}<span class="hint">{t('confirm.offline')}</span>{/if}
</footer>
{#if failed}<Failure code={failed} />{/if}
