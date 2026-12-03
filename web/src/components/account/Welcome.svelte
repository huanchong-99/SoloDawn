<script lang="ts">
  // A new account: on to today's prompt and pairing, for the first computer.
  import { accounts } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { say } from './say';

  const uid = $props.id();
</script>

<!-- design-pass: new-user welcome -->
<section class="card account-welcome" aria-labelledby={`${uid}-title`}>
  <h1 id={`${uid}-title`}>
    {say('account.welcome.title', { name: accounts.state.account!.name })}
  </h1>
  <p>{t('account.welcome.body')}</p>
  <button type="button" class="btn btn-dawn" onclick={() => accounts.go('in')}>
    {t('account.welcome.next')}
  </button>
</section>
