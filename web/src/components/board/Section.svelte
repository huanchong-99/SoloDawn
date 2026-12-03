<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { archivable, groupsOf, label, reqArchive, reqSet } from '../../lib/board';
  import type { Group } from '../../lib/groups.svelte';
  import { isAdmin } from '../../lib/members';
  import { prefs, t } from '../../lib/prefs.svelte';
  import type { BoardRow, ReqRow } from '../../lib/proto';
  import { dayLabel, now } from '../../lib/when';
  import Failure from '../Failure.svelte';
  import Refusal from './Refusal.svelte';
  import Icon, { type IconName } from '../Icon.svelte';
  import CostTable from './CostTable.svelte';
  import EntryForm from './EntryForm.svelte';
  import EntryGroup from './EntryGroup.svelte';
  import Plan from './Plan.svelte';
  import StageTrack from './StageTrack.svelte';
  import { fill, refusalOf, stageTone, stageWord } from './view';

  /** One requirement of the board, or General: a head that names it and stays in sight while
   *  the section is read (from 768 px), then its stage, its plan, its six groups and the way to
   *  write. An archived one is read only and fetches its entries when it opens. */
  let {
    group,
    req,
    open,
    ontoggle,
    taskId,
  }: { group: Group; req: ReqRow; open: boolean; ontoggle: () => void; taskId?: string } = $props();
  const uid = $props.id();

  type Op = 'rename' | 'remind' | 'archive';
  const icons: Record<Op, IconName> = { rename: 'edit', remind: 'bell', archive: 'folder' };
  const narrow = new MediaQuery('max-width: 767px');
  const numbered = $derived(req.num > 0);
  const archived = $derived(req.stage === 'archived');
  const name = $derived(numbered ? label(req) : t('board.general'));
  const offline = $derived(!group.home.ctl);
  const manage = $derived(
    numbered && !archived && (isAdmin(group) || req.requester === group.me?.id),
  );
  // Archive is offered once the home would take it (board.md 7.6).
  const ops = $derived<Op[]>(
    archivable(group, req) ? ['rename', 'remind', 'archive'] : ['rename', 'remind'],
  );
  // When the section was opened: what arrives after it comes in moving, what it opens with is there.
  const born = $derived(open ? Date.now() : 0);

  let held = $state<BoardRow[]>();
  let failed = $state('');
  let writing = $state(false);
  let writeBtn = $state<HTMLButtonElement>();
  let cost = $state<CostTable>();
  let menu = $state<HTMLElement>();
  let menuBtn = $state<HTMLButtonElement>();
  let sheet = $state<HTMLDialogElement>();
  let renameDlg = $state<HTMLDialogElement>();
  let archiveDlg = $state<HTMLDialogElement>();
  let title = $state('');
  let refused = $state('');

  const parts = $derived(
    archived ? (held ? groupsOf(group, req, { entries: held }) : []) : groupsOf(group, req),
  );

  async function fetchArchived() {
    failed = '';
    try {
      held = await group.archived(req.id);
    } catch (error) {
      failed = (error as { code?: string }).code ?? 'other';
    }
  }
  $effect(() => {
    if (open && archived && !held && !failed) void fetchArchived();
  });

  async function stopWriting() {
    writing = false;
    await tick();
    writeBtn?.focus();
  }

  async function pick(op: Op) {
    menu?.hidePopover();
    sheet?.close();
    refused = '';
    if (op === 'remind') return cost?.show(true, menuBtn);
    title = req.title;
    (op === 'rename' ? renameDlg : archiveDlg)?.showModal();
  }

  async function run(payload: Parameters<typeof group.home.command>[0], dlg?: HTMLDialogElement) {
    const answer = await group.home.command(payload);
    refused = refusalOf(answer);
    if (!answer.err) dlg?.close();
  }

  function place(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    const { bottom, right } = menuBtn!.getBoundingClientRect();
    menu!.style.right = `${Math.max(8, innerWidth - right)}px`;
    menu!.style.top = `${bottom + 4}px`;
  }
</script>

