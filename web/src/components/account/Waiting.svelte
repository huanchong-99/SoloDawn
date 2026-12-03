<script lang="ts">
  // A new device of an account, logged in but not yet confirmed: the number to pick on a device
  // already in the account, this device's fingerprint and the computers, greyed until then. It
  // ends `confirmed`, `denied` or, when the deadline passes, `timeout`. Waiting and confirmed are
  // one card that changes in place: the number gives way to a tick, the computers' locks turn
  // into ticks one after another, and then the groups come in from the computers.
  import { onDestroy } from 'svelte';
  import { accounts, loginLabel, secondsLeft } from '../../lib/account';
  import { recent } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import Avatar from '../Avatar.svelte';
  import Icon from '../Icon.svelte';
  import DeviceList from './DeviceList.svelte';
  import { Busy } from './busy.svelte';
  import Failed from './Failed.svelte';
  import { say } from './say';

  /** This device's fingerprint, from its own key: the device asked shows the same one. */
  let { fingerprint }: { fingerprint: string } = $props();
  const uid = $props.id();
  const acct = $derived(accounts.state);
  const waiting = $derived(acct.phase === 'waiting');
  let at = $state(Date.now());
  const tick = setInterval(() => (at = Date.now()), 1000);
  onDestroy(() => clearInterval(tick));
  const left = $derived(acct.pending ? secondsLeft(acct.pending.deadline, at) : 0);
  /** The whole wait of each number, from when it was first drawn: the track of the countdown is
   *  its share. Kept by deadline, so that news of the devices does not refill the track. */
  const spans = new Map<number, number>();
  const spanOf = (deadline: number) => {
    if (!spans.has(deadline)) spans.set(deadline, Math.max(1, secondsLeft(deadline, Date.now())));
    return spans.get(deadline)!;
  };
  const span = $derived(acct.pending ? spanOf(acct.pending.deadline) : 1);
  const countdown = $derived(
    left >= 60
      ? say('account.wait.left', { m: Math.floor(left / 60), s: left % 60 })
      : say('account.wait.left_sec', { s: left }),
  );
  const computers = $derived(acct.devices.filter((each) => each.kind === 'node'));
  /** The groups the computers bring, once this device may read them; four at most are named. */
  const groups = $derived(acct.phase === 'confirmed' ? recent() : []);
  const busy = new Busy();

  $effect(() => {
    if (acct.phase === 'waiting' && left === 0) accounts.timeout();
  });

  const resend = () => busy.run(() => accounts.resend());
</script>

