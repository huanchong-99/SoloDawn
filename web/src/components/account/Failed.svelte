<script lang="ts">
  // The failure of an account call, under its actions. Alone it is one red line, its glyph at the
  // first line when the words wrap. With `hint` it is the screen's own news: an inset note on the
  // soft red, the failure in its lead words and what to do after them. `retrying`: the call is
  // tried again on its own, so the note is a neutral status with a turning glyph, not an alert.
  import { t, type Key } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import type { Busy } from './busy.svelte';

  let { busy, hint, retrying = false }: { busy: Busy; hint?: Key; retrying?: boolean } = $props();
</script>

<!-- A div, not a p: a card's own paragraphs are grey, and a failure keeps its red. -->
{#if busy.failed && hint}
  <div
    class="note failed-note"
    class:retrying
    data-tone={retrying ? undefined : 'danger'}
    role={retrying ? 'status' : 'alert'}
  >
    <Icon name={retrying ? 'loader' : 'alert'} sm />
    <span><b>{t(busy.failed)}</b> {t(hint)}</span>
  </div>
{:else if busy.failed}
  <div class="failed" role="alert"><Icon name="alert" sm /><span>{t(busy.failed)}</span></div>
{/if}

<style>
  .failed {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--danger);
    font-size: var(--fs-sm);
    line-height: 1.5;
    text-align: start;

    :global(.i) {
      flex: none;
      margin-top: 2px;
    }
  }
  .failed-note {
    width: 100%;
    text-align: start;
    animation: appear var(--dur-2) var(--ease-out);

    :global(.i) {
      flex: none;
    }
  }
  /* Tried again on its own: no fill but a dashed frame, the place the buttons will take; the
     glyph turns slowly, and the words stay calm. */
  .retrying {
    border: 1px dashed var(--line-strong);
    background: none;
  }
  .retrying :global(.i) {
    animation: failed-turn 1.2s linear infinite;
  }
  .retrying b {
    color: var(--text);
  }
  @keyframes failed-turn {
    to {
      rotate: 360deg;
    }
  }
</style>
