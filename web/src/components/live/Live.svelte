<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Group } from '../../lib/groups.svelte';
  import { asksToCorrect, type Confirm } from '../../lib/confirm';
  import type { LiveWork, State } from '../../lib/live.svelte';
  import { aiMembers } from '../../lib/members';
  import { t } from '../../lib/prefs.svelte';
  import { href } from '../../lib/route.svelte';
  import type { IconName } from '../Icon.svelte';
  import Ask from './Ask.svelte';
  import Blank from './Blank.svelte';
  import Correct from './Correct.svelte';
  import { correctionsOf, docOf, going, saysFar, stateOf } from './corrections.svelte';
  import type { Pane } from './pane';
  import Paper from './Paper.svelte';
  import { Picking } from './picking.svelte';
  import Process from './Process.svelte';
  import { tells } from './steps';
  import Tab from './Tab.svelte';

  /** What each AI of a group says, does and writes while it works: the AIs as tabs, and of the
   *  chosen one the process beside its documents. A narrow page shows one of the two, and a phone
   *  has the chat of the group as the third. */
  let {
    group,
    live,
    ai: named,
    task: only,
    phone,
    unread,
    pane = $bindable(),
  }: {
    group: Group;
    live: LiveWork;
    /** The AI and the task that the address names. */
    ai?: string;
    task?: string;
    phone: boolean;
    /** How many messages came to the chat since it was last in view. */
    unread: number;
    pane: Pane;
  } = $props();
  const uid = $props.id();

  // The page takes the focus when it opens, and hands it to the process, which the keys then scroll.
  let page = $state<HTMLElement>();
  $effect(() => page!.focus({ preventScroll: true }));

  const ais = $derived(aiMembers(group));
  /** The group has been read since the page opened: who is not in it then is not in it. */
  let read = $state(false);
  $effect.pre(() => {
    if (group.live) read = true;
  });
  /** Whose work is shown when the address names nobody: an AI at work when the page opened, or when
   *  the one that was shown left the group. */
  let first = $state<string>();
  $effect.pre(() => {
    if (!ais.length || ais.some(({ id }) => id === first)) return;
    first = (ais.find(({ state }) => state === 'working') ?? ais[0]).id;
  });
  /** One that the address names and that is not in the group stays the one that is asked for. */
  const ai = $derived(ais.find(({ id }) => id === (named ?? first)));
  /** The tab that the keys start from. */
  const stop = $derived(ai ?? ais.at(0));
  const task = $derived(group.task(only));
  const work = $derived(ai && live.work(ai.id, task?.id));
  const docs = $derived(ai && live.work(ai.id, task?.id, 'doc'));
  $effect(() => work?.follow());
  $effect(() => docs?.follow());

  // The steps name the messages that the AI was given. One that the chat has not read back to is
  // fetched by itself, so that a correction stands where the AI got it: once in each read of the
  // group.
  const given = $derived(work?.steps.flatMap(({ msg }) => msg ?? []) ?? []);
  const sought = new Set<string>();
  $effect(() => {
    if (!group.live) return sought.clear();
    for (const id of given) {
      if (!sought.has(id)) untrack(() => void group.seek(id));
      sought.add(id);
    }
  });

  const panes = $derived<Pane[]>(phone ? ['work', 'docs', 'chat'] : ['work', 'docs']);
  const shown = $derived(panes.includes(pane) ? pane : 'work');

  // A dot on the documents when one changed while the process was in view.
  const lastDoc = $derived(docs?.steps.at(-1)?.n ?? 0);
  let seenDoc = $state<Record<string, number>>({});
  $effect(() => {
    if (!ai || docs?.state === 'reading') return;
    if (shown === 'docs' || !(ai.id in untrack(() => seenDoc))) seenDoc[ai.id] = lastDoc;
  });
  const newDoc = $derived(ai !== undefined && lastDoc > (seenDoc[ai.id] ?? lastDoc));

  // What the page is asked to show: the words of a correction, or what was changed after it.
  const to = $derived(
    going.to?.msg.mentions[0] === ai?.id && docs?.state !== 'reading' ? going.to : undefined,
  );
  const path = $derived(to && docs && docOf(group, to, docs.docs));
  /** The document may be an older one than are read: they are read back to the step that the
   *  correction is about. */
  const further = $derived.by(() => {
    if (!to || path || !docs?.paging.more || docs.paging.failed) return false;
    const { doc, n } = to.msg.body.at;
    return (to.change || doc !== undefined) && (docs.steps.at(0)?.n ?? 0) > n;
  });
  $effect(() => {
    if (further && docs!.paging.ready) untrack(() => void docs!.older());
  });
  $effect(() => {
    if (to && !further) pane = path ? 'docs' : 'work';
  });
  $effect(() => () => (going.to = undefined));

  const picking = new Picking();
  let panesAt = $state<HTMLElement>();
  /** The questions to this person about a correction of an AI of theirs, whichever AI is open. */
  const asks = $derived(
    group.waiting.flatMap((card) => {
      const msg = asksToCorrect(group, card);
      return msg ? [{ card: card as Confirm, msg }] : [];
    }),
  );
  /** How far the last correction of this person is, for a screen reader. */
  const mine = $derived(
    ais
      .flatMap(({ id }) => correctionsOf(group, id))
      .filter(({ by }) => by === group.me?.id)
      .sort((a, b) => b.ts - a.ts)
      .at(0),
  );

  const taken = $derived.by(() => {
    if (ai?.state !== 'takeover') return undefined;
    const mine = ai.user === group.me?.user;
    const title = t(mine ? 'live.taken.you' : 'live.taken')
      .replace('{owner}', () => group.personName(ai.user) ?? t('chat.gone'))
      .replace('{name}', () => ai.name);
    return { title, body: t('live.taken.body') };
  });

  type Word = { icon: IconName; title: string; body?: string; onretry?: () => void };
  const withName = (text: string) => text.replace('{name}', () => ai!.name);
  function silent(): Word {
    if (taken) return { icon: 'terminal', ...taken };
    if (!tells(ai!))
      return { icon: 'eye', title: withName(t('live.mute')), body: t('live.mute.body') };
    if (task) {
      const title = t('live.silent.task').replace('{task}', `T-${task.num}`);
      return { icon: 'eye', title, body: withName(t('live.silent.task.body')) };
    }
    return { icon: 'eye', title: withName(t('live.silent')), body: t('live.silent.body') };
  }
  const words: Partial<Record<State, () => Word>> = {
    offline: () => ({ icon: 'pc', title: t('live.offline'), body: t('live.offline.body') }),
    old: () => ({ icon: 'refresh', title: t('live.old'), body: t('live.old.body') }),
    failed: () => ({
      icon: 'alert',
      title: t('live.failed'),
      body: t('live.failed.body'),
      onretry: () => work!.retry(),
    }),
    silent,
  };
  function nobody(): Word {
    if (!named) return { icon: 'chat', title: t('live.none'), body: t('live.none.body') };
    const name = group.nameOf(named);
    if (name === t('chat.gone')) return { icon: 'users', title: t('live.left.unknown') };
    return { icon: 'users', title: t('live.left').replace('{name}', () => name) };
  }
  /** What is said in place of the work when there is none to show. */
  const word = $derived.by(() => {
    if (!work) return read ? nobody() : undefined;
    const held = work.steps.length > 0 && ['offline', 'reading'].includes(work.state);
    return held ? undefined : words[work.state]?.();
  });

  const moves: Record<string, (at: number) => number> = {
    ArrowLeft: (at) => at - 1,
    ArrowRight: (at) => at + 1,
    Home: () => 0,
    End: () => -1,
  };
  async function move(event: KeyboardEvent) {
    const to = moves[event.key]?.(ais.indexOf(stop!));
    if (to === undefined) return;
    event.preventDefault();
    const { id } = ais.at(to % ais.length)!;
    location.replace(href('live', { g: group.g, ai: id }));
    await tick();
    document.getElementById(`live-${id}`)?.focus();
  }
