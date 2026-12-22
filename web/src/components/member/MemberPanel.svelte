<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { prefersReducedMotion } from 'svelte/motion';
  import { addingAI, homes, takeAddAI, type Group, type Home } from '../../lib/groups.svelte';
  import {
    addDisabledReason,
    aiMembers,
    humanMembers,
    isAdmin,
    pathLabel,
    personTags,
    stalledTask,
    terminalBlock,
    terminalDisabledReason,
    usageMeter,
    watchDisabledReason,
  } from '../../lib/members';
  import type { Points } from '../../lib/mounts.svelte';
  import type { Net } from '../../lib/net.svelte';
  import { nodes } from '../../lib/nodes.svelte';
  import { accountLabel, cliName } from '../../lib/onboard.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { href } from '../../lib/route.svelte';
  import { isLoginInvalid, isOffline, statusIn } from '../../lib/stop';
  import { endTakeover, hostHomeOf, terminalTask } from '../../lib/terminal.svelte';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';
  import AllowEditor from '../allow/AllowEditor.svelte';
  import Mount from '../Mount.svelte';
  import { offersTerminal } from '../driver/driver';
  import { offeredName } from '../model/model';
  import InvitationDialog from '../people/InvitationDialog.svelte';
  import PersonActions from '../people/PersonActions.svelte';
  import Profile from '../profile/Profile.svelte';
  import Quota from '../profile/Quota.svelte';
  import { suggestedTier } from '../profile/profile';
  import RelayHint from '../terminal/RelayHint.svelte';
  import AskToWatch from '../watch/AskToWatch.svelte';
  import AddAI from './AddAI.svelte';
  import RemoveAI from './RemoveAI.svelte';
  import TaskStatusLink from './TaskStatusLink.svelte';

  /** The member column of a group's chat: AI member cards, people, and the add-AI dialog. A card
   *  is its summary (name, state, CLI and model, quota, and what needs its owner) until it is
   *  opened, and is open from the start while its owner drives the AI and has it to hand back;
   *  the head stays in view over the cards, with the way to the group's details. */
  let { group, net }: { group: Group; net: Net } = $props();
  const uid = $props.id();

  let panel = $state<HTMLElement>();
  let opened = $state<Record<string, boolean>>({});
  let slides: Animation[] = [];
  let details = $state<HTMLElement | null>();
  let adding = $state(
    untrack(() => Boolean(group.info) && !addDisabledReason(group, homes) && takeAddAI(group.g)),
  );
  let joined = $state.raw<Points['member.joined']>();
  let inviting = $state(false);
  let rechecking = $state<Record<string, boolean>>({});
  let recheckFailed = $state<Record<string, string>>({});

  const ais = $derived(aiMembers(group));
  const humans = $derived(humanMembers(group));
  const admin = $derived(isAdmin(group));
  const addReason = $derived(addDisabledReason(group, homes));

  $effect(() => nodes.sync(net.homes));
  $effect(() => {
    if (addingAI.g === group.g && group.info && !addReason && untrack(() => takeAddAI(group.g))) {
      adding = true;
    }
  });

  async function recheckAI(host: Home, ai: AIMemberRow) {
    const key = `${ai.host}:${ai.cli}`;
    rechecking[key] = true;
    recheckFailed[key] = '';
    const answer = await nodes.recheck(host, ai.host, ai.cli);
    if (answer.err) recheckFailed[key] = answer.err.code;
    rechecking[key] = false;
  }

  // The group's details are the section that comes after this panel in the side column.
  onMount(() => {
    details = panel!.parentElement!.querySelector<HTMLElement>('.group-details');
  });

  /** Whether anything may move: script asks, since the styles cannot still what it starts. */
  const moves = () => !prefersReducedMotion.current;
  /** A duration and an easing of tokens.css, for what script moves. */
  function timing(duration: string, easing: string) {
    const css = getComputedStyle(panel!);
    return {
      duration: parseFloat(css.getPropertyValue(duration)),
      easing: css.getPropertyValue(easing),
    };
  }
  /** What runs the AI, for its summary: its CLI, unless its name says that already, and its
   *  model by the name its CLI lists, else as stored, else that it is the CLI's default. */
  function runs(host: Home | undefined, ai: AIMemberRow) {
    const cli = cliName(ai.cli);
    const model = offeredName(host, ai, ai.model) ?? (ai.model || t('member.model.default'));
    return [ai.name !== cli && cli, model].filter(Boolean).join(' · ');
  }

  /** Opens or closes a card. Its body is laid out or gone at once, and every part of the column
   *  whose place that changed (the parts of this panel and the sections beside it) slides there
   *  from where it was: transforms alone move, and nothing does under reduced motion. The gap
   *  of a closed card closes as what leaves does, faster than it opened. */
  async function toggle(id: string, open: boolean) {
    for (const slide of slides.splice(0)) slide.cancel();
    const parts = [...panel!.children, ...panel!.parentElement!.children].filter(
      (part) => part !== panel,
    );
    const tops = parts.map((part) => part.getBoundingClientRect().top);
    opened[id] = !open;
    await tick();
    if (!moves()) return;
    const pace = open ? timing('--dur-out', '--ease-in') : timing('--dur-3', '--ease-out');
    parts.forEach((part, i) => {
      const by = tops[i] - part.getBoundingClientRect().top;
      if (by) slides.push(part.animate({ transform: [`translateY(${by}px)`, 'none'] }, pace));
    });
  }

  /** Brings the group's details to the top of the column and moves focus to them, so that Tab
   *  goes on from there and a screen reader says where it is. A tint over them fades away
   *  (`::before` of the section, in GroupDetails.svelte): when they were in view already and
   *  cannot come higher, it alone shows where they are. */
  function toDetails() {
    const side = panel!.parentElement!;
    const top = details!.getBoundingClientRect().top - side.getBoundingClientRect().top;
    side.scrollBy({ top, behavior: moves() ? 'smooth' : 'instant' });
    details!.focus({ preventScroll: true });
    if (!moves()) return;
    const fade = { ...timing('--dur-4', '--ease-in'), pseudoElement: '::before' };
    details!.animate({ opacity: [1, 0] }, fade);
  }
