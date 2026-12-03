<script lang="ts">
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { href } from '../../lib/route.svelte';
  import Icon from '../Icon.svelte';

  /** "View current task status" beside "Open terminal": the board card of the task the AI is on,
   *  for someone who wants to watch without taking the terminal over. It only navigates, so it
   *  opens over a relay too. Without a current task it is disabled, with the reason beside it. */
  let { group, ai }: { group: Group; ai: AIMemberRow } = $props();
  const uid = $props.id();
  const current = $derived(group.task(ai.task));
</script>

<!-- The board's mark, as the board's own empty state has it: this leads to a card there. -->
{#if current}
  <a
    class="btn btn-sm status"
    href={href('board', { g: group.g, task: current.id })}
    title={`T-${current.num} · ${current.title}`}
  >
    <Icon name="list" sm /><span>{t('member.task.view')}</span>
  </a>
{:else}
  <button type="button" class="btn btn-sm status" disabled aria-describedby={`${uid}-why`}>
    <Icon name="list" sm /><span>{t('member.task.view')}</span>
  </button>
  <span id={`${uid}-why`} class="hint">{t('member.task.none')}</span>
{/if}
