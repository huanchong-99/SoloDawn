<script lang="ts">
  // Onboarding on the official service, before this browser may act: the login, the provider's
  // consent, and then what the server knows of the account, up to `in`, where today's prompt and
  // pairing onboarding takes over. Every screen is one card in a narrow column under the line of
  // first light; the card of a new screen arrives as a page does.
  import type { Component } from 'svelte';
  import { accounts, type Phase } from '../../lib/account';
  import { loadDevice } from '../../lib/identity';
  import { loadOwner } from '../../lib/owner';
  import Bind from './Bind.svelte';
  import Login from './Login.svelte';
  import Recovery from './Recovery.svelte';
  import Waiting from './Waiting.svelte';
  import Welcome from './Welcome.svelte';

  // The provider's own page in the demo; a real login leaves for the provider instead.
  const consent = import.meta.env.DEV ? import('./Consent.svelte') : undefined;
  const phase = $derived(accounts.state.phase);
  const views: Partial<Record<Phase, Component>> = {
    login: Login,
    welcome: Welcome,
    bind: Bind,
    conflict: Bind,
    rebind: Bind,
    recovery: Recovery,
    restart: Recovery,
  };
  const View = $derived(views[phase]);
  let fingerprint = $state('');
  $effect(() => {
    if (phase !== 'waiting' || fingerprint) return;
    void loadDevice({ crypto, idb: () => indexedDB }).then((device) => {
      fingerprint = device.fingerprint;
    });
  });

  /** Whether this browser already has computers: an account then binds to them. */
  const paired = async () => Boolean((await loadOwner(crypto, () => indexedDB)).log);
</script>

<div class="flow" class:wide={phase === 'conflict'}>
  {#if phase === 'consent'}
    {#await consent then made}
      {#if made}<made.default {paired} />{/if}
    {/await}
  {:else if View}
    {#key View}<View />{/key}
  {:else}
    <Waiting {fingerprint} />
  {/if}
</div>

<style>
  /* One column, 440 px (600 for the two device sets of a conflict), centred under the horizon. */
  .flow {
    --card-pt: var(--sp-8);
    --card-px: var(--sp-6);
    width: min(100%, 440px);
    margin: 0 auto;
    padding: var(--sp-8) var(--sp-4) var(--sp-16);
  }
  .wide {
    width: min(100%, 600px);
  }
  /* The card of every screen: the dialog's radius and padding, lifted a little off the page. */
  .flow > :global(.card) {
    gap: var(--sp-4);
    padding: var(--card-pt) var(--card-px) var(--card-px);
    border-radius: var(--r-xl);
    box-shadow:
      var(--shadow-1),
      0 12px 32px light-dark(rgb(16 24 40 / 0.06), rgb(0 0 0 / 0.3));
    animation:
      arrive var(--dur-3) var(--ease-out) backwards,
      appear var(--dur-2) var(--ease-out);
    --arrive: translateY(var(--travel));
  }
  .flow :global(h1) {
    font-size: var(--fs-xl);
    line-height: var(--lh-tight);
    text-wrap: balance;
  }
  .flow > :global(.card > p),
  .flow :global(.lead) {
    color: var(--text-2);
    font-size: var(--fs-ui);
    line-height: 1.6;
    text-wrap: pretty;
  }
  /* The glyph that opens a screen: a 48 px circle, its tone told by the screen (ok, danger),
     neutral otherwise. */
  .flow :global(.mark) {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    background: var(--tone-soft, var(--surface-2));
    color: var(--tone-text, var(--text-2));
  }
  .flow :global(.mark .i) {
    width: 24px;
    height: 24px;
    stroke-width: 1.5;
  }
  /* The actions end the card, the main one last on the right; on a phone they stack, the main
     one on top, each the card's width. */
  .flow :global(.card > footer.row) {
    justify-content: flex-end;
    gap: var(--sp-2);
    margin-top: var(--sp-2);
  }
  @media (max-width: 480px) {
    .flow {
      --card-pt: var(--sp-6);
      --card-px: var(--sp-4);
      padding-top: var(--sp-4);
      padding-inline: var(--sp-3);
    }
    .flow :global(.card > footer.row) {
      flex-direction: column-reverse;
      align-items: stretch;
    }
  }
</style>
