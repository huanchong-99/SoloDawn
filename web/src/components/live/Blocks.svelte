<script lang="ts">
  import type { Block } from '../../lib/doc';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import { marked, opens, plain, type Show } from './changes';
  import Self from './Blocks.svelte';
  import Words from './Words.svelte';

  /** The blocks of a text (lib/doc.ts). What changed is marked and opens what stood there before;
   *  `fresh` is said of the parts of a new block, which are not marked themselves. A part that
   *  holds these blocks gives them their sizes: `--read` and `--gap`. */
  let {
    blocks,
    fresh = false,
    onshow,
  }: { blocks: Block[]; fresh?: boolean; onshow?: Show } = $props();

  type Of<K extends Block['k']> = Extract<Block, { k: K }>;
  const wordsOf = (block?: Block) => (block && 'words' in block ? block.words : []);
  const how = (block: Block) => (fresh ? 'new' : block.mark);
  /** The words of a block with its changes, and all that stood there before. */
  const said = (block: Block) => ({
    words: marked(wordsOf(block), how(block), wordsOf(block.was)),
    was: plain(wordsOf(block.was)),
    onshow,
  });
  function cells(row: Of<'row'>) {
    const was = (row.was as Of<'row'> | undefined)?.cells ?? [];
    return row.cells.map(({ align, words }, i) => ({
      align,
      words: marked(words, how(row), was[i]?.words),
      was: plain(was[i]?.words ?? []),
    }));
  }
  /** What a block that is gone said: as a person reads it, or its Markdown when it held more. */
  const goneWas = (block: Block) =>
    (!block.parts.length && plain(wordsOf(block))) || block.raw.trim();
  const codeWas = (block: Block) => (block.was as Of<'code'> | undefined)?.text ?? '';
</script>

