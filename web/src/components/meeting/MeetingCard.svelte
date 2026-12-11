<script lang="ts">
  import { tick } from 'svelte';
  import { meetingAction } from '../../lib/board';
  import { isAdmin, workingAis } from '../../lib/members';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { cliName } from '../../lib/onboard.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { reqTag, secretaryName } from '../../lib/system';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';
  import { changed } from '../changed';

  /** Design meeting offer, active session, or outcome (contracts/board.md 4.2, 6.1–6.4). */
  let { group, msg }: CardProps<'meeting'> = $props();
  const uid = $props.id();
  const adviceId = `${uid}-advice`;

  let cardEl: HTMLElement;
  let picksByMsg = $state<Record<string, string[]>>({});
  let busy = $state(false);
  let failed = $state('');

  const readonly = $derived(!group.home.ctl);
  const status = $derived(msg.state.status);
  const pending = $derived(status === 'pending');
  const isRequester = $derived(group.me !== undefined && msg.body.requester === group.me.id);
  const canAct = $derived(isRequester || isAdmin(group));
  const canPick = $derived(pending && canAct);
  const canStop = $derived(status === 'started' && canAct);

  const reqRow = $derived(group.reqs.find((row) => row.id === msg.body.req));
  const live = $derived(reqRow?.meeting ?? undefined);
  const startedLabel = $derived(
    live ? t('meeting.round').replace('{n}', String(live.round)) : t('meeting.started'),
  );
  const boardHref = $derived(
    href('board', { g: group.g, num: reqRow && reqRow.num > 0 ? String(reqRow.num) : undefined }),
  );

  const secretary = $derived(group.member(group.info?.secretary) ?? group.member(msg.by));
  const hostId = $derived(secretary?.id ?? group.info?.secretary ?? msg.by);
  const hostName = $derived(secretary?.name ?? secretaryName(group));
  const hostCli = $derived(secretary?.kind === 'ai' ? secretary.cli : undefined);

  const working = $derived(workingAis(group));
  const workingIds = $derived(new Set(working.map((ai) => ai.id)));
  const rawPicks = $derived(picksByMsg[msg.id] ?? msg.body.attendees);
  const pickedSet = $derived(new Set(rawPicks.filter((id) => workingIds.has(id))));
  const selected = $derived(working.map((ai) => ai.id).filter((id) => pickedSet.has(id)));

  const shownIds = $derived(
    msg.state.status === 'started' || msg.state.status === 'ended'
      ? msg.state.attendees
      : msg.body.attendees,
  );
  const nameOf = (id: string) => group.nameOf(id);

  /** The choice the secretary recommends, if any: highlighted, never preselected. */
  const recommend = $derived(msg.body.recommend);

  const endedText = $derived.by(() => {
    if (msg.state.status !== 'ended') return '';
    const key = msg.state.rounds === 1 ? 'meeting.ended.one' : 'meeting.ended.many';
    return t(key).replace('{n}', String(msg.state.rounds));
  });

  function toggleAttendee(id: string) {
    const next = new Set(selected);
    if (next.has(id)) {
      next.delete(id);
    } else if (next.size < 4) {
      next.add(id);
    }
    picksByMsg = { ...picksByMsg, [msg.id]: [...next] };
  }

  async function settleFocus() {
    await tick();
    const next = cardEl.querySelector<HTMLElement>('a[href], button:not([disabled])') ?? cardEl;
    if (next === cardEl) cardEl.tabIndex = -1;
    next.focus({ preventScroll: true });
  }

  async function act(action: 'start' | 'skip' | 'stop', attendees?: string[]) {
    const hadFocus = cardEl.contains(document.activeElement);
    busy = true;
    failed = '';
    if (hadFocus) {
      cardEl.tabIndex = -1;
      cardEl.focus({ preventScroll: true });
    }
    const answer = await group.home.command(meetingAction(group.g, msg.id, action, attendees));
    busy = false;
    if (answer.err) failed = answer.err.code;
    if (hadFocus) await settleFocus();
  }
</script>