</script>

<div class="members" bind:this={panel}>
  <div class="head">
    <div class="row">
      <h2 class="sec-title grow">{t('member.ai')} · {ais.length}</h2>
      {#if details}
        <button type="button" class="btn btn-sm btn-ghost jump" onclick={toDetails}>
          <span>{t('groupinfo.details')}</span><Icon name="arrow" sm />
        </button>
      {/if}
      <button
        class="btn btn-sm"
        data-guide="add-ai"
        onclick={() => (adding = true)}
        disabled={!group.info || Boolean(addReason)}
        aria-describedby={addReason ? `${uid}-add-why` : undefined}
      >
        <Icon name="plus" sm /><span>{t('member.add')}</span>
      </button>
    </div>
    {#if addReason}
      <p id={`${uid}-add-why`} class="hint add-why">{addReason}</p>
    {/if}
  </div>

  {#each ais as ai (ai.id)}
    {@const host = hostHomeOf(net.homes, ai.host)}
    {@const status = statusIn(group, ai, host)}
    {@const mine = ai.user === group.home.me.user}
    {@const owner = mine ? undefined : group.personName(ai.user)}
    {@const termWhy = mine ? terminalDisabledReason(net, ai) : undefined}
    {@const terminal = offersTerminal(host, ai.cli)}
    {@const watchWhy = watchDisabledReason(net, ai)}
    {@const open = opened[ai.id] ?? (mine && ai.state === 'takeover')}
    {@const use = usageMeter(ai, prefs.lang)}
    {@const stuck = stalledTask(group, ai)}
    <section class="card member">
      <header class="row">
        <span
          class="av-wrap"
          class:sec={ai.secretary}
          data-sec={t('member.sec.mark')}
          data-st={status.st}
          aria-hidden="true"
        >
          <Avatar id={ai.id} name={ai.name} cli={ai.cli} />
        </span>
        <div class="grow">
          <div class="names">
            <h3 class="grow">
              {ai.name}{#if owner}{' '}<span class="owner">· {owner}</span>{/if}
            </h3>
            <a
              class="btn btn-sm btn-ghost to-live"
              href={href('live', { g: group.g, ai: ai.id })}
              aria-label={t('live.open.of').replace('{name}', () => ai.name)}
            >
              {t('live.open')}
            </a>
          </div>
          <p class="st" data-st={status.st}><i></i><span>{status.text}</span></p>
          <p class="sum">
            <span class="cut grow">{runs(host, ai)}</span>
            {#if use?.short && !open}
              <span class="use" title={`${use.label} ${use.value}`}>{use.short}</span>
            {:else if use && !open}
              <span class="use" data-tone={use.tone}>
                <span class:sr={use.fill !== undefined}>{use.label}</span>
                {#if use.fill !== undefined}<i style={`--v: ${use.fill / 100}`}></i>{/if}
                <b>{use.value}</b>
              </span>
            {/if}
          </p>
        </div>
        <button
          type="button"
          class="toggle"
          aria-expanded={open}
          aria-controls={`${uid}-inside-${ai.id}`}
          aria-label={t('member.details').replace('{name}', () => ai.name)}
          onclick={() => toggle(ai.id, open)}
        >
          <Icon name="down" sm />
        </button>
      </header>
      {#if mine && ai.state === 'limited' && !isOffline(host) && isLoginInvalid(host, ai.cli)}
        {@const recheckKey = `${ai.host}:${ai.cli}`}
        {@const recheckErr = recheckFailed[recheckKey]}
        <div class="note" data-tone="danger" role="status">
          <Icon name="alert" sm />
          <div class="grow reauth">
            <p>
              <b>{t('member.reauth.title').replace('{cli}', cliName(ai.cli))}</b>
              {' '}{t('member.reauth.body').replace('{computer}', ai.host_name)}
            </p>
            <button
              type="button"
              class="btn btn-sm"
              disabled={Boolean(rechecking[recheckKey])}
              onclick={() => void recheckAI(host!, ai)}
            >
              {t('member.reauth.check')}
            </button>
            {#if recheckErr}
              <Failure code={recheckErr} />
            {/if}
          </div>
        </div>
      {/if}
      {#if stuck}
        <div class="note" data-tone="danger" role="status">
          <Icon name="alert" sm />
          <p class="grow">{t('member.stalled.body').replace('{task}', `T-${stuck.num}`)}</p>
        </div>
      {/if}
      <div id={`${uid}-inside-${ai.id}`} class="inside" hidden={!open}>
        <Profile {group} {ai} suggested={suggestedTier(host, ai)}>
          {#snippet children(share, skillsRow, editProfile)}
            <div
              class="work"
              role="group"
              aria-label={t(ai.secretary ? 'profile.quota' : 'profile.work')}
            >
              {#if !ai.secretary}<dl class="share">{@render share()}</dl>{/if}
              <Quota {ai} />
            </div>
            <AllowEditor {group} {ai} {humans}>
              {#snippet children(accessRows, editAccess)}
                <dl class="kv">
                  <dt>{t('member.computer')}</dt>
                  <dd>{ai.host_name} <span class="muted">· {pathLabel(ai, !!host?.ctl)}</span></dd>
                  <dt>{t('member.folder')}</dt>
                  <dd class="ws">
                    <Icon name="folder" sm />
                    <code>{ai.workspace}</code>
                  </dd>
                  <dt>{t('member.account')}</dt>
                  <dd>
                    {accountLabel(ai.account, ai.cli)}{#if ai.account !== 'api_key'}{' '}<span
                        class="muted"
                      >
                        · {t('member.account.personal.note')}
                      </span>{/if}
                  </dd>
                  <Mount at="member.ai" props={{ group, ai }} />
                  {@render skillsRow()}
                  {@render accessRows()}
                </dl>
                {#if mine}
                  <!-- Two rows: how to see the AI at work (the terminal, the mark that says why it
                       stays closed over a relay, the board card of its task), each reason right
                       after its control; then what changes the AI. -->
                  <footer class="card-foot">
                    {#if ai.state === 'takeover' || terminal}
                      <div class="watch">
                        {#if ai.state === 'takeover'}
                          <button
                            type="button"
                            class="btn btn-sm btn-dawn"
                            onclick={() =>
                              endTakeover(hostHomeOf(net.homes, ai.host), ai.host, group.g, ai.id)}
                          >
                            {t('member.handback')}
                          </button>
                          <span class="hint">{t('member.handback.queued')}</span>
                        {:else if !termWhy}
                          <a
                            class="btn btn-sm"
                            href={href('terminal', {
                              g: group.g,
                              member: ai.id,
                              task: terminalTask(group, ai),
                            })}
                          >
                            <Icon name="terminal" sm /><span>{t('member.terminal')}</span>
                          </a>
                        {:else}
                          <button
                            type="button"
                            class="btn btn-sm"
                            disabled
                            aria-describedby={`${uid}-term-${ai.id}`}
                          >
                            <Icon name="terminal" sm /><span>{t('member.terminal')}</span>
                          </button>
                          {#if terminalBlock(net, ai) === 'relay' && net.path(host!)}<RelayHint
                            />{/if}
                          <span id={`${uid}-term-${ai.id}`} class="hint">{termWhy}</span>
                        {/if}
                        {#if terminal}<TaskStatusLink {group} {ai} />{/if}
                      </div>
                    {/if}
                    <div class="manage">
                      {@render editProfile()}
                      {@render editAccess()}
                      <RemoveAI {group} {ai} />
                    </div>
                  </footer>
                {:else if ai.state === 'takeover' || admin}
                  <footer class="card-foot">
                    {#if ai.state === 'takeover'}
                      <AskToWatch {group} {ai} />
                      {#if watchWhy}
                        <button
                          type="button"
                          class="btn btn-sm"
                          disabled
                          aria-describedby={`${uid}-watch-${ai.id}`}
                        >
                          {t('watch.open')}
                        </button>
                        <span id={`${uid}-watch-${ai.id}`} class="hint">{watchWhy}</span>
                      {:else}
                        <a
                          class="btn btn-sm"
                          href={href('terminal', { g: group.g, member: ai.id })}
                        >
                          {t('watch.open')}
                        </a>
                      {/if}
                    {/if}
                    {#if admin}<RemoveAI {group} {ai} />{/if}
                  </footer>
                {/if}
              {/snippet}
            </AllowEditor>
          {/snippet}
        </Profile>
      </div>
    </section>
  {:else}
    <p class="hint">{t('member.ai.empty')}</p>
  {/each}

  <div class="row people-head">
    <h2 class="sec-title grow">{t('member.people')} · {humans.length}</h2>
    {#if admin}
      <button
        type="button"
        class="btn btn-sm"
        disabled={!group.home.ctl}
        onclick={() => (inviting = true)}
      >
        <Icon name="plus" sm /><span>{t('people.invite.action')}</span>
      </button>
    {/if}
  </div>
  <ul class="people">
    {#each humans as person (person.id)}
      {@const tags = personTags(group, person)}
      <li class="person">
        <Avatar id={person.user} name={person.name} />
        <span class="person-name grow">
          {person.name}{#if tags}{' '}<span class="muted">· {tags}</span>{/if}
        </span>
        <PersonActions {group} {person} />
      </li>
    {/each}
  </ul>
</div>

{#if adding}
  <AddAI {group} bind:open={adding} onjoined={(event) => (joined = event)} />
{/if}
{#if joined}
  {#key joined}
    <Mount at="member.joined" props={joined} />
  {/key}
{/if}
{#if inviting}
  <InvitationDialog {group} bind:open={inviting} />
{/if}

<style>
  /* The folder of an AI: one line in the mono face, cut at its end, whole in its title. */
  .ws {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: var(--fs-xs);
  }
  .ws :global(.i) {
    flex: none;
    color: var(--text-3);
  }
  /* The whole path, on as many lines as it takes. */
  .ws code {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  /* Sections, not boxed cards: a head with its count and its small actions, then the AIs one
     under another with a hairline between them. */
  .members {
    display: flex;
    flex-direction: column;
    padding: 0 var(--sp-4) var(--sp-4);
  }
  /* The head stays at the top of the column while the cards pass under it, as high as the head
     of the chat beside it and on the same line: the count, the way to the group's details and
     "Add AI" are always at hand. */
  .head {
    position: sticky;
    top: 0;
    z-index: 2;
    display: grid;
    gap: 4px;
    margin-inline: calc(-1 * var(--sp-4));
    padding: 10px var(--sp-4) 9px;
    border-bottom: 1px solid var(--line);
    background: var(--bg);
  }
  .head .row,
  .people-head {
    min-height: 36px;
  }
  .jump {
    gap: 2px;
    padding-inline: 8px 4px;
    color: var(--text-2);
  }
  /* Its arrow points down the column, and leans that way under the pointer. */
  .jump :global(.i) {
    color: var(--text-3);
    transform: rotate(90deg);
    transition: transform var(--dur-2) var(--ease-out);
  }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .jump:hover :global(.i) {
      transform: rotate(90deg) translateX(2px);
    }
  }
  .add-why {
    text-align: right;
  }
  .member {
    gap: var(--sp-3);
    padding: var(--sp-3) 0;
    border: 0;
    border-radius: 0;
    background: none;
    box-shadow: none;
  }
  .member + .member {
    border-top: 1px solid var(--line);
  }
  .member header {
    position: relative;
    isolation: isolate;
    flex-wrap: nowrap;
    align-items: flex-start;
    gap: var(--sp-3);
  }
  .member h3 {
    font-size: var(--fs-md);
  }
  .member p.st {
    margin-top: 1px;
    align-items: baseline;
    line-height: 1.4;
  }
  .member p.st i {
    align-self: center;
  }
  /* Under the state, what runs the AI and how much of its quota is used: the card's summary.
     An open card has its quota in full below, so the summary leaves it out. What runs the AI
     keeps its width: in a narrow column the quota goes to a line of its own rather than cut it. */
  .sum {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--sp-2);
    margin-top: 3px;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.4;
  }
  .sum .cut {
    flex-basis: auto;
  }
  .use {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 6px;
    font-variant-numeric: tabular-nums;
  }
  .use b {
    color: var(--tone-text, var(--text-2));
    font-weight: 500;
  }
  /* The 4px track of a meter, short; its fill is scaled, so a change of the share moves. */
  .use i {
    width: 40px;
    height: 4px;
    overflow: hidden;
    border-radius: 2px;
    background: var(--surface-3);
  }
  .use i::before {
    content: '';
    display: block;
    height: 100%;
    background: var(--tone-text, var(--sky));
    transform: scaleX(var(--v));
    transform-origin: left;
    transition: transform var(--dur-3) var(--ease);
  }
  /* The button that opens a card is its chevron, and takes a press anywhere on the card's head:
     one layer over the head is the button's, and one under it fades in under the pointer. */
  .toggle {
    display: grid;
    flex: none;
    place-items: center;
    width: 24px;
    height: 24px;
    border: 0;
    background: none;
    color: var(--text-3);
    cursor: pointer;
  }
  .toggle::before,
  .toggle::after {
    content: '';
    position: absolute;
    inset: calc(-1 * var(--sp-2));
    border-radius: var(--r-md);
  }
  .toggle::before {
    z-index: -1;
    background: var(--surface-2);
    opacity: 0;
    transition: opacity var(--dur-1) var(--ease);
  }
  .toggle::after {
    z-index: 1;
  }
  .toggle:active::before {
    opacity: 1;
  }
  @media (hover: hover) {
    .toggle:hover::before {
      opacity: 1;
    }
  }
  .names {
    display: flex;
    align-items: start;
    gap: var(--sp-2);
  }
  /* The way to the AI's work stands over the layer that opens the card. */
  .to-live {
    z-index: 2;
    margin: -4px 0 -6px;
    padding-inline: 8px;
    color: var(--sky);
  }
  .toggle:focus-visible {
    outline-color: transparent;
  }
  .toggle:focus-visible::after {
    outline: var(--focus);
  }
  .toggle :global(.i) {
    transition: transform var(--dur-2) var(--ease);
  }
  .toggle[aria-expanded='true'] :global(.i) {
    transform: rotate(180deg);
  }
  /* What an open card adds. Its three parts come down from under the head one after another,
     the lower ones later, as what lay there slides away. */
  .inside {
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
  }
  .inside[hidden] {
    display: none;
  }
  .inside > :is(.work, .kv, .card-foot) {
    animation: unfold var(--dur-3) var(--ease-out) backwards;
  }
  .inside > .kv {
    animation-delay: calc(2 * var(--stagger));
  }
  .inside > .card-foot {
    animation-delay: calc(4 * var(--stagger));
  }
  @keyframes unfold {
    from {
      opacity: 0;
      transform: translateY(calc(-1 * var(--rise)));
    }
  }
  .reauth {
    display: grid;
    gap: var(--sp-2);
    justify-items: start;
  }
  .owner {
    color: var(--text-3);
    font-weight: 400;
  }
  .av-wrap {
    position: relative;
    display: inline-grid;
    flex: none;
    align-self: flex-start;
  }
  /* The secretary's badge on its picture. */
  .av-wrap.sec::before {
    content: attr(data-sec);
    position: absolute;
    top: -5px;
    right: -5px;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    box-shadow: 0 0 0 2px var(--bg);
    background: var(--text);
    color: var(--bg);
    font-size: 10px;
    font-weight: 600;
    line-height: 1;
  }
  .kv {
    --kv-w: 72px;
    gap: 6px var(--sp-3);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  .kv :global(dt) {
    font-size: var(--fs-xs);
    line-height: calc(var(--fs-sm) * 1.5);
  }
  /* How much work the AI is given, beside how much of its quota is used: the first thing under
     its name. A secretary takes no tasks: its block holds the quota alone. */
  .work {
    display: grid;
    gap: var(--sp-2);
    padding: 10px var(--sp-3);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface-2);
  }
  .share {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--sp-3);
    font-size: var(--fs-sm);
  }
  .share :global(dt) {
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
  }
  .member :global(.card-foot) {
    flex-direction: column;
    align-items: stretch;
    gap: var(--sp-2);
  }
  .watch,
  .manage {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  /* A reason stands right after the control it is for, and breaks to a line of its own rather
     than squeeze the next control. */
  .watch :global(.hint) {
    margin: 0 var(--sp-2) 0 2px;
  }
  /* Removing an AI stands apart at the end of its row (it is the row's ghost button, and red). */
  .manage > :global(.btn-ghost),
  .manage > :global(.btn-danger) {
    margin-left: auto;
  }
  /* Removing an AI is quiet until it is asked for, but it says what it is. */
  .member :global(.card-foot .btn-ghost) {
    color: var(--danger);
    --hover: var(--danger-soft);
  }
  .people-head {
    margin-top: var(--sp-2);
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
    min-height: 48px;
  }
  .people {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    --av: 28px;
  }
  .person {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: center;
    gap: 2px 10px;
    min-height: 44px;
    padding: 4px 0;
  }
  .person-name {
    font-size: var(--fs-ui);
    overflow-wrap: anywhere;
  }
  .person-name .muted {
    font-size: var(--fs-xs);
  }
</style>
