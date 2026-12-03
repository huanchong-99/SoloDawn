<script lang="ts">
  // The account in the top bar: its avatar opens a menu with the name, the settings and logging
  // out. Only on a server with accounts, once this browser is in.
  import { accounts, loginLabel } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import LogoutDialog from './LogoutDialog.svelte';
  import { say } from './say';

  const uid = $props.id();
  const account = $derived(
    accounts.on && accounts.state.phase === 'in' ? accounts.state.account : undefined,
  );
  let menu = $state<HTMLElement>();
  let leaving = $state(false);
</script>

{#if account}
  <!-- design-pass: account avatar button in the top bar -->
  <button
    type="button"
    class="icon-btn account-menu"
    popovertarget={`${uid}-menu`}
    aria-label={say('account.menu.label', { name: account.name })}
  >
    <Avatar id="account" name={account.name} image={account.avatar} size="sm" />
  </button>
  <!-- design-pass: account menu popover (placement under the avatar) -->
  <div
    class="pop-menu"
    id={`${uid}-menu`}
    popover="auto"
    role="group"
    aria-labelledby={`${uid}-name`}
    bind:this={menu}
  >
    <p class="pop-item" id={`${uid}-name`}>
      <b>{account.name}</b>
      <small class="muted">{loginLabel(account.logins[0])}</small>
    </p>
    <a class="pop-item" href={href('settings')} onclick={() => menu?.hidePopover()}>
      <Icon name="sliders" sm /><span>{t('account.menu.settings')}</span>
    </a>
    <button
      type="button"
      class="pop-item"
      onclick={() => {
        menu?.hidePopover();
        leaving = true;
      }}
    >
      <Icon name="power" sm /><span>{t('account.settings.logout')}</span>
    </button>
  </div>
  {#if leaving}<LogoutDialog bind:open={leaving} />{/if}
{/if}
