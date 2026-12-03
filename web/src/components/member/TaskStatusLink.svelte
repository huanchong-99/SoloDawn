<script lang="ts">
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { href } from '../../lib/route.svelte';

  /** "View current task status" beside "Open terminal": the board card of the task the AI is on,
   *  for someone who wants to watch without taking the terminal over. It only navigates, so it
   *  opens over a relay too. Without a current task it is disabled, with the reason. */
  let { group, ai }: { group: Group; ai: AIMemberRow } = $props();
  const uid = $props.id();
  const current = $derived(group.task(ai.task));
</script>

<!-- design-pass: the button beside "Open terminal", and the reason when it is disabled. -->
{#if current}
  <a class="btn btn-sm" href={href('board', { g: group.g, task: current.id })}>
    {t('member.task.view')}
  </a>
{:else}
  <button type="button" class="btn btn-sm" disabled aria-describedby={`${uid}-why`}>
    {t('member.task.view')}
  </button>
  <span id={`${uid}-why`} class="hint">{t('member.task.none')}</span>
{/if}
