<script lang="ts">
  import type { Correcting } from '../../lib/confirm';
  import type { Group } from '../../lib/groups.svelte';
  import { correction } from '../../lib/live.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { leads, saysFar } from './corrections.svelte';

  /** How far an AI is with a correction. With `on` it leads to what the AI changed; `brief` it is
   *  its glyph alone, the words kept for a screen reader. */
  let {
    group,
    msg,
    on = false,
    brief = false,
  }: { group: Group; msg: Correcting; on?: boolean; brief?: boolean } = $props();
  const far = $derived(correction(group, msg)!);
  const says = $derived(saysFar(group, far));
</script>

<span class="far" class:you={says.you} data-s={far.s}>
  {#key says.text}
    <span class="says">
      {#if says.icon}<Icon name={says.icon} sm />{:else}<i></i>{/if}<span class:sr={brief}>
        {says.text}
      </span>
    </span>
  {/key}
  {#if on && ['changing', 'changed'].includes(far.s)}
    <a {...leads(group, msg, true)}>{t('live.fix.see')}</a>
  {/if}
</span>

<style>
  .far {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 8px;
    min-width: 0;
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
    line-height: 1.4;
  }
  .says {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    min-width: 0;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .says :global(.i) {
    flex: none;
    width: 13px;
    height: 13px;
    stroke-width: 2;
  }
  i {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
  }
  [data-s='got'],
  [data-s='changing'] {
    color: var(--sky);
  }
  :is([data-s='got'], [data-s='changing']) i {
    animation: pulse 1.2s ease-in-out infinite;
  }
  [data-s='changed'] {
    color: var(--ok);
  }
  .you {
    color: var(--dawn-text);
  }
</style>
