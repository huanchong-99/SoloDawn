<script lang="ts">
  import type { Inline } from '../../lib/doc';
  import { opens, type Show, type Span } from './changes';
  import Self from './Words.svelte';

  /** The words of a block. A stretch that changed opens what stood there before, `was`. */
  let {
    words,
    was = '',
    onshow,
  }: { words: (Inline | Span)[]; was?: string; onshow?: Show } = $props();
</script>

{#each words as word, i (i)}
  {#if word.k === 'text'}{word.text}
  {:else if word.k === 'code'}<code>{word.text}</code>
  {:else if word.k === 'strong'}<strong><Self words={word.words} /></strong>
  {:else if word.k === 'em'}<em><Self words={word.words} /></em>
  {:else if word.k === 'del'}<del><Self words={word.words} /></del>
  {:else if word.k === 'link'}<a href={word.href} target="_blank" rel="noreferrer">
      <Self words={word.words} />
    </a>
  {:else if word.k === 'chg'}<span class="chg" data-was={word.was} {...opens(onshow, was)}>
      <Self words={word.words} />
    </span>
  {:else}<br />{/if}
{/each}
