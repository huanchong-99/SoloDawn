<script lang="ts">
  // The demo's stand-in for the provider's consent page. Only a development server draws it
  // (AccountFlow imports it behind the development switch); a real login leaves for the provider.
  // It must never pass for the provider's page: a hatched band names it a simulation, and the
  // provider is only its name and neutral mark.
  import { accounts, providerName } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Icon from '../Icon.svelte';
  import ProviderMark from './ProviderMark.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  let { paired }: { paired: () => Promise<boolean> } = $props();
  const uid = $props.id();
  const chosen = $derived(accounts.state.provider!);
  const provider = $derived(providerName[chosen]);
  const busy = new Busy();

  async function agree() {
    const done = await busy.run(async () => accounts.agree(await paired()));
    if (done && accounts.state.phase === 'in') location.hash = href('groups');
  }
</script>

<section class="card account-consent" aria-labelledby={`${uid}-title`}>
  <p class="demo" role="note">
    <span class="badge">{t('account.consent.badge')}</span>
    <span>{t('account.consent.demo')}</span>
  </p>
  <div class="pair" aria-hidden="true">
    <img src="icon.svg" alt="" />
    <span class="link"></span>
    <ProviderMark provider={chosen} />
  </div>
  <h1 id={`${uid}-title`}>{say('account.consent.title', { provider })}</h1>
  <p>{t('account.consent.shares')}</p>
  <ul class="shares">
    <li><Icon name="check" sm />{t('account.consent.name')}</li>
    <li><Icon name="check" sm />{t('account.consent.avatar')}</li>
    <li><Icon name="check" sm />{t('account.consent.email')}</li>
  </ul>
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
    <button type="button" class="btn btn-dawn" disabled={busy.on} onclick={agree}>
      {t('account.consent.agree')}
    </button>
  </footer>
</section>

<style>
  /* The band of the simulation runs along the card's top edge, hatched in the inset fills, so
     the page reads as a stand-in at a glance and in a screenshot. */
  .account-consent {
    overflow: hidden;
  }
  .demo {
    display: flex;
    margin: calc(-1 * var(--card-pt)) calc(-1 * var(--card-px)) var(--sp-2);
    align-items: center;
    gap: var(--sp-2);
    min-height: 36px;
    padding: 6px var(--card-px);
    border-bottom: 1px solid var(--line);
    background: repeating-linear-gradient(
      -45deg,
      var(--surface-2) 0 8px,
      var(--surface-3) 8px 16px
    );
    color: var(--text-2);
    font-size: var(--fs-xs);
    line-height: 1.4;
  }
  .demo .badge {
    background: var(--text);
    color: var(--surface);
    font-weight: 600;
  }
  /* SoloDawn and the provider, joined by a short dotted line. */
  .pair {
    display: flex;
    align-items: center;
    gap: var(--sp-2);

    img {
      width: 28px;
      height: 28px;
      border-radius: 8px;
    }
  }
  .link {
    width: 28px;
    border-top: 2px dotted var(--line-strong);
  }
  .shares {
    display: grid;
    gap: 2px;
    padding: var(--sp-1) var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);

    li {
      display: flex;
      align-items: center;
      gap: var(--sp-2);
      min-height: 36px;
      font-size: var(--fs-ui);
    }
    li + li {
      border-top: 1px solid var(--line);
    }
    :global(.i) {
      color: var(--text-3);
    }
  }
</style>
