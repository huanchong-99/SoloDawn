<script lang="ts">
  // None of the person's devices is at hand. If a computer still is, it adds this browser by its
  // own key (`solodawn pair-browser` or `solodawn open` print a pairing link). If everything is
  // gone, the account starts over with this browser alone, after a warning (`restart`).
  import { accounts } from '../../lib/account';
  import { announcement, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { say } from './say';

  const uid = $props.id();
  const commands = ['solodawn pair-browser', 'solodawn open'];
  let copied = $state('');
  let busy = $state(false);
  const phase = $derived(accounts.state.phase);

  async function copy(text: string) {
    await navigator.clipboard?.writeText(text).catch(() => undefined);
    copied = text;
    announcement.text = t('account.copied');
  }

  async function restart() {
    busy = true;
    await accounts.restart();
  }
</script>

{#if phase === 'recovery'}
  <!-- design-pass: recovery choices -->
  <section class="card account-recovery" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.recover.title')}</h1>
    <section aria-labelledby={`${uid}-have`}>
      <h2 class="sec-title" id={`${uid}-have`}>{t('account.recover.have')}</h2>
      <p>{t('account.recover.have_body')}</p>
      {#each commands as command (command)}
        <!-- design-pass: copyable command -->
        <div class="row">
          <code class="mono grow">{command}</code>
          <button
            type="button"
            class="btn btn-sm"
            aria-label={say('account.copy_of', { text: command })}
            onclick={() => copy(command)}
          >
            <Icon name={copied === command ? 'check' : 'copy'} sm />
            <span>{t(copied === command ? 'account.copied' : 'account.copy')}</span>
          </button>
        </div>
      {/each}
    </section>
    <section aria-labelledby={`${uid}-lost`}>
      <h2 class="sec-title" id={`${uid}-lost`}>{t('account.recover.lost')}</h2>
      <p>{t('account.recover.lost_body')}</p>
      <button type="button" class="btn btn-danger" onclick={() => accounts.go('restart')}>
        {t('account.recover.start')}
      </button>
    </section>
    <footer class="row">
      <button type="button" class="btn btn-ghost" onclick={() => accounts.go(accounts.state.back!)}>
        {t('account.back')}
      </button>
    </footer>
  </section>
{:else}
  <!-- design-pass: start-over warning and second confirmation -->
  <section class="card account-restart" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.restart.title')}</h1>
    <p class="note" data-tone="danger">
      <Icon name="alert" sm /><span>{t('account.restart.warn')}</span>
    </p>
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy}
        onclick={() => accounts.go('recovery')}
      >
        {t('account.back')}
      </button>
      <button type="button" class="btn btn-danger solid" disabled={busy} onclick={restart}>
        {t('account.recover.start')}
      </button>
    </footer>
  </section>
{/if}
