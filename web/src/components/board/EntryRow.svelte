<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { find, label, may, ok, put, veto } from '../../lib/board';
  import { addNote } from '../../lib/groupinfo.svelte';
  import type { Group } from '../../lib/groups.svelte';
  import { announcement, prefs, t } from '../../lib/prefs.svelte';
  import type { BoardRow } from '../../lib/proto';
  import { reqTag } from '../../lib/system';
  import { clock } from '../../lib/when';
  import Avatar from '../Avatar.svelte';
  import { changed } from '../changed';
  import Icon, { type IconName } from '../Icon.svelte';
  import EntryForm from './EntryForm.svelte';
  import History from './History.svelte';
  import Refusal from './Refusal.svelte';
  import { bytesOf, fill, refusalOf, shorten } from './view';

  /** One written entry of the board: who wrote it, its text, what its kind adds, and the actions
   *  this person may take on it (board.md 5.2), in a menu under a fine pointer and in a bottom
   *  sheet under a coarse one or on a phone. Of an archived entry it may do nothing but read
   *  its history and add it to the project memory (`may`). `held` are entries fetched for an
   *  archived requirement, which the group does not hold. */
  let {
    group,
    entry,
    live = false,
    held = [],
  }: {
    group: Group;
    entry: BoardRow;
    live?: boolean;
    held?: readonly BoardRow[];
  } = $props();
  const uid = $props.id();

  type Op = 'edit' | 'close' | 'veto' | 'approve' | 'history' | 'memory';
  const icons: Record<Op, IconName> = {
    edit: 'edit',
    close: 'check',
    veto: 'x',
    approve: 'shield',
    history: 'clock',
    memory: 'doc',
  };

  const narrow = new MediaQuery('max-width: 767px');
  const coarse = new MediaQuery('pointer: coarse');
  const sheet = $derived(narrow.current || coarse.current);
  const offline = $derived(!group.home.ctl);
  const name = $derived(label(entry));
  const author = $derived(group.member(entry.by));
  const rights = $derived(may(entry, group.me, group));
  const ops = $derived<Op[]>([
    ...(['edit', 'close', 'veto', 'approve'] as const).filter((op) => rights[op]),
    'history',
    'memory',
  ]);
  const menuName = $derived(fill('board.entry.menu', { entry: name }));
  const approvable = $derived(entry.kind === 'agreement' || entry.kind === 'decision');
  // The member whose claim holds the part this claim waits for.
  const holder = $derived.by(() => {
    const row = entry.wait ? find(group, entry.wait, held) : undefined;
    return row?.r === 'board' ? group.nameOf(row.by) : undefined;
  });

  let menu = $state<HTMLElement>();
  let button = $state<HTMLButtonElement>();
  let sheetDlg = $state<HTMLDialogElement>();
  let vetoDlg = $state<HTMLDialogElement>();
  let reason = $state('');
  let editing = $state(false);
  let history = $state(false);
  let failed = $state('');
  let vetoFailed = $state('');
  let long = $state(false);
  let more = $state(false);
  let text = $state<HTMLElement>();
  const arrive = untrack(() => live);

  // "More" only for a text that the clamp cuts.
  $effect(() => {
    void entry.text;
    if (text && !more) long = text.scrollHeight > text.clientHeight + 1;
  });

  type Payload = Parameters<typeof group.home.command>[0];
  /** Sends a command; what the home says of a refusal is returned, and '' when it took it. */
  const send = async (payload: Payload) => refusalOf(await group.home.command(payload));
  const tell = async (payload: Payload) => (failed = await send(payload));

  const close = () =>
    tell(
      put(group.g, {
        id: entry.id,
        req: entry.req,
        kind: entry.kind as 'claim',
        text: entry.text,
        status: 'closed',
        refs: entry.refs,
        named: entry.to,
        task: entry.task,
        what: entry.what,
      }),
    );

  // A context note of the group with the entry's text, named by its requirement (board.md 7.6).
  async function remember() {
    failed = await addNote(group, `${reqTag(group, entry.req)}: ${entry.text}`);
    if (!failed) announcement.text = t('board.memory.done');
  }

  const actions: Record<Op, () => unknown> = {
    edit: () => (editing = true),
    close,
    veto: () => vetoDlg?.showModal(),
    approve: () => tell(ok(group.g, entry.id)),
    history: () => (history = true),
    memory: remember,
  };

  // The menu goes before the pick: a result that lands at once may replace this line.
  async function pick(op: Op) {
    menu?.hidePopover();
    sheetDlg?.close();
    await actions[op]();
  }

  async function confirmVeto(event: SubmitEvent) {
    event.preventDefault();
    vetoFailed = await send(veto(group.g, entry.id, reason));
    if (vetoFailed) return;
    reason = '';
    vetoDlg?.close();
  }

  async function stopEditing() {
    editing = false;
    await tick();
    document.getElementById(`b-${entry.id}`)?.focus();
  }

  /** Under the button, or over it in the lower half of the screen. */
  function place(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    const { top, bottom, right } = button!.getBoundingClientRect();
    const up = bottom > innerHeight / 2;
    menu!.style.right = `${Math.max(8, innerWidth - right)}px`;
    menu!.style.top = up ? 'auto' : `${bottom + 4}px`;
    menu!.style.bottom = up ? `${innerHeight - top + 4}px` : 'auto';
  }

  /** A press on a chip scrolls to the line it names, gives it the focus and flashes it once. */
  async function go(ref: string) {
    const line = document.getElementById(`b-${ref}`);
    if (!line) return;
    line.scrollIntoView({ block: 'center' });
    line.focus({ preventScroll: true });
    delete line.dataset.flash;
    await tick();
    line.dataset.flash = '';
  }

  const refName = (ref: string) => {
    const row = find(group, ref, held);
    return row ? label(row) : ref.slice(0, 7);
  };
