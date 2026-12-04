<script lang="ts">
  // The first page of onboarding on the official service: log in with Google or GitHub. There is
  // no way on without logging in; the footer tells how to host it instead.
  import { accounts } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import ProviderMark from './ProviderMark.svelte';

  const uid = $props.id();
  let selfHost: HTMLDialogElement;
  const busy = new Busy();
  /** Whether the sign-in service answered which providers it has. While it cannot be reached
   *  there is nothing to press: the note stands where the buttons will, and boot tries again. */
  const reached = $derived(accounts.providers.length > 0);
  $effect(() => {
    const failed = reached ? 'account.login.failed' : 'account.login.unreachable';
    busy.failed = accounts.state.failed ? failed : undefined;
  });
</script>

<section class="card account-login" aria-labelledby={`${uid}-title`}>
  <img class="logo" src="icon.svg" alt="" />
  <h1 id={`${uid}-title`}>{t('account.login.title')}</h1>
  <!-- What the account is for, and what it is not: two lines, the second the one that counts. -->
  <ul class="terms">
    <li><Icon name="compass" sm /><span>{t('account.login.find')}</span></li>
    <li><Icon name="key" sm /><span>{t('account.login.key')}</span></li>
  </ul>
  {#if reached}
    <div class="providers">
      {#each accounts.providers as provider (provider)}
        <button type="button" class="btn provider" onclick={() => accounts.choose(provider)}>
          <ProviderMark {provider} />
          <span class="grow">{t(`account.login.${provider}`)}</span>
          <Icon name="arrow" sm />
        </button>
      {/each}
    </div>
  {/if}
  <Failed
    {busy}
    hint={reached ? 'account.login.failed_hint' : 'account.login.unreachable_hint'}
    retrying={!reached}
  />
  <p class="hint"><Icon name="lock" sm /><span>{t('account.login.stores')}</span></p>
  <footer>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => selfHost.showModal()}>
      {t('account.login.self')}
    </button>
  </footer>
</section>

<dialog bind:this={selfHost} class="dlg self-host" aria-labelledby={`${uid}-self`}>
  <header>
    <span class="tile" aria-hidden="true"><Icon name="home" /></span>
    <h2 id={`${uid}-self`}>{t('account.self.title')}</h2>
  </header>
  <p>{t('account.self.body')}</p>
  <footer class="row">
    <span class="grow"></span>
    <button type="button" class="btn" onclick={() => selfHost.close()}>
      {t('account.self.close')}
    </button>
  </footer>
</dialog>

<style>
  .account-login {
    align-items: center;
    text-align: center;
  }
  .logo {
    width: 44px;
    height: 44px;
    border-radius: 12px;
  }
  /* The two terms of the account, as a quiet inset list: left-aligned, glyph first. */
  .terms {
    display: grid;
    gap: var(--sp-2);
    width: 100%;
    padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-md);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
    text-align: start;

    li {
      display: grid;
      grid-template-columns: 16px minmax(0, 1fr);
      gap: var(--sp-2);
    }
    li:last-child {
      color: var(--text);
    }
    :global(.i) {
      margin-top: 2px;
      color: var(--text-3);
    }
  }
  .providers {
    display: grid;
    gap: var(--sp-2);
    width: 100%;
    margin-top: var(--sp-1);
  }
  /* A provider is a plain button the card's width, 48 px: its neutral mark, the words, and an
     arrow that steps forward under the pointer. */
  .provider {
    height: 48px;
    padding: 0 var(--sp-3) 0 10px;
    gap: var(--sp-3);
    justify-content: flex-start;
    font-size: var(--fs-md);
    text-align: start;

    > :global(.i) {
      color: var(--text-3);
      transition: transform var(--dur-2) var(--ease);
    }
  }
  @media (hover: hover) {
    .provider:hover > :global(.i) {
      transform: translateX(2px);
    }
  }
  /* The trust line: the lock runs with the words, so a wrapped line stays centred. */
  .account-login .hint {
    display: block;
    text-wrap: balance;

    :global(.i) {
      display: inline;
      margin-right: 4px;
      vertical-align: -2px;
    }
  }
  footer {
    width: 100%;
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
  }
  .self-host header {
    display: grid;
    justify-items: start;
    gap: var(--sp-3);
  }
  .tile {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--surface-2);
    color: var(--text-2);
  }
  .self-host > p {
    margin: var(--sp-2) 0 var(--sp-5);
    color: var(--text-2);
    font-size: var(--fs-ui);
    line-height: 1.6;
  }
</style>
