<script lang="ts">
  import { taskLine } from '../../lib/board';
  import { jumpToMessage } from '../../lib/jump';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href, route } from '../../lib/route.svelte';
  import { taskBadge, taskSteps } from '../../lib/task';
  import Avatar from '../Avatar.svelte';
  import { taskWords } from '../board/view';
  import Icon from '../Icon.svelte';

  /** Draws one `task` message in the main line as a single compact row linking to the board. */
  let { group, msg }: CardProps<'task'> = $props();
  const uid = $props.id();
  const task = $derived(group.task(msg.body.task));
  const assignee = $derived(task ? group.member(task.assignee) : undefined);
  const assigneeName = $derived(task ? group.nameOf(task.assignee) : '');
  // The address opens the board on this task's card (`?task=`), as a copied link does; a click
  // takes the jump, which also opens the card's thread.
  const boardHref = $derived(href('board', { g: group.g, task: task?.id }));
  // The glyph before the track's words, so that how the step stands does not rest on colour; a
  // step that moves has the live dot instead. A cross ends: stopped or cancelled.
  const stepGlyph = {
    you: 'bell',
    held: 'clock',
    stalled: 'alert',
    takeover: 'terminal',
    paused: 'pause',
    fail: 'x',
    cancelled: 'x',
    queued: 'clock',
    done: 'check',
  } as const;
</script>

