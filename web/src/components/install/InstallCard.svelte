<script lang="ts">
  import { accounts } from '../../lib/account';
  import { apartNote, appInstall, browserEnv } from '../../lib/appinstall.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  /** The App card on `#/settings`: how this browser installs SoloDawn as an app, hidden in the
   *  installed app itself (`lib/appinstall.svelte.ts`). */
  const uid = $props.id();
  const way = $derived(appInstall.way(browserEnv()));
  const note = $derived(apartNote(way, accounts.on));
  let busy = $state(false);

  async function install() {
    busy = true;
    try {
      await appInstall.install();
    } catch {
      // `appInstall.install()` cleared the spent prompt; the card falls back to menu instructions.
    } finally {
      busy = false;
    }
  }
</script>

{#if way}
  <section class="card set" aria-labelledby={`${uid}-h`} data-way={way}>
    <header>
      <h3 id={`${uid}-h`}>{t('install.title')}</h3>
      <p>{t('install.lead')}</p>
    </header>
    <div class="set-row">
      <img class="mark" src="icon.svg" alt="" width="40" height="40" />
      <div>
        <b>{t(`install.${way}.title`)}</b>
        <p>{t(`install.${way}.body`)}</p>
      </div>
      {#if way === 'prompt'}
        <button type="button" class="btn btn-primary" disabled={busy} onclick={install}>
          {t('install.prompt.button')}
        </button>
      {:else if way === 'installed'}
        <span class="done"><Icon name="check" /></span>
      {/if}
    </div>
    {#if note}
      <p class="note apart">
        <Icon name="info" sm />
        <span>{t(note)}</span>
      </p>
    {/if}
  </section>
{/if}

<style>
  /* The app's own icon, at the size of an app in a list: what the person will look for. */
  .mark {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 28%;
    box-shadow: var(--shadow-1);
  }
  .set-row > div {
    flex: 1;
    min-width: 0;
  }
  .done {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    border-radius: var(--r-full);
    background: var(--ok-soft);
    color: var(--ok);
  }
  .apart {
    margin: 0 var(--sp-4) var(--sp-4);
  }
</style>
