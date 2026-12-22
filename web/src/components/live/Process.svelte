<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { prefersReducedMotion } from 'svelte/motion';
  import type { Group } from '../../lib/groups.svelte';
  import { blocks } from '../../lib/doc';
  import type { LiveWork, Work } from '../../lib/live.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { clock, dayLabel, now } from '../../lib/when';
  import Icon from '../Icon.svelte';
  import Acts from './Acts.svelte';
  import Blocks from './Blocks.svelte';
  import Busy from './Busy.svelte';
  import { arrive, correctionsOf, type Way } from './corrections.svelte';
  import { Follow } from './follow.svelte';
  import Marks from './Marks.svelte';
  import type { Picking } from './picking.svelte';
  import { lines } from './steps';
  import Told from './Told.svelte';
  import { write, type Writing } from './typing';

  /** What an AI says and does, as it goes: its words as a text to read, its actions as quiet lines
   *  between them. The end stays in view while the person is there, and a paragraph that arrives
   *  then is written out; nothing moves for a person who reads back. */
  let {
    group,
    live,
    ai,
    work,
    task,
    picking,
    to,
    taken,
  }: {
    group: Group;
    live: LiveWork;
    ai: AIMemberRow;
    work: Work;
    /** The one task whose work is shown. */
    task?: string;
    picking: Picking;
    /** The place in it that a person asked for. */
    to?: Way;
    /** Says that the AI's owner works with it directly. */
    taken?: { title: string; body: string };
  } = $props();

  const follow = new Follow();
  let scroller = $state<HTMLElement>();
  let edge = $state<HTMLElement>();
  let atEdge = $state(false);

  $effect(() => {
    if (document.activeElement === scroller!.closest('.live'))
      scroller!.focus({ preventScroll: true });
  });

  // The corrections made since the first step that is here; older ones come with older steps.
  const told = $derived(
    correctionsOf(group, ai.id).filter(({ re, ts }) => {
      const since = work.paging.more ? work.steps.at(0)?.n : 0;
      return (!task || re === task) && ts >= (since ?? 0);
    }),
  );
  const all = $derived(lines(work.steps, told));
  /** More paragraphs than this at once are no longer written out: the person would wait. */
  const many = 3;
  /** The last line to draw. The ones after it wait until the paragraph before them is written. */
  let upto = $state(-1);
  /** The paragraph that was last begun to be written, until it is. */
  let writing = $state<number>();
  /** It is being written: it may also go from the page before it is, with the steps held. */
  const pending = $derived(all.some(({ key }) => key === writing));
  let pen: Writing | undefined;
  const drawn = $derived(all.filter(({ key }) => key <= upto));
  let unseen = $state(false);

  const writes = (waiting: typeof all) =>
    follow.on &&
    upto >= 0 &&
    !prefersReducedMotion.current &&
    document.visibilityState === 'visible' &&
    waiting.filter(({ k }) => k === 'say').length <= many;

  function advance() {
    const waiting = all.filter(({ key }) => key > upto);
    if (!waiting.length) return;
    const next = writes(waiting) ? waiting.find(({ k }) => k === 'say') : undefined;
    if (upto >= 0 && !follow.on) unseen = true;
    writing = next?.key;
    upto = (next ?? waiting.at(-1)!).key;
  }
  $effect(() => {
    if (all.length && !pending) untrack(advance);
  });
  // A person who reads back waits for nothing: what is being written is there at once.
  $effect(() => {
    if (!follow.on) pen?.finish();
    else unseen = false;
  });

  function typed(node: HTMLElement) {
    pen = write(node, () => (writing = undefined));
    return () => pen?.stop();
  }

  // Words that are being written about stay where they are; a person who was at the end is taken
  // back to it after that.
  let there = false;
  $effect(() => {
    if (picking.holds)
      untrack(() => {
        there ||= follow.on;
        follow.leave();
      });
    else if (there) {
      there = false;
      untrack(() => follow.toEnd());
    }
  });
  // To the words of a correction, reading back until they are here, or to where it was made.
  $effect(() => {
    if (!to || !drawn.length) return;
    const { id, body } = to.msg;
    const made = to.change || body.at.doc;
    const place = scroller!.querySelector(
      made ? `[data-told="${CSS.escape(id)}"]` : `[data-n="${body.at.n}"]`,
    );
    if (!place && work.paging.more) return untrack(() => void work.older());
    follow.leave();
    arrive(to.msg, place ?? undefined);
  });

  $effect(() => {
    const seen = new IntersectionObserver((looks) => (atEdge = looks.at(-1)!.isIntersecting), {
      root: scroller,
      rootMargin: '400px 0px 0px',
    });
    seen.observe(edge!);
    return () => seen.disconnect();
  });
  $effect(() => {
    if (atEdge && work.state === 'ready' && work.paging.ready) untrack(() => void work.older());
  });
  // Older work goes in above what is read, which stays where it is.
  const first = $derived(all.at(0)?.key);
  $effect.pre(() => {
    void first;
    untrack(() => void follow.above(tick()));
  });

  const busy = $derived(ai.state === 'working' && !pending);
  /** Since when nothing came of it, by the clock here: since its last step, of any task, or since it
   *  went to work after that. */
  const went = $derived(ai.since);
  const since = $derived(Math.max(live.work(ai.id).got, Math.min(Date.now(), went)));
  const turnOf = (id?: string) => {
    const task = group.task(id);
    return task && `T-${task.num} ${task.title}`;
  };
</script>

