<script lang="ts">
  import { homes } from '../../lib/groups.svelte';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { hostHomeOf } from '../../lib/terminal.svelte';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import { offeredName } from '../model/model';

  /** The secretary's summary card after a task or requirement is done (contracts/messages.md 2.5,
   *  contracts/board.md 4.2). */
  let { group, msg }: CardProps<'summary'> = $props();

  const body = $derived('task' in msg.body ? msg.body : undefined);
  const reqBody = $derived('req' in msg.body ? msg.body : undefined);
  const added = $derived('added' in msg.body ? msg.body : undefined);
  const taskRow = $derived(group.task(body?.task ?? added?.added));
  const cardLabel = $derived.by(() => {
    if (added && taskRow) return `${t('summary.added.kind')} · T-${taskRow.num} · ${taskRow.title}`;
    if (added) return t('summary.added.kind');
    if (reqBody) return `${t('summary.kind')} · REQ-${reqBody.num} · ${reqBody.title}`;
    return taskRow
      ? `${t('summary.kind')} · T-${taskRow.num} · ${taskRow.title}`
      : t('summary.kind');
  });

  function formatDuration(minutes: number, spaced: boolean) {
    if (minutes < 1) return t('summary.under_minute');
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    const prefix = spaced ? 'summary.req.' : 'summary.';
    if (h === 0) return t(`${prefix}minutes`).replace('{m}', String(m));
    if (m === 0) return t(`${prefix}hours`).replace('{h}', String(h));
    return t(`${prefix}hours_minutes`).replace('{h}', String(h)).replace('{m}', String(m));
  }

  const minutes = $derived('minutes' in msg.body ? msg.body.minutes : 0);
  const duration = $derived(formatDuration(minutes, false));
  const reqDuration = $derived(formatDuration(minutes, true));
  const assignee = $derived(taskRow ? group.member(taskRow.assignee) : undefined);
  /** The model by the name its AI offers it under, as the other cards name it; as sent when
   *  that is not known. */
  const addedModel = $derived.by(() => {
    if (!added?.model) return t('model.default');
    if (assignee?.kind !== 'ai') return added.model;
    return offeredName(hostHomeOf(homes, assignee.host), assignee, added.model) ?? added.model;
  });
  const addedLevel = $derived([addedModel, added?.effort || t('model.default')].join(' · '));
  const boardHref = $derived(
    href('board', { g: group.g, num: taskRow ? String(taskRow.num) : undefined }),
  );
</script>

{#if body}
  <section class="card" aria-label={cardLabel}>
    <header class="card-head">
      <span class="done-icon"><Icon name="check" /></span>
      <span class="kind">{t('summary.kind')}</span>
      {#if taskRow}<span class="mono">T-{taskRow.num}</span>{/if}
      <span class="badge" data-tone="ok">{t('summary.done')}</span>
    </header>
    {#if taskRow}<h3>{taskRow.title}</h3>{/if}
    <ul class="stats">
      <li><b>{duration}</b><span>{t('summary.time')}</span></li>
    </ul>
  </section>
{:else if added}
  <!-- The secretary's report of a small task it added on its own, short as an employee's: what,
       who, which model and level, why, and the way to the board. -->
  <section class="card report" aria-label={cardLabel}>
    <header class="card-head">
      <Icon name="plus" />
      <span class="kind">{t('summary.added.kind')}</span>
      {#if taskRow}<span class="mono">T-{taskRow.num}</span>{/if}
    </header>
    {#if taskRow}<h3>{taskRow.title}</h3>{/if}
    <dl class="facts">
      {#if taskRow}
        <dt class="sr">{t('summary.added.who')}</dt>
        <dd class="who">
          <Avatar
            id={taskRow.assignee}
            name={group.nameOf(taskRow.assignee)}
            cli={assignee?.kind === 'ai' ? assignee.cli : undefined}
            size="sm"
          />{group.nameOf(taskRow.assignee)}
        </dd>
      {/if}
      <dt class="sr">{t('summary.added.model')}</dt>
      <dd class="level">{addedLevel}</dd>
      <dt class="sr">{t('summary.added.why')}</dt>
      <dd class="why">{added.why}</dd>
    </dl>
    <footer class="card-foot">
      <a class="board-link" href={boardHref}>
        {t('summary.added.board')}<Icon name="arrow" sm />
      </a>
    </footer>
  </section>
{:else if reqBody}
  <section class="card" aria-label={cardLabel}>
    <header class="card-head">
      <span class="done-icon"><Icon name="check" /></span>
      <span class="kind">{t('summary.kind')}</span>
      <span class="mono">REQ-{reqBody.num}</span>
      <span class="badge" data-tone="ok">
        {t('summary.req.done').replace('{num}', String(reqBody.num))}
      </span>
    </header>
    <h3>{reqBody.title}</h3>
    <ul class="stats">
      <li>
        <b>{reqBody.tasks}</b><span>
          {t(reqBody.tasks === 1 ? 'summary.tasks.one' : 'summary.tasks.many')}
        </span>
      </li>
      <li>
        <b>{reqBody.wakes}</b><span>
          {t(reqBody.wakes === 1 ? 'summary.wakes.one' : 'summary.wakes.many')}
        </span>
      </li>
      <li><b>{reqDuration}</b><span>{t('summary.time')}</span></li>
    </ul>
  </section>
{/if}

<style>
  .done-icon {
    display: inline-grid;
    color: var(--ok);
  }
  .done-icon :global(.i) {
    width: 16px;
    height: 16px;
  }
  /* The figures in a row: a large number over its small label. */
  .stats {
    display: flex;
    flex-wrap: wrap;
    gap: var(--sp-3) var(--sp-8);
    font-size: var(--fs-xs);
    color: var(--text-3);
  }
  .stats b {
    display: block;
    color: var(--text);
    font-family: var(--font-sans);
    font-size: var(--fs-2xl);
    font-weight: 600;
    line-height: 1.25;
    letter-spacing: -0.01em;
  }
  /* The report of an added task: who and how on one line, why under it, then the way on. */
  .report {
    gap: 10px;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px var(--sp-3);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 500;
  }
  .level {
    display: inline-flex;
    align-items: center;
    gap: var(--sp-3);
    color: var(--text-2);
  }
  /* A hairline between who and how, drawn only when both are there. */
  .who + dt + .level::before {
    content: '';
    width: 1px;
    height: 12px;
    background: var(--line);
  }
  .why {
    flex-basis: 100%;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  .board-link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-height: var(--ctl-sm);
    font-size: var(--fs-sm);
    font-weight: 500;

    :global(.i) {
      transition: transform var(--dur-2) var(--ease-out);
    }
  }
  @media (hover: hover) {
    .board-link:hover :global(.i) {
      transform: translateX(2px);
    }
  }
  @media (max-width: 640px) {
    .stats {
      gap: var(--sp-3) var(--sp-5);
    }
    .stats b {
      font-size: var(--fs-xl);
    }
  }
</style>
