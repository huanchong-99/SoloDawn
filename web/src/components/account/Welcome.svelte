<script lang="ts">
  // A new account: on to today's prompt and pairing, for the first computer.
  import { accounts } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import { say } from './say';

  const uid = $props.id();
  const account = $derived(accounts.state.account!);
</script>

<section class="card account-welcome" aria-labelledby={`${uid}-title`}>
  <span class="who">
    <Avatar id="account" name={account.name} image={account.avatar} />
    <span class="tick" aria-hidden="true"><Icon name="check" sm /></span>
  </span>
  <h1 id={`${uid}-title`}>{say('account.welcome.title', { name: account.name })}</h1>
  <p>{t('account.welcome.body')}</p>
  <!-- Where the person is: the account is made, the first computer is next. -->
  <ol class="steps" aria-label={t('account.welcome.steps')}>
    <li class="done"><Icon name="check" sm /><span>{t('account.welcome.step_account')}</span></li>
    <li class="now"><span class="dot"></span><span>{t('account.welcome.step_computer')}</span></li>
  </ol>
  <button type="button" class="btn btn-dawn next" onclick={() => accounts.go('in')}>
    <span>{t('account.welcome.next')}</span><Icon name="arrow" sm />
  </button>
</section>

<style>
  .account-welcome {
    align-items: center;
    text-align: center;
  }
  /* The account's picture, 64 px, with a small tick that lands on its edge. */
  .who {
    position: relative;
    --av: 64px;
  }
  .tick {
    position: absolute;
    right: -2px;
    bottom: -2px;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border: 2px solid var(--surface);
    border-radius: 50%;
    background: var(--ok);
    color: var(--on-ok);
    animation: pop var(--dur-4) var(--spring) 200ms backwards;

    :global(.i) {
      width: 12px;
      height: 12px;
      stroke-width: 2.5;
    }
  }
  .steps {
    display: grid;
    gap: var(--sp-2);
    width: 100%;
    padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    text-align: start;

    li {
      display: flex;
      align-items: center;
      gap: var(--sp-2);
    }
    .done {
      color: var(--text-3);
    }
    .done :global(.i) {
      color: var(--ok);
    }
    .now {
      color: var(--text);
      font-weight: 500;
    }
  }
  .dot {
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;

    &::before {
      content: '';
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--sky);
    }
  }
  .next {
    width: 100%;
    height: 44px;
  }
</style>
