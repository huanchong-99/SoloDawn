<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { label, put, type BoardKind } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { BoardRow } from '../../lib/proto';
  import Icon from '../Icon.svelte';
  import { fill, partAis, refusalOf, roomLeft } from './view';
  import Refusal from './Refusal.svelte';

  /** Writes a new entry of a requirement (`req`), or a new version of `entry`: the kind, the text
   *  with the room left, whom a question asks and what a claim takes. In place under the entries,
   *  a bottom sheet on a phone. A refusal keeps the form open with its text. */
  let {
    group,
    req,
    entry,
    onclose,
  }: { group: Group; req: string; entry?: BoardRow; onclose: () => void } = $props();
  const uid = $props.id();

  const kinds = ['agreement', 'decision', 'question', 'claim'] as const;
  const narrow = new MediaQuery('max-width: 767px');
  let kind = $state<BoardKind>(untrack(() => (entry?.kind as BoardKind) ?? 'agreement'));
  let text = $state(untrack(() => entry?.text ?? ''));
  let what = $state(untrack(() => entry?.what ?? ''));
  let to = $state<string[]>(untrack(() => [...(entry?.to ?? [])]));
  let busy = $state(false);
  let refusal = $state('');
  let dlg = $state<HTMLDialogElement>();
  let field = $state<HTMLTextAreaElement>();

  const left = $derived(roomLeft(kind, text));
  const ais = $derived(partAis(group, req));
  const ready = $derived(
    Boolean(group.home.ctl) &&
      !busy &&
      text.trim() !== '' &&
      left >= 0 &&
      (kind !== 'claim' || what.trim() !== ''),
  );

  onMount(() => field?.focus());
  // A sheet on a phone, also when the width crosses 768 px while the form is open.
  $effect(() => {
    if (narrow.current && dlg && !dlg.open) dlg.showModal();
  });

  const toggle = (id: string) =>
    (to = to.includes(id) ? to.filter((each) => each !== id) : [...to, id]);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!ready) return;
    busy = true;
    refusal = '';
    const answer = await group.home.command(
      put(group.g, {
        id: entry?.id,
        req,
        kind,
        text: text.trim(),
        refs: entry?.refs,
        named: kind === 'question' || entry ? to : [],
        task: entry?.task,
        what: kind === 'claim' ? what.trim() : undefined,
      }),
    );
    busy = false;
    refusal = refusalOf(answer);
    if (!answer.err) onclose();
  }
</script>

{#snippet form()}
  <form class="write" onsubmit={submit} aria-labelledby={`${uid}-title`}>
    <h3 id={`${uid}-title`} class="sr">
      {entry ? fill('board.form.edit', { entry: label(entry) }) : t('board.form.title')}
    </h3>
    {#if !entry}
      <div
        class="seg"
        role="radiogroup"
        aria-label={t('board.form.kind')}
        style:--at={kinds.indexOf(kind as 'claim')}
      >
        {#each kinds as each (each)}
          <label>
            <input type="radio" name={`${uid}-kind`} value={each} bind:group={kind} />
            {t(`board.kind.${each}`)}
          </label>
        {/each}
      </div>
    {/if}
    <label class="field">
      <span class="row">
        <span class="grow">{t('board.form.text')}</span>
        <small class="left" class:over={left < 0}>
          {fill('board.form.left', { n: left })}
        </small>
      </span>
      <textarea
        class="input"
        rows="3"
        bind:this={field}
        bind:value={text}
        aria-invalid={left < 0 || Boolean(refusal)}
        aria-describedby={refusal ? `${uid}-refusal` : undefined}></textarea>
    </label>
    {#if kind === 'claim' && !entry}
      <label class="field">
        <span>{t('board.form.what')}</span>
        <input
          class="input mono"
          maxlength="200"
          bind:value={what}
          placeholder={t('board.form.what.hint')}
        />
      </label>
    {/if}
    {#if kind === 'question' && ais.length}
      <div class="field" role="group" aria-labelledby={`${uid}-to`}>
        <span id={`${uid}-to`}>{t('board.form.to')}</span>
        <div class="ais">
          {#each ais as ai (ai.id)}
            <button
              type="button"
              class="btn btn-sm toggle"
              aria-pressed={to.includes(ai.id)}
              onclick={() => toggle(ai.id)}
            >
              {#if to.includes(ai.id)}<Icon name="check" sm />{/if}{ai.name}
            </button>
          {/each}
        </div>
      </div>
    {/if}
    {#if refusal}
      <Refusal text={refusal} id={`${uid}-refusal`} />
    {/if}
    <footer class="row">
      <button class="btn btn-primary" disabled={!ready}>
        {t(entry ? 'board.form.save' : 'board.form.send')}
      </button>
      <button type="button" class="btn btn-ghost" onclick={onclose}>{t('board.op.cancel')}</button>
    </footer>
  </form>
{/snippet}

{#if narrow.current}
  <dialog class="dlg" bind:this={dlg} aria-labelledby={`${uid}-title`} {onclose}>
    {@render form()}
  </dialog>
{:else}
  <div class="in-place">{@render form()}</div>
{/if}

<style>
  .in-place {
    padding: var(--sp-4);
    border: 1px solid var(--line);
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: var(--shadow-1);
    animation:
      popin 160ms var(--ease-out),
      appear var(--dur-2) var(--ease-out);
    transform-origin: top center;
  }
  .write {
    display: grid;
    gap: var(--sp-4);
  }
  .seg {
    justify-self: start;
  }
  .left {
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
  }
  .left.over {
    color: var(--danger);
  }
  .ais {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .toggle[aria-pressed='true'] {
    border-color: var(--sky);
    background: var(--sky-soft);
  }
  footer {
    gap: var(--sp-2);
  }
  @media (max-width: 767px) {
    .seg {
      justify-self: stretch;
    }
  }
</style>
