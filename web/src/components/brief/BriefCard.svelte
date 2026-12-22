<script lang="ts">
  import { tick } from 'svelte';
  import { actTextLimit, jsonBytes } from '../../lib/compose';
  import { imeKey } from '../../lib/ime';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import {
    choiceOf,
    choicesArg,
    confirmedChoices,
    hasChoice,
    sameChoice,
  } from '../../lib/secretary';
  import { reqTag } from '../../lib/system';
  import { clock, lookupDay, now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import { changed } from '../changed';
  import Icon from '../Icon.svelte';
  import BriefPreset from '../preset/BriefPreset.svelte';
  import { newDraft } from '../profile/profile';
  import { agreementItem, taskDeps } from './agreements';
  import TaskChoice, { type TaskDraft } from './TaskChoice.svelte';

  /** A secretary's task brief in all four states (contracts/messages.md 2.1, 3.1). */
  let { group, msg }: CardProps<'brief'> = $props();
  const uid = $props.id();

  let cardEl: HTMLElement;
  let focusNote = false;
  let focusChange = false;
  let revising = $state(false);
  let note = $state('');
  let busy = $state(false);
  let failed = $state('');
  /** The person's changes to the secretary's choices, by brief and task, and the task open. */
  let drafts = $state<Record<string, TaskDraft>>({});
  let open = $state('');

  const readonly = $derived(!group.home.ctl);
  const pending = $derived(msg.state.status === 'pending');
  const isRequester = $derived(group.me !== undefined && msg.body.requester === group.me.id);
  const isAdmin = $derived(
    group.me?.kind === 'human' && (group.me.role === 'owner' || group.me.role === 'admin'),
  );
  const canAct = $derived(pending && (isRequester || isAdmin));
  const trimmed = $derived(note.trim());
  const overLimit = $derived(trimmed !== '' && jsonBytes(trimmed) > actTextLimit);
  const canSendRevise = $derived(canAct && !readonly && !busy && trimmed !== '' && !overLimit);
  const revisionNote = $derived('note' in msg.state ? msg.state.note : undefined);

  const nameOf = (id: string) => group.nameOf(id);
  const taskCount = $derived(msg.body.tasks.length);
  const assigneeCount = $derived(new Set(msg.body.tasks.map((task) => task.assignee)).size);
  const summaryLine = $derived(
    taskCount === 1
      ? t('brief.summary.one').replace('{name}', () => nameOf(msg.body.tasks[0].assignee))
      : assigneeCount === 1
        ? t('brief.summary.many_one').replace('{n}', String(taskCount))
        : t('brief.summary.many')
            .replace('{n}', String(taskCount))
            .replace('{m}', String(assigneeCount)),
  );

  /** Whether the secretary read the models' notes online: only with the day it did. The words,
   *  the glyph and the tone all follow this one value. */
  const lookedUp = $derived.by(() => {
    const lookup = msg.body.lookup;
    return lookup?.online && lookup.at !== undefined ? lookup.at : undefined;
  });
  const lookupText = $derived.by(() => {
    if (!msg.body.lookup) return '';
    if (lookedUp === undefined) return t('brief.lookup.offline');
    const day = lookupDay(lookedUp, msg.ts, now(), prefs.lang);
    return t('brief.lookup.online').replace('{date}', () => day);
  });

  const keyOf = (i: number) => `${msg.id} ${i}`;
  const decided = $derived(confirmedChoices(msg));
  const choices = () =>
    msg.body.tasks.map((task, i) => {
      const draft = drafts[keyOf(i)];
      return draft ? { model: draft.model, effort: draft.effort } : choiceOf(task);
    });

  /** How many tasks the person changed: one confirmation applies them with the rest. */
  const changedCount = $derived(
    msg.body.tasks.filter((task, i) => {
      const draft = drafts[keyOf(i)];
      return draft !== undefined && !sameChoice(draft, choiceOf(task));
    }).length,
  );
  const hint = $derived.by(() => {
    if (!canAct) return t('brief.waiting_hint').replace('{name}', () => nameOf(msg.body.requester));
    if (!changedCount) return t('brief.hint');
    return t('brief.hint.changed').replace('{n}', String(changedCount));
  });

  function toggle(i: number) {
    const key = keyOf(i);
    drafts[key] ??= { ...newDraft(), ...choiceOf(msg.body.tasks[i]) };
    open = open === key ? '' : key;
  }

  const confirm = () => {
    const arg = choicesArg(msg.body.tasks, choices());
    return act({ action: 'confirm', ...(arg ? { arg } : {}) });
  };

  const takeNoteFocus = (el: HTMLElement) => {
    if (!focusNote) return;
    focusNote = false;
    el.focus({ preventScroll: true });
  };

  const takeChangeFocus = (el: HTMLElement) => {
    if (!focusChange) return;
    focusChange = false;
    el.focus({ preventScroll: true });
  };

  function openRevise() {
    focusNote = true;
    revising = true;
    failed = '';
  }

  function closeRevise() {
    focusChange = true;
    revising = false;
    failed = '';
  }

  async function settleFocus() {
    await tick();
    const next =
      cardEl.querySelector<HTMLElement>(
        'summary, textarea:not([disabled]), button:not([disabled])',
      ) ?? cardEl;
    if (next === cardEl) cardEl.tabIndex = -1;
    next.focus({ preventScroll: true });
  }

  async function act(
    fields: { action: 'confirm'; arg?: string } | { action: 'revise'; text: string },
  ) {
    const hadFocus = cardEl.contains(document.activeElement);
    busy = true;
    failed = '';
    if (hadFocus) {
      cardEl.tabIndex = -1;
      cardEl.focus({ preventScroll: true });
    }
    const answer = await group.home.command({ t: 'act', g: group.g, msg: msg.id, ...fields });
    busy = false;
    if (answer.err) {
      failed = answer.err.code;
    } else {
      revising = false;
      note = '';
    }
    if (hadFocus) await settleFocus();
  }
</script>

{#snippet details(settled: boolean)}
  <dl class="kv wide fold-body">
    <dt>{t('brief.goal')}</dt>
    <dd>{msg.body.goal}</dd>
    <dt>{t('brief.criteria')}</dt>
    <dd>
      <ol class="num">
        {#each msg.body.criteria as item, i (i)}<li>{item}</li>{/each}
      </ol>
    </dd>
    <dt>{t('brief.scope')}</dt>
    <dd class="scope">
      {#if msg.body.scope.in.length}
        <p>
          <span class="pill-do">{t('brief.scope.in')}</span>{msg.body.scope.in.join(t('brief.sep'))}
        </p>
      {/if}
      {#if msg.body.scope.out.length}
        <p>
          <span class="pill-dont">{t('brief.scope.out')}</span>{msg.body.scope.out.join(
            t('brief.sep'),
          )}
        </p>
      {/if}
    </dd>
    <dt>{t('brief.split')}</dt>
    <dd>
      <ul class="split">
        {#each msg.body.tasks as item, i (i)}
          {@const assignee = group.member(item.assignee)}
          {@const deps = taskDeps(group, msg.body.req, item)}
          <li>
            <span class="mono">#{i + 1}</span>
            <span class="grow">
              {item.title}
              {#if deps.length}
                <span class="muted">
                  ({t('brief.after').replace('{tasks}', () => deps.join(', '))})
                </span>
              {/if}
            </span>
            <span class="who muted">
              <Avatar
                id={item.assignee}
                name={nameOf(item.assignee)}
                cli={assignee?.kind === 'ai' ? assignee.cli : undefined}
                size="sm"
              />
              {nameOf(item.assignee)}
            </span>
            {#if hasChoice(item)}
              <TaskChoice
                {group}
                title={item.title}
                assignee={item.assignee}
                why={item.why}
                choice={decided[i]}
                bind:draft={drafts[keyOf(i)]}
                editing={!settled && open === keyOf(i)}
                disabled={readonly || busy}
                ontoggle={!settled && canAct ? () => toggle(i) : undefined}
              />
            {/if}
          </li>
        {/each}
      </ul>
    </dd>
    {#if lookupText}
      <dt>{t('brief.lookup')}</dt>
      <dd class="lookup" class:offline={lookedUp === undefined}>
        <Icon name={lookedUp === undefined ? 'info' : 'check'} sm />{lookupText}
      </dd>
    {/if}
    {#if msg.body.req && msg.body.agreements?.length}
      <dt>{t('brief.agreements')}</dt>
      <dd>
        <ul class="agreements">
          {#each msg.body.agreements as ag, i (i)}
            {@const item = agreementItem(group, ag)}
            <li>
              <span class="grow" class:muted={item.missing}>
                {#if item.tag}<span class="mono">{item.tag}</span>{' '}{/if}
                {item.missing ? t('brief.agreement.missing') : item.text}
              </span>
              {#if item.to.length}
                <span class="ag-who">
                  {#each item.to as id (id)}
                    {@const member = group.member(id)}
                    <span class="ag-ai" title={nameOf(id)}>
                      <Avatar
                        {id}
                        name={nameOf(id)}
                        cli={member?.kind === 'ai' ? member.cli : undefined}
                        size="sm"
                      />
                      <span class="sr">{nameOf(id)}</span>
                    </span>
                  {/each}
                </span>
              {/if}
            </li>
          {/each}
        </ul>
      </dd>
    {/if}
    {#if msg.body.preset}
      <dt>{t('preset.label')}</dt>
      <dd><BriefPreset {group} name={msg.body.preset} /></dd>
    {/if}
  </dl>
{/snippet}

<section
  bind:this={cardEl}
  class="card"
  class:need={canAct}
  class:settled={!pending}
  use:changed={msg.state.status}
  aria-label={`${t('brief.kind')} · ${msg.body.title}`}
>
  <header class="card-head">
    <Icon name="doc" />
    <span class="kind">{t('brief.kind')}</span>
    {#if msg.body.req}<span class="mono">{reqTag(group, msg.body.req)}</span>{/if}
    {#if msg.state.status === 'pending'}
      {#if isRequester}
        <span class="badge solid" data-tone="dawn">{t('brief.needs_you')}</span>
      {:else}
        <span class="badge">
          {t('brief.waiting_on').replace('{name}', () => nameOf(msg.body.requester))}
        </span>
      {/if}
    {:else if msg.state.status === 'confirmed'}
      {@const who = nameOf(msg.state.by)}
      <span class="badge" data-tone="ok">
        <Icon name="check" sm />
        {t('brief.confirmed')
          .replace('{name}', () => who)
          .replace('{time}', clock(msg.state.at, prefs.lang))}
      </span>
    {:else if msg.state.status === 'revise'}
      {@const who = nameOf(msg.state.by)}
      <span class="badge">
        {t('brief.revised')
          .replace('{name}', () => who)
          .replace('{time}', clock(msg.state.at, prefs.lang))}
      </span>
    {:else}
      <span class="badge">{t('brief.superseded')}</span>
    {/if}
  </header>

  <h3>{msg.body.title}</h3>
  <p>{summaryLine}</p>
  {#if msg.body.reason}<p class="muted">{msg.body.reason}</p>{/if}

  {#if !pending && revisionNote}<p class="revise-note">{revisionNote}</p>{/if}
  <details class="fold">
    <summary><Icon name="down" sm /><b>{t('brief.details')}</b></summary>
    {@render details(!pending)}
  </details>

  {#if pending}
    {#if failed}<Failure code={failed} />{/if}
    {#if revising && canAct}
      <form
        class="revise"
        onsubmit={(event) => {
          event.preventDefault();
          if (canSendRevise) void act({ action: 'revise', text: trimmed });
        }}
      >
        <textarea
          use:takeNoteFocus
          class="input"
          rows="2"
          aria-label={t('brief.note.label')}
          aria-invalid={overLimit || undefined}
          aria-describedby={overLimit ? `${uid}-over` : undefined}
          placeholder={t('brief.note.hint')}
          bind:value={note}
          disabled={readonly || busy}
          onkeydown={(event) => {
            if (event.key === 'Escape' && !busy && !imeKey(event)) {
              event.preventDefault();
              closeRevise();
            }
          }}></textarea>
        <div class="card-foot">
          <button class="btn btn-dawn" disabled={!canSendRevise}>{t('brief.send_changes')}</button>
          <button type="button" class="btn" disabled={busy} onclick={closeRevise}>
            {t('brief.cancel')}
          </button>
          {#if overLimit}
            <span class="hint over" id={`${uid}-over`} role="status">{t('brief.too_long')}</span>
          {/if}
        </div>
      </form>
    {:else}
      <footer class="card-foot">
        <button
          type="button"
          class="btn btn-dawn"
          disabled={!canAct || readonly || busy}
          onclick={() => void confirm()}
        >
          <Icon name="check" sm />{t('brief.confirm')}
        </button>
        <button
          type="button"
          class="btn"
          disabled={!canAct || readonly || busy}
          onclick={() =>
            void act({
              action: 'revise',
              text: taskCount === 1 ? t('brief.split_it.note') : t('brief.no_split.note'),
            })}
        >
          {taskCount === 1 ? t('brief.split_it') : t('brief.no_split')}
        </button>
        <button
          use:takeChangeFocus
          type="button"
          class="btn"
          disabled={!canAct || readonly || busy}
          onclick={openRevise}
        >
          {t('brief.change')}
        </button>
        <span class="hint" class:changed={canAct && changedCount > 0} aria-live="polite">
          {hint}
        </span>
      </footer>
    {/if}
  {/if}
</section>

<style>
  .scope p + p {
    margin-top: 6px;
  }
  .num {
    list-style: decimal;
    padding-left: 1.4em;

    li + li {
      margin-top: 2px;
    }
    li::marker {
      color: var(--text-3);
      font-size: var(--fs-sm);
    }
  }
  /* In and out of scope: two small chips, one neutral and one muted. No colour says which. */
  .pill-do,
  .pill-dont {
    display: inline-block;
    margin-right: 8px;
    padding: 0 6px;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
    line-height: 20px;
  }
  .pill-dont {
    background: none;
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--text-3);
  }
  .split li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 2px var(--sp-2);
    padding: 7px 0;

    & + li {
      border-top: 1px solid var(--line);
    }
    &:first-child {
      padding-top: 0;
    }
  }
  .split .mono {
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  /* The title of a task that carries the secretary's settings leads its block. */
  .split li:has(> :global(.choice)) > .grow {
    font-weight: 500;
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: var(--fs-sm);
  }
  .revise {
    display: grid;
    gap: var(--sp-2);
  }
  .revise-note {
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-ui);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .over {
    color: var(--danger);
  }
  /* A task with the secretary's settings: they take the width under its title and its people. */
  .split li > :global(.choice) {
    grid-column: 2 / -1;
  }
  .split li:has(> :global(.choice)) {
    padding: 12px 0;

    &:first-child {
      padding-top: 0;
    }
  }
  /* Whether the secretary read the models' notes online: a quiet fact with its glyph. */
  .lookup {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--text-2);
    font-size: var(--fs-sm);

    :global(.i) {
      flex: none;
      margin-top: 3px;
      color: var(--ok);
    }
    &.offline :global(.i) {
      color: var(--text-3);
    }
  }
  .hint.changed {
    color: var(--sky);
  }
  .who :global(.av) {
    align-self: center;
  }
  .agreements li {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    padding: 5px 0;

    & + li {
      border-top: 1px solid var(--line);
    }
    &:first-child {
      padding-top: 0;
    }
  }
  .agreements .mono {
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .ag-who {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex: none;
  }
  .ag-ai {
    display: inline-flex;
    align-items: center;
  }
  @media (max-width: 640px) {
    .split li {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .split .who {
      grid-column: 2;
    }
  }
</style>
