<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { prefersReducedMotion } from 'svelte/motion';
  import { room } from '../../lib/compose';
  import type { Group } from '../../lib/groups.svelte';
  import { imeKey } from '../../lib/ime';
  import type { LiveStep } from '../../lib/live_shapes';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';
  import { needsWord } from './corrections.svelte';
  import { boxes, find, roomBy, scrollerOf, selected, stepOf, thingAt, wordsIn } from './pick';
  import type { Picking } from './picking.svelte';
  import Quote from './Quote.svelte';

  /** 「这里不对」 beside the words that a person selects or points at, and the small box in which
   *  they say what is wrong with them. */
  let {
    group,
    picking,
    page,
    steps,
  }: {
    group: Group;
    picking: Picking;
    /** What the texts of the AI stand in. */
    page: HTMLElement;
    /** The steps that the texts on the page are. */
    steps: LiveStep[];
  } = $props();

  /** Without a pointer that hovers, a tap points at a paragraph. */
  const touch = new MediaQuery('hover: none');
  let button = $state<HTMLElement>();
  let box = $state<HTMLElement>();
  let field = $state<HTMLTextAreaElement>();
  let text = $state('');
  let busy = $state(false);
  let failed = $state('');

  const open = $derived(picking.open);
  const about = $derived(open && group.member(open.step.ai));
  const name = $derived(open ? group.nameOf(open.step.ai) : '');
  /** The owner whose word the AI needs first. */
  const owner = $derived(
    about?.kind === 'ai' && needsWord(group, about)
      ? { user: about.user, name: group.personName(about.user) ?? t('chat.gone') }
      : undefined,
  );
  const long = $derived(room(text, 1) === 'over');
  const sendable = $derived(text.trim() !== '' && !long && !busy);

  // 1. Which words. A selection counts when it is made: not while the button of the mouse is
  // down, and not when a press on 「这里不对」 takes it away.
  let choosing = false;
  let pressed = false;
  let settling = 0;
  let leaving = 0;
  $effect(() => () => {
    clearTimeout(settling);
    clearTimeout(leaving);
  });

  function settle() {
    clearTimeout(settling);
    settling = window.setTimeout(() => {
      if (choosing || pressed || open) return;
      const now = getSelection()!;
      const picked =
        !now.isCollapsed && page.contains(scrollerOf(now.getRangeAt(0).endContainer) ?? null)
          ? selected(now.getRangeAt(0))
          : undefined;
      if (picked || picking.holds) picking.offer = picked;
    }, 200);
  }
  function pointAt(thing?: Element) {
    clearTimeout(leaving);
    if (thing === picking.offer?.thing) return;
    const picked = thing && wordsIn(thing);
    if (picked?.text) picking.offer = { ...picked, thing };
    else leaving = window.setTimeout(() => (picking.offer = undefined), 420);
  }
  const textAt = (event: Event) =>
    page.contains(event.target as Node) ? thingAt(event.target as Node) : undefined;

  function hover(event: PointerEvent) {
    if (event.pointerType === 'touch' || choosing || picking.holds) return;
    if (button?.contains(event.target as Node)) return clearTimeout(leaving);
    pointAt(textAt(event));
  }
  function tap(event: MouseEvent) {
    if (!touch.current || picking.holds || !getSelection()!.isCollapsed) return;
    if ((event.target as Element).closest('a, button, [role="button"]')) return;
    const thing = textAt(event);
    pointAt(thing === picking.offer?.thing ? undefined : thing);
  }
  function press(event: PointerEvent) {
    const at = event.target as Node;
    pressed = Boolean(button?.contains(at));
    choosing = event.pointerType !== 'touch' && !pressed;
    // Words that were typed are not lost to a press beside the box.
    if (open && !box!.contains(at) && !text.trim()) close(false);
  }
  function release() {
    choosing = false;
    settle();
  }

  // 2. Where the button and the box stand: over the page, in the part of it that is in view.
  const within = (at: number, from: number, to: number) => Math.max(from, Math.min(at, to));

  function besideThing(thing: Element, w: number, h: number) {
    const { right, top, bottom } = thing.getBoundingClientRect();
    if (thing.matches('tr')) {
      const { left, middle } = roomBy(thing, w);
      return { left: left ?? right - w, top: (left === undefined ? bottom : middle) - h / 2 };
    }
    return { left: right + 4 - w, top: top - 13 - h / 2 };
  }
  // On a touch screen the system puts its own menu right over or under what is selected, so the
  // button keeps away from there, at the other end of the page when that is near.
  function besideSelection(last: DOMRect, view: DOMRect, w: number, h: number) {
    if (touch.current) {
      const low = view.bottom - 60 - h;
      const left = (view.left + view.right - w) / 2;
      return { left, top: last.bottom > low - 72 ? view.top + 12 : low };
    }
    const under = last.bottom + 6;
    const top = under + h > view.bottom - 8 ? last.top - h - 6 : under;
    return { left: last.right - w / 2, top };
  }
  function placeButton() {
    const { offer } = picking;
    if (!button || !offer) return;
    const { offsetWidth: w, offsetHeight: h, style } = button;
    const view = scrollerOf(offer.spots[0][0])?.getBoundingClientRect();
    const last = boxes(offer).at(-1);
    if (!view || !last) return;
    const at = offer.thing ? besideThing(offer.thing, w, h) : besideSelection(last, view, w, h);
    style.left = `${within(at.left, view.left + 8, view.right - w - 8)}px`;
    style.top = `${within(at.top, view.top + 4, view.bottom - h - 8)}px`;
  }
  // Words that went from the page leave the box where it is.
  function placeBox() {
    const words = box && open && find(page, open.step.n, open.quote);
    const rects = words ? boxes(words) : [];
    if (!rects.length) return;
    const { offsetWidth: w, offsetHeight: h, style } = box!;
    const { offsetTop, height } = visualViewport!;
    const [low, high] = [offsetTop + 8, offsetTop + height - h - 8];
    const under = rects.at(-1)!.bottom + 10;
    const over = rects[0].top - h - 10;
    const top = under <= high || over < low ? under : over;
    const middle = (rects[0].left + rects.at(-1)!.right) / 2;
    style.left = `${within(middle - w / 2, 12, innerWidth - w - 12)}px`;
    style.top = `${within(top, low, Math.max(low, high))}px`;
    style.transformOrigin = `50% ${top === over ? '100%' : '0'}`;
  }
  function place() {
    placeButton();
    placeBox();
  }
  $effect(place);
  $effect(() => {
    if (!picking.offer && !open) return;
    const scrolled = () => {
      if (picking.offer?.thing && !touch.current) picking.offer = undefined;
      place();
    };
    page.addEventListener('scroll', scrolled, { capture: true, passive: true });
    visualViewport!.addEventListener('resize', place);
    // The page moves when something opens over it, and the words when the text grows.
    const sizes = new ResizeObserver(place);
    for (const each of [page, ...page.querySelectorAll('.marks')]) sizes.observe(each);
    return () => {
      sizes.disconnect();
      page.removeEventListener('scroll', scrolled, { capture: true });
      visualViewport!.removeEventListener('resize', place);
    };
  });

  // 3. What is wrong with them.
  let reader: HTMLElement | null = null;
  async function start() {
    const { thing, ...chosen } = picking.offer!;
    const words = thing ? wordsIn(thing) : chosen;
    const n = stepOf(words);
    const step = steps.find((each) => each.n === n);
    pressed = false;
    if (!step) return;
    reader = scrollerOf(words.spots[0][0]);
    picking.open = { step, quote: words.text };
    picking.offer = undefined;
    failed = '';
    getSelection()!.removeAllRanges();
    await tick();
    box!.showPopover();
    place();
    field!.focus({ preventScroll: true });
  }
  function close(back = true) {
    picking.open = undefined;
    text = '';
    if (back) reader?.focus({ preventScroll: true });
  }
  async function send() {
    if (!sendable) return;
    const { step, quote } = open!;
    const from = field!.getBoundingClientRect();
    busy = true;
    failed = '';
    const answer = await group.correct(step, quote, text.trim());
    busy = false;
    if (answer.err) return void (failed = answer.err.code);
    fly(from, step.ai, Boolean(owner));
    close();
  }
  function keydown(event: KeyboardEvent) {
    if (imeKey(event)) return;
    if (event.key === 'Escape') close();
    else if (event.key === 'Enter' && !event.shiftKey && !touch.current) void send();
    else return;
    event.preventDefault();
  }

  // 4. The person's picture carries it to the AI, or to the owner whose word it needs.
  let flying = $state.raw<{ from: DOMRect; to: Element }>();
  function fly(from: DOMRect, ai: string, asks: boolean) {
    const to = document.querySelector(`#live-${CSS.escape(ai)} ${asks ? '.own .av' : '.av'}`);
    if (to && !prefersReducedMotion.current) flying = { from, to };
  }
  const flight =
    ({ from, to }: { from: DOMRect; to: Element }) =>
    (node: HTMLElement) => {
      const end = to.getBoundingClientRect();
      const half = node.offsetWidth / 2;
      const [x0, y0] = [from.right - 40, from.bottom];
      const [x1, y1] = [(end.left + end.right) / 2 - half, (end.top + end.bottom) / 2 - half];
      const lift = Math.min(y0, y1) - 40;
      const trip = node.animate(
        [
          { transform: `translate(${x0}px, ${y0}px) scale(0.6)`, opacity: 0 },
          { transform: `translate(${(x0 + x1) / 2}px, ${lift}px)`, opacity: 1, offset: 0.45 },
          { transform: `translate(${x1}px, ${y1}px) scale(0.7)`, opacity: 1 },
        ],
        { duration: 620, easing: 'cubic-bezier(0.4, 0, 0.2, 1)', fill: 'both' },
      );
      trip.onfinish = () => {
        flying = undefined;
        to.animate([{ scale: 1 }, { scale: 1.18 }, { scale: 1 }], { duration: 320 });
      };
      return () => trip.cancel();
    };
