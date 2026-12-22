<script lang="ts">
  import { t } from '../../lib/prefs.svelte';

  /** That an AI is at work, and once nothing has come of it for a while, for how long: its CLI says
   *  nothing while the model thinks or writes one long message. The seconds are for the eye alone. */
  let { since }: { since: number } = $props();

  let now = $state(Date.now());
  $effect(() => {
    const clock = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(clock);
  });
  const seconds = $derived(Math.floor((now - since) / 1000));
  const time = $derived(
    t(seconds < 60 ? 'live.busy.sec' : 'live.busy.min')
      .replace('{m}', String(Math.floor(seconds / 60)))
      .replace('{s}', String(seconds % 60)),
  );
</script>

<p class="quiet">
  <span class="busy"></span>
  <span>
    {t('live.busy')}
    {#if seconds >= 5}<span class="time" aria-hidden="true">· {time}</span>{/if}
  </span>
</p>
{#if seconds >= 60}<p class="quiet why">{t('live.busy.long')}</p>{/if}

<style>
  .time {
    font-variant-numeric: tabular-nums;
  }
  .quiet + .quiet.why {
    min-height: 0;
    margin-top: -20px;
    padding-left: 24px;
  }
</style>
