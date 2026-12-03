<script lang="ts">
  // Onboarding on the official service, before this browser may act: the login, the provider's
  // consent, and then what the server knows of the account, up to `in`, where today's prompt and
  // pairing onboarding takes over.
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

{#if phase === 'consent'}
  {#await consent then made}
    {#if made}<made.default {paired} />{/if}
  {/await}
{:else if View}
  <View />
{:else}
  <Waiting {fingerprint} />
{/if}
