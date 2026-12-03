<script lang="ts">
  // An account meets the devices this browser already has. `bind`: the account has none yet.
  // `conflict`: it holds another set, which cannot be merged with this one; rebinding drops that
  // set from the account, after a second confirmation (`rebind`).
  import { accounts } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import DeviceList from './DeviceList.svelte';
  import { say } from './say';

  const uid = $props.id();
  const acct = $derived(accounts.state);
  const names = $derived(acct.bound.map((each) => each.name).join('、'));
  let busy = $state(false);

  async function bind(replace: boolean) {
    busy = true;
    await accounts.bind(replace);
    location.hash = href('groups');
  }
</script>

{#if acct.phase === 'bind'}
  <!-- design-pass: existing-user binding -->
  <section class="card account-bind" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.bind.title')}</h1>
    <p>{t('account.bind.body')}</p>
    <DeviceList devices={acct.devices} />
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy}
        onclick={() => accounts.go('login')}
      >
        {t('account.cancel')}
      </button>
      <button type="button" class="btn btn-dawn" disabled={busy} onclick={() => bind(false)}>
        {t('account.bind.confirm')}
      </button>
    </footer>
  </section>
{:else if acct.phase === 'conflict'}
  <!-- design-pass: account already bound to other devices -->
  <section class="card account-conflict" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.conflict.title')}</h1>
    <p>{t('account.conflict.body')}</p>
    <h2 class="sec-title">{t('account.conflict.bound')}</h2>
    <DeviceList devices={acct.bound} />
    <h2 class="sec-title">{t('account.conflict.yours')}</h2>
    <DeviceList devices={acct.devices} />
    <footer class="row">
      <button type="button" class="btn btn-ghost" onclick={() => accounts.go('login')}>
        {t('account.cancel')}
      </button>
      <button type="button" class="btn btn-danger" onclick={() => accounts.go('rebind')}>
        {t('account.conflict.rebind')}
      </button>
    </footer>
  </section>
{:else}
  <!-- design-pass: rebind second confirmation -->
  <section class="card account-rebind" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.rebind.title')}</h1>
    <p>{say('account.rebind.body', { names })}</p>
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy}
        onclick={() => accounts.go('conflict')}
      >
        {t('account.back')}
      </button>
      <button type="button" class="btn btn-danger solid" disabled={busy} onclick={() => bind(true)}>
        {t('account.rebind.confirm')}
      </button>
    </footer>
  </section>
{/if}
