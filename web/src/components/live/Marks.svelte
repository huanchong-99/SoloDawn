<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Correcting } from '../../lib/confirm';
  import type { Group } from '../../lib/groups.svelte';
  import Avatar, { hue } from '../Avatar.svelte';
  import { going, saysFar, stateOf } from './corrections.svelte';
  import Far from './Far.svelte';
  import { boxes, find, roomBy, thingAt } from './pick';
  import type { Picking } from './picking.svelte';

  /** A text of an AI with the words that are talked about marked behind it, and beside them how far
   *  the AI is with each correction. The text itself is never touched, so nothing that is selected
   *  or written out in it breaks. */
  let {
    group,
    picking,
    corrections,
    version,
    children,
  }: {
    group: Group;
    picking: Picking;
    corrections: Correcting[];
    /** The version of the document that is drawn. Without it a correction is about the step that
     *  it names. */
    version?: number;
    children: Snippet;
  } = $props();

  type Box = Record<'left' | 'top' | 'width' | 'height', number>;
  interface Mark {
    key: string;
    boxes: Box[];
    how: 'hot' | 'open' | 'over';
    hue?: number;
    flag?: string;
    lit?: boolean;
  }
  let page = $state<HTMLElement>();
  let marks = $state.raw<Mark[]>([]);
  let notes = $state.raw<{ thing: Element; msgs: Correcting[] }[]>([]);

  /** Where a correction is seen now: at its words, or at what they became. */
  function placeOf({ body: { at } }: Correcting) {
    const words = find(page!, version ?? at.n, at.quote);
    if (words) return { rects: boxes(words), at: words.spots.at(-1)![0], became: false };
    const chg = [...page!.querySelectorAll<HTMLElement>('.chg')].find(
      ({ dataset: { was } }) => was && (was.includes(at.quote) || at.quote.includes(was)),
    );
    return chg && { rects: [...chg.getClientRects()], at: chg, became: true };
  }

  function measure() {
    const from = page!.getBoundingClientRect();
    const local = (rects: DOMRect[], pad = 0) =>
      rects.map(({ left, top, width, height }) => ({
        left: left - from.left - pad,
        top: top - from.top - pad,
        width: width + 2 * pad,
        height: height + 2 * pad,
      }));
    const found: Mark[] = [];
    const { open, offer } = picking;
    const hot = offer?.thing;
    if (hot && page!.contains(hot)) {
      const rects = local([hot.getBoundingClientRect()], hot.matches('tr, .said') ? 0 : 8);
      found.push({ key: 'hot', boxes: rects, how: 'hot' });
    }
    const words = open && find(page!, open.step.n, open.quote);
    if (words) found.push({ key: 'open', boxes: local(boxes(words)), how: 'open' });

    const by = new Map<Element, Correcting[]>();
    for (const msg of corrections) {
      const place = placeOf(msg);
      if (!place) continue;
      const { over } = stateOf(group, msg);
      const lit = going.lit === msg.id;
      const mine = msg.by === group.me?.id;
      const person = group.member(msg.by);
      if (!place.became || lit)
        found.push({
          key: msg.id,
          boxes: local(place.rects),
          how: over ? 'over' : 'open',
          hue: mine || over ? undefined : hue(person?.kind === 'human' ? person.user : msg.by),
          flag: mine || over ? undefined : group.nameOf(msg.by),
          lit,
        });
      const thing = thingAt(place.at) ?? page!;
      by.set(thing, [msg, ...(by.get(thing) ?? [])]);
    }
    marks = found;
    notes = [...by].map(([thing, msgs]) => ({ thing, msgs }));
  }

  // What is drawn is looked at again when it changes, by itself or by its room, and when what is
  // said of it does.
  $effect(() => {
    let frame = 0;
    const later = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(measure);
    };
    const sizes = new ResizeObserver(later);
    sizes.observe(page!);
    const text = new MutationObserver(later);
    text.observe(page!, { childList: true, subtree: true });
    return () => {
      cancelAnimationFrame(frame);
      sizes.disconnect();
      text.disconnect();
    };
  });
  $effect(measure);

  /** Puts the notes of a paragraph beside its words, where they cover none. */
  const beside = (thing: Element) => (node: HTMLElement) => {
    void notes;
    const from = page!.getBoundingClientRect();
    const { left, middle } = roomBy(thing, node.offsetWidth);
    const most = page!.offsetWidth - node.offsetWidth;
    node.style.left = `${Math.max(0, Math.min(left - from.left, most))}px`;
    node.style.top = `${middle - from.top}px`;
  };
