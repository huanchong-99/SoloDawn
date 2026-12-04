<script lang="ts">
  // An account meets the devices this browser already has. `bind`: the account has none yet.
  // `conflict`: it holds another set, which cannot be merged with this one; rebinding drops that
  // set from the account, after a second confirmation (`rebind`). When this browser's log forked
  // from the account's copy, a rebind cannot help: the card says so and offers only "Cancel",
  // which is then a plain button, the one way on.
  import { accounts } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Icon from '../Icon.svelte';
  import DeviceList from './DeviceList.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  const uid = $props.id();
  const acct = $derived(accounts.state);
  const names = $derived(acct.bound.map((each) => each.name).join('、'));
  const busy = new Busy();

  async function bind(replace: boolean) {
    if (await busy.run(() => accounts.bind(replace))) location.hash = href('groups');
  }
</script>

{#if acct.phase === 'bind'}
  <section class="card account-bind" aria-labelledby={`${uid}-title`}>
    <span class="mark" aria-hidden="true"><Icon name="key" /></span>
    <h1 id={`${uid}-title`}>{t('account.bind.title')}</h1>
    <p>{t('account.bind.body')}</p>
    <DeviceList devices={acct.devices} />
    <Failed {busy} />
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy.on}
        onclick={() => accounts.go('login')}
      >
        {t('account.cancel')}
      </button>
      <button type="button" class="btn btn-dawn" disabled={busy.on} onclick={() => bind(false)}>
        {t('account.bind.confirm')}
      </button>
    </footer>
  </section>
{:else if acct.phase === 'conflict'}
  <section class="card account-conflict" aria-labelledby={`${uid}-title`}>
    <span class="mark" aria-hidden="true"><Icon name="alert" /></span>
    <h1 id={`${uid}-title`}>{t('account.conflict.title')}</h1>
    <p>{t(acct.forked ? 'account.conflict.forked' : 'account.conflict.body')}</p>
    <!-- The two sets side by side, apart: they cannot be merged. -->
    <div class="sets">
      <div class="set">
        <h2 class="sec-title">{t('account.conflict.bound')}</h2>
        <DeviceList devices={acct.bound} />
      </div>
      <span class="apart" aria-hidden="true"><Icon name="x" sm /></span>
      <div class="set">
        <h2 class="sec-title">{t('account.conflict.yours')}</h2>
        <DeviceList devices={acct.devices} />
      </div>
    </div>
    <footer class="row">
      <button
        type="button"
        class="btn"
        class:btn-ghost={!acct.forked}
        onclick={() => accounts.go('login')}
      >
        {t('account.cancel')}
      </button>
      {#if !acct.forked}
        <button type="button" class="btn btn-danger" onclick={() => accounts.go('rebind')}>
          {t('account.conflict.rebind')}
        </button>
      {/if}
    </footer>
  </section>
{:else}
  <section class="card account-rebind" aria-labelledby={`${uid}-title`}>
    <span class="mark" data-tone="danger" aria-hidden="true"><Icon name="alert" /></span>
    <h1 id={`${uid}-title`}>{t('account.rebind.title')}</h1>
    <p>{say('account.rebind.body', { names })}</p>
    <Failed {busy} />
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy.on}
        onclick={() => accounts.go('conflict')}
      >
        {t('account.back')}
      </button>
      <button
        type="button"
        class="btn btn-danger solid"
        disabled={busy.on}
        onclick={() => bind(true)}
      >
        {t('account.rebind.confirm')}
      </button>
    </footer>
  </section>
{/if}

<style>
  .sets {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    align-items: start;
    gap: var(--sp-3);
  }
  .set {
    display: grid;
    gap: var(--sp-2);
  }
  /* Each set brings its own heads (computers, browsers): the head of the set leads them. */
  .set > .sec-title {
    color: var(--text);
  }
  .apart {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    margin-top: 40px;
    border-radius: 50%;
    background: var(--surface-3);
    color: var(--text-3);
  }
  @media (max-width: 600px) {
    .sets {
      grid-template-columns: minmax(0, 1fr);
    }
    .apart {
      margin: 0 auto;
    }
  }
</style>
