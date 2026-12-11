<script lang="ts">
  import type { CardProps } from '../../lib/mounts.svelte';
  import Rich from '../Rich.svelte';

  interface LegacyItem {
    text: string;
    file?: string;
    line?: number;
  }

  function legacyItems(body: Record<string, unknown>): LegacyItem[] {
    if (!Array.isArray(body.items)) return [];
    const out: LegacyItem[] = [];
    for (const raw of body.items) {
      if (!raw || typeof raw !== 'object') continue;
      const item = raw as Record<string, unknown>;
      if (typeof item.text !== 'string' || !item.text) continue;
      out.push({
        text: item.text,
        file: typeof item.file === 'string' && item.file ? item.file : undefined,
        line: typeof item.line === 'number' ? item.line : undefined,
      });
    }
    return out;
  }

  /** Read-only display for historical pre-no-review review messages (contracts/storage.md §7). */
  let { group, msg }: CardProps<'review'> = $props();
  const items = $derived(legacyItems(msg.body));
</script>

{#if items.length}
  <div class="review">
    <ul class="bul">
      {#each items as item, i (i)}
        <li>
          <Rich {group} text={item.text} mentions={[]} />
          {#if item.file}
            <code class="loc">
              {item.line !== undefined ? `${item.file}:${item.line}` : item.file}
            </code>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .review {
    padding: 10px var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
  }
  .bul {
    list-style: disc;
    padding-left: 1.2em;
  }
  .bul li + li {
    margin-top: 2px;
  }
  code {
    padding: 1px 5px;
    border-radius: var(--r-sm);
    background: var(--surface-3);
  }
  .loc {
    margin-left: 4px;
  }
</style>
