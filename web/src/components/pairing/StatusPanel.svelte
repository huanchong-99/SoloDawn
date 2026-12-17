<script lang="ts">
  import Icon from '../Icon.svelte';
  import { asksAccount, offeredAccounts } from '../driver/driver';
  import Permit from '../permit/Permit.svelte';
  import { accountLabel, cliName, type PairingSession, type Stage } from '../../lib/onboard.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';

  let { session }: { session: PairingSession } = $props();
  // A link from `solodawn pair-browser` to a computer already set up: every AI's account type is
  // declared, so nothing is asked again and the groups are all there.
  const rejoined = $derived(
    session.role === 'b' &&
      session.stage === 'ready' &&
      Boolean(session.agents?.length) &&
      session.agents!.every((each) => each.account !== null),
  );
  // An AI gets a card for its question, or to say that it cannot sign in.
  const cards = $derived(
    rejoined ? [] : (session.agents ?? []).filter((each) => asksAccount(each) || !each.login_ok),
  );

  const tones: Partial<Record<Stage, string>> = {
    linking: 'sky',
    confirm: 'dawn',
    accounts: 'dawn',
    ready: 'ok',
    expired: 'danger',
    failed: 'danger',
  };
  const dots: Record<Stage, string> = {
    waiting: 'waiting',
    linking: 'linking',
    confirm: 'needyou',
    accounts: 'needyou',
    ready: 'ok',
    expired: 'down',
    failed: 'down',
  };

  const nodeLine = $derived(
    session.node
      ? [session.node.name, session.node.os, session.node.version].filter(Boolean).join(' · ')
      : session.stage === 'expired' || session.stage === 'failed'
        ? t(`pairing.status.${session.stage}`)
        : t(session.role === 'b' ? 'pairing.step.node_wait_browser' : 'pairing.step.node_wait'),
  );
  // Once enrolled, the step is named by the path that carries the connection.
  const connectTitle = $derived(
    t(
      session.enrolled && session.path
        ? `pairing.step.connect_${session.path.kind}`
        : 'pairing.step.connect',
    ),
  );
  const connectLine = $derived(
    t(
      session.enrolled
        ? 'pairing.step.connect_ready'
        : session.stage === 'confirm'
          ? 'pairing.step.connect_confirm'
          : 'pairing.step.connect_try',
    ),
  );
  const foundLine = $derived.by(() => {
    if (!session.agents) return t('pairing.step.ai_wait');
    if (session.agents.length === 0) return t('pairing.step.ai_none');
    const sep = prefs.lang === 'zh-CN' ? '、' : ', ';
    const names = session.agents.map((item) => cliName(item.agent)).join(sep);
    return t('pairing.step.ai_found').replace('{list}', names);
  });

  type StepMark = 'done' | 'active' | 'needyou' | 'error' | 'todo';

  function stepState(n: 1 | 2 | 3 | 4): StepMark {
    if (session.error?.step === n) return 'error';
    if (n <= 2) {
      if (session.node) return 'done';
      return n === 1 && session.stage === 'waiting' ? 'active' : 'todo';
    }
    if (n === 3) {
      if (session.enrolled) return 'done';
      if (session.stage === 'confirm') return 'needyou';
      return session.node && session.stage === 'linking' ? 'active' : 'todo';
    }
    if (session.stage === 'ready') return 'done';
    if (session.stage === 'accounts') return 'needyou';
    return session.enrolled && session.stage !== 'failed' ? 'active' : 'todo';
  }

  const errorText = $derived(
    session.error
      ? t(`pairing.error.${session.error.key}`).replace('{code}', session.error.code ?? '')
      : '',
  );
</script>

