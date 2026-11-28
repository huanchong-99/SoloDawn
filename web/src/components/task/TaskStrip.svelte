<script lang="ts">
  import { tick } from 'svelte';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { firstToOpen, flightOf, tasksInFlight } from '../../lib/presence';
  import { hiddenEdges, wheelSideways } from '../../lib/sideways';
  import { now } from '../../lib/when';
  import Icon from '../Icon.svelte';
  import TaskView from './TaskView.svelte';

  /** The fixed home of a group's tasks in flight, under the head of its chat: one chip a task,
   *  which says its state at a glance and opens its card, with its menu and its thread, in a tray
   *  over the top of the main line. Nothing in flight: nothing drawn. */
  let { group }: { group: Group } = $props();
  const uid = $props.id();

  let root = $state<HTMLElement>();
  // The task whose card the tray shows. It keeps its chip while it is shown, also once done.
  let shown = $state<string>();
  const flights = $derived(tasksInFlight(group, shown).map((task) => flightOf(group, task, now())));
  const open = $derived(flights.find((flight) => flight.task.id === shown)?.task);

  // The row of chips, and which of its edges hide more chips: those fade.
  let chips = $state<HTMLElement>();
  let hidden = $state('');
  const measure = () => (hidden = hiddenEdges(chips!));
  $effect(() => {
    if (!chips) return;
    const sizes = new ResizeObserver(measure);
    sizes.observe(chips);
    return () => sizes.disconnect();
  });
  // Chips come and go without the row changing its size.
  $effect(() => {
    if (flights.length && chips) measure();
  });

  /** Opens the card of a task in the tray, or closes it at a second press. The tray takes the
   *  focus, so the card's menu and thread are the next stops of the keyboard, not the other
   *  chips; the chip comes into view when the button at the end opened a task beyond the edge. */
  async function toggle(id: string | undefined) {
    shown = shown === id ? undefined : id;
    await tick();
    root?.querySelector('.chip.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    root?.querySelector<HTMLElement>('.tray')?.focus({ preventScroll: true });
  }

  /** Closes the tray; focus goes back to the chip it came from. */
  async function close() {
    const chip = root!.querySelector<HTMLElement>('.chip.on');
    shown = undefined;
    await tick();
    chip?.focus();
  }

  /** Escape closes the tray, unless something in it took the key: a menu, a list, a dialog. */
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !open || event.defaultPrevented) return;
    if (root!.querySelector(':popover-open')) return;
    event.preventDefault();
    void close();
  }

  /** A press anywhere else puts the tray away, and so does focus that goes elsewhere: a link of
   *  the card to a card of the main line takes the focus there. */
  function away(event: Event) {
    if (open && !root!.contains(event.target as Node)) shown = undefined;
  }
</script>

<svelte:window onkeydown={escape} onpointerdown={away} onfocusin={away} />