{#snippet gone(block: Block)}
  <span class="gone" data-gone {...opens(onshow, goneWas(block))}>{t('live.change.gone')}</span>
{/snippet}

<!-- A block of words is drawn anew when they change, so that a change can be written out in it. -->
{#each blocks as block (block.key)}
  {#if block.k === 'row'}
    {#key `${how(block)} ${block.raw}`}
      <tr class:head={block.head}>
        {#if block.mark === 'gone'}
          <td colspan={block.cells.length}>{@render gone(block)}</td>
        {:else}
          {#each cells(block) as { align, words, was }, i (i)}
            <svelte:element
              this={block.head ? 'th' : 'td'}
              scope={block.head ? 'col' : undefined}
              class:end={align === 'right'}
              class:center={align === 'center'}
            >
              <Words {words} {was} {onshow} />
            </svelte:element>
          {/each}
        {/if}
      </tr>
    {/key}
  {:else if block.k === 'item'}
    <li class:task={block.checked !== undefined} class:on={block.checked}>
      {#if block.mark === 'gone'}
        {@render gone(block)}
      {:else}
        {#if block.checked !== undefined}
          {#key block.checked}<span class="tick"><Icon name="check" sm /></span>{/key}
        {/if}
        {#key `${how(block)} ${block.raw}`}<div class="said"><Words {...said(block)} /></div>{/key}
        <Self blocks={block.parts} fresh={how(block) === 'new'} {onshow} />
      {/if}
    </li>
  {:else if block.mark === 'gone'}
    <p>{@render gone(block)}</p>
  {:else if block.k === 'heading'}
    {#key `${how(block)} ${block.raw}`}
      <svelte:element this={`h${Math.min(block.depth + 2, 6)}`} class="h{Math.min(block.depth, 4)}">
        <Words {...said(block)} />
      </svelte:element>
    {/key}
  {:else if block.k === 'paragraph'}
    {#key `${how(block)} ${block.raw}`}<p><Words {...said(block)} /></p>{/key}
  {:else if block.k === 'code'}
    <div class="code" class:marked={how(block) !== 'same'}>
      <pre><code>{block.text}</code></pre>
      {#if how(block) !== 'same'}
        <span class="gone" {...opens(onshow, codeWas(block))}>{t('live.change.show')}</span>
      {/if}
    </div>
  {:else if block.k === 'rule'}
    <hr />
  {:else if block.k === 'quote'}
    <blockquote><Self blocks={block.parts} fresh={how(block) === 'new'} {onshow} /></blockquote>
  {:else if block.k === 'table'}
    <div class="table">
      <table>
        <tbody><Self blocks={block.parts} fresh={how(block) === 'new'} {onshow} /></tbody>
      </table>
    </div>
  {:else if block.k === 'list'}
    <svelte:element
      this={block.start === undefined ? 'ul' : 'ol'}
      start={block.start}
      class:tasks={block.parts.some((part) => part.k === 'item' && part.checked !== undefined)}
    >
      <Self blocks={block.parts} fresh={how(block) === 'new'} {onshow} />
    </svelte:element>
  {/if}
{/each}

<style>
  p,
  ul,
  ol,
  blockquote,
  .code,
  .table {
    margin: 0 0 var(--gap);
  }
  p,
  li {
    line-height: var(--read);
    overflow-wrap: anywhere;
    text-wrap: pretty;
  }
  .h1,
  .h2,
  .h3,
  .h4 {
    overflow-wrap: anywhere;
  }
  .h1 {
    margin: 0 0 12px;
    font-size: var(--h1);
    line-height: 1.25;
  }
  .h2 {
    margin: 26px 0 9px;
    font-size: var(--h2);
  }
  .h3 {
    margin: 22px 0 8px;
    font-size: var(--fs-md);
  }
  .h4 {
    margin: 18px 0 6px;
    font-size: var(--fs-ui);
    color: var(--text-2);
  }
  :is(.h1, .h2, .h3, .h4):first-child {
    margin-top: 0;
  }
  /* The paragraph under the title says what the document is for. */
  .h1 + p {
    color: var(--text-2);
  }
  ul:not(.tasks),
  ol {
    padding-left: 1.4em;
  }
  ul:not(.tasks) {
    list-style: disc;
  }
  ol {
    list-style: decimal;
  }
  li::marker {
    color: var(--text-3);
  }
  li + li:not(.task) {
    margin-top: 4px;
  }
  li > :global(:is(ul, ol)) {
    margin: 4px 0 0;
  }
  /* What is done and what is not: a line each, with a round tick. */
  .tasks {
    margin-inline: -10px;
  }
  .task {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    align-items: center;
    gap: 0 12px;
    min-height: 52px;
    padding: 8px 10px;
    border-bottom: 1px solid var(--line);
    line-height: 1.6;
  }
  .task:last-child {
    border-bottom: 0;
  }
  .task > :global(:not(.tick, .said)) {
    grid-column: 2;
  }
  .task > .said:has(> :global(strong)) {
    color: var(--text-2);
  }
  .task > .said > :global(strong) {
    margin-right: 6px;
    color: var(--text);
    font-weight: 500;
  }
  .tick {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line-strong);
    color: transparent;
  }
  .tick :global(.i) {
    width: 13px;
    height: 13px;
    stroke-width: 2.4;
  }
  .on > .tick {
    background: var(--ok);
    box-shadow: none;
    color: var(--on-ok);
    animation: land var(--dur-4) var(--spring);
  }
  .table {
    overflow-x: auto;
    scrollbar-width: thin;
    scrollbar-color: var(--line) transparent;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--fs-md);
  }
  th {
    padding: 8px 10px;
    border-bottom: 1px solid var(--line-strong);
    color: var(--text-3);
    font-size: var(--fs-sm);
    font-weight: 500;
    text-align: start;
    white-space: nowrap;
  }
  td {
    height: 42px;
    padding: 4px 10px;
    border-bottom: 1px solid var(--line);
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  tr:last-child > td {
    border-bottom: 0;
  }
  .end {
    text-align: right;
    white-space: nowrap;
  }
  .center {
    text-align: center;
  }
  blockquote {
    padding-left: 14px;
    border-left: 2px solid var(--line-strong);
    color: var(--text-2);
  }
  blockquote > :global(:last-child) {
    margin-bottom: 0;
  }
  hr {
    margin: 24px 0;
    border: 0;
    border-top: 1px solid var(--line);
  }
  pre {
    overflow-x: auto;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    line-height: 1.6;
    scrollbar-width: thin;
    scrollbar-color: var(--line-strong) transparent;
  }
  .marked pre {
    box-shadow: inset 2px 0 0 var(--sky);
  }
  :is(p, li, td, th) :global(code) {
    padding: 1px 5px;
    border-radius: 5px;
    background: var(--surface-2);
    font-size: 0.88em;
  }
  /* A place where something was, or where a whole piece of code changed. */
  .gone {
    display: inline-flex;
    min-height: 24px;
    align-items: center;
    border-radius: 4px;
    color: var(--text-3);
    font-size: var(--fs-sm);
    text-decoration: underline dotted var(--line-strong);
    text-underline-offset: 4px;
    cursor: pointer;
  }
  .gone:hover {
    color: var(--text-2);
  }
  /* What was changed: a calm mark that opens. */
  :global(.chg) {
    padding: 2px 1px;
    border-radius: 4px;
    background: var(--sky-soft);
    box-shadow: inset 0 -2px 0 color-mix(in srgb, var(--sky) 45%, transparent);
    cursor: pointer;
    -webkit-box-decoration-break: clone;
    box-decoration-break: clone;
  }
  :global(.chg:hover) {
    background: color-mix(in srgb, var(--sky) 22%, var(--surface));
  }
  .end :global(.chg) {
    display: inline-block;
    margin-right: -7px;
    padding: 1px 7px;
  }
</style>