{#snippet marker(state: StepMark)}
  {#if state === 'done'}
    <span class="mark ok"><Icon name="check" /></span>
  {:else if state === 'needyou'}
    <span class="st step-dot" data-st="needyou" aria-hidden="true"><i></i></span>
  {:else if state === 'active'}
    <span class="spin" aria-hidden="true"></span>
  {:else if state === 'error'}
    <span class="mark err"><Icon name="alert" /></span>
  {:else}
    <Icon name="plus" />
  {/if}
{/snippet}

<section class="card" aria-labelledby="st-h">
  <header class="card-head">
    <h2 class="kind" id="st-h">{t('pairing.status.title')}</h2>
    <span class="badge" data-tone={tones[session.stage]}>
      <span class="st" data-st={dots[session.stage]}><i></i></span>
      <span>{t(`pairing.status.${session.stage}`)}</span>
    </span>
  </header>

  <div role="status" aria-live="polite">
    <ol class="link-steps">
      <li class:todo={stepState(1) === 'todo'}>
        {@render marker(stepState(1))}
        <div>
          <b>{t('pairing.step.node')}</b>
          <span class="muted">{nodeLine}</span>
        </div>
      </li>
      <li class:todo={stepState(2) === 'todo'}>
        {@render marker(stepState(2))}
        <div>
          <b>{t('pairing.step.identity')}</b>
          {#if session.node}
            <span class="muted">
              <span>{t('pairing.step.fingerprint')}</span>
              <code>{session.node.fingerprint}</code>
            </span>
          {:else}
            <span class="muted">{t('pairing.step.identity_wait')}</span>
          {/if}
        </div>
      </li>
      <li class:todo={stepState(3) === 'todo'}>
        {@render marker(stepState(3))}
        <div>
          <b>{connectTitle}</b>
          <span class="muted">{connectLine}</span>
        </div>
      </li>
      <li class:todo={stepState(4) === 'todo'}>
        {@render marker(stepState(4))}
        <div>
          <b>{t('pairing.step.ai')}</b>
          <span class={session.agents ? undefined : 'muted'}>{foundLine}</span>
        </div>
      </li>
    </ol>
  </div>

  {#if session.error}
    <p class="note" data-tone="danger" role="alert">
      <Icon name="alert" sm />
      <span>{errorText}</span>
    </p>
  {/if}

  {#if session.alreadyPaired}
    <p class="note">
      <Icon name="info" sm />
      <span>{t('pairing.already_paired')}</span>
    </p>
  {/if}

  {#if session.hasRelay}
    <p class="note">
      <Icon name="info" sm />
      <span>{t('pairing.status.relay_note')}</span>
    </p>
  {/if}
</section>

{#if session.stage === 'confirm' && session.node}
  <section class="card need" aria-labelledby="confirm-h">
    <header class="card-head">
      <h2 class="kind" id="confirm-h">{t('pairing.confirm.title')}</h2>
    </header>
    <p class="confirm-body">
      {t('pairing.confirm.body').replace('{name}', () => session.node!.name)}
    </p>
    <p class="muted">
      <span>{t('pairing.step.fingerprint')}</span>
      <code>{session.node.fingerprint}</code>
    </p>
    <button
      type="button"
      class="btn btn-dawn trust-btn"
      onclick={() => void session.trustComputer()}
    >
      {t('pairing.confirm.trust')}
    </button>
  </section>
{/if}

<Permit
  name={session.node?.name ?? ''}
  os={session.node?.os ?? ''}
  relayed={session.path?.kind === 'relay'}
  permissions={session.permissions}
  ask={(body) => session.permit(body)}
  open
/>

{#each cards as item (item.agent)}
  {@const label = cliName(item.agent)}
  {@const asked = asksAccount(item)}
  <section class="card" class:need={item.account === null} aria-labelledby={`acct-h-${item.agent}`}>
    <header class="card-head">
      <h2 class="kind" id={`acct-h-${item.agent}`}>
        {asked ? t('pairing.acct.title').replace('{name}', label) : label}
      </h2>
    </header>
    {#if asked}
      <fieldset class="acct" disabled={session.busy}>
        <legend class="sr">{t('pairing.acct.legend')} · {label}</legend>
        {#each offeredAccounts(item.driver) as acct (acct)}
          <label>
            <input
              type="radio"
              name={`acct-${item.agent}`}
              value={acct}
              checked={item.account === acct}
              onchange={() => void session.setAccount(item.agent, acct)}
            />
            <span>
              <b>{accountLabel(acct, item.agent)}</b>
              <span>{t(`pairing.acct.${acct}_body`)}</span>
            </span>
          </label>
        {/each}
      </fieldset>
    {/if}
    {#if !item.login_ok}
      <p class="note" data-tone="danger" role="status">
        <Icon name="alert" sm />
        <span>
          <b>{t('nodes.ai.reauth.title').replace('{cli}', label)}</b>
          {t('nodes.ai.reauth.body').replace('{name}', () => session.node?.name ?? '')}
        </span>
      </p>
    {/if}
    {#if asked}
      <p class="hint">{t('pairing.acct.hint')}</p>
    {/if}
  </section>
{/each}

{#if rejoined}
  <!-- A computer already set up took this browser back: nothing is asked again. -->
  <p class="rejoined" role="status">
    <span class="rejoined-mark"><Icon name="check" /></span>
    <b>{t('pairing.rejoined')}</b>
  </p>
  <a class="btn btn-dawn done-btn" href={href('groups')}>
    {t('pairing.go_groups')}
  </a>
{:else if session.stage === 'ready'}
  <a class="btn btn-dawn done-btn" href={href('nodes')}>
    {t('pairing.done')}
  </a>
{:else if session.alreadyPaired}
  <a class="btn btn-dawn done-btn" href={href('groups')}>
    {t('pairing.go_groups')}
  </a>
{/if}

<style>
  /* The steps as a list: a 20px glyph, the step, and under it what is known so far. */
  .link-steps li {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    gap: 10px;
    padding: 10px 0;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.5;
  }
  .link-steps li + li {
    border-top: 1px solid var(--line);
  }
  .link-steps li:first-child {
    padding-top: 0;
  }
  .link-steps b {
    display: block;
    color: var(--text);
    font-size: var(--fs-ui);
    font-weight: 500;
  }
  .link-steps span:not(.muted) {
    color: var(--text-2);
  }
  .link-steps :global(.i) {
    margin-top: 1px;
  }
  .link-steps .todo b {
    color: var(--text-3);
  }
  .step-dot {
    justify-content: center;
    width: 20px;
    height: 20px;
    margin-top: 1px;
  }
  .mark {
    display: inline-flex;
  }
  /* A step that is done lands. */
  .mark.ok {
    color: var(--ok);
    animation: done var(--dur-4) var(--spring);
  }
  @keyframes done {
    from {
      opacity: 0;
      transform: scale(0.6);
    }
  }
  .mark.err {
    color: var(--danger);
  }
  .spin {
    width: 16px;
    height: 16px;
    margin: 3px 2px;
    border-radius: 50%;
    border: 2px solid var(--surface-3);
    border-top-color: var(--sky);
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .confirm-body {
    font-size: var(--fs-ui);
    color: var(--text-2);
  }
  /* Rejoined: a round tick that lands, and one line in the result's colour, on its soft fill. */
  .rejoined {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-lg);
    background: var(--ok-soft);

    b {
      font-size: var(--fs-md);
      font-weight: 600;
    }
  }
  .rejoined-mark {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--ok);
    color: var(--on-ok);
    animation: done var(--dur-4) var(--spring);
  }
  .done-btn,
  .trust-btn {
    width: 100%;
    height: 44px;
  }
</style>
