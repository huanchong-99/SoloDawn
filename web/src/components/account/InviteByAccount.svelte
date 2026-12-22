<script lang="ts">
  // Inviting by account: find a person by their Google address or GitHub user name, send them an
  // invitation, and the invitations of the group still waiting. It sits inside the invitation
  // dialog's form, so it has none of its own: Enter in the field finds, never submits that form.
  import { accounts, daysLeft, shortLabel, type Person } from '../../lib/account';
  import { imeKey } from '../../lib/ime';
  import { t } from '../../lib/prefs.svelte';
  import { now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import ProviderMark from './ProviderMark.svelte';
  import { Busy, type Words } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  let { g }: { g: string } = $props();
  const uid = $props.id();
  let query = $state('');
  let found = $state.raw<Person | null>();
  const busy = new Busy();
  // Why the home sends or withdraws no invitation (contracts/step-2/people.md 2.7).
  const refusals: Words = {
    conflict: 'account.invite.refused.conflict',
    forbidden: 'account.invite.refused.forbidden',
  };
  const sent = $derived(accounts.state.sent.filter((each) => each.g === g));

  async function find() {
    if (!query.trim()) return;
    await busy.run(async () => (found = (await accounts.find(query)) ?? null));
  }

  function enter(event: KeyboardEvent) {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    if (!imeKey(event)) void find();
  }

  async function send(person: Person) {
    if (!(await busy.run(() => accounts.invite(g, person), refusals))) return;
    found = undefined;
    query = '';
  }

  const withdraw = (id: string) => busy.run(() => accounts.withdraw(id), refusals);
</script>

<div class="account-invite">
  <label class="field" for={`${uid}-q`}>
    <span>{t('account.invite.query')}</span>
  </label>
  <div class="search">
    <span class="glass" aria-hidden="true"><Icon name="at" sm /></span>
    <input
      id={`${uid}-q`}
      class="input"
      type="text"
      autocomplete="off"
      spellcheck="false"
      placeholder={t('account.invite.placeholder')}
      bind:value={query}
      oninput={() => (found = undefined)}
      onkeydown={enter}
    />
    <button type="button" class="btn" disabled={busy.on || !query.trim()} onclick={find}>
      {t('account.invite.find')}
    </button>
  </div>
  <div role="status">
    {#if found}
      <!-- The person found, as a small card: who they are and by which login, and the send. -->
      <div class="pick-row found">
        <Avatar id={found.login.handle} name={found.name} image={found.avatar} />
        <span class="grow">
          <b>{found.name}</b>
          <small>
            <ProviderMark provider={found.login.provider} size="sm" />{shortLabel(found.login)}
          </small>
        </span>
        <button
          type="button"
          class="btn btn-dawn btn-sm"
          disabled={busy.on}
          onclick={() => send(found!)}
        >
          <Icon name="send" sm /><span>{t('account.invite.send')}</span>
        </button>
      </div>
    {:else if found === null}
      <p class="hint none"><Icon name="info" sm />{t('account.invite.none')}</p>
    {/if}
  </div>
  <Failed {busy} />
  {#if sent.length}
    <section aria-labelledby={`${uid}-sent`}>
      <h4 class="sec-title" id={`${uid}-sent`}>{t('account.invite.pending')} · {sent.length}</h4>
      {#each sent as invite (invite.id)}
        <div class="pick-row sent">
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
            onclick={() => withdraw(invite.id)}
          >
            {t('account.invite.withdraw')}
          </button>
        </div>
      {/each}
    </section>
  {/if}
</div>

<style>
  .account-invite {
    display: grid;
    gap: var(--sp-3);
    --av: 36px;
  }
  .field {
    margin-bottom: calc(-1 * var(--sp-1));
  }
  /* The field with its glyph inside, and the find button beside it. */
  .search {
    position: relative;
    display: flex;
    gap: var(--sp-2);

    .input {
      flex: 1;
      padding-left: 32px;
    }
  }
  .glass {
    position: absolute;
    left: 10px;
    top: 0;
    bottom: 0;
    display: grid;
    place-items: center;
    color: var(--text-3);
    pointer-events: none;
  }
  .found {
    padding: 10px var(--sp-3);
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--raised);
    box-shadow: var(--shadow-1);
    cursor: default;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);

    small {
      display: flex;
      align-items: center;
      gap: 4px;
    }
  }
  .none {
    align-items: flex-start;
    font-size: var(--fs-sm);
  }
  section {
    display: grid;
    gap: 2px;
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
  }
  .sent {
    cursor: default;

    small {
      display: inline;
    }
    .hint::before {
      content: ' · ';
    }
  }
</style>
