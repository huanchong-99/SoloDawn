<script lang="ts">
  import type { TextAt } from '../../lib/live_shapes';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  /** The words that a correction is about and the path of the document they stand in, both whole:
   *  the AI gets them so, and its owner agrees to what is shown. */
  let { at }: { at: TextAt } = $props();
</script>

<span class="quote">
  {#if at.doc}<strong><Icon name="doc" sm />{at.doc}</strong>{/if}
  {t('live.quote').replace('{quote}', () => at.quote)}
</span>

<style>
  .quote {
    display: block;
    color: var(--text-2);
    font-size: var(--fs-sm);
    font-weight: 400;
    line-height: 1.55;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  strong {
    margin-right: 6px;
    color: var(--text);
    font-weight: 500;
  }
  strong :global(.i) {
    width: 14px;
    height: 14px;
    margin-right: 4px;
    color: var(--text-3);
    vertical-align: -2px;
  }
</style>
