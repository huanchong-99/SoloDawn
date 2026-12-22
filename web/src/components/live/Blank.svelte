<script lang="ts">
  import { t } from '../../lib/prefs.svelte';
  import Icon, { type IconName } from '../Icon.svelte';

  /** A quiet word where there is nothing to show, and why. */
  let {
    icon,
    title,
    body,
    onretry,
  }: { icon: IconName; title: string; body?: string; onretry?: () => void } = $props();
</script>

<div class="blank" role="status">
  <span class="blank-mark"><Icon name={icon} /></span>
  <h3>{title}</h3>
  {#if body}<p>{body}</p>{/if}
  {#if onretry}
    <button type="button" class="btn btn-sm" onclick={onretry}>{t('live.retry')}</button>
  {/if}
</div>

<style>
  .blank {
    padding: clamp(48px, 14vh, 120px) var(--sp-6) var(--sp-6);
    animation: appear var(--dur-3) var(--ease-out);
  }
  p {
    max-width: 44ch;
    text-wrap: balance;
  }
</style>
