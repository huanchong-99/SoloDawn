<script lang="ts">
  // Settings → My devices: every computer and browser of the account, each removable (revoked)
  // after a confirmation, except the last one.
  import { accounts, removable, seenAgo, type AccountDevice } from '../../lib/account';
  import { href } from '../../lib/route.svelte';
  import { now } from '../../lib/when';
  import { prefs, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  const uid = $props.id();
  const devices = $derived(accounts.state.devices);
  const last = $derived(!removable(devices));
  let asked = $state<AccountDevice>();
  let dialog = $state<HTMLDialogElement>();
  const busy = new Busy();

  $effect(() => {
    if (asked) dialog!.showModal();
  });

  async function remove() {
    const self = asked!.self;
    if (!(await busy.run(() => accounts.remove(asked!.id)))) return;
    // Removing this device logs it out: the settings page draws no account any more.
    if (self) return void (location.hash = href('onboarding'));
    dialog!.close();
  }

  const seen = (device: AccountDevice) =>
    device.online
      ? t('account.online')
      : say('account.devices.seen', { when: seenAgo(device.seen, now(), prefs.lang) });
  const icon = (device: AccountDevice) => (device.kind === 'node' ? 'pc' : 'compass');
</script>

<section class="card set devices" aria-labelledby={`${uid}-title`}>
  <header>
    <h3 id={`${uid}-title`}>{t('account.devices.title')}</h3>
    <p>{t('account.devices.lead')}</p>
  </header>
  {#each ['node', 'browser'] as const as kind (kind)}
    {#each devices.filter((each) => each.kind === kind) as device (device.id)}
      <div class="set-row">
        <div class="row">
          <span class="tile"><Icon name={icon(device)} sm /></span>
          <div>
            <b>{device.name}</b>
            {#if device.self}<span class="badge" data-tone="sky">
                {t('account.devices.this')}
              </span>{/if}
            <p>
              <span class="dot" class:on={device.online}></span>
              {t(`account.kind.${kind}`)}{device.os ? ` · ${device.os}` : ''} · {seen(device)}
            </p>
          </div>
        </div>
        <button
          type="button"
          class="btn btn-ghost btn-sm remove"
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
  {#if last}
    <p class="hint last" id={`${uid}-last`}>
      <Icon name="info" sm />{t('account.devices.last')}
    </p>
  {/if}
</section>

{#if asked}
  <dialog
    bind:this={dialog}
    class="dlg remove-dlg"
    aria-labelledby={`${uid}-remove`}
    onclose={() => (asked = undefined)}
  >
    <header>
      <span class="tile danger" aria-hidden="true"><Icon name="alert" /></span>
      <h2 id={`${uid}-remove`}>{say('account.remove.title', { name: asked.name })}</h2>
    </header>
    <!-- The device itself, so the person sees which one goes. -->
    <div class="which">
      <span class="tile"><Icon name={icon(asked)} sm /></span>
      <div>
        <b>{asked.name}</b>
        <small>{asked.os ? `${asked.os} · ` : ''}<code>{asked.fingerprint}</code></small>
      </div>
    </div>
    <p>{t('account.remove.body')}</p>
    {#if asked.self}
      <p class="note"><Icon name="power" sm />{t('account.remove.self')}</p>
    {/if}
    <Failed {busy} />
    {#if last}<p class="hint">{t('account.devices.last')}</p>{/if}
    <footer class="row">
      <span class="grow"></span>
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy.on}
        onclick={() => dialog!.close()}
      >
        {t('account.cancel')}
      </button>
      <button
        type="button"
        class="btn btn-danger solid"
        disabled={busy.on || last}
        onclick={remove}
      >
        {t('account.remove.confirm')}
      </button>
    </footer>
  </dialog>
{/if}

<style>
  .devices .set-row > .row {
    gap: var(--sp-3);
  }
  .devices .badge {
    margin-left: 6px;
    vertical-align: 1px;
  }
  .devices p {
    display: flex;
    align-items: center;
    gap: 6px;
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
  .dot {
    flex: none;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--text-3);
  }
  .dot.on {
    background: var(--ok);
    box-shadow: none;
  }
  /* Removing is real: the word is red, quietly, until it is asked. */
  .remove:not(:disabled) {
    color: var(--danger);
  }
  .last {
    padding: 0 var(--sp-4) var(--sp-4);
  }
  .remove-dlg {
    header {
      display: grid;
      justify-items: start;
      gap: var(--sp-3);
    }
    > p {
      margin-top: var(--sp-3);
      color: var(--text-2);
      font-size: var(--fs-ui);
    }
    > .note {
      color: var(--text);
    }
    footer {
      margin-top: var(--sp-5);
    }
  }
  .danger {
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--danger-soft);
    color: var(--danger);
  }
  .which {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    margin-top: var(--sp-4);
    padding: 10px var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);

    .tile {
      background: var(--raised);
    }
    b {
      display: block;
      font-size: var(--fs-ui);
      font-weight: 500;
    }
    small {
      color: var(--text-3);
      font-size: var(--fs-xs);
    }
  }
</style>
