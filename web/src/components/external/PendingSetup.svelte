<script lang="ts">
  import { untrack } from 'svelte';
  import type { Points } from '../../lib/mounts.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { takeSetup } from '../../lib/setup.svelte';
  import SetupDialog from './SetupDialog.svelte';

  let { group }: Points['chat.top'] = $props();
  let pending = $state<string[]>([]);

  $effect(() => {
    const g = group.g;
    pending = untrack(() => takeSetup(g));
  });

  const current = $derived(
    pending.length
      ? group.members.find(
          (member): member is AIMemberRow =>
            member.kind === 'ai' &&
            member.cli === 'external' &&
            member.user === group.home.me.user &&
            member.name === pending[0],
        )
      : undefined,
  );
</script>

{#if current}
  {#key current.id}
    <SetupDialog
      {group}
      ai={current}
      autoCheck
      onclose={() => {
        pending = pending.slice(1);
      }}
    />
  {/key}
{/if}
