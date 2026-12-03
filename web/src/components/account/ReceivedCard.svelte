<script lang="ts">
  // One invitation received by account: join under a name, by default the account's, or ignore.
  import { accounts, daysLeft, type ReceivedInvite } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import { say } from './say';

  let { invite }: { invite: ReceivedInvite } = $props();
  const uid = $props.id();
  let naming = $state(false);
  let name = $state(accounts.state.account?.name ?? '');
  let busy = $state(false);

  async function join(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    const g = await accounts.accept(invite.id, name.trim());
    if (g) location.hash = href('chat', { g });
  }

  async function ignore() {
    busy = true;
    await accounts.ignore(invite.id);
  }
</script>

<!-- One line under the top bar: the group's mark, who invites to what, and the two answers;
     accepting opens the name to join under in place. -->
<section class="card account-received" aria-labelledby={`${uid}-title`}>
  <div class="line">
    <Avatar id={invite.group} name={invite.group} group size="sm" />
    <div class="grow">
      <h2 id={`${uid}-title`}>
        {say('account.received.title', { from: invite.from, group: invite.group })}
      </h2>
      <p class="hint">
        <Icon name="clock" sm />{say('account.received.left', {
          n: daysLeft(invite.expires, now()),
        })}
      </p>
    </div>
    {#if !naming}
      <div class="row answers">
        <button type="button" class="btn btn-ghost btn-sm" disabled={busy} onclick={ignore}>
          {t('account.received.ignore')}
        </button>
        <button type="button" class="btn btn-dawn btn-sm" onclick={() => (naming = true)}>
          {t('account.received.accept')}
        </button>
      </div>
    {/if}
  </div>
  {#if naming}
    <form class="name" onsubmit={join}>
      <label class="field grow">
        <span>{t('account.received.name')}</span>
        <input class="input" bind:value={name} required maxlength="40" />
      </label>
      <div class="row">
        <button type="button" class="btn btn-ghost" onclick={() => (naming = false)}>
          {t('account.cancel')}
        </button>
        <button class="btn btn-dawn" disabled={busy || !name.trim()}>
          {t('account.received.join')}
        </button>
      </div>
    </form>
  {/if}
</section>

<style>
  .account-received {
    gap: var(--sp-3);
    margin: var(--sp-3) var(--sp-4) 0;
    padding: 10px var(--sp-3) 10px 10px;
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    min-width: 0;
  }
  h2 {
    font-size: var(--fs-ui);
    font-weight: 500;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .answers {
    flex: none;
    gap: var(--sp-1);
  }
  .name {
    display: flex;
    align-items: flex-end;
    gap: var(--sp-2);
    max-width: calc(44px + 480px);
    padding-left: 44px;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  @media (max-width: 560px) {
    .line {
      flex-wrap: wrap;
    }
    .answers {
      width: 100%;
      justify-content: flex-end;
    }
    .name {
      flex-direction: column;
      align-items: stretch;
      padding-left: 0;
    }
    .name .row {
      justify-content: flex-end;
    }
  }
</style>
