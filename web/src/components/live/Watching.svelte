<script lang="ts">
  import type { LiveWork } from '../../lib/live.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';

  /** The people who have this page open now, the one at this browser included. */
  let { live, most }: { live: LiveWork; most: number } = $props();

  const people = $derived(live.people);
  const names = $derived(people.map(({ name }) => name).join(t('live.names')));
</script>

{#if people.length}
  <div class="watching" title="{t('live.watching')} {names}">
    <span class="label" aria-hidden="true">{t('live.watching')}</span>
    <span class="sr">{t('live.watching')} {names}</span>
    <span class="faces" aria-hidden="true">
      {#each people.slice(0, most) as person (person.id)}
        <span class="face"><Avatar id={person.user} name={person.name} /></span>
      {/each}
      {#if people.length > most}<span class="rest">+{people.length - most}</span>{/if}
    </span>
  </div>
{/if}

<style>
  .watching {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    color: var(--text-3);
    font-size: var(--fs-sm);
    white-space: nowrap;
  }
  .faces {
    --av: 28px;
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .face {
    position: relative;
    display: grid;
    animation: land var(--dur-4) var(--spring);
  }
  .face::after {
    content: '';
    position: absolute;
    right: -2px;
    bottom: -2px;
    width: 10px;
    height: 10px;
    border: 2px solid var(--bg);
    border-radius: 50%;
    background: var(--ok);
  }
  .rest {
    color: var(--text-2);
    font-weight: 500;
  }
  @media (max-width: 767px) {
    .label {
      display: none;
    }
  }
</style>
