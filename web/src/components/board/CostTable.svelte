<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { costOf, reqSet } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { ReqRow } from '../../lib/proto';
  import Avatar from '../Avatar.svelte';
  import Refusal from './Refusal.svelte';
  import Icon from '../Icon.svelte';
  import { counted, fill, refusalOf } from './view';

  /** The wake-ups of a requirement as a ghost button in its section's head, and the table it
   *  opens: one row per AI with its meeting and work wake-ups, the total, and the reminder, which
   *  the requester and admins may change (`req set`). A popover; a bottom sheet on a phone. */
  let { group, req, mayEdit }: { group: Group; req: ReqRow; mayEdit: boolean } = $props();
  const uid = $props.id();

  const narrow = new MediaQuery('max-width: 767px');
  const cost = $derived(costOf(req));
  let pop = $state<HTMLElement>();
  let dlg = $state<HTMLDialogElement>();
  let button = $state<HTMLButtonElement>();
  let editing = $state(false);
  let cap = $state(0);
  let failed = $state('');

  // What the popover opens under: the wake-ups button, or the control that asked for it.
  let anchor: HTMLElement | undefined;

  /** Opens the table; `edit` opens it with the reminder's field. `from` is the control that
   *  opens it when the wake-ups button is not drawn (no wake-up yet). */
  export async function show(edit = false, from?: HTMLElement) {
    editing = edit;
    anchor = button ?? from;
    cap = req.cap;
    if (narrow.current) dlg?.showModal();
    else pop?.showPopover();
    await tick();
    if (edit) document.getElementById(`${uid}-cap`)?.focus();
  }

  /** Under its anchor, at the anchor's left edge, kept on the screen. */
  function place(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    const { bottom, left } = anchor!.getBoundingClientRect();
    pop!.style.left = `${Math.max(8, Math.min(left, innerWidth - 328))}px`;
    pop!.style.top = `${bottom + 4}px`;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    const answer = await group.home.command(reqSet(group.g, req.id, { cap }));
    failed = refusalOf(answer);
    if (!answer.err) editing = false;
  }
</script>

{#snippet table()}
  <h3 id={`${uid}-title`}>{fill('board.cost.title', { req: `REQ-${req.num}` })}</h3>
  <table>
    <thead>
      <tr>
        <th scope="col">{t('board.cost.ai')}</th>
        <th scope="col">{t('board.cost.meet')}</th>
        <th scope="col">{t('board.cost.work')}</th>
        <th scope="col">{t('board.cost.sum')}</th>
      </tr>
    </thead>
    <tbody>
      {#each cost.rows as row (row.ai)}
        {@const ai = group.member(row.ai)}
        <tr>
          <th scope="row">
            <span class="who">
              <Avatar
                id={row.ai}
                name={group.nameOf(row.ai)}
                cli={ai?.kind === 'ai' ? ai.cli : undefined}
                size="sm"
              />
              {group.nameOf(row.ai)}
            </span>
          </th>
          <td>{row.meet}</td>
          <td>{row.work}</td>
          <td>{row.meet + row.work}</td>
        </tr>
      {/each}
    </tbody>
    <tfoot>
      <tr>
        <th scope="row">{t('board.cost.total')}</th>
        <td colspan="3">{cost.total}</td>
      </tr>
    </tfoot>
  </table>
  {#if editing}
    <form class="cap" onsubmit={save}>
      <label class="field">
        <span>{t('board.cost.cap.label')}</span>
        <input class="input" id={`${uid}-cap`} type="number" min="0" step="1" bind:value={cap} />
      </label>
      <button class="btn btn-primary" disabled={!group.home.ctl || !(cap >= 0)}>
        {t('board.cost.save')}
      </button>
    </form>
  {:else}
    <p class="remind">
      <span class="grow">
        {req.cap ? fill('board.cost.cap', { cap: req.cap }) : t('board.cost.nocap')}
      </span>
      {#if mayEdit}
        <button
          type="button"
          class="icon-btn"
          aria-label={t('board.cost.edit')}
          disabled={!group.home.ctl}
          onclick={() => void show(true)}
        >
          <Icon name="edit" sm />
        </button>
      {/if}
    </p>
  {/if}
  {#if failed}<Refusal text={failed} />{/if}
{/snippet}

<!-- With no wake-up yet there is nothing to show, but the menu's "Remind at" still opens it. -->
{#if cost.rows.length || cost.over}
  <button
    type="button"
    class="btn btn-sm btn-ghost wakes"
    class:over={cost.over}
    bind:this={button}
    aria-haspopup="dialog"
    onclick={() => void show()}
  >
    {#if cost.over}<i class="dot"></i>{/if}
    {#key cost.total}
      <span class="n">
        {cost.over ? fill('board.over', { cap: req.cap }) : counted('board.wakes', cost.total)}
      </span>
    {/key}
  </button>
{/if}
{#if narrow.current}
  <dialog class="dlg" bind:this={dlg} aria-labelledby={`${uid}-title`}>
    <div class="body">{@render table()}</div>
  </dialog>
{:else}
  <div
    class="pop"
    popover="auto"
    role="dialog"
    aria-labelledby={`${uid}-title`}
    bind:this={pop}
    onbeforetoggle={place}
  >
    {@render table()}
  </div>
{/if}

<style>
  .wakes {
    font-family: var(--font-mono);
    font-size: var(--fs-xs);
    color: var(--text-3);
  }
  .wakes.over {
    --hover: color-mix(in srgb, var(--dawn) 26%, var(--surface));
    background: var(--dawn-soft);
    color: var(--dawn-text);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dawn);
  }
  .n {
    display: inline-block;
    animation: land var(--dur-4) var(--spring);
  }
  .pop {
    position: fixed;
    inset: auto;
    width: 320px;
    margin: 0;
    padding: var(--sp-4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--raised);
    color: var(--text);
    box-shadow: var(--shadow-pop);
    transform-origin: top left;
  }
  .pop:popover-open {
    display: grid;
    gap: var(--sp-3);
    animation: popin 160ms var(--ease-out);
  }
  .body {
    display: grid;
    gap: var(--sp-3);
  }
  h3 {
    font-size: var(--fs-ui);
    font-weight: 600;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--fs-sm);
    font-variant-numeric: tabular-nums;
  }
  th,
  td {
    height: 36px;
    padding: 0 6px;
    text-align: end;
    border-bottom: 1px solid var(--line);
  }
  :is(th, td):first-child {
    padding-left: 0;
    text-align: start;
  }
  thead th {
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-weight: 500;
  }
  tbody th {
    font-weight: 500;
  }
  tfoot :is(th, td) {
    border-bottom: 0;
    font-weight: 600;
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .remind {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  .cap {
    display: flex;
    align-items: end;
    gap: var(--sp-2);
  }
  .cap .field {
    flex: 1;
  }
</style>