<div class="wrap">
  <div
    class="scroll"
    role="region"
    aria-label={t('live.work')}
    tabindex="-1"
    bind:this={scroller}
    {@attach follow.attach}
  >
    <div class="inner">
      <p class="edge" bind:this={edge} role={work.paging.busy ? 'status' : undefined}>
        {#if work.paging.failed}
          {t('live.older.failed')}
          <button type="button" class="btn btn-sm btn-ghost" onclick={() => work.retry()}>
            {t('live.retry')}
          </button>
        {:else if work.paging.more && work.state === 'offline'}
          {t('live.older.offline')}
        {:else if work.paging.busy}
          <span class="busy"></span><span class="sr">{t('live.older.busy')}</span>
        {/if}
      </p>
      <Marks {group} {picking} corrections={told.filter(({ body }) => !body.at.doc)}>
        {#each drawn as line, i (line.key)}
          {#if line.k === 'say'}
            <!-- Read once: the lines are made anew with each step, and what is drawn stays. -->
            {@const text = line.step.text!}
            {@const said = blocks(text)}
            <div data-n={line.key} {@attach line.key === writing && typed}>
              <Blocks blocks={said} />
            </div>
          {:else if line.k === 'acts'}
            <Acts {live} steps={line.steps} about={line.about} onopen={() => follow.leave()} />
          {:else if line.k === 'told'}
            <Told {group} msg={line.msg} />
          {:else if line.k === 'stop'}
            <p class="quiet"><Icon name="alert" sm />{t('live.stopped')}</p>
          {:else if i}
            <p class="turn">
              <span class="cut">
                {turnOf(line.task) ?? dayLabel(line.key, now(), prefs.lang)}
                <time datetime={new Date(line.key).toISOString()}>
                  {clock(line.key, prefs.lang)}
                </time>
              </span>
            </p>
          {/if}
        {/each}
      </Marks>
      {#if work.state === 'offline'}
        <p class="quiet"><Icon name="alert" sm />{t('live.offline.held')}</p>
      {:else if taken}
        <p class="quiet"><Icon name="terminal" sm />{taken.title} · {taken.body}</p>
      {:else if busy}
        <Busy {since} />
      {/if}
    </div>
  </div>
  {#if follow.away}
    <button type="button" class="latest" onclick={() => follow.toEnd()}>
      <Icon name="down" sm />{t(unseen ? 'live.latest.new' : 'live.latest')}
    </button>
  {/if}
</div>

<style>
  .wrap {
    position: relative;
    display: grid;
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    min-height: 0;
  }
  /* What scrolls fades out at the edges, where there is no line to end it. */
  .scroll {
    overflow: auto;
    overflow-anchor: none;
    outline: none;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: var(--line) transparent;
    mask-image: linear-gradient(transparent, #000 16px, #000 calc(100% - 20px), transparent);
  }
  .inner {
    --read: 1.85;
    --gap: 20px;
    --h1: 18px;
    --h2: var(--fs-lg);
    padding: 0 28px 72px;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .edge {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--sp-2);
    min-height: 14px;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .edge:not(:empty) {
    min-height: 36px;
  }
  .inner :global(.busy) {
    display: grid;
    place-items: center;
    flex: none;
    width: 16px;
    height: 16px;
  }
  .inner :global(.busy)::before {
    content: '';
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--sky);
    animation: pulse 1.2s ease-in-out infinite;
  }
  .inner :global(.quiet) {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    margin: -4px 0 16px;
    color: var(--text-3);
    font-size: var(--fs-sm);
    line-height: 1.5;
    animation: appear var(--dur-3) var(--ease-out);
  }
  .inner :global(.quiet .i) {
    flex: none;
  }
  /* The work goes on with another task, or on another day. */
  .turn {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 10px 0 22px;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .turn::before,
  .turn::after {
    content: '';
    flex: 1;
    min-width: 16px;
    border-top: 1px solid var(--line);
  }
  .turn time {
    margin-left: 4px;
  }
  .latest {
    position: absolute;
    left: 50%;
    bottom: 18px;
    z-index: 4;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 34px;
    padding: 0 14px 0 11px;
    border: 0;
    border-radius: var(--r-full);
    background: var(--raised-2);
    box-shadow: var(--shadow-pop);
    font-size: var(--fs-sm);
    font-weight: 500;
    white-space: nowrap;
    translate: -50% 0;
    animation:
      rise var(--dur-3) var(--spring),
      appear var(--dur-2) var(--ease-out);
  }
  .latest :global(.i) {
    color: var(--sky);
  }
  /* Words that are written out come into view one after the other, behind the pen. */
  :global(.unwritten) {
    display: none !important;
  }
  :global(.word) {
    animation: appear 360ms var(--ease-out);
  }
  :global(.pen) {
    position: relative;
    display: inline-block;
    width: 0;
    height: 1em;
    vertical-align: -0.12em;
  }
  :global(.pen::before) {
    content: '';
    position: absolute;
    left: 2px;
    top: -1px;
    width: 2px;
    height: 1.15em;
    border-radius: 1px;
    background: var(--sky);
    animation: pulse 1s steps(1) infinite;
  }
  @media (max-width: 1040px) {
    .inner {
      padding-inline: 24px 22px;
    }
  }
  @media (max-width: 859px) {
    .inner {
      max-width: 680px;
      margin: 0 auto;
      padding-top: 8px;
    }
  }
  @media (max-width: 767px) {
    .inner {
      padding: 4px 20px 72px;
    }
  }
</style>
