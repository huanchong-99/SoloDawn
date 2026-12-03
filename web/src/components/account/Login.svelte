<script lang="ts">
  // The first page of onboarding on the official service: log in with Google or GitHub. There is
  // no way on without logging in; the footer tells how to host it instead.
  import { accounts, providers } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  const uid = $props.id();
  let selfHost: HTMLDialogElement;
</script>

<!-- design-pass: login page (title, two provider buttons, privacy line, footer link) -->
<section class="card account-login" aria-labelledby={`${uid}-title`}>
  <h1 id={`${uid}-title`}>{t('account.login.title')}</h1>
  <p class="muted">{t('account.login.lead')}</p>
  <div class="row">
    {#each providers as provider (provider)}
      <!-- design-pass: provider button; text and a neutral icon only, no brand artwork -->
      <button type="button" class="btn btn-dawn" onclick={() => accounts.choose(provider)}>
        <Icon name="key" sm />
        <span>{t(`account.login.${provider}`)}</span>
      </button>
    {/each}
  </div>
  <p class="hint"><Icon name="lock" sm /><span>{t('account.login.stores')}</span></p>
  <footer>
    <button type="button" class="btn btn-ghost btn-sm" onclick={() => selfHost.showModal()}>
      {t('account.login.self')}
    </button>
  </footer>
</section>

<!-- design-pass: self-hosting explanation dialog -->
<dialog bind:this={selfHost} class="dlg" aria-labelledby={`${uid}-self`}>
  <header><h2 id={`${uid}-self`}>{t('account.self.title')}</h2></header>
  <p>{t('account.self.body')}</p>
  <footer class="row">
    <span class="grow"></span>
    <button type="button" class="btn" onclick={() => selfHost.close()}>
      {t('account.self.close')}
    </button>
  </footer>
</dialog>
