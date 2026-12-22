<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { withoutInlineReplies } from '../../lib/call';
  import { addingAI, homes, type Group } from '../../lib/groups.svelte';
  import { imeKey } from '../../lib/ime';
  import { release } from '../../lib/jump';
  import { addDisabledReason, hasAI, workingAis } from '../../lib/members';
  import { LiveWork } from '../../lib/live.svelte';
  import type { Net } from '../../lib/net.svelte';
  import { besideWork } from '../../lib/notify.svelte';
  import { card as cardOf, mounts, side } from '../../lib/mounts.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import { dayLabel, days, now } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import BoardView from '../board/BoardView.svelte';
  import { boardNeeds, counted } from '../board/view';
  import Icon from '../Icon.svelte';
  import { asOne, going } from '../live/corrections.svelte';
  import type { Pane } from '../live/pane';
  import Watching from '../live/Watching.svelte';
  import Mount from '../Mount.svelte';
  import PartMissing from '../PartMissing.svelte';
  import { Arrivals } from './arrivals.svelte';
  import Composer from './Composer.svelte';
  import Message from './Message.svelte';
  import Replying from './Replying.svelte';

  /** The chat of one group: its main line, newest at the bottom, and the composer, with what the
   *  areas mount in its head, above its main line and beside it (lib/mounts.svelte.ts). With
   *  `board` its board stands in place of the main line and the composer; `num` opens one of its
   *  requirements there. With `live` the work of its AIs has the page, of `ai` and of one task
   *  when the address names them, and the main line and the composer become the column beside it,
   *  a drawer where there is no room for one, and one of its panes on a phone. */
  let {
    group,
    net,
    board = false,
    live = false,
    num,
    taskId,
    ai,
  }: {
    group: Group;
    net: Net;
    board?: boolean;
    live?: boolean;
    num?: string;
    taskId?: string;
    ai?: string;
  } = $props();
  const view = $derived(board ? 'board' : live ? 'live' : 'chat');
  const needs = $derived(boardNeeds(group).length);
  // Each card that comes to wait for the person sends one pulse through the waiting strip; the
  // two names alternate so that the next arrival starts the animation again.
  // The baseline waits for the group to be read (arrivals.svelte.ts); the cursor is not watched.
  const arrivals = new Arrivals();
  $effect(() =>
    arrivals.see(
      group.live,
      group.waiting,
      untrack(() => group.cursor),
    ),
  );
  const pulse = $derived(arrivals.count ? ['a', 'b'][arrivals.count % 2] : undefined);
  // The views have changed places since the chat opened: the one that comes in arrives as a
  // page does. What the chat opens with arrives with the chat.
  let switched = $state(false);
  let last = untrack(() => view);
  $effect(() => {
    if (view === last) return;
    last = view;
    switched = true;
  });

  // The live work of the group is watched while its page is open.
  const work = $derived(live ? new LiveWork(group) : undefined);
  $effect(() => work?.watch());
  const beside = new MediaQuery('min-width: 1180px');
  const phone = new MediaQuery('max-width: 767px');
  let drawer = $state(false);
  let pane = $state<Pane>('work');
  let fold = $state<HTMLButtonElement>();
  /** The drawer with the main line is over the live work. */
  const over = $derived(live && drawer && !beside.current && !phone.current);
  const lineShown = $derived(!live || beside.current || (phone.current ? pane === 'chat' : drawer));
  $effect(() => {
    if (!live || !lineShown) return;
    besideWork.g = group.g;
    return () => (besideWork.g = undefined);
  });
  $effect(() => {
    if (!live || going.to) drawer = false;
    else side.open = false;
  });
  // What came to the main line while it was out of view.
  let readTo = $state(untrack(() => group.main.at(-1)?.pos ?? 0));
  $effect(() => {
    if (lineShown || !group.live) readTo = group.main.at(-1)?.pos ?? 0;
  });
  const main = $derived(asOne(group, group.main));
  const unread = $derived(main.filter(({ pos }) => pos > readTo).length);

  async function turnDrawer(open: boolean) {
    drawer = open;
    await tick();
    (open ? scroller : fold)?.focus({ preventScroll: true });
  }

  // The side panel has a column from 1024 px; below that it slides over, closed on each chat.
  // While it is over the chat, focus is in it and the chat behind it cannot be reached.
  const sided = $derived(mounts['chat.side'].length > 0 && !live);
  side.open = false;
  const sliding = new MediaQuery('max-width: 1023px');
  const covered = $derived(side.open && sliding.current);
  let toggle = $state<HTMLButtonElement>();
  let closer = $state<HTMLButtonElement>();

  async function openSide() {
    side.open = true;
    await tick();
    if (sliding.current) closer?.focus();
  }
  async function closeSide() {
    side.open = false;
    await tick();
    toggle?.focus();
  }
  // Escape closes the panel over the chat, unless a dialog took it, or a part already did.
  function escape(event: KeyboardEvent) {
    const inDialog = event.target instanceof Element && event.target.closest('dialog');
    if (event.key !== 'Escape' || event.defaultPrevented || inDialog || imeKey(event)) return;
    if (covered) closeSide();
    else if (over) turnDrawer(false);
  }

  const paging = $derived(group.paging());
  const line = $derived(days(withoutInlineReplies(main, Boolean(cardOf('call')))));
  // A group of people only has nobody to turn a request into a brief.
  const emptyBody = $derived(hasAI(group) ? 'chat.empty.body' : 'chat.empty.people');
  const workingCount = $derived(workingAis(group).length);
  const addReason = $derived(addDisabledReason(group, homes));
  const newest = $derived(group.main.at(-1));
  let lastSeenId = untrack(() => newest?.id);
  // Older messages may exist and cannot be had now: the home refused a page, or is not reachable.
  const stuck = $derived(paging.failed || (paging.more && !group.home.ctl));
  // Bound while the main line is drawn, not while the board stands in its place.
  let scroller = $state<HTMLElement>();
  let edge = $state<HTMLElement>();
  // The top of what has been read is in view, or nearly.
  let atEdge = $state(false);
  // The reader has scrolled back from the newest message, and one arrived since.
  let away = $state(false);
  let unseen = $state(false);
  // The person is using the keyboard: a key was pressed since the pointer was last used. The
  // focus that the main line is given when a chat opens counts as seen by the keyboard to a
  // browser after a page load; this does not.
  let keys = $state(false);

  // The observer can look twice before it tells, oldest first: as when a jump scrolls to the top
  // in the frame after the line drew the newest messages.
  $effect(() => {
    if (!scroller || !edge) return;
    const seen = new IntersectionObserver((looks) => (atEdge = looks.at(-1)!.isIntersecting), {
      root: scroller,
      rootMargin: '600px 0px 0px',
    });
    seen.observe(edge);
    return () => seen.disconnect();
  });
  // Scroll-back: while the top is in view the page before it is fetched, one page at a time.
  $effect(() => {
    if (atEdge && paging.ready && group.home.ctl) untrack(() => void group.older());
  });
  $effect(() => {
    const msg = newest;
    if (msg?.id === lastSeenId) return;
    lastSeenId = msg?.id;
    if (!msg) return;
    if (group.me && msg.by === group.me.id) untrack(() => toLatest(false));
    else if (untrack(() => away)) unseen = true;
  });
  // Opening a group moves keyboard focus to its main line, which then scrolls with the keys,
  // unless opening the group already placed focus in its composer. Beside the live work it is
  // not what the page is for.
  $effect(() => {
    if (scroller && !live && !document.activeElement?.closest('.composer')) {
      scroller.focus({ preventScroll: true });
    }
  });

  // The scroller's start is its bottom, so its offset is 0 at the newest message.
  function scrolled() {
    away = Math.abs(scroller!.scrollTop) > 240;
    if (!away) unseen = false;
  }
  function toLatest(focus = true) {
    release();
    away = false;
    unseen = false;
    scroller?.scrollTo({ top: 0, behavior: 'auto' });
    if (focus) scroller?.focus({ preventScroll: true });
  }