</script>

{#snippet items()}
  {#each ops as op (op)}
    <button type="button" class="pop-item" disabled={offline} onclick={() => void pick(op)}>
      <Icon name={icons[op]} sm /><span class="grow">{t(`board.op.${op}`)}</span>
    </button>
  {/each}
{/snippet}

<div
  class="entry flash-line"
  class:arrive
  id={`b-${entry.id}`}
  tabindex="-1"
  data-kind={entry.kind}
  use:changed={`${entry.rev} ${entry.status}`}
>
  <Avatar
    id={entry.by}
    name={group.nameOf(entry.by)}
    cli={author?.kind === 'ai' ? author.cli : undefined}
    size="sm"
  />
  <div class="body">
    {#if editing}
      <EntryForm {group} req={entry.req} {entry} onclose={() => void stopEditing()} />
    {:else}
      <p class="text" class:open={more} bind:this={text}>{entry.text}</p>
      {#if long || more}
        <button type="button" class="link" onclick={() => (more = !more)}>
          {t(more ? 'board.entry.less' : 'board.entry.more')}
        </button>
      {/if}
    {/if}
    {#if entry.status === 'vetoed' && entry.veto?.text}
      <p class="why">{entry.veto.text}</p>
    {/if}
    <p class="meta">
      <span class="sr">{t(`board.kind.${entry.kind as 'claim'}`)} {name} ·</span>
      <span>{group.nameOf(entry.by)}</span>
      {#if entry.task}<span class="mono">{refName(entry.task)}</span>{/if}
      <time datetime={new Date(entry.at).toISOString()}>{clock(entry.at, prefs.lang)}</time>
      {#if entry.rev > 1}
        <button type="button" class="link mono" onclick={() => (history = true)}>
          v{entry.rev}<span class="sr"> · {fill('board.entry.history', { entry: name })}</span>
        </button>
      {/if}
    </p>
  </div>

  <div class="adds">
    {#if entry.kind === 'claim' && entry.what}
      <code class="chip" title={entry.what}>{shorten(entry.what)}</code>
    {/if}
    {#if entry.status === 'waiting' && holder}
      <span class="badge">{fill('board.entry.waiting', { who: holder })}</span>
    {/if}
    {#if entry.kind === 'blocked'}
      {#each entry.refs as ref (ref)}
        <button
          type="button"
          class="chip ref mono"
          aria-label={fill('board.entry.ref', { ref: refName(ref) })}
          onclick={() => void go(ref)}
        >
          {refName(ref)}
        </button>
      {/each}
    {/if}
    {#if entry.kind === 'question' && entry.to.length}
      <span class="to">
        {fill('board.entry.to', { who: entry.to.map((id) => group.nameOf(id)).join(', ') })}
        {#each entry.to as id (id)}
          {@const ai = group.member(id)}
          <Avatar
            {id}
            name={group.nameOf(id)}
            cli={ai?.kind === 'ai' ? ai.cli : undefined}
            size="sm"
          />
        {/each}
      </span>
    {/if}
    {#key `${entry.status} ${entry.ok?.by}`}
      {#if entry.status === 'vetoed'}
        <span class="badge pill">
          <Icon name="x" sm />{fill('board.entry.vetoed', { who: group.nameOf(entry.veto?.by) })}
        </span>
      {:else if approvable && entry.ok}
        <span class="badge pill" data-tone="ok">
          <Icon name="check" sm />{fill('board.entry.approved', { who: group.nameOf(entry.ok.by) })}
        </span>
      {:else if approvable}
        <span class="badge pill">
          {fill('board.entry.unapproved', { who: group.nameOf(entry.by) })}
        </span>
        {#if rights.approve}
          <button
            type="button"
            class="btn btn-sm btn-primary"
            disabled={offline}
            onclick={() => void pick('approve')}
          >
            {t('board.op.approve')}
          </button>
        {/if}
        {#if rights.veto}
          <button
            type="button"
            class="btn btn-sm btn-ghost"
            disabled={offline}
            onclick={() => void pick('veto')}
          >
            {t('board.op.veto')}
          </button>
        {/if}
      {/if}
    {/key}
  </div>

  {#if sheet}
    <button
      type="button"
      class="icon-btn more"
      aria-label={menuName}
      aria-haspopup="dialog"
      disabled={offline}
      onclick={() => sheetDlg?.showModal()}
    >
      <Icon name="more" />
    </button>
    <dialog class="dlg" bind:this={sheetDlg} aria-label={menuName}>
      <div class="pop-sheet" role="group" aria-label={menuName}>{@render items()}</div>
      <button type="button" class="btn sheet-cancel" onclick={() => sheetDlg?.close()}>
        {t('board.op.cancel')}
      </button>
    </dialog>
  {:else}
    <button
      type="button"
      class="icon-btn more"
      bind:this={button}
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
  {#if failed}<div class="failed"><Refusal text={failed} /></div>{/if}
</div>

<dialog class="dlg" bind:this={vetoDlg} aria-labelledby={`${uid}-veto`}>
  <form onsubmit={confirmVeto}>
    <h2 id={`${uid}-veto`}>{fill('board.veto.title', { entry: name })}</h2>
    <p>{entry.text}</p>
    <label class="field">
      <span>{t('board.veto.why')}</span>
      <textarea class="input" rows="3" bind:value={reason} aria-invalid={bytesOf(reason) > 300}
      ></textarea>
    </label>
    {#if vetoFailed}<Refusal text={vetoFailed} />{/if}
    <footer class="row">
      <button class="btn btn-danger solid" disabled={offline || bytesOf(reason) > 300}>
        {t('board.veto.confirm')}
      </button>
      <button type="button" class="btn" onclick={() => vetoDlg?.close()}>
        {t('board.op.cancel')}
      </button>
    </footer>
  </form>
</dialog>

{#if history}
  <History {group} {entry} mayRestore={rights.edit} onclose={() => (history = false)} />
{/if}

<style>
  .entry {
    position: relative;
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) auto auto;
    align-items: start;
    gap: 4px var(--sp-3);
    padding: 10px var(--sp-2);
    margin-inline: calc(-1 * var(--sp-2));
    border-radius: var(--r-md);
    outline: none;
  }
  .entry > :global(.av) {
    margin-top: 2px;
  }
  .entry:focus-visible {
    outline: var(--focus);
  }
  /* A line that arrives while the board is open comes as a message does. */
  .arrive {
    animation:
      arrive-line var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  @keyframes arrive-line {
    from {
      transform: translateY(var(--rise)) scale(0.98);
    }
  }
  .body {
    min-width: 0;
  }
  .text {
    font-size: var(--fs-ui);
    line-height: 1.6;
    white-space: pre-line;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
  }
  .text.open {
    display: block;
  }
  .why {
    margin-top: 4px;
    padding-left: 10px;
    border-left: 2px solid var(--line);
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 8px;
    margin-top: 2px;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.6;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--sky);
    font-size: var(--fs-xs);
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  .adds {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    max-width: 320px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    height: 24px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-family: var(--font-mono);
    font-size: var(--fs-xs);
    white-space: nowrap;
  }
  .ref {
    position: relative;
    color: var(--sky);
    cursor: pointer;
  }
  .ref:hover {
    text-decoration: underline;
  }
  .sheet-cancel {
    width: 100%;
    height: 44px;
    margin-top: var(--sp-3);
  }
  .to {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--text-2);
    font-size: var(--fs-xs);
  }
  .pill {
    gap: 4px;
  }
  .entry:global([data-changed]) .pill {
    animation: land var(--dur-4) var(--spring);
  }
  /* The actions show under the pointer and with the focus; a finger has them always. */
  .more {
    margin: -6px -6px 0 0;
  }
  @media (hover: hover) and (pointer: fine) {
    .more:not(:focus-visible, [aria-expanded='true']) {
      opacity: 0;
      transition: opacity var(--dur-1) var(--ease);
    }
    .entry:is(:hover, :focus-within) .more {
      opacity: 1;
    }
  }
  .failed {
    grid-column: 2 / -1;
  }
  /* On a phone what a kind adds stands under the text. */
  @media (max-width: 767px) {
    .entry {
      grid-template-columns: 20px minmax(0, 1fr) auto;
    }
    .adds {
      grid-column: 2;
      grid-row: 2;
      justify-content: flex-start;
      max-width: none;
    }
    .adds:empty {
      display: none;
    }
  }
</style>