{#snippet choice(action: 'start' | 'skip', label: string, disabled: boolean, onclick: () => void)}
  {@const rec = recommend === action}
  <button
    type="button"
    class="btn"
    class:btn-dawn={!recommend && action === 'start'}
    class:rec
    data-recommended={rec || undefined}
    aria-describedby={rec ? adviceId : undefined}
    {disabled}
    {onclick}
  >
    {label}
    {#if rec}<span class="rec-tag">{t('meeting.recommended')}</span>{/if}
  </button>
{/snippet}

<section
  bind:this={cardEl}
  class="card"
  class:need={canPick}
  class:settled={status === 'ended' || status === 'skipped'}
  use:changed={status}
  aria-label={`${t('meeting.kind')} · ${msg.body.title}`}
>
  <header class="card-head">
    <Icon name="users" />
    <span class="kind">{t('meeting.kind')}</span>
    <span class="mono">{reqTag(group, msg.body.req)}</span>
    {#if status === 'pending'}
      {#if canAct}
        <span class="badge solid" data-tone="dawn">{t('meeting.waiting_you')}</span>
      {:else}
        <span class="badge">
          {t('meeting.waiting_on').replace('{name}', () => nameOf(msg.body.requester))}
        </span>
      {/if}
    {:else if status === 'started'}
      <span class="badge" data-tone="sky">{startedLabel}</span>
    {:else if status === 'ended'}
      <span class="badge">{endedText}</span>
    {:else}
      <span class="badge">{t('meeting.skipped')}</span>
    {/if}
  </header>

  <h3>{msg.body.title}</h3>

  <dl class="kv wide">
    <dt>{t('meeting.topic')}</dt>
    <dd>{msg.body.topic}</dd>
    <dt>{t('meeting.attendees')}</dt>
    <dd class="attendees">
      <span class="attendee host">
        <Avatar id={hostId} name={hostName} cli={hostCli} size="sm" />
        <span>{hostName}</span>
        {#if hostCli}<span class="muted">{cliName(hostCli)}</span>{/if}
        <span class="badge">{t('meeting.host')}</span>
      </span>
      {#if canPick}
        {#each working as ai (ai.id)}
          {@const pressed = pickedSet.has(ai.id)}
          <button
            type="button"
            class="attendee pick"
            aria-pressed={pressed}
            disabled={readonly || busy || (!pressed && selected.length >= 4)}
            onclick={() => toggleAttendee(ai.id)}
          >
            <Avatar id={ai.id} name={ai.name} cli={ai.cli} size="sm" />
            <span>{ai.name}</span>
            <span class="muted">{cliName(ai.cli)}</span>
            {#if pressed}<Icon name="check" sm />{/if}
          </button>
        {/each}
      {:else}
        {#each shownIds as id (id)}
          {@const ai = group.member(id)}
          {@const cli = ai?.kind === 'ai' ? ai.cli : undefined}
          <span class="attendee">
            <Avatar {id} name={nameOf(id)} {cli} size="sm" />
            <span>{nameOf(id)}</span>
            {#if cli}<span class="muted">{cliName(cli)}</span>{/if}
          </span>
        {/each}
      {/if}
    </dd>
    {#if pending}
      <dt>{t('meeting.rounds')}</dt>
      <dd>{t('meeting.rounds_max')}</dd>
    {/if}
  </dl>

  {#if pending && recommend}
    <div class="advice" id={adviceId}>
      <Avatar id={hostId} name={hostName} cli={hostCli} size="sm" />
      <p>
        <b>{t(recommend === 'start' ? 'meeting.advice.start' : 'meeting.advice.skip')}</b>
        {#if msg.body.reason}<span>{msg.body.reason}</span>{/if}
      </p>
    </div>
  {/if}

  {#if status === 'started' && live?.at}
    <p class="st" data-st="working">
      <i></i><span>{t('meeting.speaking_now').replace('{name}', () => nameOf(live.at))}</span>
    </p>
  {/if}

  {#if failed}<Failure code={failed} />{/if}

  {#if canPick}
    <footer class="card-foot">
      {@render choice(
        'start',
        t('meeting.start'),
        readonly || busy || selected.length < 1 || selected.length > 4,
        () => void act('start', selected),
      )}
      {@render choice('skip', t('meeting.skip'), readonly || busy, () => void act('skip'))}
      <span class="hint">{t('meeting.hint')}</span>
    </footer>
  {:else if pending}
    <p class="hint">
      {t('meeting.waiting_hint').replace('{name}', () => nameOf(msg.body.requester))}
    </p>
  {:else if status === 'started'}
    <footer class="card-foot">
      <a class="board-link" href={boardHref}>{t('meeting.on_board')}</a>
      {#if canStop}
        <button
          type="button"
          class="btn btn-sm btn-ghost"
          disabled={readonly || busy}
          onclick={() => void act('stop')}
        >
          {t('meeting.stop')}
        </button>
      {/if}
      {#if msg.body.start}
        <span class="hint">{t('meeting.started_self').replace('{name}', () => hostName)}</span>
      {/if}
    </footer>
  {/if}
</section>

<style>
  .attendees {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .attendee {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    padding: 2px 8px 2px 4px;
    border: 1px solid var(--line);
    border-radius: var(--r-full);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    line-height: 1.3;
  }
  .attendee.host {
    background: var(--surface);
  }
  .attendee.pick {
    background: var(--surface);
    color: var(--text-2);
  }
  .attendee.pick[aria-pressed='true'] {
    border-color: var(--sky);
    background: var(--sky-soft);
    color: var(--text);
    box-shadow: inset 0 0 0 0.5px var(--sky);
  }
  .attendee.pick:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  /* The secretary's advice: an inset in its own voice, the advice in words and the reason under
     it. It stands before the two choices, which it describes. */
  .advice {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--sp-2);
    align-items: start;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    line-height: 1.5;

    p {
      display: grid;
      gap: 2px;
      min-width: 0;
      overflow-wrap: anywhere;
    }
    b {
      color: var(--text);
      font-weight: 500;
    }
    span {
      color: var(--text-2);
    }
  }
  /* The recommended choice is the accent in outline and tint, with its tag; it is not the
     primary fill, so it never reads as already chosen. The other choice is a plain button. */
  .rec:not([disabled]) {
    --hover: color-mix(in srgb, var(--sky) 20%, var(--surface));
    border-color: var(--sky);
    background: var(--sky-soft);
    box-shadow: none;
    color: var(--sky);
  }
  .rec-tag {
    display: inline-flex;
    align-items: center;
    height: 18px;
    margin-right: -6px;
    padding: 0 6px;
    border-radius: var(--r-full);
    background: var(--sky);
    color: var(--on-sky);
    font-size: var(--fs-xs);
    font-weight: 600;
  }
  .rec[disabled] .rec-tag {
    background: var(--line-strong);
    color: var(--surface);
  }
  .board-link {
    display: inline-flex;
    align-items: center;
    min-height: var(--ctl-sm);
    font-size: var(--fs-sm);
    font-weight: 500;
  }
  @media (pointer: coarse) {
    .attendee.pick {
      min-height: 36px;
    }
  }
</style>
