<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { prefersReducedMotion } from 'svelte/motion';
  import { blocks, compare, type Block } from '../../lib/doc';
  import type { Doc, LiveWork } from '../../lib/live.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Blank from './Blank.svelte';
  import Blocks from './Blocks.svelte';
  import { rewrite } from './typing';

  /** One document as a finished page. What its last change changed is marked, and opens what
   *  stood there before. A version that arrives while it is read is written into it. */
  let {
    live,
    doc,
    writer,
    held,
    onhold,
  }: {
    live: LiveWork;
    doc: Doc;
    /** The name of the AI that wrote it. */
    writer: string;
    /** The person reads here: the page is not scrolled to a change. */
    held: boolean;
    onhold: () => void;
  } = $props();

  let drawn = $state.raw<Block[]>();
  /** The version that is drawn. */
  let at = 0;
  let paper = $state<HTMLElement>();
  let box = $state<HTMLElement>();
  let was = $state('');
  let stop = () => {};
  $effect(() => () => stop());

  const newest = $derived(doc.versions[0]);
  const detail = $derived(newest.has ? live.detail(newest) : undefined);
  const before = $derived.by(() => {
    const step = doc.versions.find(({ n, has }) => has && n < newest.n);
    return step && live.detail(step);
  });
  $effect(() => detail?.read());
  // Only a page that opens needs the version before: after that it is the one drawn.
  $effect(() => {
    if (!untrack(() => drawn)) before?.read();
  });
  $effect(() => {
    if (detail?.state !== 'ready' || newest.n === at) return;
    if (!drawn && before && ['none', 'reading'].includes(before.state)) return;
    untrack(() => void draw(detail.text, before?.text));
  });

  async function draw(text: string, old?: string) {
    const first = !drawn;
    const from = drawn ?? (old ? blocks(old) : undefined);
    stop();
    at = newest.n;
    drawn = from ? compare(from, blocks(text)) : blocks(text);
    await tick();
    const marks = [...paper!.querySelectorAll<HTMLElement>('.chg, [data-gone]')];
    if (!held) marks[0]?.scrollIntoView({ block: first ? 'nearest' : 'center' });
    if (!first && !prefersReducedMotion.current)
      stop = rewrite(marks.filter((mark) => 'was' in mark.dataset));
  }

  /** Beside what was opened: under it, or over it in the lower half of the screen. */
  function show(beside: HTMLElement, text: string) {
    was = text;
    const { top, bottom, left } = beside.getBoundingClientRect();
    const up = bottom > innerHeight * 0.6;
    const { style } = box!;
    style.left = `${Math.max(12, Math.min(left, innerWidth - 332))}px`;
    style.top = up ? 'auto' : `${bottom + 8}px`;
    style.bottom = up ? `${innerHeight - top + 8}px` : 'auto';
    box!.showPopover();
  }
</script>

{#if drawn}
  <div
    class="scroll"
    role="region"
    aria-label={doc.path}
    bind:this={paper}
    onwheel={onhold}
    ontouchmove={onhold}
    onpointerdown={onhold}
    onscroll={() => box!.hidePopover()}
  >
    <div class="inner"><Blocks blocks={drawn} onshow={show} /></div>
  </div>
{:else if !detail}
  <Blank
    icon="doc"
    title={t('live.doc.long')}
    body={t('live.doc.long.body').replace('{name}', () => writer)}
  />
{:else if detail.state === 'gone'}
  <Blank icon="doc" title={t('live.doc.gone')} body={t('live.doc.gone.body')} />
{:else if detail.state === 'failed'}
  <Blank icon="alert" title={t('live.doc.failed')} onretry={() => detail.read()} />
{/if}
<div class="box" popover="auto" bind:this={box}>
  <h4>{t(was ? 'live.change.was' : 'live.change.none')}</h4>
  {#if was}<p>{was}</p>{/if}
</div>

<style>
  .scroll {
    overflow: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: var(--line) transparent;
  }
  .inner {
    --read: 1.8;
    --gap: 14px;
    --h1: var(--fs-2xl);
    --h2: 18px;
    max-width: 680px;
    margin: 0 auto;
    padding: 28px 46px 80px;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .inner :global(.chg) {
    animation: flash 1.4s var(--ease);
  }
  /* What was there before, for as long as it takes to see it go. */
  .inner :global(.old) {
    background: linear-gradient(var(--danger), var(--danger)) no-repeat 0 54% / 0 1.5px;
    text-decoration: none;
  }
  .inner :global(.old.going) {
    color: var(--text-3);
    animation: leave 620ms var(--ease) forwards;
  }
  @keyframes leave {
    from,
    20% {
      background-size: 0 1.5px;
    }
    70% {
      background-size: 100% 1.5px;
      opacity: 1;
    }
    to {
      opacity: 0;
    }
  }
  .box {
    position: fixed;
    inset: auto;
    width: min(320px, calc(100vw - 24px));
    max-height: 40vh;
    margin: 0;
    padding: 14px;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: var(--shadow-dlg);
    color: var(--text);
    font-size: var(--fs-sm);
    line-height: 1.6;
  }
  .box:popover-open {
    animation: popin var(--dur-3) var(--spring);
  }
  h4 {
    color: var(--text-3);
    font-size: var(--fs-xs);
    font-weight: 500;
  }
  .box p {
    margin-top: 4px;
    color: var(--text-2);
    font-size: var(--fs-md);
    text-decoration: line-through;
    text-decoration-color: color-mix(in srgb, var(--danger) 70%, transparent);
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  @media (max-width: 1040px) {
    .inner {
      padding-inline: 34px;
    }
  }
  @media (max-width: 767px) {
    .inner {
      --h1: 24px;
      padding: 24px 20px 80px;
    }
    .inner :global(:is(th, td)) {
      padding-inline: 6px;
    }
  }
</style>
