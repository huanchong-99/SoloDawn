<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { TaskItem } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { announcement, t } from '../../lib/prefs.svelte';
  import { taskArtifact, taskBadge, taskKindBadges } from '../../lib/task';
  import Avatar from '../Avatar.svelte';
  import { changed } from '../changed';
  import { taskLink } from './link.svelte';
  import TaskView from '../task/TaskView.svelte';
  import { fill, taskWords } from './view';

  /** A task as an entry of the board (board.md 3.1): one 44 px row with its state, number,
   *  title, people and words, which opens the task card in place, with its steps, its menu, its
   *  actions and its thread. */
  let {
    group,
    item,
    live = false,
    selected = false,
  }: { group: Group; item: TaskItem; live?: boolean; selected?: boolean } = $props();
  const uid = $props.id();

  let open = $state(false);
  let tray = $state<HTMLElement>();
  let button = $state<HTMLButtonElement>();
  const task = $derived(item.task);
  const words = $derived(taskWords(group, item));
  const dot = $derived(taskBadge(group, task).dot);
  const badges = $derived(taskKindBadges(group, task));
  const artifact = $derived(task.state === 'done' ? taskArtifact(task) : undefined);
  const assignee = $derived(group.member(task.assignee));
  const reviewer = $derived(group.member(task.reviewer));
  const arrive = untrack(() => live);

  $effect(() => {
    if (selected) void reveal();
  });

  const link = taskLink();

  async function reveal() {
    open = true;
    await tick();
    if (!selected || !button) return;
    button.scrollIntoView({ block: 'center' });
    button.focus({ preventScroll: true });
    if (link) link.target = undefined;
  }

  async function toggle() {
    open = !open;
    await tick();
    if (open) tray?.focus({ preventScroll: true });
  }

  // "Copied" is said only when the browser took the text.
  async function copy() {
    const copied = await navigator.clipboard
      ?.writeText(task.commit ?? task.branch ?? '')
      .then(() => true)
      .catch(() => false);
    if (!copied) return;
    announcement.text = '';
    await tick();
    announcement.text = t('board.copied');
  }
</script>

<div class="task flash-line" class:arrive id={`b-${task.id}`} tabindex="-1" use:changed={words}>
  <div class="line">
    <button
      type="button"
      class="row-btn"
      bind:this={button}
      aria-expanded={open}
      aria-controls={`${uid}-card`}
      onclick={() => void toggle()}
    >
      <span class="st" data-st={dot ?? (task.state === 'done' ? 'ok' : 'waiting')}><i></i></span>
      <span class="mono num">T-{task.num}</span>
      <span class="title cut">{task.title}</span>
      {#each badges as badge (badge.kind)}<span class="badge kind">{badge.text}</span>{/each}
      <span class="people">
        <Avatar
          id={task.assignee}
          name={group.nameOf(task.assignee)}
          cli={assignee?.kind === 'ai' ? assignee.cli : undefined}
          size="sm"
        />
        {#if task.reviewer}
          <small>{t('board.task.reviewed')}</small>
          <Avatar
            id={task.reviewer}
            name={group.nameOf(task.reviewer)}
            cli={reviewer?.kind === 'ai' ? reviewer.cli : undefined}
            size="sm"
          />
        {/if}
      </span>
      {#key words}
        <span
          class="badge pill"
          data-tone={item.view.tone === 'neutral' ? undefined : item.view.tone}
        >
          {words}
        </span>
      {/key}
    </button>
    {#if artifact}
      <button
        type="button"
        class="chip mono"
        title={fill('board.copy', { what: task.commit ?? task.branch ?? '' })}
        onclick={() => void copy()}
      >
        {artifact.text}
      </button>
    {/if}
  </div>
  {#if open}
    <div class="tray" id={`${uid}-card`} bind:this={tray} tabindex="-1">
      <TaskView {group} {task} unfold />
    </div>
  {/if}
</div>

<style>
  .task {
    margin-inline: calc(-1 * var(--sp-2));
    border-radius: var(--r-md);
    outline: none;
  }
  .task:focus-visible {
    outline: var(--focus);
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-width: 0;
    padding-right: var(--sp-2);
  }
  .row-btn {
    position: relative;
    isolation: isolate;
    flex: 1;
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    min-height: 44px;
    padding: 0 var(--sp-2);
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--text);
    font-size: var(--fs-ui);
    text-align: start;
  }
  .row-btn::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    background: var(--surface-2);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  .row-btn[aria-expanded='true']::before {
    opacity: 1;
  }
  @media (hover: hover) {
    .row-btn:hover::before {
      opacity: 1;
    }
  }
  .row-btn:focus-visible {
    outline: var(--focus);
    outline-offset: -2px;
  }
  .num {
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .title {
    flex: 1;
    min-width: 6ch;
    font-weight: 500;
  }
  .kind {
    flex: none;
  }
  .people {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  /* A neutral pill keeps a hairline, so it shows on the ground of an open or hovered row. */
  .pill:not([data-tone]) {
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .pill {
    max-width: 280px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .task:global([data-changed]) .pill {
    animation: land var(--dur-4) var(--spring);
  }
  .chip {
    flex: none;
    height: 24px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-xs);
    cursor: copy;
  }
  .chip:hover {
    color: var(--text);
  }
  /* The card comes as from under its row: it fades and grows from the row's edge. */
  .tray {
    padding: var(--sp-2) 0 var(--sp-3) var(--sp-2);
    outline: none;
    transform-origin: top center;
    animation:
      popin 160ms var(--ease-out),
      appear 160ms var(--ease-out);
  }
  .arrive {
    animation:
      arrive-task var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  @keyframes arrive-task {
    from {
      transform: translateY(var(--rise)) scale(0.98);
    }
  }
  /* On a phone the row gives the title its line and puts the people and the words under it. */
  @media (max-width: 767px) {
    .row-btn {
      flex-wrap: wrap;
      row-gap: 4px;
      padding-block: 8px;
    }
    .title {
      flex-basis: calc(100% - 80px);
    }
    .people {
      margin-left: 26px;
    }
    .line {
      flex-wrap: wrap;
    }
    .row-btn {
      flex-basis: 100%;
    }
    .chip {
      margin: -4px 0 8px 34px;
    }
  }
</style>
