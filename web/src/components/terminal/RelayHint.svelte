<script lang="ts">
  import { tick } from 'svelte';
  import { t } from '../../lib/prefs.svelte';

  /** The exclamation mark beside an "Open terminal" that a relayed path keeps closed. Its tip says
   *  that a self-hosted server may carry the terminal over its relay. The tip shows while the
   *  pointer is on the mark or on the tip itself, or the mark has focus; a click or a tap keeps it
   *  shown until the next one or until focus leaves. While it shows, Escape anywhere hides it, and
   *  so does a press outside the mark and its tip: Safari gives a clicked button no focus, so a
   *  pinned tip could not wait for focus to leave. */
  const uid = $props.id();
  let hover = $state(false);
  let focus = $state(false);
  let pinned = $state(false);
  const shown = $derived(hover || focus || pinned);
  let tip = $state<HTMLElement>();
  let box = $state<HTMLElement>();
  /** How far the tip moves aside to stay in the window, and whether it opens below the mark. */
  let shift = $state(0);
  let below = $state(false);

  const hide = () => (hover = focus = pinned = false);

  function key(event: KeyboardEvent) {
    if (event.key === 'Escape') hide();
  }

  function press(event: PointerEvent) {
    if (!box?.contains(event.target as Node)) hide();
  }

  /** Keeps a shown tip 8 px inside the window: aside at an edge, below the mark at the top. */
  async function place() {
    shift = 0;
    below = false;
    await tick();
    if (!tip || tip.hidden) return;
    const box = tip.getBoundingClientRect();
    const room = document.documentElement.clientWidth - 8;
    shift = box.left < 8 ? 8 - box.left : Math.min(0, room - box.right);
    below = box.top < 8;
  }

  $effect(() => {
    if (shown) void place();
  });

  // Only while the tip shows: the window hears Escape and a press elsewhere.
  $effect(() => {
    if (!shown) return;
    window.addEventListener('keydown', key);
    window.addEventListener('pointerdown', press);
    return () => {
      window.removeEventListener('keydown', key);
      window.removeEventListener('pointerdown', press);
    };
  });
</script>

<!-- The mark and its tip share one box: the pointer may go from the mark onto the tip and stay. -->
<span
  bind:this={box}
  class="relay-hint"
  role="presentation"
  onpointerenter={() => (hover = true)}
  onpointerleave={() => (hover = false)}
>
  <button
    type="button"
    class="icon-btn mark"
    class:on={shown}
    aria-label={t('member.terminal.selfHosted.label')}
    aria-describedby={`${uid}-tip`}
    onfocus={() => (focus = true)}
    onblur={() => (focus = pinned = false)}
    onclick={() => (pinned = !pinned)}
  >
    <!-- alert-circle (Lucide circle-alert, ICONS-NOTICE.md): an exclamation mark in a ring. -->
    <svg class="i sm" viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="10" /><path d="M12 8v4m0 4h.01" />
    </svg>
  </button>
  <span
    bind:this={tip}
    id={`${uid}-tip`}
    role="tooltip"
    class="tip"
    class:below
    style:--shift={`${shift}px`}
    hidden={!shown}
  >
    {t('member.terminal.selfHosted')}
  </span>
</span>

<style>
  /* The mark sits close to the button it explains, as one unit with it. */
  .relay-hint {
    position: relative;
    display: inline-flex;
    margin-left: -4px;
  }
  .mark {
    width: var(--ctl-sm);
    height: var(--ctl-sm);
    border-radius: 8px;
    color: var(--text-3);
  }
  .mark.on {
    color: var(--text);
  }
  /* The tip is a small raised layer over the mark, out of the flow so that showing it moves
     nothing. It grows from the mark (popin, 160 ms); a transparent bridge spans the gap, so the
     pointer can cross onto it. Its place is told by `translate`; only `transform` animates. */
  .tip {
    position: absolute;
    bottom: calc(100% + 6px);
    left: 50%;
    z-index: 10;
    width: max-content;
    max-width: min(240px, calc(100vw - 16px));
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--raised);
    box-shadow: var(--shadow-pop);
    color: var(--text);
    font-size: var(--fs-xs);
    font-weight: 400;
    line-height: 1.5;
    text-align: left;
    white-space: normal;
    translate: calc(-50% + var(--shift, 0px)) 0;
    transform-origin: bottom center;
    animation: popin 160ms var(--ease-out);
  }
  .tip::before {
    content: '';
    position: absolute;
    inset: 100% 0 auto;
    height: 8px;
  }
  .tip.below {
    top: calc(100% + 6px);
    bottom: auto;
    transform-origin: top center;
  }
  .tip.below::before {
    inset: auto 0 100%;
  }
  .tip[hidden] {
    display: none;
  }
</style>
