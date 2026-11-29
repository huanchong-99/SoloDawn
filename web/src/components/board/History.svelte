<script lang="ts">
  import { onMount } from 'svelte';
  import { label, put } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import type { BoardRow, RevRow } from '../../lib/proto';
  import { clock } from '../../lib/when';
  import Failure from '../Failure.svelte';
  import Refusal from './Refusal.svelte';
  import { diffWords, fill, refusalOf } from './view';

  /** The versions of one entry, newest first, each with the words that came and went since the
   *  one before it (`fetch` kind `rev`). Whoever may change the entry can restore a version: an
   *  ordinary write of its text. A dialog, a bottom sheet on a phone. */
  let {
    group,
    entry,
    mayRestore,
    onclose,
  }: { group: Group; entry: BoardRow; mayRestore: boolean; onclose: () => void } = $props();
  const uid = $props.id();

  let dlg = $state<HTMLDialogElement>();
  let versions = $state<RevRow[]>();
  let failed = $state('');
  let refused = $state('');

  async function load() {
    failed = '';
    versions = undefined;
    try {
      versions = await group.versions(entry.id);
    } catch (error) {
      failed = (error as { code?: string }).code ?? 'other';
    }
  }

  onMount(() => {
    dlg!.showModal();
    void load();
  });

  async function restore(rev: RevRow) {
    const answer = await group.home.command(
      put(group.g, {
        id: entry.id,
        req: entry.req,
        kind: entry.kind as 'claim',
        text: rev.text,
        refs: entry.refs,
        named: entry.to,
        task: entry.task,
        what: entry.what,
      }),
    );
    refused = refusalOf(answer);
    if (!answer.err) dlg!.close();
  }
</script>

<dialog class="dlg" bind:this={dlg} aria-labelledby={`${uid}-title`} {onclose}>
  <div class="body">
    <h2 id={`${uid}-title`}>{fill('board.history.title', { entry: label(entry) })}</h2>
    {#if failed}
      <div class="state">
        <Failure code={failed} />
        <button type="button" class="btn btn-sm" onclick={() => void load()}>
          {t('board.retry')}
        </button>
      </div>
    {:else if !versions}
      <p class="state loading" role="status">{t('board.loading')}</p>
    {:else}
      <ol class="revs">
        {#each versions as rev, i (rev.id)}
          {@const before = versions[i + 1]}
          <li>
            <p class="head">
              <b class="mono">v{rev.n}</b> · {group.nameOf(rev.by)} ·
              <time datetime={new Date(rev.ts).toISOString()}>{clock(rev.ts, prefs.lang)}</time>
            </p>
            <p class="text">
              {#if before}
                {#each diffWords(before.text, rev.text) as piece, k (k)}
                  {#if piece.op === 'add'}
                    <ins><span class="sr">{t('board.history.added')}</span>+{piece.text}</ins>
                  {:else if piece.op === 'del'}
                    <del><span class="sr">{t('board.history.removed')}</span>{piece.text}</del>
                  {:else}{piece.text}{/if}
                {/each}
              {:else}{rev.text}{/if}
            </p>
            {#if mayRestore && i > 0}
              <button
                type="button"
                class="btn btn-sm"
                disabled={!group.home.ctl}
                onclick={() => void restore(rev)}
              >
                {t('board.history.restore')}
              </button>
            {/if}
          </li>
        {/each}
      </ol>
      {#if refused}<Refusal text={refused} />{/if}
    {/if}
    <footer class="row">
      <button type="button" class="btn" onclick={() => dlg!.close()}>
        {t('board.history.close')}
      </button>
    </footer>
  </div>
</dialog>

<style>
  .body {
    display: grid;
    gap: var(--sp-4);
  }
  .state {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
  }
  .loading {
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  .revs {
    display: grid;
    gap: var(--sp-4);
    padding: 0;
    list-style: none;
  }
  .revs li {
    display: grid;
    justify-items: start;
    gap: 6px;
  }
  .revs li + li {
    padding-top: var(--sp-4);
    border-top: 1px solid var(--line);
  }
  .head {
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .head b {
    color: var(--text);
    font-weight: 600;
  }
  .text {
    font-size: var(--fs-ui);
    line-height: 1.6;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  /* What came is underlined on the soft green and starts with "+"; what went is struck through
     on the soft red. The marks and the words say it, not the colour alone. */
  ins {
    background: var(--ok-soft);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  del {
    background: var(--danger-soft);
    text-decoration: line-through;
  }
</style>
