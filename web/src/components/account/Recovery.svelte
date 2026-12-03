<script lang="ts">
  // None of the person's devices is at hand. If a computer still is, it adds this browser by its
  // own key (`solodawn pair-browser` or `solodawn open` print a pairing link). If everything is
  // gone, the account starts over with this browser alone, after a warning (`restart`).
  import { accounts } from '../../lib/account';
  import { announcement, t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  const uid = $props.id();
  const commands = ['solodawn pair-browser', 'solodawn open'];
  let copied = $state('');
  const busy = new Busy();
  const phase = $derived(accounts.state.phase);

  async function copy(text: string) {
    await navigator.clipboard?.writeText(text).catch(() => undefined);
    copied = text;
    announcement.text = t('account.copied');
  }

  const restart = () => busy.run(() => accounts.restart());
</script>

{#if phase === 'recovery'}
  <section class="card account-recovery" aria-labelledby={`${uid}-title`}>
    <button
      type="button"
      class="btn btn-ghost btn-sm back"
      onclick={() => accounts.go(accounts.state.back!)}
    >
      <Icon name="back" sm /><span>{t('account.back')}</span>
    </button>
    <h1 id={`${uid}-title`}>{t('account.recover.title')}</h1>
    <!-- Two ways, as two blocks: the usual one first, with its commands; the last resort after. -->
    <section class="way" aria-labelledby={`${uid}-have`}>
      <h2 id={`${uid}-have`}><Icon name="pc" sm />{t('account.recover.have')}</h2>
      <p>{t('account.recover.have_body')}</p>
      {#each commands as command (command)}
        <div class="cmd">
          <code class="mono grow">{command}</code>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            aria-label={say('account.copy_of', { text: command })}
            onclick={() => copy(command)}
          >
            {#key copied === command}
              <span class="swap"><Icon name={copied === command ? 'check' : 'copy'} sm /></span>
            {/key}
            <span>{t(copied === command ? 'account.copied' : 'account.copy')}</span>
          </button>
        </div>
      {/each}
    </section>
    <section class="way lost" aria-labelledby={`${uid}-lost`}>
      <h2 id={`${uid}-lost`}><Icon name="alert" sm />{t('account.recover.lost')}</h2>
      <p>{t('account.recover.lost_body')}</p>
      <div>
        <button type="button" class="btn btn-danger btn-sm" onclick={() => accounts.go('restart')}>
          {t('account.recover.start')}
        </button>
      </div>
    </section>
  </section>
{:else}
  <section class="card account-restart" aria-labelledby={`${uid}-title`}>
    <span class="mark" data-tone="danger" aria-hidden="true"><Icon name="alert" /></span>
    <h1 id={`${uid}-title`}>{t('account.restart.title')}</h1>
    <p class="note" data-tone="danger">
      <Icon name="alert" sm /><span>{t('account.restart.warn')}</span>
    </p>
    <Failed {busy} />
    <footer class="row">
      <button
        type="button"
        class="btn btn-ghost"
        disabled={busy.on}
        onclick={() => accounts.go('recovery')}
      >
        {t('account.back')}
      </button>
      <button type="button" class="btn btn-danger solid" disabled={busy.on} onclick={restart}>
        {t('account.recover.start')}
      </button>
    </footer>
  </section>
{/if}

<style>
  .back {
    align-self: flex-start;
    margin: calc(-1 * var(--sp-3)) 0 0 calc(-1 * var(--sp-2));
    padding-left: 4px;
  }
  .way {
    display: grid;
    gap: var(--sp-2);
    padding: var(--sp-4);
    border: 1px solid var(--line);
    border-radius: var(--r-lg);

    h2 {
      display: flex;
      align-items: center;
      gap: var(--sp-2);
      font-size: var(--fs-md);
    }
    h2 :global(.i) {
      color: var(--text-3);
    }
    p {
      color: var(--text-2);
      font-size: var(--fs-sm);
      line-height: 1.6;
    }
  }
  /* The last resort sits on the inset fill: quieter, and set apart from the usual way. */
  .lost {
    border-color: transparent;
    background: var(--surface-2);
  }
  .lost h2 :global(.i) {
    color: var(--danger);
  }
  /* A command to type on the computer: mono on the inset fill, its copy button inside. */
  .cmd {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-height: 40px;
    padding: 0 4px 0 var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);

    code {
      font-size: var(--fs-sm);
      overflow-wrap: anywhere;
    }
  }
</style>
