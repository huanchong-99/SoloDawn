<script lang="ts">
  // Settings → Account: who is logged in and by which logins, another login, logging out.
  import { accounts, loginLabel, providerName, providers } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import LogoutDialog from './LogoutDialog.svelte';
  import { say } from './say';

  const uid = $props.id();
  const account = $derived(accounts.state.account!);
  const missing = $derived(
    providers.filter((each) => !account.logins.some((login) => login.provider === each)),
  );
  let leaving = $state(false);
  let busy = $state(false);

  async function link(provider: (typeof providers)[number]) {
    busy = true;
    await accounts.link(provider);
    busy = false;
  }
</script>

<!-- design-pass: account card in settings -->
<section class="card set" aria-labelledby={`${uid}-title`}>
  <header><h3 id={`${uid}-title`}>{t('account.settings.title')}</h3></header>
  <div class="set-row">
    <div class="row">
      <Avatar id="account" name={account.name} image={account.avatar} />
      <b>{account.name}</b>
    </div>
    <button type="button" class="btn btn-ghost" onclick={() => (leaving = true)}>
      {t('account.settings.logout')}
    </button>
  </div>
  <div class="set-row">
    <div>
      <b>{t('account.settings.logins')}</b>
      <ul>
        {#each account.logins as login (login.provider)}
          <li>{loginLabel(login)}</li>
        {/each}
      </ul>
    </div>
    {#each missing as provider (provider)}
      <!-- design-pass: "再绑一个" (add another login) -->
      <button
        type="button"
        class="btn"
        disabled={busy}
        aria-label={say('account.settings.link_to', { provider: providerName[provider] })}
        onclick={() => link(provider)}
      >
        {t('account.settings.link')}
      </button>
    {/each}
  </div>
</section>
{#if leaving}<LogoutDialog bind:open={leaving} />{/if}
