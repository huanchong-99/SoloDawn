<script lang="ts">
  // The demo's stand-in for the provider's consent page. Only a development server draws it
  // (AccountFlow imports it behind the development switch); a real login leaves for the provider.
  import { accounts, providerName } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { say } from './say';

  let { paired }: { paired: () => Promise<boolean> } = $props();
  const uid = $props.id();
  const provider = $derived(providerName[accounts.state.provider!]);
  let busy = $state(false);

  async function agree() {
    busy = true;
    await accounts.agree(await paired());
    if (accounts.state.phase === 'in') location.hash = href('groups');
  }
</script>

<!-- design-pass: simulated consent page; must read clearly as a demo, not as the provider -->
<section class="card account-consent" aria-labelledby={`${uid}-title`}>
  <p class="note" data-tone="dawn" role="note">{t('account.consent.demo')}</p>
  <h1 id={`${uid}-title`}>{say('account.consent.title', { provider })}</h1>
  <p>{t('account.consent.shares')}</p>
  <ul>
    <li>{t('account.consent.name')}</li>
    <li>{t('account.consent.avatar')}</li>
    <li>{t('account.consent.email')}</li>
  </ul>
  <footer class="row">
    <button
      type="button"
      class="btn btn-ghost"
      disabled={busy}
      onclick={() => accounts.go('login')}
    >
      {t('account.cancel')}
    </button>
    <button type="button" class="btn btn-dawn" disabled={busy} onclick={agree}>
      {t('account.consent.agree')}
    </button>
  </footer>
</section>