</script>

<svelte:document onselectionchange={settle} />
<svelte:window
  onpointermove={hover}
  onpointerdown={press}
  onpointerup={release}
  onpointercancel={() => {
    choosing = false;
    pressed = false;
  }}
  onclick={tap}
/>

{#if picking.offer}
  <button type="button" class="wrong" bind:this={button} onclick={start}>
    <Icon name="wrong" sm />{t('live.fix.wrong')}
  </button>
{/if}

{#if open}
  <div
    class="box"
    popover="manual"
    role="dialog"
    tabindex="-1"
    aria-label={t('live.fix.wrong')}
    bind:this={box}
    onkeydown={keydown}
  >
    <div class="words"><Quote at={{ n: open.step.n, quote: open.quote }} /></div>
    <textarea
      bind:this={field}
      bind:value={text}
      aria-label={t('live.fix.ask')}
      placeholder={t('live.fix.ask')}
      aria-invalid={long || undefined}></textarea>
    {#if owner}
      <p class="word">
        <Avatar id={owner.user} name={owner.name} size="sm" />
        <span>
          {t('live.fix.word')
            .replace('{ai}', () => name)
            .replaceAll('{owner}', () => owner.name)}
        </span>
      </p>
    {/if}
    {#if long}<p class="long" role="status">{t('chat.length.over').replace('{n}', '100')}</p>{/if}
    {#if failed}<Failure code={failed} />{/if}
    <footer>
      <button type="button" class="btn btn-sm btn-ghost" onclick={() => close()}>
        {t('live.fix.cancel')}
      </button>
      <button
        type="button"
        class="btn btn-sm btn-primary"
        disabled={!sendable}
        aria-busy={busy}
        onclick={send}
      >
        {t('live.fix.send').replace('{ai}', () => name)}
      </button>
    </footer>
  </div>
{/if}

{#if flying}
  {@const me = group.home.me.user}
  <span class="fly" aria-hidden="true" {@attach flight(flying)}>
    <Avatar id={me} name={group.me?.name ?? ''} />
  </span>
{/if}

<style>
  .wrong {
    position: fixed;
    z-index: 5;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 11px 0 8px;
    border: 0;
    border-radius: var(--r-full);
    background: var(--raised-2);
    box-shadow:
      var(--shadow-pop),
      0 0 0 1px color-mix(in srgb, var(--sky) 45%, var(--line));
    color: var(--sky);
    font-size: var(--fs-sm);
    font-weight: 600;
    white-space: nowrap;
    user-select: none;
    -webkit-user-select: none;
    animation: popin var(--dur-3) var(--spring);
  }
  .wrong:hover,
  .wrong:active {
    background: var(--sky);
    color: var(--on-sky);
  }
  .box {
    position: fixed;
    inset: auto;
    width: min(348px, calc(100vw - 24px));
    max-height: calc(100dvh - 16px);
    margin: 0;
    padding: 14px;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: var(--shadow-dlg);
    color: var(--text);
    overflow: auto;
    outline: none;
  }
  .box:popover-open {
    animation: popin var(--dur-3) var(--spring);
  }
  .words {
    max-height: 8em;
    overflow: auto;
  }
  textarea {
    display: block;
    width: 100%;
    height: 78px;
    margin-top: 10px;
    padding: 9px 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--r-md);
    background: var(--raised);
    color: var(--text);
    line-height: 1.6;
    resize: none;
    outline: none;
  }
  textarea:focus {
    border-color: var(--sky);
    box-shadow: 0 0 0 3px var(--sky-soft);
  }
  .word {
    --av-sm: 20px;
    display: flex;
    gap: 8px;
    margin-top: 10px;
    padding: 9px 11px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  .long {
    margin-top: 8px;
    color: var(--danger);
    font-size: var(--fs-sm);
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
    margin-top: 12px;
  }
  .fly {
    --av: 30px;
    position: fixed;
    inset: 0 auto auto 0;
    z-index: 45;
    border-radius: 50%;
    box-shadow: var(--shadow-pop);
    pointer-events: none;
  }
  @media (pointer: coarse) {
    .wrong {
      height: 36px;
      padding: 0 14px 0 11px;
    }
    footer .btn {
      height: 40px;
      padding: 0 16px;
    }
    textarea {
      font-size: 16px;
    }
  }
</style>
