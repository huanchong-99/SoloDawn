<script lang="ts">
  // Inviting by account: find a person by their Google address or GitHub user name, send them an
  // invitation, and the invitations of the group still waiting. It sits inside the invitation
  // dialog's form, so it has none of its own: Enter in the field finds, never submits that form.
  import { accounts, daysLeft, shortLabel, type Person } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import { say } from './say';

  let { g }: { g: string } = $props();
  const uid = $props.id();
  let query = $state('');
  let found = $state.raw<Person | null>();
  let busy = $state(false);
  const sent = $derived(accounts.state.sent.filter((each) => each.g === g));

  async function find() {
    if (!query.trim()) return;
    busy = true;
    found = (await accounts.find(query)) ?? null;
    busy = false;
  }

  function enter(event: KeyboardEvent) {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    void find();
  }

  async function send(person: Person) {
    busy = true;
    await accounts.invite(g, person);
    busy = false;
    found = undefined;
    query = '';
  }
</script>

<!-- design-pass: invite by account (search field, preview, sent list) -->
<div class="account-invite">
  <div class="row">
    <label class="field grow">
      <span>{t('account.invite.query')}</span>
      <input
        class="input"
        type="text"
        autocomplete="off"
        bind:value={query}
        oninput={() => (found = undefined)}
        onkeydown={enter}
      />
    </label>
    <button type="button" class="btn" disabled={busy || !query.trim()} onclick={find}>
      {t('account.invite.find')}
    </button>
  </div>
  <div role="status">
    {#if found}
      <div class="pick-row">
        <Avatar id={found.login.handle} name={found.name} image={found.avatar} />
        <span class="grow">
          <b>{found.name}</b> <small class="muted">{shortLabel(found.login)}</small>
        </span>
        <button
          type="button"
          class="btn btn-dawn btn-sm"
          disabled={busy}
          onclick={() => send(found!)}
        >
          {t('account.invite.send')}
        </button>
      </div>
    {:else if found === null}
      <p class="hint">{t('account.invite.none')}</p>
    {/if}
  </div>
  {#if sent.length}
    <section aria-labelledby={`${uid}-sent`}>
      <h4 class="sec-title" id={`${uid}-sent`}>{t('account.invite.pending')} · {sent.length}</h4>
      {#each sent as invite (invite.id)}
        <div class="pick-row">
          <Avatar
            id={invite.person.login.handle}
            name={invite.person.name}
            image={invite.person.avatar}
          />
          <span class="grow">
            <b>{invite.person.name}</b>
            <small class="muted">{shortLabel(invite.person.login)}</small>
            <small class="hint">
              {t('account.invite.pending')} · {say('account.invite.valid', {
                n: daysLeft(invite.expires, now()),
              })}
            </small>
          </span>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            aria-label={say('account.invite.withdraw_of', { name: invite.person.name })}
            onclick={() => accounts.withdraw(invite.id)}
          >
            {t('account.invite.withdraw')}
          </button>
        </div>
      {/each}
    </section>
  {/if}
</div>
