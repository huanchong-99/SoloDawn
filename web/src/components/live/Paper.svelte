<script lang="ts">
  import { untrack } from 'svelte';
  import type { Group } from '../../lib/groups.svelte';
  import type { LiveWork, Work } from '../../lib/live.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { now, shortWhen } from '../../lib/when';
  import Icon from '../Icon.svelte';
  import Blank from './Blank.svelte';
  import type { Way } from './corrections.svelte';
  import type { Picking } from './picking.svelte';
  import Sheet from './Sheet.svelte';
  import { called } from './steps';

  /** The documents of an AI, one at a time: the one it changed last, until the person picks
   *  another or reads in the one that is open. */
  let {
    group,
    live,
    work,
    writer,
    task,
    picking,
    to,
  }: {
    group: Group;
    live: LiveWork;
    work: Work;
    writer: AIMemberRow;
    /** The one task whose documents are shown. */
    task?: string;
    picking: Picking;
    /** The place that a person asked for, in the document `path`. */
    to?: Way & { path: string };
  } = $props();
  const uid = $props.id();

  let held = $state<string>();
  let menu = $state<HTMLElement>();
  let button = $state<HTMLButtonElement>();
  const docs = $derived(work.docs);
  const doc = $derived(docs.find(({ path }) => path === held) ?? docs.at(0));
  /** Another document changed after the one that is open. */
  const other = $derived(doc !== docs.at(0));
  const paths = $derived(docs.map(({ path }) => path));
  const name = (path: string) => called(path, paths);

  // The menu has all of them: while it is open, the older ones are read back.
  let choosing = $state(false);
  $effect(() => {
    if (choosing && work.state === 'ready' && work.paging.ready) untrack(() => void work.older());
  });

  // A document that is written about, or that a link leads to, is the one that is open.
  const wanted = $derived(picking.open?.step.k === 'doc' ? picking.open.step.text : to?.path);
  $effect(() => {
    if (wanted) held = wanted;
  });

  /** For so long a change is one that was just made. */
  const recent = 2 * 60_000;
  const written = $derived.by(() => {
    if (!doc) return '';
    const [{ n }, before] = doc.versions;
    // One that is not here may be older than what was read, or of another task.
    const there = before || task || work.paging.more;
    if (now() - n < recent) return t(there ? 'live.doc.just' : 'live.doc.new');
    return t('live.doc.at').replace('{time}', () => shortWhen(n, now(), prefs.lang));
  });

  function place(event: ToggleEvent) {
    choosing = event.newState === 'open';
    if (!choosing) return;
    const { bottom, left } = button!.getBoundingClientRect();
    menu!.style.left = `${Math.max(12, Math.min(left, innerWidth - 292))}px`;
    menu!.style.top = `${bottom + 4}px`;
  }
  function pick(path: string) {
    held = path;
    menu!.hidePopover();
  }
</script>

<div class="paper">
  {#if doc}
    <header>
      <Icon name="doc" sm />
      {#if docs.length > 1 || work.paging.more || choosing}
        <button
          type="button"
          class="pick"
          bind:this={button}
          popovertarget={uid}
          title={doc.path}
          aria-label="{name(doc.path)} · {t('live.doc.pick')}"
        >
          <span class="cut">{name(doc.path)}</span>
          {#if other}<i class="news"></i><span class="sr">{t('live.news')}</span>{/if}
          <Icon name="down" sm />
        </button>
        <div
          class="menu"
          id={uid}
          popover="auto"
          role="group"
          aria-label={t('live.docs')}
          bind:this={menu}
          onbeforetoggle={place}
        >
          {#each docs as { path, versions } (path)}
            <button
              type="button"
              class="item"
              aria-current={path === doc.path ? 'true' : undefined}
              onclick={() => pick(path)}
            >
              <span class="cut" title={path}>{name(path)}</span>
              <small>{shortWhen(versions[0].n, now(), prefs.lang)}</small>
            </button>
          {/each}
          {#if work.paging.failed}
            <p>
              {t('live.doc.older.failed')}
              <button type="button" class="btn btn-sm btn-ghost" onclick={() => work.retry()}>
                {t('live.retry')}
              </button>
            </p>
          {:else if work.paging.busy}
            <p role="status">{t('live.doc.older')}</p>
          {/if}
        </div>
      {:else}
        <h3 class="cut" title={doc.path}>{name(doc.path)}</h3>
      {/if}
      <span class="st" data-st="ok">
        {#key written}<i></i><span class="when">{written}</span>{/key}
      </span>
    </header>
    {#key doc.path}
      <Sheet
        {group}
        {live}
        {doc}
        {writer}
        {picking}
        {to}
        held={held === doc.path}
        onhold={() => (held = doc.path)}
      />
    {/key}
  {:else if ['ready', 'silent'].includes(work.state)}
    <Blank icon="doc" title={t('live.doc.none').replace('{name}', () => writer.name)} />
  {/if}
</div>

<style>
  .paper {
    display: grid;
    grid-template: auto minmax(0, 1fr) / minmax(0, 1fr);
    min-height: 0;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: var(--shadow-1);
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    height: 43px;
    padding: 0 16px;
    border-bottom: 1px solid var(--line);
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  h3 {
    min-width: 0;
    font-size: var(--fs-sm);
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    height: 30px;
    margin-left: -6px;
    padding: 0 6px;
    border: 0;
    border-radius: 8px;
    background: none;
    font-weight: 600;
  }
  .pick:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .st {
    flex: none;
    margin-left: auto;
    white-space: nowrap;
  }
  .when {
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .menu {
    position: fixed;
    inset: auto;
    width: min(280px, calc(100vw - 24px));
    max-height: 50vh;
    overflow: auto;
    margin: 0;
    padding: 6px;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--raised-2);
    box-shadow: var(--shadow-pop);
    color: var(--text);
  }
  .menu:popover-open {
    animation: popin var(--dur-2) var(--ease-out);
  }
  .item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
    min-height: 36px;
    padding: 0 10px;
    border: 0;
    border-radius: 8px;
    background: none;
    font-size: var(--fs-sm);
    text-align: start;
  }
  .item:hover,
  .item[aria-current] {
    background: var(--surface-3);
  }
  .item[aria-current] {
    font-weight: 600;
  }
  .menu p {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 36px;
    padding: 0 10px;
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  small {
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-weight: 400;
  }
</style>
