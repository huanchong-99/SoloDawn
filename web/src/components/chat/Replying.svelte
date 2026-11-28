<script lang="ts">
  import type { Group } from '../../lib/groups.svelte';
  import { replying, replyingText } from '../../lib/presence';
  import { now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';

  /** Under the newest message of the main line while the turn of an AI's group session runs: its
   *  picture where its answer will stand, a bubble whose dots breathe, and who it is in words.
   *  Nothing is asked of the node for it: the member rows say who is at work on no task. */
  let { group }: { group: Group } = $props();
  const ais = $derived(replying(group));
</script>

{#if ais.length}
  {@const [first, ...others] = ais}
  <div class="replying" role="status">
    <Avatar id={first.id} name={first.name} cli={first.cli} />
    <span class="bubble" aria-hidden="true"><i></i><i></i><i></i></span>
    {#each others as ai (ai.id)}
      <Avatar id={ai.id} name={ai.name} cli={ai.cli} size="sm" />
    {/each}
    <span class="say">{replyingText(ais, now())}</span>
  </div>
{/if}

<style>
  /* It stands where a message of another member stands, and comes as one does: from the left,
     rising a little. The answer then takes its place. */
  .replying {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-width: 0;
    margin-top: var(--sp-4);
    transform-origin: bottom left;
    animation: replying-in var(--dur-2) var(--ease-out);
  }
  @keyframes replying-in {
    from {
      opacity: 0;
      transform: translateY(var(--rise)) scale(0.98);
    }
  }
  .bubble {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 5px;
    height: 36px;
    margin-left: 2px;
    padding: 0 14px;
    border-radius: var(--r-xl);
    background: var(--surface-2);
  }
  /* The dots breathe in turn: the one motion that loops, in the accent, as an AI at work is. */
  .bubble i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--sky);
    opacity: 0.3;
    animation: replying-dot 1.4s var(--ease) infinite;
  }
  .bubble i:nth-child(2) {
    animation-delay: 0.18s;
  }
  .bubble i:nth-child(3) {
    animation-delay: 0.36s;
  }
  @keyframes replying-dot {
    35% {
      opacity: 1;
      transform: translateY(-2px);
    }
    70% {
      opacity: 0.3;
      transform: none;
    }
  }
  .say {
    min-width: 0;
    overflow: hidden;
    color: var(--text-3);
    font-size: var(--fs-xs);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
