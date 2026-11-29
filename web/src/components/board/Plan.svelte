<script lang="ts">
  import { planCards } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { card } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { MsgRow, ReqRow } from '../../lib/proto';
  import Icon from '../Icon.svelte';
  import { counted, fill } from './view';

  /** The top of a section: the cards of its requirement, mounted as the chat mounts them. A card
   *  that waits and a running meeting are open; the newest confirmed brief is one line that opens
   *  to the whole card; older cards are folded under "Earlier". `empty`: nothing is written yet. */
  let { group, req, empty }: { group: Group; req: ReqRow; empty: boolean } = $props();
  const uid = $props.id();

  const plan = $derived(planCards(group, req));
  const brief = $derived(
    plan.confirmedBrief?.kind === 'brief' && plan.confirmedBrief.state?.status === 'confirmed'
      ? plan.confirmedBrief
      : undefined,
  );
  let full = $state(false);
  let earlier = $state(false);

  const by = (id: string) => group.member(id)?.name ?? group.personName(id) ?? group.nameOf(id);
</script>

{#snippet mounted(msg: MsgRow)}
  {@const Card = card(msg.kind)}
  {#if Card}<div class="slot" id={`b-${msg.id}`}><Card {group} {msg} /></div>{/if}
{/snippet}

<div class="plan">
  {#each plan.waiting as msg (msg.id)}{@render mounted(msg)}{/each}
  {#if plan.activeMeeting}{@render mounted(plan.activeMeeting)}{/if}
  {#if req.stage === 'offered' && empty}
    <p class="nothing">{t('board.plan.nothing')}</p>
  {/if}
  {#if brief && brief.state?.status === 'confirmed'}
    <button
      type="button"
      class="line"
      aria-expanded={full}
      aria-controls={`${uid}-brief`}
      onclick={() => (full = !full)}
    >
      <Icon name="doc" sm />
      <span class="grow cut">
        {fill('board.plan.confirmed', {
          who: by(brief.state.by),
          tasks: counted('board.plan.tasks', brief.body.tasks.length),
          agreements: counted('board.plan.agreements', brief.body.agreements?.length ?? 0),
          criteria: counted('board.plan.criteria', brief.body.criteria.length),
        })}
      </span>
      <Icon name="down" sm />
    </button>
    {#if full}<div class="open" id={`${uid}-brief`}>{@render mounted(brief)}</div>{/if}
  {/if}
  {#if plan.earlier.length}
    <button
      type="button"
      class="line quiet"
      aria-expanded={earlier}
      aria-controls={`${uid}-earlier`}
      onclick={() => (earlier = !earlier)}
    >
      <Icon name="clock" sm />
      <span class="grow">{fill('board.plan.earlier', { n: plan.earlier.length })}</span>
      <Icon name="down" sm />
    </button>
    {#if earlier}
      <div class="open" id={`${uid}-earlier`}>
        {#each plan.earlier as msg (msg.id)}{@render mounted(msg)}{/each}
      </div>
    {/if}
  {/if}
</div>

<style>
  .plan {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--sp-3);
  }
  .plan:empty {
    display: none;
  }
  .slot {
    max-width: var(--card-w);
  }
  .nothing {
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  /* The plan folded to one line: a quiet inset row that opens to the brief card. */
  .line {
    position: relative;
    isolation: isolate;
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-height: 44px;
    padding: 0 var(--sp-3);
    border: 0;
    border-radius: var(--r-md);
    background: var(--surface-2);
    color: var(--text);
    font-size: var(--fs-sm);
    text-align: start;
  }
  .line.quiet {
    background: none;
    color: var(--text-2);
    min-height: 36px;
  }
  .line :global(.i) {
    flex: none;
    color: var(--text-3);
  }
  .line :global(.i:last-child) {
    transform: rotate(-90deg);
    transition: transform var(--dur-2) var(--ease);
  }
  .line[aria-expanded='true'] :global(.i:last-child) {
    transform: none;
  }
  .line::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    background: var(--surface-3);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  @media (hover: hover) {
    .line:hover::before {
      opacity: 1;
    }
  }
  .open {
    display: grid;
    gap: var(--sp-3);
    transform-origin: top center;
    animation:
      popin 160ms var(--ease-out),
      appear 160ms var(--ease-out);
  }
</style>
