<script lang="ts">
  // On a device already in the account: a new device is logging in. The person picks the number
  // it shows, or "not me". Its name and browser are only what it says of itself. The card comes
  // down from the top of the screen (up from the bottom edge on a phone), and its three numbers
  // land one after another: the numbers are what the person looks at. Focus starts on the
  // title, never on a number, so a stray Enter answers nothing. Put away unanswered (Escape), the
  // request stays: a small dawn pill under the top bar opens it again.
  import { accounts, type LoginRequest } from '../../lib/account';
  import { clock } from '../../lib/when';
  import { prefs, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  const uid = $props.id();
  const request = $derived(
    accounts.on && accounts.state.phase === 'in' ? accounts.state.request : undefined,
  );
  const answered = $derived(accounts.state.answered);
  let dialog = $state<HTMLDialogElement>();
  let title = $state<HTMLElement>();
  const busy = new Busy();
  let picked = $state<number>();
  /** The request the person put away unanswered: it waits under the pill. */
  let later = $state.raw<LoginRequest>();

  $effect(() => {
    if (request && later !== request && !dialog!.open) open();
  });

  function open() {
    later = undefined;
    dialog!.showModal();
    title!.focus();
  }

  async function answer(code: number | undefined) {
    picked = code;
    await busy.run(() => accounts.answer(code));
  }

  /** Answered, the request is done; unanswered, it is only put away. */
  function closed() {
    if (answered) accounts.dismiss();
    else later = request;
  }
</script>

{#if request}
  <dialog bind:this={dialog} class="dlg ask" aria-labelledby={`${uid}-title`} onclose={closed}>
    <header>
      <span class="tile" aria-hidden="true"><Icon name="shield" /></span>
      <div>
        <h2 id={`${uid}-title`} tabindex="-1" bind:this={title}>{t('account.ask.title')}</h2>
        <p>{say('account.ask.lead', { device: request.device, browser: request.browser })}</p>
      </div>
    </header>
    {#if answered === 'added'}
      <p class="note" data-tone="ok" role="status">
        <Icon name="check" sm /><span>{say('account.ask.added', { name: request.device })}</span>
      </p>
    {:else if answered === 'refused'}
      <div class="note" data-tone="danger" role="alert">
        <Icon name="shield" sm />
        <span><b>{t('account.ask.refused')}</b> {t('account.ask.advice')}</span>
      </div>
    {:else}
      <fieldset class="account-choices" disabled={busy.on}>
        <legend>{t('account.ask.pick')}</legend>
        <div class="numbers">
          {#each request.choices as choice, i (choice)}
            <button
              type="button"
              class="number"
              class:picked={busy.on && picked === choice}
              style:--i={i}
              onclick={() => answer(choice)}
            >
              {choice}
            </button>
          {/each}
        </div>
      </fieldset>
    {/if}
    <!-- What the new device says of itself, and what the server saw: small, under the numbers. -->
    <dl class="account-request">
      <dt>{t('account.ask.device')}</dt>
      <dd>{request.device} <small class="badge">{t('account.ask.self')}</small></dd>
      <dt>{t('account.ask.browser')}</dt>
      <dd>{request.browser} <small class="badge">{t('account.ask.self')}</small></dd>
      <dt>{t('account.ask.place')}</dt>
      <dd>{request.place}</dd>
      <dt>{t('account.ask.time')}</dt>
      <dd>
        <time datetime={new Date(request.at).toISOString()}>{clock(request.at, prefs.lang)}</time>
      </dd>
      <dt>{t('account.ask.fingerprint')}</dt>
      <dd><code>{request.fingerprint}</code></dd>
    </dl>
    <Failed {busy} />
    <footer class="row">
      {#if answered}
        <span class="grow"></span>
        <button type="button" class="btn" onclick={() => dialog!.close()}>
          {t('account.ask.close')}
        </button>
      {:else}
        <button
          type="button"
          class="btn btn-danger not-me"
          disabled={busy.on}
          onclick={() => answer(undefined)}
        >
          {t('account.ask.not_me')}
        </button>
      {/if}
    </footer>
  </dialog>
  {#if later === request && !answered}
    <button type="button" class="later" onclick={open}>
      <span class="dot" aria-hidden="true"></span>{t('account.ask.later')}
    </button>
  {/if}
{/if}

<style>
  /* The heading takes the first focus without a ring: it is not a control. */
  h2:focus {
    outline: none;
  }
  /* A request put away: one soft dawn pill under the top bar (a person is needed). */
  .later {
    position: fixed;
    top: calc(var(--bar-h) + var(--sp-2));
    left: 50%;
    z-index: 20;
    display: inline-flex;
    align-items: center;
    gap: var(--sp-2);
    height: 32px;
    padding: 0 var(--sp-3);
    border: 1px solid var(--need-line);
    border-radius: var(--r-full);
    background: var(--dawn-soft);
    box-shadow: var(--shadow-pop);
    color: var(--dawn-text);
    font-size: var(--fs-sm);
    font-weight: 500;
    translate: -50% 0;
    animation:
      drop var(--dur-4) var(--spring),
      appear var(--dur-2) var(--ease-out);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dawn);
  }
  .ask {
    display: grid;
    gap: var(--sp-4);
  }
  .ask:not([open]) {
    display: none;
  }
  /* From the top of the screen, as a word from another device; on a phone the sheet comes up
     from the bottom edge as every sheet does (base.css). */
  @media (min-width: 768px) {
    .ask {
      margin-top: 12vh;
    }
    .ask[open] {
      animation:
        ask-in var(--dur-4) var(--spring),
        appear var(--dur-2) var(--ease-out);
    }
  }
  @keyframes ask-in {
    from {
      transform: translateY(-32px) scale(0.98);
    }
  }
  header {
    display: flex;
    gap: var(--sp-3);
    align-items: flex-start;

    p {
      margin-top: 2px;
      color: var(--text-2);
      font-size: var(--fs-ui);
    }
  }
  .tile {
    display: grid;
    place-items: center;
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--sky-soft);
    color: var(--sky);
  }
  fieldset {
    display: grid;
    gap: var(--sp-3);
    min-width: 0;
    margin: 0;
    padding: var(--sp-4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface-2);
    text-align: center;
  }
  legend {
    float: left;
    width: 100%;
    color: var(--text-2);
    font-size: var(--fs-sm);
    font-weight: 500;
  }
  /* Three numbers as three large keys of equal width. */
  .numbers {
    clear: both;
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--sp-2);
  }
  .number {
    position: relative;
    isolation: isolate;
    height: 72px;
    border: 1px solid var(--line);
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: var(--shadow-1);
    color: var(--text);
    font-size: 34px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.02em;
    animation: land var(--dur-4) var(--spring) calc(160ms + var(--i) * 60ms) backwards;
    transition: transform var(--dur-1) var(--ease);

    &::before {
      content: '';
      position: absolute;
      inset: 0;
      z-index: -1;
      border-radius: inherit;
      background: var(--sky-soft);
      opacity: 0;
      transition: opacity var(--dur-1) var(--ease);
    }
    &:active {
      transform: scale(0.96);
    }
    &:focus-visible::before,
    &.picked::before {
      opacity: 1;
    }
  }
  .picked {
    border-color: var(--sky);
    color: var(--sky);
  }
  @media (hover: hover) {
    .number:not(:disabled):hover::before {
      opacity: 1;
    }
  }
  fieldset:disabled .number:not(.picked) {
    opacity: 0.5;
  }
  /* The details: label and value on one line each, in a compact grid. */
  .account-request {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px var(--sp-4);
    font-size: var(--fs-sm);

    dt {
      color: var(--text-3);
    }
    dd {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;
      min-width: 0;
    }
    code {
      letter-spacing: 0.04em;
    }
  }
  footer {
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
  }
  .not-me {
    width: 100%;
  }
</style>
