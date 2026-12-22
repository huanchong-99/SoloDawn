<script lang="ts">
  import { tick } from 'svelte';
  import { actTextLimit, jsonBytes } from '../../lib/compose';
  import { imeKey } from '../../lib/ime';
  import { isAdmin } from '../../lib/members';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import { clock } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import { changed } from '../changed';
  import Icon from '../Icon.svelte';

  /** A decision card with multiple-choice options and a free-text answer field (messages.md 2.4, 3.3). */
  let { group, msg }: CardProps<'decision'> = $props();
  const uid = $props.id();

  let cardEl: HTMLElement;
  let freeText = $state('');
  let busy = $state(false);
  let failed = $state('');

  const readonly = $derived(!group.home.ctl);
  const pending = $derived(msg.state.status === 'pending');
  /** The secretary has the card first (messages.md 3.3): nobody is reminded yet, and the people
   *  in `to` may still answer it at once. */
  const asked = $derived(msg.state.status === 'asked');
  const open = $derived(pending || asked);
  const inTo = $derived(msg.body.to.includes(group.home.me.user));
  /** An admin may answer for the people in `to` (contracts/commands.md 1.4), and is not asked to. */
  const canAct = $derived(open && (inTo || isAdmin(group)));
  const trimmed = $derived(freeText.trim());
  const overLimit = $derived(trimmed !== '' && jsonBytes(trimmed) > actTextLimit);
  const ready = $derived(canAct && !readonly && !busy && !overLimit);
  const canSendText = $derived(ready && trimmed !== '');

  const taskRow = $derived(group.task(msg.body.task));
  const settled = $derived(msg.body.settled === true && msg.state.status === 'decided');
  const settledText = $derived.by(() => {
    if (msg.state.status !== 'decided') return '';
    const choice = msg.state.choice;
    const label = msg.body.options.find((opt) => opt.id === choice)?.label ?? msg.state.text;
    return t('decision.settled').replace('{choice}', () => label ?? '');
  });

  const memberName = (id: string) => group.nameOf(id);
  const secretary = $derived(group.member(group.info?.secretary));
  const voice = $derived({
    id: secretary?.id ?? group.info?.secretary ?? 'secretary',
    name: secretary?.name ?? t('decision.opinion'),
    cli: secretary?.kind === 'ai' ? secretary.cli : undefined,
  });
  /** The option the secretary settled on, when it settled the question itself. */
  const settledOption = $derived(
    settled && msg.state.status === 'decided'
      ? msg.body.options.find(
          (opt) => msg.state.status === 'decided' && opt.id === msg.state.choice,
        )
      : undefined,
  );
  const waitingOn = $derived(
    msg.body.to.map((uid) => group.personName(uid) ?? uid).join(t('decision.sep')),
  );

  const allowed = (arg?: string) => ready && (arg !== undefined || trimmed !== '');

  function requestBody(arg?: string) {
    return {
      t: 'act' as const,
      g: group.g,
      msg: msg.id,
      action: 'choose' as const,
      ...(arg !== undefined ? { arg } : {}),
      ...(trimmed !== '' ? { text: trimmed } : {}),
    };
  }

  async function settleFocus() {
    await tick();
    const next = cardEl.querySelector<HTMLElement>('button:not([disabled]), input:not([disabled])');
    if (next) next.focus({ preventScroll: true });
  }

  async function choose(arg?: string) {
    if (!allowed(arg)) return;
    const hadFocus = cardEl.contains(document.activeElement);
    busy = true;
    failed = '';
    if (hadFocus) {
      cardEl.tabIndex = -1;
      cardEl.focus({ preventScroll: true });
    }
    const answer = await group.home.command(requestBody(arg));
    busy = false;
    if (answer.err) failed = answer.err.code;
    else freeText = '';
    if (hadFocus) await settleFocus();
  }
</script>

<section
  bind:this={cardEl}
  class="card"
  class:need={pending && inTo}
  class:settled={!open}
  use:changed={msg.state.status}
  aria-label={t('decision.kind')}
