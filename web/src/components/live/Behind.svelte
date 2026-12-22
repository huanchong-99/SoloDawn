<script lang="ts">
  import type { LiveWork } from '../../lib/live.svelte';
  import type { LiveStep } from '../../lib/live_shapes';
  import { t } from '../../lib/prefs.svelte';

  /** What is behind an action: the change it made, or the end of what it printed. */
  let { live, step }: { live: LiveWork; step: LiveStep } = $props();

  const detail = $derived(live.detail(step));
  $effect(() => detail.read());
  const text = $derived(detail.text.replace(/\n$/, ''));
  const signs: Record<string, string> = { '+': 'add', '-': 'del', '@': 'gap' };
  /** The lines of a change. Where lines are left out between its parts there is a gap. */
  const lines = $derived(text.split('\n').slice(text.startsWith('@@') ? 1 : 0));
</script>

<div class="behind">
  {#if step.text}<p class="what mono">{step.text}</p>{/if}
  {#if detail.state === 'failed'}
    <p class="note">
      {t('live.act.lost')}
      <button type="button" class="btn btn-sm btn-ghost" onclick={() => detail.read()}>
        {t('live.retry')}
      </button>
    </p>
  {:else if detail.state === 'gone'}
    <p class="note">{t('live.act.gone')}</p>
  {:else if detail.state !== 'ready'}
    <p class="note" role="status">{t('live.reading')}</p>
  {:else if !text}
    <p class="note">{t('live.act.quiet')}</p>
  {:else if step.act === 'edit'}
    <pre class="change"><code
        >{#each lines as line, i (i)}<span class={signs[line[0]]}
            >{line.startsWith('@@') ? '' : line}{'\n'}</span
          >{/each}</code
      ></pre>
  {:else}
    <pre>{text}</pre>
  {/if}
</div>

<style>
  .behind {
    margin: 4px 10px 6px 34px;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .what {
    margin-bottom: 6px;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .note {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-height: 30px;
    color: var(--text-3);
  }
  pre {
    max-height: 340px;
    overflow: auto;
    overscroll-behavior: contain;
    padding: 10px 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--text-2);
    font-size: var(--fs-xs);
    line-height: 1.65;
    scrollbar-width: thin;
    scrollbar-color: var(--line-strong) transparent;
  }
  .change {
    padding-inline: 0;
  }
  code {
    display: grid;
    min-width: max-content;
    font-size: inherit;
  }
  code span {
    padding-inline: 12px;
  }
  .add {
    background: var(--ok-soft);
    color: var(--text);
  }
  .del {
    background: var(--danger-soft);
    color: var(--text);
  }
  .gap {
    height: 0;
    margin: 6px 0;
    overflow: hidden;
    border-top: 1px dashed var(--line-strong);
  }
</style>
