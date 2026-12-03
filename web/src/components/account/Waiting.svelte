<script lang="ts">
  // A new device of an account, logged in but not yet confirmed: the number to pick on a device
  // already in the account, this device's fingerprint and the computers, greyed until then. It
  // ends `confirmed`, `denied` or, when the deadline passes, `timeout`.
  import { onDestroy } from 'svelte';
  import { accounts, secondsLeft } from '../../lib/account';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Avatar from '../Avatar.svelte';
  import DeviceList from './DeviceList.svelte';
  import { say } from './say';

  /** This device's fingerprint, from its own key: the device asked shows the same one. */
  let { fingerprint }: { fingerprint: string } = $props();
  const uid = $props.id();
  const acct = $derived(accounts.state);
  let at = $state(Date.now());
  const tick = setInterval(() => (at = Date.now()), 1000);
  onDestroy(() => clearInterval(tick));
  const left = $derived(acct.pending ? secondsLeft(acct.pending.deadline, at) : 0);
  const countdown = $derived(
    left >= 60
      ? say('account.wait.left', { m: Math.floor(left / 60), s: left % 60 })
      : say('account.wait.left_sec', { s: left }),
  );
  let busy = $state(false);

  $effect(() => {
    if (acct.phase === 'waiting' && left === 0) accounts.timeout();
  });

  async function resend() {
    busy = true;
    await accounts.resend();
    busy = false;
  }
</script>

{#snippet again()}
  <footer class="row">
    <button type="button" class="btn btn-dawn" disabled={busy} onclick={resend}>
      {t('account.wait.resend')}
    </button>
    <button type="button" class="btn btn-ghost" onclick={() => accounts.go('recovery')}>
      {t('account.wait.away')}
    </button>
  </footer>
{/snippet}

{#if acct.phase === 'waiting'}
  <!-- design-pass: new device waiting for confirmation (large number, countdown) -->
  <section class="card account-waiting" aria-labelledby={`${uid}-title`}>
    <header class="row">
      <Avatar id="account" name={acct.account!.name} image={acct.account!.avatar} />
      <b>{acct.account!.name}</b>
    </header>
    <h1 id={`${uid}-title`}>{t('account.wait.title')}</h1>
    <p>{t('account.wait.body')}</p>
    <!-- design-pass: the large number 47 -->
    <p class="account-code" aria-label={`${t('account.wait.number')}: ${acct.pending!.code}`}>
      <span class="hint" aria-hidden="true">{t('account.wait.number')}</span>
      <strong aria-hidden="true">{acct.pending!.code}</strong>
    </p>
    <p class="muted">
      <span>{t('account.wait.fingerprint')}</span>
      <code>{fingerprint}</code>
    </p>
    <DeviceList devices={acct.devices.filter((each) => each.kind === 'node')} held />
    <p class="hint" role="timer" aria-live="off">{countdown}</p>
    {@render again()}
  </section>
{:else if acct.phase === 'confirmed'}
  <!-- design-pass: success on the new device: computers available, then groups -->
  <section class="card account-confirmed" role="status" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t('account.ok.title')}</h1>
    <DeviceList devices={acct.devices.filter((each) => each.kind === 'node')} />
    <p>{t('account.ok.body')}</p>
    <a class="btn btn-dawn" href={href('groups')} onclick={() => accounts.go('in')}>
      {t('account.ok.go')}
    </a>
  </section>
{:else}
  {@const kind = acct.phase === 'denied' ? 'denied' : 'timeout'}
  <!-- design-pass: denied / timed-out new device -->
  <section class="card account-{kind}" role="alert" aria-labelledby={`${uid}-title`}>
    <h1 id={`${uid}-title`}>{t(`account.${kind}.title`)}</h1>
    <p>{t(`account.${kind}.body`)}</p>
    {@render again()}
  </section>
{/if}
