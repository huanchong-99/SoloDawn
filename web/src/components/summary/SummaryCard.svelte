<script lang="ts">
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Icon from '../Icon.svelte';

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

  const rounds = $derived(
    t(body?.rounds === 1 ? 'summary.rounds.one' : 'summary.rounds.many').replace(
      '{n}',
      String(body?.rounds),
    ),
  );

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
  const addedLevel = $derived(
    [added?.model || t('model.default'), added?.effort || t('model.default')].join(' · '),
  );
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
      <li><b>{body.score}</b><span>{t('summary.score')}</span></li>
      <li><b>{rounds}</b><span>{t('summary.rounds')}</span></li>
      <li><b>{duration}</b><span>{t('summary.time')}</span></li>
    </ul>
  </section>
{:else if added}
  <!-- design-pass: the secretary's report of a small task it added on its own: what, who, which
       model and level, why, and the way to the board. -->
  <section class="card" aria-label={cardLabel}>
    <header class="card-head">
      <Icon name="plus" />
      <span class="kind">{t('summary.added.kind')}</span>
      {#if taskRow}<span class="mono">T-{taskRow.num}</span>{/if}
    </header>
    {#if taskRow}<h3>{taskRow.title}</h3>{/if}
    <dl class="kv wide">
      {#if taskRow}
        <dt>{t('summary.added.who')}</dt>
        <dd>{group.nameOf(taskRow.assignee)}</dd>
      {/if}
      <dt>{t('summary.added.model')}</dt>
      <dd>{addedLevel}</dd>
      <dt>{t('summary.added.why')}</dt>
      <dd>{added.why}</dd>
    </dl>
    <footer class="card-foot">
      <a href={boardHref}>{t('summary.added.board')}</a>
    </footer>
  </section>
{:else if reqBody}
  <section class="card" aria-label={cardLabel}>
    <header class="card-head">
      <span class="done-icon"><Icon name="check" /></span>
      <span class="kind">{t('summary.kind')}</span>
      <span class="mono">REQ-{reqBody.num}</span>
      <span class="badge" data-tone="ok">
        {t('summary.req.accepted').replace('{num}', String(reqBody.num))}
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
  @media (max-width: 640px) {
    .stats {
      gap: var(--sp-3) var(--sp-5);
    }
    .stats b {
      font-size: var(--fs-xl);
    }
  }
</style>