</script>

<div class="marks">
  <div class="under" aria-hidden="true">
    {#each marks as { key, boxes: each, how, hue: h, flag, lit } (key)}
      {#each each as { left, top, width, height }, i (i)}
        <i
          class={how}
          class:peer={h !== undefined}
          class:lit
          style:--h={h}
          style="left:{left}px;top:{top}px;width:{width}px;height:{height}px"
        ></i>
      {/each}
      {#if flag && each.length}
        <b style:--h={h} style="left:{each[0].left}px;top:{each[0].top}px">{flag}</b>
      {/if}
    {/each}
  </div>
  <div bind:this={page}>{@render children()}</div>
  {#each notes as { thing, msgs } (msgs.at(-1)!.id)}
    <span class="notes" {@attach beside(thing)}>
      {#each msgs as msg, i (msg.id)}
        {@const person = group.member(msg.by)}
        <span class="chip" class:brief={i} class:you={saysFar(group, stateOf(group, msg)).you}>
          <Avatar
            id={person?.kind === 'human' ? person.user : msg.by}
            name={group.nameOf(msg.by)}
            size="sm"
          />
          <span class="sr">{group.nameOf(msg.by)}</span>
          <Far {group} {msg} brief={i > 0} />
        </span>
      {/each}
    </span>
  {/each}
</div>

<style>
  .marks {
    position: relative;
    isolation: isolate;
  }
  .under {
    position: absolute;
    inset: 0;
    z-index: -1;
    pointer-events: none;
  }
  i,
  b,
  .notes {
    position: absolute;
  }
  /* The paragraph that is pointed at. */
  .hot {
    border-radius: 6px;
    background: var(--surface-2);
    animation: appear var(--dur-1) var(--ease-out);
  }
  /* Words with a correction that is written or on its way: in the accent for the person's own, in
     the hue of whoever else wrote it. */
  .open {
    background: color-mix(in srgb, var(--sky) 16%, transparent);
    border-bottom: 1.5px dotted color-mix(in srgb, var(--sky) 80%, transparent);
    border-radius: 3px 3px 0 0;
    animation: sweep var(--dur-3) var(--ease-out);
  }
  .open.peer {
    background: light-dark(oklch(0.86 0.07 var(--h)), oklch(0.4 0.08 var(--h)));
    border-color: light-dark(oklch(0.5 0.1 var(--h)), oklch(0.8 0.08 var(--h)));
  }
  .over {
    border-bottom: 1.5px dotted var(--line-strong);
  }
  @keyframes sweep {
    from {
      clip-path: inset(0 100% 0 0);
    }
    to {
      clip-path: inset(0);
    }
  }
  .lit {
    animation: glow 1.6s var(--ease);
  }
  @keyframes glow {
    15%,
    55% {
      background: color-mix(in srgb, var(--sky) 34%, transparent);
    }
  }
  /* Who talks about those words, as a small flag on their first letter. It stands over the line
     above, so it leaves again; the picture beside the words stays. */
  b {
    padding: 2px 8px;
    border-radius: 7px 7px 7px 0;
    background: light-dark(oklch(0.42 0.09 var(--h)), oklch(0.86 0.07 var(--h)));
    color: light-dark(#fff, #10131c);
    font-size: var(--fs-xs);
    font-weight: 600;
    line-height: 1.4;
    white-space: nowrap;
    translate: 0 -100%;
    transform-origin: 0 100%;
    opacity: 0;
    animation:
      flag 6s var(--ease),
      land var(--dur-4) var(--spring);
  }
  @keyframes flag {
    0%,
    94% {
      opacity: 1;
    }
  }
  .notes {
    z-index: 2;
    display: inline-flex;
    gap: 5px;
    translate: 0 -50%;
    user-select: none;
    -webkit-user-select: none;
  }
  .chip {
    --av-sm: 16px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 22px;
    padding: 0 9px 0 3px;
    border-radius: var(--r-full);
    background: var(--raised-2);
    box-shadow:
      0 0 0 1px var(--line),
      var(--shadow-1);
    white-space: nowrap;
    animation: land var(--dur-4) var(--spring);
  }
  .brief {
    padding-right: 3px;
  }
  .you {
    background: var(--dawn-soft);
  }
  @media (max-width: 767px) {
    .chip {
      height: 24px;
    }
  }
</style>
