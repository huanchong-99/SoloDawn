<script lang="ts">
  import { tick } from 'svelte';
  import type { Net } from '../../lib/net.svelte';
  import { t } from '../../lib/prefs.svelte';

  /** The whole page of a tab while another tab of this browser holds the device's connection
   *  lock (planning/flows/connect.md section F; step-1-acceptance.md A1.12). Such a tab holds no
   *  connection, so the shell draws this in place of its pages; "Use here" takes the lock and
   *  brings them back, with focus on their main landmark. */
  let { net }: { net: Net } = $props();
  const uid = $props.id();
</script>

<main class="tab-page" tabindex="-1" aria-labelledby={`${uid}-h`} {@attach (el) => el.focus()}>
  <img class="mark" src="icon.svg" alt="" />
  <h1 id={`${uid}-h`}>{t('app.otherTab')}</h1>
  <p>{t('app.otherTab.body')}</p>
  <button
    type="button"
    class="btn btn-dawn"
    onclick={async () => {
      net.useHere!();
      await tick();
      document.querySelector('main')?.focus();
    }}
  >
    {t('app.useHere')}
  </button>
</main>

<style>
  .tab-page {
    display: grid;
    place-content: center;
    justify-items: center;
    gap: var(--sp-3);
    min-height: 100dvh;
    padding: var(--sp-6) var(--sp-4);
    background: var(--bg);
    text-align: center;
    text-wrap: balance;
    outline: none;
  }
  .tab-page > * {
    max-width: 400px;
    animation:
      rise var(--dur-3) var(--ease-out) backwards,
      appear var(--dur-2) var(--ease-out) backwards;
  }
  .tab-page > :nth-child(2) {
    animation-delay: var(--stagger);
  }
  .tab-page > :nth-child(n + 3) {
    animation-delay: calc(2 * var(--stagger));
  }
  .mark {
    width: 48px;
    height: 48px;
    margin-bottom: var(--sp-2);
  }
  h1 {
    font-size: var(--fs-xl);
    font-weight: 600;
  }
  p {
    color: var(--text-2);
    font-size: var(--fs-ui);
  }
  .btn {
    margin-top: var(--sp-3);
  }
  @keyframes rise {
    from {
      transform: translateY(6px);
    }
  }
</style>
