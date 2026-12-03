<script lang="ts">
  // The devices of the account, computers then browsers, each with whether it is online. `held`:
  // this device is not confirmed yet, so none of them can be used from here.
  import type { AccountDevice } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  let { devices, held = false }: { devices: AccountDevice[]; held?: boolean } = $props();
  const uid = $props.id();
  const kinds = ['node', 'browser'] as const;
</script>

{#each kinds as kind (kind)}
  {@const list = devices.filter((each) => each.kind === kind)}
  {#if list.length}
    <!-- design-pass: device list (bind, conflict, waiting, confirmed screens); greyed when held -->
    <section class="device-list" aria-labelledby={`${uid}-${kind}`}>
      <h3 class="sec-title" id={`${uid}-${kind}`}>
        {t(kind === 'node' ? 'account.devices.nodes' : 'account.devices.browsers')} · {list.length}
      </h3>
      <ul>
        {#each list as device (device.id)}
          <li class="pick-row" class:muted={held}>
            <Icon name={kind === 'node' ? 'pc' : 'compass'} sm />
            <span class="grow">
              <b>{device.name}</b>
              {#if device.os}<small class="muted"> · {device.os}</small>{/if}
            </span>
            <small class="badge" data-tone={device.online ? 'ok' : undefined}>
              {t(device.online ? 'account.online' : 'account.offline')}
            </small>
            {#if held}<small class="hint">{t('account.wait.after')}</small>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/each}