</script>

<section class="live" data-pane={shown} aria-label={t('live.view')} tabindex="-1" bind:this={page}>
  {#if ais.length}
    <!-- The tabs take the arrow keys as one; each is a link and takes its own focus. -->
    <div class="ais" role="tablist" aria-label={t('live.ais')} tabindex="-1" onkeydown={move}>
      {#each ais as each (each.id)}
        <Tab {group} {live} ai={each} on={each === ai} stop={each === stop} panel={uid} />
      {/each}
    </div>
  {/if}
  <div class="asks">
    {#each asks as { card, msg } (card.id)}<Ask {group} {card} {msg} />{/each}
  </div>
  <p class="sr" role="status">{mine && saysFar(group, stateOf(group, mine)).text}</p>
  {#if !word || phone}
    <div class="switch">
      <div
        class="seg"
        role="radiogroup"
        aria-label={t('live.panes')}
        style:--at={panes.indexOf(shown)}
      >
        {#each panes as each (each)}
          <label>
            <input
              type="radio"
              name="{uid}-pane"
              value={each}
              checked={each === shown}
              onchange={() => (pane = each)}
            />
            {t(`live.${each}`)}
            {#if each === 'docs' && newDoc}
              <i class="news"></i><span class="sr">{t('live.news')}</span>
            {:else if each === 'chat' && unread}
              <span class="count">{unread}</span>
            {/if}
          </label>
        {/each}
      </div>
    </div>
  {/if}
  <div
    class="panes"
    id={uid}
    role="tabpanel"
    aria-labelledby={ai && `live-${ai.id}`}
    bind:this={panesAt}
  >
    {#if word}
      <div class="word"><Blank {...word} /></div>
    {:else if !work || (work.state === 'reading' && !work.steps.length)}
      <p class="word reading" role="status">{t('live.reading')}</p>
    {:else if ai}
      {#key `${ai.id} ${task?.id}`}
        <div class="pane work">
          <header class:filtered={task}>
            <h3>{t('live.work')}</h3>
            {#if task}
              <span class="only">
                <span class="cut">
                  {t('live.task.only').replace('{task}', () => `T-${task.num} ${task.title}`)}
                </span>
                <a href={href('live', { g: group.g, ai: ai.id })}>{t('live.task.all')}</a>
              </span>
            {/if}
          </header>
          <Process
            {group}
            {live}
            {ai}
            {work}
            task={task?.id}
            {picking}
            to={path || further ? undefined : to}
            {taken}
          />
        </div>
        <div class="pane docs">
          <Paper
            {group}
            {live}
            work={docs!}
            writer={ai}
            task={task?.id}
            {picking}
            to={to && path ? { ...to, path } : undefined}
          />
        </div>
      {/key}
    {/if}
  </div>
  {#if panesAt}
    <Correct
      {group}
      {picking}
      page={panesAt}
      steps={[...(work?.steps ?? []), ...(docs?.steps ?? [])]}
    />
  {/if}
</section>

<style>
  .live {
    display: grid;
    grid-template: auto auto auto minmax(0, 1fr) / minmax(0, 1fr);
    min-width: 0;
    min-height: 0;
    outline: none;
  }
  .ais {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(212px, 1fr);
    gap: 8px;
    overflow-x: auto;
    padding: 12px 16px 1px 12px;
    outline: none;
    scrollbar-width: none;
  }
  .ais > :global(:only-child) {
    max-width: 480px;
  }
  /* What waits for the person stands over the work, and leaves it half the page at least. */
  .asks {
    grid-row: 2;
    max-height: 50dvh;
    overflow-y: auto;
  }
  .switch {
    grid-row: 3;
    display: none;
    padding: 10px 16px 0 12px;
  }
  .switch .seg {
    display: grid;
  }
  .switch label {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }
  .live :global(.news) {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--sky);
    animation: land var(--dur-4) var(--spring);
  }
  .panes {
    grid-row: 4;
    display: grid;
    grid-template: minmax(0, 1fr) / 42fr 58fr;
    min-height: 0;
    margin-top: 12px;
  }
  .word {
    grid-column: 1 / -1;
    overflow: auto;
  }
  /* A read that is quick shows no word of waiting. */
  .reading {
    padding-top: clamp(48px, 14vh, 120px);
    color: var(--text-3);
    font-size: var(--fs-sm);
    text-align: center;
    animation: appear var(--dur-3) var(--ease-out) 400ms backwards;
  }
  .pane {
    display: grid;
    min-width: 0;
    min-height: 0;
  }
  .work {
    grid-template: auto minmax(0, 1fr) / minmax(0, 1fr);
  }
  .docs {
    grid-template: minmax(0, 1fr) / minmax(0, 1fr);
    padding: 0 16px 16px 4px;
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    height: 36px;
    padding: 6px 28px 0;
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  h3 {
    flex: none;
    font-size: var(--fs-sm);
  }
  .only {
    display: flex;
    gap: 8px;
    min-width: 0;
    color: var(--text-3);
  }
  .only a {
    flex: none;
  }
  @media (max-width: 1040px) {
    header {
      padding-inline: 24px;
    }
  }
  @media (max-width: 859px) {
    .switch {
      display: block;
    }
    .panes {
      grid-template-columns: minmax(0, 1fr);
      margin-top: 0;
    }
    .live[data-pane='work'] .docs,
    .live[data-pane='docs'] .work,
    .live[data-pane='chat'] .panes {
      display: none;
    }
    h3,
    header:not(.filtered) {
      display: none;
    }
    .docs {
      padding: 12px 16px 14px 12px;
    }
  }
  @media (max-width: 767px) {
    .ais {
      grid-auto-columns: minmax(168px, 1fr);
      gap: 6px;
      padding: 8px 10px 1px;
    }
    .switch {
      padding: 8px 10px 0;
    }
    header {
      padding-inline: 20px;
    }
    .docs {
      padding: 10px 10px 12px;
    }
  }
</style>
