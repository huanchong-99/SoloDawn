<script lang="ts">
  import { atWork, costOf, label, needsYou, taskCounts, waitsFor } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { ReqRow } from '../../lib/proto';
  import Avatar from '../Avatar.svelte';
  import StageTrack from './StageTrack.svelte';
  import { counted, fill } from './view';

  /** The dashboard of the group's requirements: one row each, newest first, saying how far it
   *  is, who is at work, who must act, what waits for this person and what it cost. A row opens
   *  its section. On a phone each row is a card of three lines. */
  let { group, reqs, onopen }: { group: Group; reqs: ReqRow[]; onopen: (req: ReqRow) => void } =
    $props();
</script>

<section class="overview" aria-label={t('board.overview')}>
  <ul>
    {#each reqs as req (req.id)}
      {@const counts = taskCounts(group, req)}
      {@const workers = atWork(group, req)}
      {@const others = waitsFor(group, req)}
      {@const mine = needsYou(group, req).length}
      {@const wakes = costOf(req).total}
      <li>
        <button type="button" class="req" onclick={() => onopen(req)}>
          <span class="mono num">{label(req)}</span>
          <span class="title cut">{req.title}</span>
          <span class="track"><StageTrack {group} {req} /></span>
          {#if counts.total}
            <span class="tasks">
              {counted('board.tasks', counts.total, { done: counts.done })}
            </span>
          {/if}
          <span class="people">
            {#if workers.length}
              <span class="stack">
                {#each workers.slice(0, 4) as ai (ai.id)}
                  <Avatar id={ai.id} name={ai.name} cli={ai.cli} size="sm" />
                {/each}
                {#if workers.length > 4}<small>
                    {fill('board.more', { n: workers.length - 4 })}
                  </small>{/if}
                <span class="sr">{workers.map((ai) => ai.name).join(', ')}</span>
              </span>
            {/if}
            {#each others.slice(0, 2) as who (who)}
              <span class="badge">{fill('board.waits', { who })}</span>
            {/each}
            {#if others.length > 2}<span class="badge">
                {fill('board.more', { n: others.length - 2 })}
              </span>{/if}
            {#if mine}
              <span class="badge need" data-tone="dawn">
                <i></i>{counted('board.you', mine)}
              </span>
            {/if}
            {#if wakes}<span class="mono wakes">{wakes}</span>{/if}
          </span>
        </button>
      </li>
    {/each}
  </ul>
</section>

<style>
  .overview {
    container-type: inline-size;
  }
  .overview ul {
    padding: 0;
    list-style: none;
    border: 1px solid var(--line);
    border-radius: var(--r-lg);
    background: var(--surface);
    overflow: hidden;
  }
  /* A row of 52 px; hairlines inset 16 px, as the grouped lists of the settings. */
  li + li .req::after {
    content: '';
    position: absolute;
    top: 0;
    left: var(--sp-4);
    right: 0;
    height: 1px;
    background: var(--line);
  }
  .req {
    position: relative;
    isolation: isolate;
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    width: 100%;
    min-height: 52px;
    padding: 0 var(--sp-4);
    border: 0;
    background: none;
    color: var(--text);
    text-align: start;
  }
  .req::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    background: var(--surface-2);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  @media (hover: hover) {
    .req:hover::before {
      opacity: 1;
    }
  }
  .req:focus-visible {
    outline: var(--focus);
    outline-offset: -3px;
  }
  .num {
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  .title {
    flex: 1;
    min-width: 12ch;
    font-size: var(--fs-md);
    font-weight: 500;
  }
  .track {
    flex: none;
    width: 136px;
  }
  .tasks,
  .wakes {
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-variant-numeric: tabular-nums;
  }
  .people {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }
  .stack {
    display: inline-flex;
    align-items: center;
  }
  .stack > :global(.av + .av) {
    margin-left: -4px;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .stack small {
    margin-left: 4px;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .need i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dawn);
  }
  /* In a narrow column the title keeps its line and the rest goes under it. */
  @container (max-width: 760px) {
    .req {
      flex-wrap: wrap;
      row-gap: 6px;
      padding-block: 10px;
    }
    .title {
      flex-basis: calc(100% - 64px);
    }
    .track {
      margin-left: 48px;
    }
  }
  /* On a phone a row is a card of three lines: the number and title; the track and the tasks;
     the people and the pills. */
  @media (max-width: 767px) {
    .req {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto;
      gap: 8px var(--sp-2);
      padding-block: 12px;
    }
    .title {
      grid-column: 2 / -1;
    }
    .track {
      grid-column: 1 / 3;
      width: auto;
      margin-left: 0;
    }
    .people {
      grid-column: 1 / -1;
      flex-wrap: wrap;
    }
  }
</style>
