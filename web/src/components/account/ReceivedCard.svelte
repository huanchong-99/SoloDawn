<script lang="ts">
  // One invitation received by account: join under a name, by default the account's, or ignore.
  import { accounts, daysLeft, type ReceivedInvite } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import { Busy, type Words } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  let { invite }: { invite: ReceivedInvite } = $props();
  const uid = $props.id();
  let naming = $state(false);
  let name = $state(accounts.state.account?.name ?? '');
  const busy = new Busy();
  // Why the home lets nobody in by it (contracts/step-2/people.md 2.2).
  const refusals: Words = {
    conflict: 'people.join.fail.conflict',
    forbidden: 'account.received.ended',
    expired: 'account.received.ended',
  };
  let pending: AbortController | undefined;

  async function join(event: SubmitEvent) {
    event.preventDefault();
    const joining = name.trim();
    if (!joining) return;
    const ctrl = (pending = new AbortController());
    let g: string | undefined;
    await busy.run(
      async () => (g = await accounts.accept(invite.id, joining, ctrl.signal)),
      refusals,
    );
    if (pending === ctrl) pending = undefined;
    if (g) location.hash = href('chat', { g });
  }

  function cancel() {
    pending?.abort();
    pending = undefined;
    naming = false;
  }

  $effect(() => () => pending?.abort());

  const ignore = () => busy.run(() => accounts.ignore(invite.id));
</script>

<!-- One line under the top bar: the group's mark, who invites to what, and the two answers;
     accepting opens the name to join under in place. -->
<section class="card account-received" aria-labelledby={`${uid}-title`}>
  <div class="line">
    <Avatar id={invite.group} name={invite.group} group size="sm" />
    <div class="grow">
      <h2 id={`${uid}-title`}>
        <!-- The home names no inviter who has left the group. -->
        {say(invite.from ? 'account.received.title' : 'account.received.title_only', {
          from: invite.from,
          group: invite.group,
        })}
      </h2>
      <p class="hint">
        <Icon name="clock" sm />{say('account.received.left', {
          n: daysLeft(invite.expires, now()),
        })}
      </p>
    </div>
    {#if !naming}
      <div class="row answers">
        <button type="button" class="btn btn-ghost btn-sm" disabled={busy.on} onclick={ignore}>
          {t('account.received.ignore')}
        </button>
        <button type="button" class="btn btn-dawn btn-sm" onclick={() => (naming = true)}>
          {t('account.received.accept')}
        </button>
      </div>
    {/if}
  </div>
  <Failed {busy} />
  {#if naming}
    <form class="name" onsubmit={join}>
      <label class="field grow">
        <span>{t('account.received.name')}</span>
        <input class="input" bind:value={name} required maxlength="40" />
      </label>
      <div class="row">
        <button type="button" class="btn btn-ghost" onclick={cancel}>
          {t('account.cancel')}
        </button>
        <button class="btn btn-dawn" disabled={busy.on || !name.trim()}>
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
