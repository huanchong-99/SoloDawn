<script lang="ts">
  // Logging out: of the account only, this device keeping its key and its computers; or also
  // removing this device, as on someone else's computer. The last device cannot be removed.
  import { accounts, removable } from '../../lib/account';
  import { href } from '../../lib/route.svelte';
  import { t } from '../../lib/prefs.svelte';

  let { open = $bindable() }: { open: boolean } = $props();
  const uid = $props.id();
  let dialog: HTMLDialogElement;
  let busy = $state(false);
  const last = $derived(!removable(accounts.state.devices));

  $effect(() => dialog.showModal());

  async function leave(removeThis: boolean) {
    busy = true;
    // Logged out, the menu and the settings that opened this dialog draw no account any more.
    await accounts.signOut(removeThis);
    location.hash = href('onboarding');
  }
</script>

<!-- design-pass: logout dialog with its two choices -->
<dialog
  bind:this={dialog}
  class="dlg"
  aria-labelledby={`${uid}-title`}
  onclose={() => (open = false)}
>
  <header><h2 id={`${uid}-title`}>{t('account.logout.title')}</h2></header>
  <div class="account-logout">
    <button type="button" class="btn" disabled={busy} onclick={() => leave(false)}>
      {t('account.logout.keep')}
    </button>
    <button
      type="button"
      class="btn btn-danger"
      disabled={busy || last}
      aria-describedby={last ? `${uid}-last` : undefined}
      onclick={() => leave(true)}
    >
      {t('account.logout.remove')}
    </button>
    {#if last}<p class="hint" id={`${uid}-last`}>{t('account.logout.last')}</p>{/if}
  </div>
  <footer class="row">
    <span class="grow"></span>
    <button type="button" class="btn btn-ghost" onclick={() => dialog.close()}>
      {t('account.cancel')}
    </button>
  </footer>
</dialog>