{#snippet again(main: boolean)}
  <Failed {busy} />
  <footer class="row">
    <button type="button" class="btn btn-ghost away" onclick={() => accounts.go('recovery')}>
      {t('account.wait.away')}
    </button>
    <button type="button" class="btn" class:btn-dawn={main} disabled={busy.on} onclick={resend}>
      {t('account.wait.resend')}
    </button>
  </footer>
{/snippet}

{#if waiting || acct.phase === 'confirmed'}
  <section
    class="card {waiting ? 'account-waiting' : 'account-confirmed'}"
    role={waiting ? undefined : 'status'}
    aria-labelledby={`${uid}-title`}
  >
    <header class="who">
      <Avatar id="account" name={acct.account!.name} image={acct.account!.avatar} size="sm" />
      <b>{acct.account!.name}</b>
      {#if acct.account!.logins[0]}<small>{loginLabel(acct.account!.logins[0])}</small>{/if}
    </header>
    {#if waiting}
      <h1 id={`${uid}-title`}>{t('account.wait.title')}</h1>
      <p>{t('account.wait.body')}</p>
      <!-- The number is the one thing to carry to the other device: two large figures. -->
      <div class="code">
        <p class="account-code">
          <span class="sr">{`${t('account.wait.number')}: ${acct.pending!.code}`}</span>
          <span class="label" aria-hidden="true">{t('account.wait.number')}</span>
          {#key acct.pending!.code}
            <strong aria-hidden="true">
              {#each String(acct.pending!.code) as figure, i (i)}<span style:--i={i}>
                  {figure}
                </span>{/each}
            </strong>
          {/key}
        </p>
        <div class="time">
          <span class="track" aria-hidden="true">
            <span style:transform={`scaleX(${left / span})`}></span>
          </span>
          <span class="hint" role="timer" aria-live="off">
            <Icon name="clock" sm />{countdown}
          </span>
        </div>
      </div>
      <p class="print">
        <span>{t('account.wait.fingerprint')}</span>
        <code>{fingerprint}</code>
      </p>
    {:else}
      <span class="mark ok" data-tone="ok" aria-hidden="true"><Icon name="check" /></span>
      <h1 id={`${uid}-title`}>{t('account.ok.title')}</h1>
    {/if}
    <DeviceList devices={computers} held={waiting} freed={!waiting} />
    {#if waiting}
      {@render again(false)}
    {:else}
      <section class="groups" aria-labelledby={`${uid}-groups`} style:--n={computers.length}>
        <h3 class="sec-title" id={`${uid}-groups`}>
          {t('account.ok.groups')}{groups.length ? ` · ${groups.length}` : ''}
        </h3>
        {#if groups.length}
          <ul>
            {#each groups.slice(0, 4) as group, i (group.g)}
              <li style:--i={i}>
                <Avatar id={group.g} name={group.name} group size="sm" />
                <span class="cut">{group.name}</span>
              </li>
            {/each}
            {#if groups.length > 4}
              <li class="more" style:--i={4}>+{groups.length - 4}</li>
            {/if}
          </ul>
        {:else}
          <p class="soon"><Icon name="chat" sm /><span>{t('account.ok.body')}</span></p>
        {/if}
      </section>
      <a class="btn btn-dawn go" href={href('groups')} onclick={() => accounts.go('in')}>
        <span>{t('account.ok.go')}</span><Icon name="arrow" sm />
      </a>
    {/if}
  </section>
{:else}
  {@const kind = acct.phase === 'denied' ? 'denied' : 'timeout'}
  <section class="card account-{kind}" role="alert" aria-labelledby={`${uid}-title`}>
    <span class="mark" data-tone={kind === 'denied' ? 'danger' : undefined} aria-hidden="true">
      <Icon name={kind === 'denied' ? 'shield' : 'clock'} />
    </span>
    <h1 id={`${uid}-title`}>{t(`account.${kind}.title`)}</h1>
    <p>{t(`account.${kind}.body`)}</p>
    {@render again(true)}
  </section>
{/if}

<style>
  .who {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-width: 0;
    font-size: var(--fs-sm);

    b {
      font-weight: 500;
    }
    small {
      overflow: hidden;
      color: var(--text-3);
      font-size: var(--fs-xs);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }
  /* The number: a band of the inset fill with its label, two figures of 48 px in tiles, and
     the countdown as a hairline track that empties toward the left. */
  .code {
    display: grid;
    gap: var(--sp-3);
    padding: var(--sp-5) var(--sp-4) var(--sp-4);
    border-radius: var(--r-lg);
    background: var(--surface-2);
    text-align: center;
  }
  .account-code {
    display: grid;
    justify-items: center;
    gap: var(--sp-3);
  }
  .label {
    color: var(--text-2);
    font-size: var(--fs-sm);
    font-weight: 500;
  }
  strong {
    display: flex;
    gap: var(--sp-2);
  }
  strong span {
    display: grid;
    place-items: center;
    width: 64px;
    height: 80px;
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow:
      inset 0 0 0 1px var(--line),
      var(--shadow-1);
    color: var(--text);
    font-size: 48px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 1;
    letter-spacing: -0.02em;
    /* A new number (sent again) lands figure by figure. */
    animation: land var(--dur-4) var(--spring) calc(var(--i) * 70ms) backwards;
  }
  .time {
    display: grid;
    justify-items: center;
    gap: var(--sp-2);
  }
  .track {
    display: block;
    width: min(100%, 160px);
    height: 3px;
    overflow: hidden;
    border-radius: 2px;
    background: var(--surface-3);

    span {
      display: block;
      height: 100%;
      background: var(--sky);
      transform-origin: left;
      transition: transform 1s linear;
    }
  }
  .print {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: center;
    gap: 4px var(--sp-2);
    color: var(--text-3);
    font-size: var(--fs-xs);

    code {
      color: var(--text-2);
      font-size: var(--fs-sm);
      letter-spacing: 0.04em;
    }
  }
  /* Confirmed: the tick lands where the number stood. */
  .ok {
    animation: pop var(--dur-4) var(--spring);
  }
  /* The groups come in after the computers' ticks, one after another. */
  .groups {
    display: grid;
    gap: 6px;

    ul {
      display: flex;
      flex-wrap: wrap;
      gap: var(--sp-2);
    }
    li {
      display: inline-flex;
      align-items: center;
      gap: var(--sp-2);
      max-width: 100%;
      height: 40px;
      padding: 0 var(--sp-3) 0 4px;
      border-radius: var(--r-md);
      background: var(--surface-2);
      font-size: var(--fs-ui);
      font-weight: 500;
      animation:
        rise var(--dur-3) var(--ease-out) calc(300ms + var(--n) * 90ms + var(--i) * 60ms) backwards,
        appear var(--dur-3) var(--ease-out) calc(300ms + var(--n) * 90ms + var(--i) * 60ms)
          backwards;
    }
    .more {
      padding-inline: var(--sp-3);
      color: var(--text-3);
    }
  }
  /* Before the computers answer: one quiet row where the groups will stand. */
  .soon {
    display: flex;
    gap: var(--sp-2);
    padding: 10px var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
    animation: appear var(--dur-3) var(--ease-out) calc(300ms + var(--n) * 90ms) backwards;

    :global(.i) {
      flex: none;
      margin-top: 2px;
      color: var(--text-3);
    }
  }
  .go {
    height: 44px;
  }
  @media (max-width: 480px) {
    strong span {
      width: 56px;
      height: 72px;
      font-size: 44px;
    }
  }
</style>
