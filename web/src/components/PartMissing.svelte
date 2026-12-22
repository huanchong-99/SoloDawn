<script lang="ts">
  import { t } from '../lib/prefs.svelte';
  import Icon from './Icon.svelte';

  /** Stands in the place of a part that the client loads when it is first opened (`import()`) and
   *  that did not come. The browser gives one error for a file that an update of the server took
   *  away and for a lost network, so the words name both. The page never reloads by itself: what
   *  the person is typing would be lost. */
</script>

<div class="blank" role="alert">
  <span class="blank-mark"><Icon name="alert" /></span>
  <p>{t('app.part')}</p>
  <button type="button" class="btn btn-sm" onclick={() => location.reload()}>
    {t('app.part.reload')}
  </button>
</div>

<style>
  .blank {
    align-content: start;
    height: 100%;
    padding: clamp(48px, 14vh, 120px) var(--sp-6) var(--sp-6);
    overflow: auto;
  }
  p {
    max-width: 44ch;
    text-wrap: balance;
  }
</style>
