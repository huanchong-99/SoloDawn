<script lang="ts">
  // Logging out: of the account only, this device keeping its key and its computers; or also
  // removing this device, as on someone else's computer. The last device cannot be removed.
  import { accounts, removable } from '../../lib/account';
  import { href } from '../../lib/route.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';

  let { open = $bindable() }: { open: boolean } = $props();
  const uid = $props.id();
  let dialog: HTMLDialogElement;
  const busy = new Busy();
  const last = $derived(!removable(accounts.state.devices));

  $effect(() => dialog.showModal());

  async function leave(removeThis: boolean) {
    if (!(await busy.run(() => accounts.signOut(removeThis)))) return;
    // Logged out, the menu and the settings that opened this dialog draw no account any more.
    location.hash = href('onboarding');
  }
</script>

<dialog
  bind:this={dialog}
  class="dlg"
  aria-labelledby={`${uid}-title`}
  onclose={() => (open = false)}
>
  <header><h2 id={`${uid}-title`}>{t('account.logout.title')}</h2></header>
  <!-- Two ways out, as two large choices; each says what stays and what goes. -->
  <div class="account-logout">
    <button type="button" class="way" disabled={busy.on} onclick={() => leave(false)}>
      <span class="tile"><Icon name="power" sm /></span>
      <span class="grow">
        <b>{t('account.logout.keep')}</b>
        <small>{t('account.logout.keep_body')}</small>
      </span>
      <Icon name="arrow" sm />
    </button>
    <button
      type="button"
      class="way out"
      disabled={busy.on || last}
      aria-describedby={last ? `${uid}-last` : undefined}
      onclick={() => leave(true)}
    >
      <span class="tile"><Icon name="x" sm /></span>
      <span class="grow">
        <b>{t('account.logout.remove')}</b>
        <small>{t('account.logout.remove_body')}</small>
      </span>
      <Icon name="arrow" sm />
    </button>
    <Failed {busy} />
    {#if last}
      <p class="hint" id={`${uid}-last`}><Icon name="info" sm />{t('account.logout.last')}</p>
    {/if}
  </div>
  <footer class="row">
    <span class="grow"></span>
    <button type="button" class="btn btn-ghost" onclick={() => dialog.close()}>
      {t('account.cancel')}
    </button>
  </footer>
</dialog>

<style>
  .account-logout {
    display: grid;
    gap: var(--sp-2);
    margin: var(--sp-4) 0;
  }
  /* A choice: a raised row with its glyph, its name and what it means, and an arrow. */
  .way {
    position: relative;
    isolation: isolate;
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    min-height: 64px;
    padding: 10px var(--sp-3);
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--raised);
    box-shadow: var(--shadow-1);
    color: var(--text);
    text-align: start;
    transition: transform var(--dur-1) var(--ease);

    &::before {
      content: '';
      position: absolute;
      inset: 0;
      z-index: -1;
      border-radius: inherit;
      background: var(--surface-3);
      opacity: 0;
      transition: opacity var(--dur-1) var(--ease);
    }
    &:not(:disabled):active {
      transform: scale(0.98);
    }
    b {
      display: block;
      font-size: var(--fs-ui);
      font-weight: 500;
    }
    small {
      display: block;
      color: var(--text-3);
      font-size: var(--fs-xs);
      line-height: 1.5;
    }
    > :global(.i) {
      color: var(--text-3);
    }
    &:disabled {
      opacity: 0.55;
      box-shadow: none;
      cursor: not-allowed;
    }
  }
  @media (hover: hover) {
    .way:not(:disabled):hover::before {
      opacity: 0.6;
    }
  }
  .tile {
    display: grid;
    place-items: center;
    flex: none;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--surface-2);
    color: var(--text-2);
  }
  .out .tile {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .out b {
    color: var(--danger);
  }
</style>
