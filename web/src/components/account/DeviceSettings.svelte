<script lang="ts">
  // Settings → My devices: every computer and browser of the account, each removable (revoked)
  // after a confirmation, except the last one.
  import { accounts, removable, seenAgo, type AccountDevice } from '../../lib/account';
  import { href } from '../../lib/route.svelte';
  import { now } from '../../lib/when';
  import { prefs, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { say } from './say';

  const uid = $props.id();
  const devices = $derived(accounts.state.devices);
  const last = $derived(!removable(devices));
  let asked = $state<AccountDevice>();
  let dialog = $state<HTMLDialogElement>();
  let busy = $state(false);

  $effect(() => {
    if (asked) dialog!.showModal();
  });

  async function remove() {
    busy = true;
    const self = asked!.self;
    await accounts.remove(asked!.id);
    // Removing this device logs it out: the settings page draws no account any more.
    if (self) return void (location.hash = href('onboarding'));
    busy = false;
    dialog!.close();
  }

  const seen = (device: AccountDevice) =>
    device.online
      ? t('account.online')
      : say('account.devices.seen', { when: seenAgo(device.seen, now(), prefs.lang) });
</script>

<!-- design-pass: my devices list in settings -->
<section class="card set" aria-labelledby={`${uid}-title`}>
  <header>
    <h3 id={`${uid}-title`}>{t('account.devices.title')}</h3>
    <p>{t('account.devices.lead')}</p>
  </header>
  {#each ['node', 'browser'] as const as kind (kind)}
    {#each devices.filter((each) => each.kind === kind) as device (device.id)}
      <div class="set-row">
        <div class="row">
          <Icon name={kind === 'node' ? 'pc' : 'compass'} sm />
          <div>
            <b>{device.name}</b>
            {#if device.self}<span class="badge" data-tone="dawn">
                {t('account.devices.this')}
              </span>{/if}
            <p>
              {t(`account.kind.${kind}`)}{device.os ? ` · ${device.os}` : ''} · {seen(device)}
            </p>
          </div>
        </div>
        <button
          type="button"
          class="btn btn-ghost btn-sm"
          disabled={last}
          title={last ? t('account.devices.last') : undefined}
          aria-label={say('account.devices.remove_of', { name: device.name })}
          aria-describedby={last ? `${uid}-last` : undefined}
          onclick={() => (asked = device)}
        >
          {t('account.devices.remove')}
        </button>
      </div>
    {/each}
  {/each}
  {#if last}<p class="hint" id={`${uid}-last`}>{t('account.devices.last')}</p>{/if}
</section>

{#if asked}
  <!-- design-pass: remove-device confirmation -->
  <dialog
    bind:this={dialog}
    class="dlg"
    aria-labelledby={`${uid}-remove`}
    onclose={() => (asked = undefined)}
  >
    <header>
      <h2 id={`${uid}-remove`}>{say('account.remove.title', { name: asked.name })}</h2>
    </header>
    <p>{t('account.remove.body')}</p>
    {#if asked.self}<p class="note" data-tone="dawn">{t('account.remove.self')}</p>{/if}
    <footer class="row">
      <span class="grow"></span>
      <button type="button" class="btn btn-ghost" disabled={busy} onclick={() => dialog!.close()}>
        {t('account.cancel')}
      </button>
      <button type="button" class="btn btn-danger solid" disabled={busy} onclick={remove}>
        {t('account.devices.remove')}
      </button>
    </footer>
  </dialog>
{/if}
