<script lang="ts">
  import { prefersReducedMotion } from 'svelte/motion';
  import { flip } from 'svelte/animate';
  import type { BoardGroup } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { card } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { BoardRow, MsgRow } from '../../lib/proto';
  import Icon from '../Icon.svelte';
  import EntryRow from './EntryRow.svelte';
  import TaskEntry from './TaskEntry.svelte';
  import { fill } from './view';

  /** One of the six groups of a section: its head with the count, the tasks first, the cards
   *  that wait (under Decisions), the written entries, and what was closed, folded. Done shows its
   *  newest three. `born` is when the section was opened: what arrives later comes in moving. */
  let {
    group,
    part,
    born,
    held = [],
    taskId,
  }: {
    group: Group;
    part: BoardGroup;
    born: number;
    held?: readonly BoardRow[];
    taskId?: string;
  } = $props();
  const uid = $props.id();

  let all = $state(false);
  let closed = $state(false);
  const glyph = {
    blocked: 'alert',
    questions: 'info',
    decisions: 'shield',
    claims: 'key',
    agreements: 'doc',
    done: 'check',
  } as const;
  const done = $derived(part.key === 'done');
  // Done is newest first, three of it until all are asked for.
  const tasks = $derived(done ? part.tasks.toReversed().slice(0, all ? undefined : 3) : part.tasks);
  const inOlder = $derived(done && part.tasks.slice(0, -3).some(({ task }) => task.id === taskId));
  const inClosed = $derived(part.closedTasks.some(({ task }) => task.id === taskId));
  $effect(() => {
    if (inOlder) all = true;
  });
  $effect(() => {
    if (inClosed) closed = true;
  });
  const move = $derived({ duration: prefersReducedMotion.current ? 0 : 240 });
  const live = () => Date.now() - born > 600;
  const Card = (msg: MsgRow) => card(msg.kind);
</script>

<div class="part" role="group" aria-labelledby={`${uid}-head`} data-part={part.key}>
  <h4 class="head" id={`${uid}-head`}>
    <Icon name={glyph[part.key]} sm />
    <span class="sec-title">{t(`board.group.${part.key}`)}</span>
    {#key part.count}<span class="n">{part.count}</span>{/key}
    {#if part.unapproved}
      <span class="badge">{fill('board.unapproved', { n: part.unapproved })}</span>
    {/if}
  </h4>
  <ul class="lines" id={`${uid}-lines`}>
    {#each tasks as item (item.task.id)}
      <li animate:flip={move}>
        <TaskEntry {group} {item} live={live()} selected={item.task.id === taskId} />
      </li>
    {/each}
    {#each part.cards as msg (msg.id)}
      {@const Mounted = Card(msg)}
      {#if Mounted}<li class="slot" id={`b-${msg.id}`}><Mounted {group} {msg} /></li>{/if}
    {/each}
    {#each part.entries as entry (entry.id)}
      <li animate:flip={move}><EntryRow {group} {entry} {held} live={live()} /></li>
    {/each}
  </ul>
  {#if done && part.tasks.length > 3}
    <button
      type="button"
      class="fold-btn"
      aria-expanded={all}
      aria-controls={`${uid}-lines`}
      onclick={() => (all = !all)}
    >
      <Icon name="down" sm />{fill('board.all', { n: part.tasks.length })}
    </button>
  {/if}
  {#if part.closedCount}
    <button
      type="button"
      class="fold-btn"
      aria-expanded={closed}
      aria-controls={`${uid}-closed`}
      onclick={() => (closed = !closed)}
    >
      <Icon name="down" sm />{fill('board.closed', { n: part.closedCount })}
    </button>
    {#if closed}
      <ul class="lines closed" id={`${uid}-closed`}>
        {#each part.closedTasks as item (item.task.id)}
          <li><TaskEntry {group} {item} selected={item.task.id === taskId} /></li>
        {/each}
        {#each part.closedEntries as entry (entry.id)}
          <li><EntryRow {group} {entry} {held} /></li>
        {/each}
      </ul>
    {/if}
  {/if}
</div>

<style>
  .part {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--sp-1);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    color: var(--text-3);
  }
  .head :global(.i) {
    color: var(--text-3);
  }
  .n {
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    animation: land var(--dur-4) var(--spring);
  }
  .head .badge {
    margin-left: auto;
  }
  .lines {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    padding: 0;
    list-style: none;
  }
  .lines > li + li {
    border-top: 1px solid var(--line);
  }
  .slot {
    padding: var(--sp-2) 0;
    border-top-color: transparent !important;
  }
  .closed {
    opacity: 0.85;
  }
  .fold-btn {
    position: relative;
    isolation: isolate;
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 0 var(--sp-2);
    margin-left: calc(-1 * var(--sp-2));
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  .fold-btn :global(.i) {
    color: var(--text-3);
    transform: rotate(-90deg);
    transition: transform var(--dur-2) var(--ease);
  }
  .fold-btn[aria-expanded='true'] :global(.i) {
    transform: none;
  }
  .fold-btn::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    background: var(--surface-2);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  @media (hover: hover) {
    .fold-btn:hover::before {
      opacity: 1;
    }
  }
  @media (pointer: coarse) {
    .fold-btn {
      min-height: 44px;
    }
  }
</style>