</script>

<svelte:window
  onkeydown={(event) => {
    keys = true;
    escape(event);
  }}
  onpointerdown={() => (keys = false)}
/>

<section
  class="chat"
  class:keys
  class:sided
  class:watch={live}
  data-pane={live ? pane : undefined}
  aria-label={group.name}
>
  <header class="chat-head" inert={covered}>
    <div class="ident">
      <a
        class="icon-btn"
        class:back={!board}
        href={view === 'chat' ? href('groups') : href('chat', { g: group.g })}
        aria-label={t(view === 'chat' ? 'chat.back' : 'chat.back.conversation')}
      >
        <Icon name="back" />
      </a>
      <Avatar id={group.g} name={group.name} group size="sm" />
      <div class="bar-title">
        <h2>{group.name}</h2>
        <p>
          {#if group.info}
            {t('chat.members')}
            {group.members.length}
            {#if group.home.name}· <Icon name="home" sm /> {group.home.name}{/if}
          {:else}&nbsp;{/if}
        </p>
      </div>
    </div>
    {#if live}
      <button
        type="button"
        class="btn btn-sm to-chat"
        bind:this={fold}
        aria-expanded={drawer}
        aria-controls="chat-talk"
        onclick={() => turnDrawer(!drawer)}
      >
        <Icon name="chat" sm />{t('live.chat')}
        {#if unread}<span class="count">{unread}</span>{/if}
      </button>
    {/if}
    <nav
      class="views"
      aria-label={t('board.views')}
      style:--at={['chat', 'board', 'live'].indexOf(view)}
    >
      <a href={href('chat', { g: group.g })} aria-current={view === 'chat' ? 'page' : undefined}>
        {t('board.chat')}
      </a>
      <a href={href('board', { g: group.g })} aria-current={board ? 'page' : undefined}>
        {t('board.board')}
        {#if needs}
          {#key needs}<span class="need" aria-hidden="true"><i></i>{needs}</span>{/key}
          <span class="sr">({counted('board.needs', needs)})</span>
        {/if}
      </a>
      <a href={href('live', { g: group.g })} aria-current={live ? 'page' : undefined}>
        {t('live.view')}
      </a>
    </nav>
    {#if work}
      <span class="grow"></span>
      <Watching live={work} most={phone.current ? 2 : 4} />
    {/if}
    <Mount at="chat.head" props={{ group }} />
    {#if sided}
      <button
        class="icon-btn side-open"
        bind:this={toggle}
        aria-label={t('app.side')}
        aria-expanded={side.open}
        aria-controls="chat-side"
        onclick={() => (side.open ? closeSide() : openSide())}
      >
        <Icon name="users" />
      </button>
    {/if}
  </header>
  <div class="top" data-pulse={pulse} inert={covered}>
    <Mount at="chat.top" props={{ group }} />
  </div>

  {#if board}
    <div class="board-place" class:turn={switched} inert={covered}>
      <BoardView {group} {num} {taskId} />
    </div>
    <!-- What is above the composer holds on the board too: a paused group says so, with Resume. -->
    <div class="dock under-board" inert={covered}><Mount at="chat.write" props={{ group }} /></div>
  {:else}
    <div id="chat-talk" class="talk" class:open={drawer} inert={covered}>
      <!-- The scroller is reversed and holds one child: its start is the bottom, so the newest
         message is in view when it opens and stays there, and a page added above moves nothing.
         Opening the chat puts focus on it, so that the keys scroll it. -->
      <div
        class="scroller"
        class:turn={switched && !live}
        bind:this={scroller}
        tabindex="-1"
        role="region"
        aria-label={t('chat.line')}
        onscroll={scrolled}
      >
        <div class="line">
          <p class="edge" bind:this={edge} role={paging.busy ? 'status' : undefined}>
            {#if stuck}
              {t('chat.older.offline')}
            {:else if paging.more}
              <span class="dots" class:busy={paging.busy} aria-hidden="true">
                <i></i><i></i><i></i>
              </span>
              <span class="sr">{t(paging.busy ? 'chat.older.busy' : 'chat.older')}</span>
            {:else if group.main.length}
              {t('chat.start')}
            {/if}
          </p>
          {#each line as day (day.key)}
            <section class="day" class:above={day.msgs.at(-1)!.msg.pos < group.gap}>
              <p class="sep">
                <time datetime={new Date(day.day).toISOString()}>
                  {dayLabel(day.day, now(), prefs.lang)}
                </time>
              </p>
              {#each day.msgs as { msg, joined } (msg.id)}
                <Message {group} {msg} {joined} above={msg.pos < group.gap} />
              {/each}
            </section>
          {:else}
            {#if !paging.more}
              <div class="empty blank">
                <span class="blank-mark"><Icon name="chat" /></span>
                <h3>{t('chat.empty.title')}</h3>
                <p>{t(emptyBody)}</p>
              </div>
            {/if}
          {/each}
          <Replying {group} />
          {#if group.info && hasAI(group) && !group.info.secretary}
            <p class="nosec"><Icon name="alert" sm />{t('chat.nosecretary')}</p>
          {/if}
          {#if group.info && hasAI(group) && workingCount < 1}
            <div class="need-ais">
              <p><Icon name="alert" sm /><span>{t('chat.need_working_ais')}</span></p>
              {#if group.info.secretary}
                <button
                  type="button"
                  class="btn btn-sm btn-primary"
                  disabled={Boolean(addReason)}
                  onclick={() => (addingAI.g = group.g)}
                >
                  <Icon name="plus" sm /><span>{t('member.add')}</span>
                </button>
              {/if}
            </div>
          {/if}
        </div>
      </div>

      <div class="dock">
        {#if away}
          <button class="btn btn-sm latest" onclick={() => toLatest()}>
            <Icon name="down" sm />{t(unseen ? 'chat.latest.new' : 'chat.latest')}
            {#if unseen}<i class="dot"></i>{/if}
          </button>
        {/if}
        <Mount at="chat.write" props={{ group }} />
        <Composer {group} {net} />
      </div>
    </div>
    {#if work}
      {#if over}
        <button
          type="button"
          class="scrim"
          tabindex="-1"
          aria-label={t('live.chat.close')}
          onclick={() => turnDrawer(false)}
        ></button>
      {/if}
      <!-- The page and what it reads documents with are loaded when it is first opened. -->
      {#await import('../live/Live.svelte') then { default: Live }}
        <div class="stage" class:turn={switched} inert={over}>
          <Live {group} live={work} {ai} task={taskId} phone={phone.current} {unread} bind:pane />
        </div>
      {:catch}
        <div class="stage" class:turn={switched} inert={over}><PartMissing /></div>
      {/await}
    {/if}
  {/if}
  {#if sided}
    <aside id="chat-side" class="side" class:open={side.open} aria-label={t('app.side')}>
      <button
        class="icon-btn side-close"
        bind:this={closer}
        aria-label={t('app.side.close')}
        onclick={closeSide}
      >
        <Icon name="x" />
      </button>
      <Mount at="chat.side" props={{ group, net }} />
    </aside>
  {/if}
</section>

<style>
  /* The chat stands on the page colour, as the navigation and the group list beside it do: the
     cards and bubbles in it are what is lighter. */
  .chat {
    display: grid;
    grid-template: auto auto minmax(0, 1fr) auto / minmax(0, 1fr);
    min-height: 0;
    overflow: hidden;
    background: var(--bg);
  }
  .top {
    min-width: 0;
  }
  /* While something waits for the person, the strip under the head asks for them (the person
     once missed a card that had scrolled away under a thin strip): a band of soft dawn, and at its
     start the count as a filled dawn pill with a dot, the one filled dawn of the page. The chips
     stay neutral, raised off the band. */
  .top :global(.needbar) {
    position: relative;
    isolation: isolate;
    min-height: 48px;
    border-bottom-color: var(--need-line);
    background: var(--dawn-soft);
  }
  /* The count stays at the start while the chips scroll under it, as after a jump to the last
     one: the strip never hides what it is for. */
  .top :global(.needbar b) {
    position: sticky;
    /* The sticking edge is inside the strip's padding: the band behind the pill reaches back out
       to the strip's own edge. */
    left: calc(-1 * var(--sp-4));
    z-index: 1;
    margin-left: calc(-1 * var(--sp-4));
    padding: 0 var(--sp-2) 0 var(--sp-4);
    background: var(--dawn-soft);
  }
  .top :global(.needbar b a) {
    gap: 8px;
    height: 32px;
    padding: 0 14px 0 12px;
    border-radius: var(--r-full);
    background: var(--dawn);
    color: var(--on-dawn);
    font-size: var(--fs-ui);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .top :global(.needbar b a span::before) {
    content: '';
    display: inline-block;
    width: 7px;
    height: 7px;
    margin-right: 8px;
    border-radius: 50%;
    background: currentColor;
    vertical-align: 0.1em;
  }
  /* Hover darkens the pill by a layer, as every press and hover does. */
  .top :global(.needbar b a::after) {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: inherit;
    background: var(--on-dawn);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  .top :global(.needbar b a:active::after) {
    opacity: 0.14;
  }
  .top :global(.needbar b a:focus-visible) {
    outline: var(--focus);
    outline-offset: 2px;
  }
  .top :global(.needbar a:not(.lead)) {
    background: var(--raised);
    box-shadow: inset 0 0 0 1px var(--line);
  }
  @media (hover: hover) {
    .top :global(.needbar b a:hover::after) {
      opacity: 0.08;
    }
  }
  /* Under a finger the layer is the pill's hit area again, the whole height of the strip (as
     base.css gives every chip), and a press sinks the pill instead. */
  @media (pointer: coarse) {
    .top :global(.needbar b a) {
      transition: transform var(--dur-1) var(--ease);
    }
    .top :global(.needbar b a::after) {
      inset: -8px 0;
      background: none;
    }
    .top :global(.needbar b a:active) {
      transform: scale(0.96);
    }
  }
  /* A card that comes to wait sends one pulse through the strip, once: the band glows and settles,
     the pill lands with the spring and a ring leaves it. Opacity and transform only; under reduced
     motion (base.css) nothing moves and the strip simply holds its stronger look. */
  .top :global(.needbar::after),
  .top :global(.needbar b::before),
  .top :global(.needbar b a::before) {
    content: '';
    position: absolute;
    pointer-events: none;
    opacity: 0;
  }
  .top :global(.needbar::after),
  .top :global(.needbar b::before) {
    inset: 0;
    width: auto;
    height: auto;
    border-radius: 0;
    z-index: -1;
    background: var(--dawn);
  }
  .top :global(.needbar b a::before) {
    inset: -3px;
    border: 2px solid var(--dawn);
    border-radius: inherit;
    background: none;
    transition: none;
  }
  .top[data-pulse='a'] :global(.needbar::after),
  .top[data-pulse='a'] :global(.needbar b::before) {
    animation: need-glow-a 1400ms var(--ease-out);
  }
  .top[data-pulse='b'] :global(.needbar::after),
  .top[data-pulse='b'] :global(.needbar b::before) {
    animation: need-glow-b 1400ms var(--ease-out);
  }
  .top[data-pulse='a'] :global(.needbar b a) {
    animation: need-land-a var(--dur-4) var(--spring);
  }
  .top[data-pulse='b'] :global(.needbar b a) {
    animation: need-land-b var(--dur-4) var(--spring);
  }
  .top[data-pulse='a'] :global(.needbar b a::before) {
    animation: need-ring-a 900ms var(--ease-out) 120ms;
  }
  .top[data-pulse='b'] :global(.needbar b a::before) {
    animation: need-ring-b 900ms var(--ease-out) 120ms;
  }
  @keyframes need-glow-a {
    20% {
      opacity: 0.3;
    }
  }
  @keyframes need-glow-b {
    20% {
      opacity: 0.3;
    }
  }
  @keyframes need-land-a {
    from {
      transform: scale(0.9);
    }
  }
  @keyframes need-land-b {
    from {
      transform: scale(0.9);
    }
  }
  @keyframes need-ring-a {
    from {
      opacity: 0.9;
    }
    to {
      transform: scale(1.12, 1.45);
    }
  }
  @keyframes need-ring-b {
    from {
      opacity: 0.9;
    }
    to {
      transform: scale(1.12, 1.45);
    }
  }
  /* The card a jump from the strip landed on (in a message of the main line, the card in it): its
     border lights in dawn and fades. Under reduced motion the light stays still for as long. */
  .chat :global([data-landing]:not(:has(> .card))),
  .chat :global([data-landing] > .card) {
    position: relative;
  }
  .chat :global([data-landing]:not(:has(> .card))::after),
  .chat :global([data-landing] > .card::after) {
    content: '';
    position: absolute;
    inset: -1px;
    border: 2px solid var(--dawn);
    border-radius: inherit;
    box-shadow: 0 0 0 4px color-mix(in srgb, var(--dawn) 22%, transparent);
    pointer-events: none;
    animation: landing 1600ms var(--ease) forwards;
  }
  @keyframes landing {
    0% {
      opacity: 0;
      transform: scale(1.015);
    }
    12%,
    55% {
      opacity: 1;
      transform: none;
    }
    100% {
      opacity: 0;
    }
  }
  /* The board stands where the main line stands, above the dock, which keeps what is above the
     composer and not the composer. */
  .board-place {
    display: grid;
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    min-height: 0;
  }
  /* Beside the live work the main line and its dock are one part; else they stand in the chat's own
     rows. */
  .talk {
    display: contents;
  }
  .stage {
    display: grid;
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    min-width: 0;
    min-height: 0;
  }
  .turn {
    animation:
      arrive var(--dur-3) var(--ease-out) backwards,
      appear var(--dur-2) var(--ease-out);
  }
  /* Chat and Board: two links drawn as the segmented control, a raised thumb that slides to the
     current one. Board carries a dawn dot with a count when a card on it waits for the person. */
  .views {
    position: relative;
    display: inline-grid;
    grid-auto-flow: column;
    grid-auto-columns: 1fr;
    flex: none;
    padding: 3px;
    border-radius: var(--r-md);
    background: var(--surface-2);
  }
  .views::before {
    content: '';
    grid-area: 1 / 1;
    border-radius: 7px;
    background: var(--raised-2);
    box-shadow: var(--shadow-1);
    transform: translateX(calc(var(--at) * 100%));
    transition: transform var(--dur-4) var(--spring);
  }
  .views a {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    min-height: 30px;
    padding: 0 12px;
    border-radius: 7px;
    color: var(--text-2);
    font-size: var(--fs-sm);
    white-space: nowrap;
    text-decoration: none;
  }
  .views a:first-of-type {
    grid-area: 1 / 1;
  }
  .views a:hover {
    color: var(--text);
  }
  .views a[aria-current='page'] {
    color: var(--text);
    font-weight: 500;
  }
  .views a:focus-visible {
    outline: var(--focus);
    outline-offset: 1px;
  }
  .need {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    color: var(--dawn-text);
    font-size: var(--fs-xs);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    animation: land var(--dur-4) var(--spring);
  }
  .need i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dawn);
  }
  @media (pointer: coarse) {
    .views a {
      min-height: 38px;
    }
  }
  /* The side panel: a column beside the line from 1024 px, which the head's button does not
     need; below that, a panel that slides in over the chat from the right edge. */
  .side {
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: auto;
    border-left: 1px solid var(--line);
    background: var(--bg);
  }
  @media (min-width: 1024px) {
    .chat.sided {
      grid-template-columns: minmax(0, 1fr) var(--side-w);
    }
    .chat.sided > :not(.side) {
      grid-column: 1;
    }
    .side {
      grid-column: 2;
      grid-row: 1 / -1;
    }
    .side-open,
    .side-close {
      display: none;
    }
  }
  @media (max-width: 1023px) {
    /* It comes in over 300 ms and leaves faster than it came. */
    .side {
      position: fixed;
      inset: var(--bar-h) 0 0 auto;
      z-index: 5;
      width: min(360px, 100%);
      border-left: 0;
      box-shadow: var(--shadow-dlg);
      transform: translateX(100%);
      visibility: hidden;
      transition:
        transform var(--dur-out) var(--ease-in),
        visibility 0s var(--dur-out);
    }
    .side.open {
      transform: none;
      visibility: visible;
      transition: transform var(--dur-3) var(--ease-out);
    }
    /* A scrim over the chat behind the panel; it fades in with it. On the chat, since the
       panel's own scrolling would clip it. */
    .chat::after {
      content: '';
      position: fixed;
      inset: var(--bar-h) 0 0;
      z-index: 4;
      background: var(--scrim);
      opacity: 0;
      pointer-events: none;
      transition: opacity var(--dur-out) var(--ease-in);
    }
    .chat:has(.side.open)::after {
      opacity: 1;
      transition: opacity var(--dur-2) var(--ease-out);
    }
    .side-close {
      align-self: flex-end;
      margin: var(--sp-2) var(--sp-2) 0;
    }
  }
  .ident {
    display: contents;
  }
  .chat-head {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    height: 56px;
    padding: 0 var(--sp-4) 0 var(--sp-5);
    border-bottom: 1px solid var(--line);
  }
  .chat-head h2 {
    font-size: var(--fs-md);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .chat-head .bar-title {
    min-width: 3ch;
  }
  .chat-head p :global(.i) {
    width: 12px;
    height: 12px;
    vertical-align: -1.5px;
  }
  .scroller {
    display: flex;
    flex-direction: column-reverse;
    overflow-y: auto;
    overscroll-behavior: contain;
    outline: none;
  }
  /* The ring of the main line shows to someone at the keyboard, not for the focus it is given
     when the chat opens. */
  .keys .scroller:focus-visible {
    outline: var(--focus);
    outline-offset: -2px;
  }
  .line {
    width: 100%;
    max-width: calc(var(--measure) + 2 * var(--sp-6));
    margin-inline: auto;
    padding: 0 var(--sp-6) var(--sp-5);
  }
  .edge {
    display: grid;
    place-items: center;
    min-height: 40px;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  /* Scroll anchoring skips the top edge always, and messages and whole days above a gap, so a
     page landing above or in the gap leaves what is read below in place. */
  .edge,
  .above {
    overflow-anchor: none;
  }
  /* Three dots that breathe in turn while a page is on its way. */
  .dots {
    display: flex;
    gap: 5px;
  }
  .dots i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--text-3);
    opacity: 0.35;
  }
  .dots.busy i {
    animation: breathe 1.2s var(--ease) infinite;
  }
  .dots.busy i:nth-child(2) {
    animation-delay: 0.15s;
  }
  .dots.busy i:nth-child(3) {
    animation-delay: 0.3s;
  }
  @keyframes breathe {
    40% {
      opacity: 1;
      transform: translateY(-3px);
    }
  }
  /* The day stays at the top of the line while its messages pass under it. It stands on a band
     of the page colour, so that nothing shows above the day and nothing is covered by it: the
     top edge of the line reads clean. */
  .sep {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    justify-content: center;
    margin: var(--sp-3) calc(-1 * var(--sp-2)) 0;
    padding: 6px 0;
    background: var(--bg);
    pointer-events: none;
  }
  .sep time {
    display: inline-flex;
    align-items: center;
    height: 24px;
    padding: 0 12px;
    border-radius: var(--r-full);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-xs);
    text-transform: capitalize;
  }
  /* The band already keeps the first message of a day off the day's name. */
  .sep + :global(.msg) {
    margin-top: var(--sp-2);
  }
  /* A quiet word under the line: this group has no secretary, or too few working AIs. Told by its glyph and its words. */
  .nosec,
  .need-ais {
    display: flex;
    justify-content: center;
    margin-top: var(--sp-5);
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  .nosec {
    align-items: flex-start;
    gap: 6px;
  }
  .need-ais {
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-2) var(--sp-3);
  }
  .need-ais p {
    display: flex;
    align-items: flex-start;
    gap: 6px;
  }
  .nosec :global(.i),
  .need-ais p :global(.i) {
    flex: none;
    margin-top: 2px;
    color: var(--dawn-text);
  }
  .dock {
    position: relative;
    min-width: 0;
  }
  /* Under the board no composer follows what the dock holds: it keeps a margin of its own. */
  .under-board:not(:empty) {
    padding-bottom: var(--sp-3);
  }
  /* Comes up over the composer when the reader has scrolled back. */
  .latest {
    position: absolute;
    left: 50%;
    bottom: calc(100% + var(--sp-3));
    z-index: 2;
    translate: -50% 0;
    height: 32px;
    padding: 0 14px 0 10px;
    border-color: transparent;
    border-radius: var(--r-full);
    box-shadow: var(--shadow-pop);
    animation:
      rise var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .latest::before {
    border-radius: inherit;
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--sky);
  }
  @media (min-width: 1280px) {
    .back {
      display: none;
    }
  }
  @media (max-width: 1279px) {
    .chat-head {
      padding-left: var(--sp-2);
      gap: var(--sp-2);
    }
  }
  @media (max-width: 767px) {
    .chat-head {
      padding: 0 var(--sp-2) 0 var(--sp-1);
      gap: var(--sp-1);
    }
    /* On a phone the chat has the screen without the top bar. The group's name is worth more
       there than its picture. */
    .ident > :global(.av) {
      display: none;
    }
    .side {
      top: 0;
    }
  }
  @media (max-width: 640px) {
    .line {
      padding-inline: var(--sp-4);
    }
  }
  /* On a phone the head has no room beside the group's name: the two links take a row of their
     own under it, across the screen. */
  @media (max-width: 767px) {
    .chat-head {
      flex-wrap: wrap;
      height: auto;
      min-height: 56px;
      padding-block: 10px var(--sp-2);
      row-gap: var(--sp-2);
    }
    .views {
      order: 1;
      flex: 1 0 100%;
      margin-inline: var(--sp-1);
    }
  }
  /* The live work: the main line keeps a column of its own at the left, with the group's name over
     it, as wide as the head's first part. */
  .watch .talk {
    --av: 32px;
    --bubble-w: 92%;
    display: grid;
    grid-template: minmax(0, 1fr) auto / minmax(0, 1fr);
    min-height: 0;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }
  .watch .line,
  .watch .talk :global(.composer) {
    padding-inline: var(--sp-4);
  }
  /* A card takes the whole width of the column, as on a phone (Message.svelte). */
  .watch .line :global(.sys) {
    padding-left: 0;
  }
  .watch .line :global(.msg:has(.card) > .av) {
    grid-row: 1;
  }
  .watch .line :global(.msg:has(.card) > .msg-body) {
    grid-column: 1 / -1;
  }
  .to-chat,
  .count {
    flex: none;
  }
  .watch .chat-head {
    gap: 12px;
  }
  .count,
  .stage :global(.count) {
    display: inline-grid;
    place-items: center;
    min-width: 18px;
    height: 18px;
    padding: 0 5px;
    border-radius: 9px;
    background: var(--sky);
    color: var(--on-sky);
    font-size: 11px;
    font-weight: 600;
    line-height: 1;
    animation: land var(--dur-4) var(--spring);
  }
  @media (min-width: 1180px) {
    .watch {
      grid-template-columns: var(--talk-w) minmax(0, 1fr);
    }
    .watch > :is(.chat-head, .top) {
      grid-column: 1 / -1;
    }
    .watch .chat-head {
      padding-left: 0;
    }
    .watch .ident {
      display: flex;
      align-items: center;
      gap: 10px;
      width: var(--talk-w);
      height: 100%;
      margin-right: 8px;
      padding: 0 var(--sp-4);
      border-right: 1px solid var(--line);
    }
    .watch :is(.back, .to-chat) {
      display: none;
    }
  }
  .watch {
    --talk-w: 340px;
    position: relative;
  }
  /* No room for a column: it slides over the page from the left, under the head, whose button
     opens and closes it. */
  @media (max-width: 1179px) and (min-width: 768px) {
    .watch :is(.talk, .stage, .scrim) {
      grid-area: 3 / 1 / 5;
    }
    .watch .talk {
      z-index: 6;
      width: var(--talk-w);
      box-shadow: var(--shadow-dlg);
      visibility: hidden;
      opacity: 0;
      transform: translateX(-24px);
      transition:
        transform var(--dur-out) var(--ease-in),
        opacity var(--dur-out) var(--ease-in),
        visibility 0s var(--dur-out);
    }
    .watch .talk.open {
      visibility: visible;
      opacity: 1;
      transform: none;
      transition:
        transform var(--dur-3) var(--ease-out),
        opacity var(--dur-1) var(--ease-out);
    }
    .scrim {
      z-index: 5;
      border: 0;
      background: var(--scrim);
      animation: appear var(--dur-2) var(--ease-out);
    }
  }
  /* On a phone the views and who is looking fill one row, and the chat is a pane of the page. */
  @media (max-width: 767px) {
    .watch {
      grid-template-rows: auto auto minmax(0, 1fr);
    }
    .watch .chat-head {
      flex-wrap: nowrap;
      gap: 8px;
      min-height: 52px;
      padding-block: 0;
    }
    .watch .views {
      order: 0;
      flex: none;
      margin-inline: 0;
    }
    .watch :is(.to-chat, .bar-title),
    .watch .chat-head > :global(.conn) {
      display: none;
    }
    .watch .talk {
      grid-row: 4;
      border: 0;
    }
    .watch[data-pane='chat'] {
      grid-template-rows: auto auto auto minmax(0, 1fr);
    }
    .watch:not([data-pane='chat']) .talk {
      display: none;
    }
  }
</style>