>
  <header class="card-head">
    <Icon name="fork" />
    <span class="kind">{t(settled ? 'decision.report.kind' : 'decision.kind')}</span>
    {#if taskRow}<span class="mono">T-{taskRow.num}</span>{/if}
    {#if asked}
      <span class="badge looking">{t('decision.asked')}</span>
    {:else if pending}
      {#if inTo}
        <span class="badge solid" data-tone="dawn">{t('decision.needs_you')}</span>
      {:else}
        <span class="badge">{t('decision.waiting_on').replace('{name}', () => waitingOn)}</span>
      {/if}
    {:else if settled}
      <span class="badge" data-tone="ok">
        <Icon name="check" sm />{t('decision.settled.badge')}
      </span>
    {:else if msg.state.status === 'decided'}
      {@const who = memberName(msg.state.by)}
      <span class="badge" data-tone="ok">
        <Icon name="check" sm />
        {t('decision.decided')
          .replace('{name}', () => who)
          .replace('{time}', clock(msg.state.at, prefs.lang))}
      </span>
    {:else if msg.state.status === 'expired'}
      <span class="badge">
        {t('decision.expired').replace('{time}', clock(msg.state.at, prefs.lang))}
      </span>
    {/if}
  </header>

  {#snippet opinion()}
    <div class="opinion">
      <Avatar {...voice} size="sm" />
      <p><b>{t('decision.opinion')}</b> <span>{msg.body.opinion}</span></p>
    </div>
  {/snippet}

  {#if settled}
    <!-- A question the secretary settled within its authority reads as a report: what it chose
         first, then what was asked and why; nothing is left to choose. -->
    <h3 class="settled-note">{settledText}</h3>
    {#if settledOption?.effect}<p class="context">{settledOption.effect}</p>{/if}
    <p class="asked">
      {t('decision.report.asked')
        .replace('{name}', () => memberName(msg.by))
        .replace('{question}', () => msg.body.question)}
    </p>
    {#if msg.body.opinion}{@render opinion()}{/if}
  {:else}
    <h3>{msg.body.question}</h3>
    {#if msg.body.opinion}
      <p class="asked">{t('decision.asked_by').replace('{name}', () => memberName(msg.by))}</p>
    {/if}
    {#if msg.body.context}<p class="context">{msg.body.context}</p>{/if}
    {#if msg.body.opinion}{@render opinion()}{/if}
    {#if asked}
      <!-- Not yet the person's to answer, and no reminder: one quiet line in the secretary's
           voice says who looks first, and that the person may still decide now. -->
      <p class="first">
        <Avatar {...voice} size="sm" />
        <span class="says">
          {inTo
            ? t('decision.asked.note')
            : t('decision.asked.other').replace('{name}', () => waitingOn)}
        </span>
      </p>
    {/if}
  {/if}

  {#if msg.body.options.length && !settled}
    <div class="opts">
      {#each msg.body.options as opt (opt.id)}
        {#if open}
          {@const rec = opt.id === msg.body.recommended}
          <button
            type="button"
            class="opt"
            class:rec
            disabled={!canAct || readonly || busy || overLimit}
            onclick={() => void choose(opt.id)}
          >
            <span class="opt-top">
              <b><span class="key">{opt.id}</span> · {opt.label}</b>
              {#if rec}<span class="badge" data-tone="sky">{t('decision.recommended')}</span>{/if}
            </span>
            <span>{opt.effect}</span>
          </button>
        {:else}
          {@const chosen = msg.state.status === 'decided' && msg.state.choice === opt.id}
          <div class="opt static" class:chosen>
            <b><span class="key">{opt.id}</span> · {opt.label}</b>
            <span>{opt.effect}</span>
            {#if chosen}
              <span class="badge" data-tone="ok">
                <Icon name="check" sm />{t('decision.chosen')}
              </span>
            {:else if opt.id === msg.body.recommended}
              <span class="badge">{t('decision.recommended')}</span>
            {/if}
          </div>
        {/if}
      {/each}
    </div>
  {/if}

  {#if !settled && msg.state.status === 'decided' && msg.state.text !== undefined}
    <p class="answer">{msg.state.text}</p>
  {:else if open}
    {#if failed}<Failure code={failed} />{/if}
    {#if canAct}
      <form
        class="free-answer"
        onsubmit={(event) => {
          event.preventDefault();
          void choose();
        }}
      >
        <input
          class="input grow"
          type="text"
          aria-label={msg.body.options.length
            ? t('decision.custom.label')
            : t('decision.answer.label')}
          aria-invalid={overLimit || undefined}
          aria-describedby={`${uid}-hint`}
          placeholder={msg.body.options.length
            ? t('decision.custom.hint')
            : t('decision.answer.hint')}
          bind:value={freeText}
          disabled={readonly || busy}
          onkeydown={(event) => {
            if (imeKey(event) && event.key === 'Enter') event.preventDefault();
          }}
        />
        <button class="btn" class:btn-dawn={msg.body.options.length === 0} disabled={!canSendText}>
          {t('decision.submit')}
        </button>
      </form>
      {#if overLimit}
        <p class="hint over" id={`${uid}-hint`} role="status">{t('decision.too_long')}</p>
      {:else if inTo}
        <p class="hint" id={`${uid}-hint`}>
          {msg.body.options.length ? t('decision.hint') : t('decision.hint.free')}
        </p>
      {:else}
        <p class="hint" id={`${uid}-hint`}>
          {t('decision.hint.admin').replace('{name}', () => waitingOn)}
        </p>
      {/if}
    {:else if pending}
      <p class="hint">{t('decision.waiting_hint').replace('{name}', () => waitingOn)}</p>
    {/if}
  {/if}
</section>

<style>
  /* The free answer and its button share one row while the field keeps room to be read. */
  .free-answer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-2);

    input {
      flex-basis: 220px;
    }
  }
  .context {
    color: var(--text-2);
    font-size: var(--fs-ui);
  }
  /* Who asked: one quiet line under the question (or, in a report, the question itself). */
  .asked {
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  h3 + .asked {
    margin-top: calc(-1 * var(--sp-2));
  }
  /* The secretary has the card first: a neutral pill whose dot breathes in the accent, as an AI
     at work does. No dawn: nobody is asked yet, so nothing calls for the person. */
  .looking::before {
    content: '';
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--sky);
    animation: -global-pulse 1.6s ease-in-out infinite;
  }
  .first {
    display: flex;
    align-items: flex-start;
    gap: var(--sp-2);
    color: var(--text-3);
    font-size: var(--fs-sm);
    line-height: 1.5;

    :global(.av) {
      flex: none;
    }
    .says {
      min-width: 0;
      padding-top: 1px;
      overflow-wrap: anywhere;
    }
  }
  /* The secretary's opinion, in its own voice: an inset with its picture, before the options it
     weighs. */
  .opinion {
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
      color: var(--text-2);
      overflow-wrap: anywhere;
    }
    b {
      color: var(--text);
      font-weight: 500;
    }
  }

  /* The options are radio cards side by side; they stack where two no longer fit. */
  .opts {
    display: grid;
    gap: var(--sp-2);
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
  }
  .opt {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-height: 56px;
    padding: 10px 14px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    text-align: left;
    font-size: var(--fs-sm);
    line-height: 1.5;
    color: var(--text-2);

    b {
      color: var(--text);
      font-size: var(--fs-ui);
      font-weight: 500;
    }
    .key {
      font-family: var(--font-mono);
      font-size: var(--fs-sm);
    }
    .opt-top {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: var(--sp-2);
    }
    .badge {
      align-self: flex-start;
      margin-top: 4px;
    }
    .opt-top .badge {
      margin-top: 1px;
    }
    /* What the secretary recommends: the accent in its border, and its tag. Still a choice. */
    &.rec {
      border-color: var(--sky);
    }
    /* Decided: the options not taken step back. */
    &.static:not(.chosen) {
      color: var(--text-3);

      b {
        color: var(--text-2);
      }
    }
    /* The one taken: the accent in its border, and a tick. */
    &.chosen {
      border-color: var(--sky);
      background: var(--sky-soft);
      box-shadow: inset 0 0 0 0.5px var(--sky);

      .badge {
        padding: 0;
        background: none;
        color: var(--sky);
      }
    }
  }
  button.opt {
    position: relative;
    isolation: isolate;

    &::before {
      content: '';
      position: absolute;
      inset: 0;
      z-index: -1;
      border-radius: 11px;
      background: var(--surface-2);
      opacity: 0;
      pointer-events: none;
      transition: opacity var(--dur-1) var(--ease);
    }
    &:not([disabled]):active::before {
      opacity: 1;
    }
  }
  @media (hover: hover) {
    button.opt:not([disabled]):hover::before {
      opacity: 1;
    }
  }
  button.opt[disabled] {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .answer {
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
</style>