{#snippet items()}
  {#each ops as op (op)}
    <button type="button" class="pop-item" disabled={offline} onclick={() => void pick(op)}>
      <Icon name={icons[op]} sm /><span class="grow">{t(`board.req.${op}`)}</span>
    </button>
  {/each}
{/snippet}

<section class="sec" class:open id={`req-${req.id}`} aria-labelledby={`${uid}-name ${uid}-title`}>
  <header class="sec-head">
    {#if numbered}<span class="mono num" id={`${uid}-name`}>{name}</span>{/if}
    <h3 id={`${uid}-title`} class="cut">{numbered ? req.title : name}</h3>
    {#if numbered}
      {#key req.stage}
        <span class="badge stage" data-tone={stageTone(req.stage)}>{stageWord(req.stage)}</span>
      {/key}
    {/if}
    {#if archived && req.archived}
      <span class="hint">
        {fill('board.archived.on', { date: dayLabel(req.archived, now(), prefs.lang) })}
      </span>
    {/if}
    <span class="grow"></span>
    {#if numbered}<CostTable bind:this={cost} {group} {req} mayEdit={manage} />{/if}
    {#if manage}
      {@const menuName = fill('board.req.menu', { req: name })}
      {#if narrow.current}
        <button
          type="button"
          class="icon-btn"
          aria-label={menuName}
          aria-haspopup="dialog"
          disabled={offline}
          onclick={() => sheet?.showModal()}
        >
          <Icon name="more" />
        </button>
        <dialog class="dlg" bind:this={sheet} aria-label={menuName}>
          <div class="pop-sheet" role="group" aria-label={menuName}>{@render items()}</div>
        </dialog>
      {:else}
        <button
          type="button"
          class="icon-btn"
          bind:this={menuBtn}
          popovertarget={`${uid}-menu`}
          aria-label={menuName}
          disabled={offline}
        >
          <Icon name="more" />
        </button>
        <div
          class="pop-menu"
          id={`${uid}-menu`}
          popover="auto"
          role="group"
          aria-label={menuName}
          bind:this={menu}
          onbeforetoggle={place}
        >
          {@render items()}
        </div>
      {/if}
    {/if}
    <button
      type="button"
      class="icon-btn chev"
      aria-expanded={open}
      aria-controls={`${uid}-body`}
      aria-label={fill('board.fold', { req: name })}
      onclick={ontoggle}
    >
      <Icon name="down" />
    </button>
  </header>

  {#if open}
    <div class="sec-body" id={`${uid}-body`}>
      {#if offline}
        <p class="offline"><Icon name="alert" sm />{t('board.offline')}</p>
      {/if}
      {#if numbered}
        <StageTrack {group} {req} labels />
        <Plan {group} {req} empty={parts.length === 0} />
      {/if}
      {#if failed}
        <div class="state">
          <Failure code={failed} />
          <button type="button" class="btn btn-sm" onclick={() => void fetchArchived()}>
            {t('board.retry')}
          </button>
        </div>
      {:else if archived && !held}
        <p class="state loading" role="status">{t('board.loading')}</p>
      {/if}
      {#each parts as part (part.key)}
        <EntryGroup {group} {part} {born} {taskId} held={held ?? []} />
      {/each}
      {#if !archived}
        {#if writing}
          <EntryForm {group} req={req.id} onclose={() => void stopWriting()} />
        {:else}
          <button
            type="button"
            class="btn write"
            bind:this={writeBtn}
            disabled={offline}
            onclick={() => (writing = true)}
          >
            <Icon name="plus" sm />{t('board.write')}
          </button>
        {/if}
      {/if}
    </div>
  {/if}
</section>

{#if manage}
  <dialog class="dlg" bind:this={renameDlg} aria-labelledby={`${uid}-rename`}>
    <form
      onsubmit={(event) => {
        event.preventDefault();
        void run(reqSet(group.g, req.id, { title: title.trim() }), renameDlg);
      }}
    >
      <h2 id={`${uid}-rename`}>{t('board.req.rename')} · {name}</h2>
      <label class="field">
        <span>{t('board.req.title')}</span>
        <input class="input" maxlength="120" bind:value={title} />
      </label>
      {#if refused}<Refusal text={refused} />{/if}
      <footer class="row">
        <button class="btn btn-primary" disabled={offline || !title.trim()}>
          {t('board.form.save')}
        </button>
        <button type="button" class="btn" onclick={() => renameDlg?.close()}>
          {t('board.op.cancel')}
        </button>
      </footer>
    </form>
  </dialog>
  <dialog class="dlg" bind:this={archiveDlg} aria-labelledby={`${uid}-archive`}>
    <div class="body">
      <h2 id={`${uid}-archive`}>{t('board.req.archive')} · {name}</h2>
      <p>{t('board.req.archive.body')}</p>
      {#if refused}<Refusal text={refused} />{/if}
      <footer class="row">
        <button
          type="button"
          class="btn btn-danger solid"
          disabled={offline}
          onclick={() => void run(reqArchive(group.g, req.id), archiveDlg)}
        >
          {t('board.req.archive')}
        </button>
        <button type="button" class="btn" onclick={() => archiveDlg?.close()}>
          {t('board.op.cancel')}
        </button>
      </footer>
    </div>
  </dialog>
{/if}

<style>
  .sec {
    border-bottom: 1px solid var(--line);
  }
  /* The head: number in mono, the title, the stage, the cost, the menu and the chevron. */
  .sec-head {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    min-width: 0;
    min-height: 48px;
    padding-block: 6px;
    background: var(--surface);
  }
  .open .sec-head {
    border-bottom: 1px solid var(--line);
  }
  /* From 768 px the head stays at the top of the board while its section is in view. */
  @media (min-width: 768px) {
    .sec-head {
      position: sticky;
      top: 0;
      z-index: 2;
    }
  }
  .num {
    flex: none;
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  h3 {
    min-width: 6ch;
    font-size: var(--fs-lg);
    font-weight: 600;
  }
  .stage {
    animation: land var(--dur-4) var(--spring);
  }
  .chev :global(.i) {
    transform: rotate(-90deg);
    transition: transform var(--dur-2) var(--ease);
  }
  .chev[aria-expanded='true'] :global(.i) {
    transform: none;
  }
  .sec-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--sp-6);
    padding: var(--sp-4) 0 var(--sp-8);
  }
  /* The parts of a section that opens come one after another, eight at most. */
  .sec-body > :global(*) {
    animation:
      arrive var(--dur-3) var(--ease-out) backwards,
      appear var(--dur-2) var(--ease-out);
    --arrive: translateY(var(--travel));
  }
  .sec-body > :global(:nth-child(2)) {
    animation-delay: var(--stagger), 0s;
  }
  .sec-body > :global(:nth-child(3)) {
    animation-delay: calc(2 * var(--stagger)), 0s;
  }
  .sec-body > :global(:nth-child(4)) {
    animation-delay: calc(3 * var(--stagger)), 0s;
  }
  .sec-body > :global(:nth-child(5)) {
    animation-delay: calc(4 * var(--stagger)), 0s;
  }
  .sec-body > :global(:nth-child(6)) {
    animation-delay: calc(5 * var(--stagger)), 0s;
  }
  .sec-body > :global(:nth-child(7)) {
    animation-delay: calc(6 * var(--stagger)), 0s;
  }
  .sec-body > :global(:nth-child(n + 8)) {
    animation-delay: calc(7 * var(--stagger)), 0s;
  }
  .offline {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  .offline :global(.i) {
    flex: none;
    margin-top: 2px;
    color: var(--dawn-text);
  }
  .state {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
  }
  .loading {
    color: var(--text-3);
    font-size: var(--fs-sm);
  }
  .write {
    justify-self: start;
  }
  .body {
    display: grid;
    gap: var(--sp-4);
  }
  /* On a phone the head is two lines: the number, the title and the chevron; then the stage,
     the cost and the menu. The empty part between them breaks the line. */
  @media (max-width: 767px) {
    .sec-head {
      flex-wrap: wrap;
      row-gap: 2px;
    }
    h3 {
      flex: 1 1 0;
      white-space: normal;
    }
    .chev {
      order: 1;
    }
    .sec-head > .grow {
      order: 2;
      flex-basis: 100%;
    }
    .sec-head > :global(:not(.num, h3, .chev, .grow)) {
      order: 3;
    }
  }
</style>