{#if flights.length}
  <nav class="flight" aria-label={t('task.strip')} bind:this={root}>
    <span class="lead">
      <Icon name="list" sm />
      <b>{t('task.strip.label')}</b>
      {#key flights.length}<span class="n">{flights.length}</span>{/key}
    </span>
    <div
      class="chips"
      data-more={hidden}
      bind:this={chips}
      onwheel={wheelSideways}
      onscroll={measure}
    >
      {#each flights as { task, pulse, steps, label } (task.id)}
        <button
          type="button"
          class="chip"
          class:on={task.id === shown}
          aria-expanded={task.id === shown}
          aria-controls={`${uid}-tray`}
          aria-label={label}
          title={label}
          onclick={() => toggle(task.id)}
        >
          <span class="st" data-st={pulse}><i></i></span>
          <span class="mono">T-{task.num}</span>
          <span class="cut">{task.title}</span>
          <span class="pips" aria-hidden="true">
            {#each steps as mark, at (at)}<i data-s={mark}></i>{/each}
          </span>
        </button>
      {/each}
    </div>
    <button
      type="button"
      class="icon-btn toggle"
      class:turned={open}
      aria-label={t(open ? 'task.strip.close' : 'task.strip.open')}
      aria-expanded={Boolean(open)}
      aria-controls={`${uid}-tray`}
      onclick={() => toggle(shown ?? firstToOpen(flights)!.id)}
    >
      <Icon name="down" sm />
    </button>
    {#if open}
      <div class="tray" id={`${uid}-tray`} tabindex="-1">
        {#key open.id}
          <TaskView {group} task={open} unfold />
        {/key}
      </div>
    {/if}
  </nav>
{/if}

<style>
  /* One row above the main line, under the waiting strip and as high as it. It stays while the
     main line scrolls under it. */
  .flight {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    min-height: 40px;
    padding: 0 var(--sp-2) 0 var(--sp-4);
    border-bottom: 1px solid var(--line);
    background: var(--surface);
    font-size: var(--fs-sm);
  }
  .lead {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 6px;
    color: var(--text-2);
  }
  .lead :global(.i) {
    color: var(--text-3);
  }
  .lead b {
    font-weight: 500;
  }
  /* The count lands with the spring each time it changes. */
  .n {
    display: inline-block;
    color: var(--text-3);
    font-variant-numeric: tabular-nums;
    animation: land var(--dur-4) var(--spring);
  }
  /* The chips scroll sideways when there are more than the row holds, also by a wheel that goes
     up and down (lib/sideways.ts). An edge that hides more of them fades out. */
  .chips {
    --fade: 24px;
    display: flex;
    flex: 1;
    gap: 6px;
    min-width: 0;
    padding: 6px 2px;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .chips[data-more='end'] {
    mask-image: linear-gradient(90deg, #000 calc(100% - var(--fade)), transparent);
  }
  .chips[data-more='start'] {
    mask-image: linear-gradient(90deg, transparent, #000 var(--fade));
  }
  .chips[data-more='start end'] {
    mask-image: linear-gradient(
      90deg,
      transparent,
      #000 var(--fade),
      #000 calc(100% - var(--fade)),
      transparent
    );
  }
  .chip {
    position: relative;
    isolation: isolate;
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 6px;
    max-width: 320px;
    height: 28px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--r-full);
    background: var(--surface-2);
    color: var(--text);
    white-space: nowrap;
    animation: chip var(--dur-2) var(--ease-out);
  }
  /* A task alone has the room to say its whole title. */
  .chip:only-child {
    flex: 0 1 auto;
    max-width: 100%;
  }
  .chip::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    background: var(--surface-3);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  .chip:active::before {
    opacity: 1;
  }
  @media (hover: hover) {
    .chip:hover::before {
      opacity: 1;
    }
  }
  /* The chip whose card is open is lifted off the row, neutral as a selected row is. */
  .chip.on {
    background: var(--raised);
    box-shadow:
      inset 0 0 0 1px var(--line),
      var(--shadow-1);
  }
  .chip.on::before {
    content: none;
  }
  .chip .mono {
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .chip .st {
    flex: none;
  }
  .cut {
    min-width: 0;
  }
  /* The three steps in small: done, the one being worked on, one that waits for the person. The
     glyph and the words of the chip say the state; these only show how far it is. */
  .pips {
    display: inline-flex;
    flex: none;
    gap: 2px;
    margin-left: 2px;
  }
  .pips i {
    width: 8px;
    height: 3px;
    border-radius: 2px;
    background: var(--line);
  }
  .pips i[data-s='done'] {
    background: var(--ok);
  }
  .pips i[data-s='now'] {
    background: var(--sky);
  }
  .pips i[data-s='wait'] {
    background: var(--dawn);
  }
  .pips i[data-s='fail'] {
    background: var(--danger);
  }
  .toggle {
    color: var(--text-3);
  }
  .toggle :global(.i) {
    transition: transform var(--dur-2) var(--ease);
  }
  .toggle.turned :global(.i) {
    transform: rotate(180deg);
  }
  /* The tray opens from the strip, over the top of the main line, and moves nothing under it. It
     leaves the composer in view, and scrolls by itself when a thread is long. It stands in the
     column of the cards of the main line (the line is centred at --measure with --sp-6 at its
     sides, and a card follows the picture's column), a little wider than a card on each side,
     so the card under it is covered whole. */
  .tray {
    --at: calc(
      max(0px, (100% - var(--measure) - 2 * var(--sp-6)) / 2) + var(--sp-6) + var(--av, 36px) +
        10px - var(--sp-2)
    );
    position: absolute;
    top: calc(100% + 6px);
    left: var(--at);
    z-index: 3;
    width: min(100% - var(--at) - var(--sp-3), var(--card-w) + 2 * var(--sp-2));
    max-height: min(640px, 100dvh - 300px);
    overflow-y: auto;
    overscroll-behavior: contain;
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: var(--shadow-pop);
    transform-origin: top center;
    animation: popin 160ms var(--ease-out);
  }
  /* It has the focus when it opens, by a press as by a key: the ring is for the keyboard. */
  .tray:focus:not(:focus-visible) {
    outline: none;
  }
  /* The tray is the card's surface. */
  .tray > :global(.card) {
    border: 0;
    background: none;
    box-shadow: none;
  }
  @media (pointer: coarse) {
    .flight {
      min-height: 44px;
    }
    .chip {
      height: 32px;
    }
    /* A finger has the whole height of the strip for a chip. */
    .chip::after {
      content: '';
      position: absolute;
      inset: -6px 0;
    }
  }
  @media (max-width: 640px) {
    .flight {
      gap: var(--sp-2);
      padding-left: var(--sp-3);
    }
    /* On a phone the count says it: the word goes. */
    .lead b {
      display: none;
    }
    .chip {
      max-width: 200px;
    }
    .tray {
      left: var(--sp-2);
      width: calc(100% - 2 * var(--sp-2));
    }
  }
</style>
