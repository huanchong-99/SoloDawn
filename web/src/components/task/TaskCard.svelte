<script lang="ts">
  import { taskLine } from '../../lib/board';
  import { boardHash, jumpToMessage } from '../../lib/jump';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { taskBadge } from '../../lib/task';
  import Avatar from '../Avatar.svelte';
  import { taskWords } from '../board/view';
  import Icon from '../Icon.svelte';

  /** Draws one `task` message in the main line as a single compact row linking to the board. */
  let { group, msg }: CardProps<'task'> = $props();
  const uid = $props.id();
  const task = $derived(group.task(msg.body.task));
  const assignee = $derived(task ? group.member(task.assignee) : undefined);
  const assigneeName = $derived(task ? group.nameOf(task.assignee) : '');
  const boardHref = $derived(task ? boardHash(group, task.req) : href('board', { g: group.g }));
</script>

{#if !task}
  <div class="task-row missing">
    <code class="cut">{msg.body.task}</code>
  </div>
{:else}
  {@const view = taskLine(group, task)}
  {@const words = taskWords(group, { task, view })}
  {@const dot = taskBadge(group, task).dot ?? (task.state === 'done' ? 'ok' : 'waiting')}
  <div class="task-row">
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
    <a
      class="board-link"
      href={boardHref}
      aria-describedby={`${uid}-num ${uid}-title`}
      onclick={(e) => jumpToMessage(e, msg.id, 'task')}
    >
      {t('task.on_board')}
      <Icon name="arrow" sm />
    </a>
  </div>
{/if}

<style>
  .task-row {
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 40px;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface-2);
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
     leaves, cut or gone before the title is. */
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

  .board-link {
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
    color: var(--dawn-text, var(--dawn));
    font-size: var(--fs-xs);
    font-weight: 500;
    text-decoration: none;
    white-space: nowrap;
  }

  .board-link:hover {
    text-decoration: underline;
  }

  code {
    padding: 2px 6px;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    font-size: var(--fs-xs);
    overflow-wrap: anywhere;
  }

  @media (max-width: 640px) {
    .task-row {
      gap: 6px;
      padding: 0 10px;
    }

    .who .name {
      display: none;
    }
  }
</style>
