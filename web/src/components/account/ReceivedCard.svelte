<script lang="ts">
  // One invitation received by account: join under a name, by default the account's, or ignore.
  import { accounts, daysLeft, type ReceivedInvite } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { now } from '../../lib/when';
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

<!-- design-pass: received-invitation card above the group list -->
<section class="card account-received" aria-labelledby={`${uid}-title`}>
  <h2 id={`${uid}-title`}>
    {say('account.received.title', { from: invite.from, group: invite.group })}
  </h2>
  <p class="hint">{say('account.received.left', { n: daysLeft(invite.expires, now()) })}</p>
  {#if naming}
    <form class="row" onsubmit={join}>
      <label class="field grow">
        <span>{t('account.received.name')}</span>
        <input class="input" bind:value={name} required maxlength="40" />
      </label>
      <button class="btn btn-dawn" disabled={busy || !name.trim()}>
        {t('account.received.join')}
      </button>
      <button type="button" class="btn btn-ghost" onclick={() => (naming = false)}>
        {t('account.cancel')}
      </button>
    </form>
  {:else}
    <div class="row">
      <button type="button" class="btn btn-dawn" onclick={() => (naming = true)}>
        {t('account.received.accept')}
      </button>
      <button type="button" class="btn btn-ghost" disabled={busy} onclick={ignore}>
        {t('account.received.ignore')}
      </button>
    </div>
  {/if}
</section>
