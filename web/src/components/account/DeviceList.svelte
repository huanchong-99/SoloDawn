<script lang="ts">
  // The devices of the account, computers then browsers, each with whether it is online. `held`:
  // this device is not confirmed yet, so none of them can be used from here; they are greyed,
  // each with a lock. `freed`: it was just confirmed, and each lock turns into a tick in turn.
  import type { AccountDevice } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  let {
    devices,
    held = false,
    freed = false,
  }: { devices: AccountDevice[]; held?: boolean; freed?: boolean } = $props();
  const uid = $props.id();
  const kinds = ['node', 'browser'] as const;
</script>

{#each kinds as kind (kind)}
  {@const list = devices.filter((each) => each.kind === kind)}
  {#if list.length}
    <section class="device-list" aria-labelledby={`${uid}-${kind}`}>
      <h3 class="sec-title" id={`${uid}-${kind}`}>
        {t(kind === 'node' ? 'account.devices.nodes' : 'account.devices.browsers')} · {list.length}
      </h3>
      <ul>
        {#each list as device, at (device.id)}
          <li class:held style:--at={at}>
            <span class="tile"><Icon name={kind === 'node' ? 'pc' : 'compass'} sm /></span>
            <span class="grow">
              <b>{device.name}</b>
              <small>
                <span class="dot" class:on={device.online}></span>
                {[device.os, t(device.online ? 'account.online' : 'account.offline')]
                  .filter(Boolean)
                  .join(' · ')}
              </small>
            </span>
            {#if held}
              <small class="hint chip"><Icon name="lock" sm />{t('account.wait.after')}</small>
            {:else if freed}
              <small class="chip freed"><Icon name="check" sm />{t('account.ok.ready')}</small>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/each}

<style>
  .device-list {
    display: grid;
    gap: 6px;
    text-align: start;
  }
  /* The rows stand in one inset block, a hairline between them. */
  ul {
    padding: 0 var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    min-height: 52px;
    padding: 8px 0;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .tile {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    border-radius: 9px;
    background: var(--raised);
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--text-2);
  }
  b {
    display: block;
    font-size: var(--fs-ui);
    font-weight: 500;
    line-height: 1.4;
  }
  small {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.4;
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--text-3);
  }
  .dot.on {
    background: var(--ok);
    box-shadow: none;
  }
  /* Held: the device itself recedes; the lock and its words stay readable. */
  .held :is(.tile, .grow) {
    opacity: 0.5;
    transition: opacity var(--dur-3) var(--ease);
  }
  .chip {
    flex: none;
    gap: 4px;
    height: 24px;
    padding: 0 8px;
    border-radius: var(--r-full);
    background: var(--surface-3);
    color: var(--text-2);
    white-space: nowrap;

    :global(.i) {
      width: 12px;
      height: 12px;
      stroke-width: 2;
    }
  }
  /* Freed: each tick lands with the spring, one row after another. */
  .freed {
    background: var(--ok-soft);
    color: var(--ok);
    animation: land var(--dur-4) var(--spring) calc(120ms + var(--at) * 90ms) backwards;
  }
</style>
