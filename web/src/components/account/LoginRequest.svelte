<script lang="ts">
  // On a device already in the account: a new device is logging in. The person picks the number
  // it shows, or "not me". Its name and browser are only what it says of itself.
  import { accounts } from '../../lib/account';
  import { clock } from '../../lib/when';
  import { prefs, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { say } from './say';

  const uid = $props.id();
  const request = $derived(
    accounts.on && accounts.state.phase === 'in' ? accounts.state.request : undefined,
  );
  const answered = $derived(accounts.state.answered);
  let dialog = $state<HTMLDialogElement>();
  let busy = $state(false);

  $effect(() => {
    if (request && !dialog!.open) dialog!.showModal();
  });

  async function answer(code: number | undefined) {
    busy = true;
    await accounts.answer(code);
    busy = false;
  }
</script>

{#if request}
  <!-- design-pass: "是不是你在登录？" card on a logged-in device -->
  <dialog
    bind:this={dialog}
    class="dlg"
    aria-labelledby={`${uid}-title`}
    onclose={() => accounts.dismiss()}
  >
    <header><h2 id={`${uid}-title`}>{t('account.ask.title')}</h2></header>
    <dl class="account-request">
      <dt>{t('account.ask.device')}</dt>
      <dd>{request.device} <small class="badge">{t('account.ask.self')}</small></dd>
      <dt>{t('account.ask.browser')}</dt>
      <dd>{request.browser} <small class="badge">{t('account.ask.self')}</small></dd>
      <dt>{t('account.ask.place')}</dt>
      <dd>{request.place}</dd>
      <dt>{t('account.ask.time')}</dt>
      <dd>
        <time datetime={new Date(request.at).toISOString()}>{clock(request.at, prefs.lang)}</time>
      </dd>
      <dt>{t('account.ask.fingerprint')}</dt>
      <dd><code>{request.fingerprint}</code></dd>
    </dl>
    {#if answered === 'added'}
      <p class="note" data-tone="ok" role="status">
        <Icon name="check" sm /><span>{say('account.ask.added', { name: request.device })}</span>
      </p>
    {:else if answered === 'refused'}
      <div class="note" data-tone="danger" role="alert">
        <Icon name="shield" sm />
        <span><b>{t('account.ask.refused')}</b> {t('account.ask.advice')}</span>
      </div>
    {:else}
      <fieldset class="account-choices" disabled={busy}>
        <legend>{t('account.ask.pick')}</legend>
        <!-- design-pass: the three number buttons -->
        <div class="row">
          {#each request.choices as choice (choice)}
            <button type="button" class="btn" onclick={() => answer(choice)}>{choice}</button>
          {/each}
        </div>
      </fieldset>
    {/if}
    <footer class="row">
      <span class="grow"></span>
      {#if answered}
        <button type="button" class="btn" onclick={() => dialog!.close()}>
          {t('account.ask.close')}
        </button>
      {:else}
        <button
          type="button"
          class="btn btn-danger"
          disabled={busy}
          onclick={() => answer(undefined)}
        >
          {t('account.ask.not_me')}
        </button>
      {/if}
    </footer>
  </dialog>
{/if}
