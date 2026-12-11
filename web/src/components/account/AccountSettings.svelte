<script lang="ts">
  // Settings → Account: who is logged in and by which logins, another login, logging out.
  import { accounts, loginLabel, providerName, providers } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import LogoutDialog from './LogoutDialog.svelte';
  import ProviderMark from './ProviderMark.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  const uid = $props.id();
  const account = $derived(accounts.state.account!);
  const missing = $derived(
    providers.filter((each) => !account.logins.some((login) => login.provider === each)),
  );
  let leaving = $state(false);
  const busy = new Busy();

  $effect(() => {
    if (accounts.takeLinkFailed()) busy.failed = 'account.settings.link_failed';
  });

  const link = (provider: (typeof providers)[number]) => busy.run(() => accounts.link(provider));
</script>

<section class="card set account-card" aria-labelledby={`${uid}-title`}>
  <header><h3 id={`${uid}-title`}>{t('account.settings.title')}</h3></header>
  <div class="set-row who">
    <div class="row">
      <Avatar id="account" name={account.name} image={account.avatar} />
      <div>
        <b>{account.name}</b>
        <p>{t('account.settings.note')}</p>
      </div>
    </div>
    <button type="button" class="btn logout" onclick={() => (leaving = true)}>
      {t('account.settings.logout')}
    </button>
  </div>
  <div class="set-row logins">
    <div>
      <b>{t('account.settings.logins')}</b>
      <ul>
        {#each account.logins as login (login.provider)}
          <li><ProviderMark provider={login.provider} size="sm" />{loginLabel(login)}</li>
        {/each}
      </ul>
    </div>
    {#each missing as provider (provider)}
      <button
        type="button"
        class="btn btn-sm"
        disabled={busy.on}
        aria-label={say('account.settings.link_to', { provider: providerName[provider] })}
        onclick={() => link(provider)}
      >
        <ProviderMark {provider} size="sm" />{t('account.settings.link')}
      </button>
    {/each}
  </div>
  <div class="fail"><Failed {busy} /></div>
</section>
{#if leaving}<LogoutDialog bind:open={leaving} />{/if}

<style>
  .who {
    --av: 44px;

    .row {
      gap: var(--sp-3);
    }
    b {
      font-size: var(--fs-md);
    }
  }
  .fail:not(:empty) {
    padding: 0 var(--sp-4) var(--sp-3);
  }
  .logins {
    align-items: flex-start;

    ul {
      display: grid;
      gap: 4px;
      margin-top: 6px;
    }
    li {
      display: flex;
      align-items: center;
      gap: 6px;
      color: var(--text-2);
      font-size: var(--fs-sm);
    }
  }
</style>