<!-- How the card is laid out goes by its own width: it also stands in the narrow column beside the
     live work. -->
{#if !task}
  <div class="task-row missing">
    <code class="cut">{msg.body.task}</code>
  </div>
{:else}
  {@const view = taskLine(group, task)}
  {@const words = taskWords(group, { task, view })}
  {@const badge = taskBadge(group, task)}
  {@const dot = badge.dot ?? (task.state === 'done' ? 'ok' : 'waiting')}
  {@const steps = taskSteps(group, task, badge.text)}
  <div class="hold">
    <div class="task">
      <div class="task-row" class:beside={route.page === 'live'}>
        <span class="st" data-st={dot} aria-hidden="true"><i></i></span>
        <span class="mono" id={`${uid}-num`}>T-{task.num}</span>
        <span class="title cut" id={`${uid}-title`}>{task.title}</span>
        <span class="who">
          <Avatar
            id={assignee?.kind === 'human' ? assignee.user : task.assignee}
            name={assigneeName}
            cli={assignee?.kind === 'ai' ? assignee.cli : undefined}
            size="sm"
          />
          <span class="name cut">{assigneeName}</span>
        </span>
        <span class="words cut" data-tone={view.tone}>{words}</span>
        {#if assignee?.kind === 'ai'}
          <a
            class="link to-live"
            href={href('live', { g: group.g, ai: assignee.id, task: task.id })}
            aria-describedby={`${uid}-num ${uid}-title`}
          >
            {t('live.open')}
            <Icon name="arrow" sm />
          </a>
        {/if}
        <a
          class="link board-link"
          href={boardHref}
          aria-describedby={`${uid}-num ${uid}-title`}
          onclick={(e) => jumpToMessage(e, msg.id, 'task')}
        >
          {t('task.on_board')}
          <Icon name="arrow" sm />
        </a>
      </div>
      <div
        class="task-steps"
        role="img"
        aria-label={steps.aria}
        data-live={steps.kind === 'now' || undefined}
      >
        {#each steps.items as step (step.key)}
          <i data-s={step.mark}></i>
        {/each}
      </div>
      <span
        class="step-words"
        data-at={steps.kind}
        data-glyph={steps.kind === 'now' ? 'live' : stepGlyph[steps.kind]}
        aria-hidden="true"
      >
        {#if steps.kind === 'now'}
          <span class="live"></span>
        {:else}
          <Icon name={stepGlyph[steps.kind]} sm />
        {/if}
        <span>{steps.line}</span>
      </span>
    </div>
  </div>
{/if}

<style>
  /* The task as one framed object in the main line: its row, and under it a line of its own with
     the board card's three steps as a track and, at its end, where the task is in words. */
  .hold {
    width: 100%;
    container-type: inline-size;
  }
  .task,
  .missing {
    box-sizing: border-box;
    width: 100%;
    min-width: 0;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface-2);
  }
  .task {
    display: grid;
    /* The words take the room they need, whole; the track keeps at least 120 px (72 where it is narrow)
       and the words wrap beside it when they need more. */
    grid-template-columns: minmax(120px, 1fr) auto;
    align-items: center;
    overflow: hidden;

    > .task-row {
      grid-column: 1 / -1;
      border-bottom: 1px solid var(--line);
    }
  }

  /* Three segments of 6 px: done ok, the current step accent, waiting for the person dawn in
     stripes, failed red; to come, an empty groove that shows on either theme. A step that comes
     fills from the left; one taken back (sent back to work) empties toward it. While the step
     moves, a light sweeps along its segment. */
  .task-steps {
    display: flex;
    gap: 4px;
    min-width: 0;
    padding: 10px 0 10px 12px;

    i {
      position: relative;
      flex: 1;
      height: 6px;
      border-radius: 3px;
      background: color-mix(in srgb, var(--text-3) 20%, transparent);
      overflow: hidden;
    }
    i::before {
      content: '';
      position: absolute;
      inset: 0;
      background: var(--fill, transparent);
      transform: scaleX(0);
      transform-origin: left;
      transition: transform var(--dur-3) var(--ease-out);
    }
    i[data-s]::before {
      transform: none;
    }
    i[data-s='done'] {
      --fill: var(--ok);
    }
    i[data-s='now'] {
      --fill: var(--sky);
    }
    i[data-s='wait'] {
      --fill: repeating-linear-gradient(
        -45deg,
        var(--dawn) 0 4px,
        color-mix(in srgb, var(--dawn) 40%, transparent) 4px 7px
      );
    }
    i[data-s='fail'] {
      --fill: var(--danger);
    }
  }

  .step-words {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 7px 12px 7px 14px;
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 600;
    line-height: 1.35;
    font-variant-numeric: tabular-nums;
    text-wrap: pretty;

    &[data-at='now'] {
      color: var(--sky);
    }
    &[data-at='done'] {
      color: var(--ok);
    }
    &[data-at='you'] {
      color: var(--dawn-text);
    }
    &[data-at='fail'],
    &[data-at='stalled'] {
      color: var(--danger);
    }
    :global(.i) {
      width: 14px;
      height: 14px;
      stroke-width: 2;
    }
  }

  /* The live mark of a step that moves: a dot in the accent with a ring that leaves it. */
  .live {
    position: relative;
    flex: none;
    width: 8px;
    height: 8px;
    margin: 0 3px;
    border-radius: 50%;
    background: currentColor;
  }
  .live::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: 50%;
    border: 2px solid currentColor;
    opacity: 0;
  }

  @media (prefers-reduced-motion: no-preference) {
    .task-steps[data-live] i[data-s='now']::after {
      content: '';
      position: absolute;
      inset: 0;
      background: linear-gradient(
        90deg,
        transparent,
        light-dark(rgb(255 255 255 / 0.6), rgb(255 255 255 / 0.75)),
        transparent
      );
      transform: translateX(-100%);
      animation: sweep 2.4s var(--ease) infinite;
    }
    .live::after {
      animation: ring 1.8s var(--ease-out) infinite;
    }
  }
  @keyframes sweep {
    70%,
    100% {
      transform: translateX(100%);
    }
  }
  @keyframes ring {
    0% {
      transform: scale(1);
      opacity: 0.6;
    }
    100% {
      transform: scale(2.4);
      opacity: 0;
    }
  }

  .task-row {
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 40px;
    height: 40px;
    padding: 0 12px;
    font-size: var(--fs-sm);
    min-width: 0;
  }

  .st {
    flex: none;
  }

  .mono {
    flex-shrink: 0;
    color: var(--text-2);
    font-size: var(--fs-xs);
  }

  /* The title keeps its words: it takes its own width first, and the state words get only what it
     leaves, cut or gone before the title is. On a phone, where it leaves nothing, they have their
     own line (below). */
  .title {
    flex: 0 1 auto;
    min-width: 6ch;
    font-weight: 500;
  }

  .who {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    flex-shrink: 0;
    max-width: 140px;
    font-size: var(--fs-xs);
  }

  .words {
    flex: 1 1 0;
    min-width: 0;
    color: var(--text-2);
    text-align: end;
    font-size: var(--fs-xs);
  }

  .link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
    color: var(--sky);
    font-size: var(--fs-xs);
    font-weight: 500;
    text-decoration: none;
    white-space: nowrap;
  }

  .link:hover {
    text-decoration: underline;
  }

  code {
    padding: 2px 6px;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    font-size: var(--fs-xs);
    overflow-wrap: anywhere;
  }

  .to-live :global(.i) {
    display: none;
  }

  @container (max-width: 560px) {
    .task-row {
      gap: 6px;
      padding: 0 10px;
    }

    /* As on the board: the picture and the words stand under the number and the title, and the
       words wrap. */
    .task > .task-row {
      display: grid;
      grid-template-columns: auto auto minmax(0, 1fr) auto;
      gap: 4px 6px;
      height: auto;
      padding-block: 8px;
    }

    .who {
      grid-area: 2 / 2;
    }

    .who .name {
      display: none;
    }

    .words {
      grid-area: 2 / 3 / auto / -1;
      text-align: start;
      white-space: normal;
    }

    .link {
      grid-area: 1 / 4;
      justify-self: end;
    }

    /* With two ways on, the second stands under the first. */
    .to-live ~ .board-link {
      grid-area: 2 / 4;
      align-self: start;
      line-height: 20px;
    }
    .task-row:has(.to-live) .words {
      grid-column-end: 4;
    }

    .task {
      grid-template-columns: minmax(72px, 1fr) auto;
    }

    .task-steps {
      padding-left: 10px;
    }

    .step-words {
      padding: 7px 10px 7px 12px;
    }
  }

  /* In the column beside the live work the one way on is there; the state is said under it. */
  .task > .task-row.beside:has(.to-live) {
    display: flex;
    height: 40px;
    padding: 0 12px;

    > :is(.st, .words, .board-link) {
      display: none;
    }
    .who {
      flex-shrink: 1;
      min-width: 20px;
    }
    .who .name {
      display: inline;
    }
    .to-live {
      margin-left: auto;
    }
    .to-live :global(.i) {
      display: block;
    }
  }
</style>
