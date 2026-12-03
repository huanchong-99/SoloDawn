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
  let opener = $state<HTMLElement>();
  let menu = $state<HTMLElement>();
  let leaving = $state(false);

  /** Under the avatar, its right edge on the avatar's. */
  function place(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    const { bottom, right } = opener!.getBoundingClientRect();
    menu!.style.right = `${Math.max(8, innerWidth - right)}px`;
    menu!.style.top = `${bottom + 6}px`;
  }
</script>

{#if account}
  <button
    type="button"
    class="icon-btn account-menu"
    popovertarget={`${uid}-menu`}
    aria-label={say('account.menu.label', { name: account.name })}
    bind:this={opener}
  >
    <Avatar id="account" name={account.name} image={account.avatar} />
  </button>
  <div
    class="pop-menu menu"
    id={`${uid}-menu`}
    popover="auto"
    role="group"
    aria-labelledby={`${uid}-name`}
    bind:this={menu}
    onbeforetoggle={place}
  >
    <div class="head">
      <Avatar id="account" name={account.name} image={account.avatar} />
      <p id={`${uid}-name`}>
        <b>{account.name}</b>
        <small>{loginLabel(account.logins[0])}</small>
      </p>
    </div>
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

<style>
  /* The avatar is the button: 28 px, with a ring that shows on hover and while the menu is
     open. */
  .account-menu {
    --av: 28px;
    border-radius: 50%;

    &::before {
      border-radius: 50%;
    }
    &:has(+ :popover-open) {
      box-shadow: 0 0 0 2px var(--surface-3);
    }
  }
  .menu {
    width: 260px;
    transform-origin: top right;
  }
  /* The head: who is logged in, by which login; set apart from the actions by a hairline. */
  .head {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 4px;
    padding: 8px 10px 12px;
    border-bottom: 1px solid var(--line);
    --av: 36px;

    p {
      display: grid;
      min-width: 0;
    }
    b {
      font-size: var(--fs-ui);
      font-weight: 600;
    }
    small {
      overflow: hidden;
      color: var(--text-3);
      font-size: var(--fs-xs);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }
</style>
