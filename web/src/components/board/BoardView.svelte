<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { needsYou, sections } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { announcement, t } from '../../lib/prefs.svelte';
  import type { ReqRow } from '../../lib/proto';
  import Icon from '../Icon.svelte';
  import Overview from './Overview.svelte';
  import { provideTaskLink, TaskLink } from './link.svelte';
  import Section from './Section.svelte';
  import { fill, liveReqs, needWords } from './view';

  /** The board of a group in place of its main line and composer (`#/groups/<g>/board/<num>`):
   *  the overview of its requirements when it has more than one, then a section each, newest
   *  first, General last, and the archived ones folded. `num` opens that requirement. */
  let { group, num, taskId }: { group: Group; num?: string; taskId?: string } = $props();

  let region = $state<HTMLElement>();
  // Each new address hands its task to the board once (link.svelte.ts).
  const link = provideTaskLink(new TaskLink(untrack(() => taskId)));
  $effect.pre(() => {
    link.target = taskId;
  });
  const all = $derived(sections(group));
  const live = $derived(liveReqs(group));
  const held = $derived(live.length + all.archived.length > 0);
  // Ids, not rows: a row is replaced on every change of its requirement, an id only by another
  // address.
  const task = $derived(taskId ? group.task(taskId) : undefined);
  const taskReq = $derived(task ? task.req || group.g : undefined);
  const wantedId = $derived(
    taskReq ?? all.open.concat(all.archived).find((req) => String(req.num) === num)?.id,
  );
  const firstId = $derived(wantedId ?? live[0]?.id);
  let opened = $state(new Set<string>());
  let archivedOpen = $state(false);
  let chosen = false;

  // One section is open at first: the one the address names, else the newest that is not archived.
  $effect(() => {
    if (!firstId || untrack(() => chosen)) return;
    chosen = true;
    opened = new Set([firstId]);
  });
  // The requirement the address names opens and comes into view, then and at a later address.
  $effect(() => {
    const id = wantedId;
    if (id) untrack(() => void reveal(id, id !== taskReq));
  });

  // The board takes the focus when it opens, so that the keys scroll it.
  $effect(() => region?.focus({ preventScroll: true }));

  // The live region says what newly waits for this person, and nothing else.
  let seen: Set<string> | undefined;
  $effect(() => {
    const now = live.flatMap((req) => needsYou(group, req).map((msg) => ({ req, msg })));
    const fresh = seen ? now.filter(({ msg }) => !seen!.has(msg.id)) : [];
    seen = new Set(now.map(({ msg }) => msg.id));
    if (fresh.length) {
      announcement.text = fresh.map(({ req, msg }) => needWords(group, req, msg)).join('. ');
    }
  });

  function toggle(req: ReqRow) {
    const next = new Set(opened);
    if (!next.delete(req.id)) next.add(req.id);
    opened = next;
  }

  async function reveal(id: string, scroll = true) {
    if (all.archived.some((req) => req.id === id)) archivedOpen = true;
    opened = new Set([...opened, id]);
    if (scroll) {
      await tick();
      document.getElementById(`req-${id}`)?.scrollIntoView({ block: 'start' });
    }
  }
</script>

<div class="board" bind:this={region} tabindex="-1" role="region" aria-label={t('board.label')}>
  <div class="column">
    {#if !held && !group.live}
      <p class="loading" role="status">{t('board.loading')}</p>
    {:else if !held}
      <div class="blank">
        <span class="blank-mark"><Icon name="list" /></span>
        <h3>{t('board.empty.title')}</h3>
        <p>{t('board.empty.body')}</p>
      </div>
    {:else}
      {#if all.open.length > 1}
        <Overview {group} reqs={all.open} onopen={(req) => void reveal(req.id)} />
      {/if}
      <div class="sections">
        {#each live as req (req.id)}
          <Section
            {group}
            {req}
            taskId={link.target}
            open={opened.has(req.id)}
            ontoggle={() => toggle(req)}
          />
        {/each}
      </div>
      {#if all.archived.length}
        <button
          type="button"
          class="archived"
          aria-expanded={archivedOpen}
          aria-controls="board-archived"
          onclick={() => (archivedOpen = !archivedOpen)}
        >
          <Icon name="down" sm />{fill('board.archived', { n: all.archived.length })}
        </button>
        {#if archivedOpen}
          <div class="sections" id="board-archived">
            {#each all.archived as req (req.id)}
              <Section
                {group}
                {req}
                taskId={link.target}
                open={opened.has(req.id)}
                ontoggle={() => toggle(req)}
              />
            {/each}
          </div>
        {/if}
      {/if}
    {/if}
  </div>
</div>

<style>
  /* The board scrolls in the main column, in one column of at most 880 px. */
  .board {
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    outline: none;
  }
  .column {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--sp-6);
    width: 100%;
    max-width: calc(880px + 2 * var(--sp-6));
    margin-inline: auto;
    padding: var(--sp-5) var(--sp-6) var(--sp-12);
  }
  .loading {
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  .sections {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .archived {
    position: relative;
    isolation: isolate;
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 36px;
    padding: 0 var(--sp-2);
    margin-left: calc(-1 * var(--sp-2));
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--text-2);
    font-size: var(--fs-sm);
    font-weight: 500;
  }
  .archived :global(.i) {
    color: var(--text-3);
    transform: rotate(-90deg);
    transition: transform var(--dur-2) var(--ease);
  }
  .archived[aria-expanded='true'] :global(.i) {
    transform: none;
  }
  @media (max-width: 767px) {
    .column {
      gap: var(--sp-5);
      padding: var(--sp-4) var(--sp-4) var(--sp-12);
    }
  }
</style>
