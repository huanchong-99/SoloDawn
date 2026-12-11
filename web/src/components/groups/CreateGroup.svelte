<script lang="ts">
  import { tick as nextTick, untrack } from 'svelte';
  import { homes, type Home } from '../../lib/groups.svelte';
  import {
    candidatesOf,
    found,
    freeName,
    joinError,
    knownPeople,
    lifetimes,
    nameClash,
    secretaryOf,
    unavailable,
    type Candidate,
    type Draft,
    type OpenCode,
    type Refusal,
    type Stop,
  } from '../../lib/members';
  import { nodes } from '../../lib/nodes.svelte';
  import { cliName } from '../../lib/onboard.svelte';
  import { t, type Key } from '../../lib/prefs.svelte';
  import { queueSetup } from '../../lib/setup.svelte';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import FollowSwitch from '../defaults/FollowSwitch.svelte';
  import { defaultsOf, draftOf } from '../defaults/defaults';
  import Icon from '../Icon.svelte';
  import FolderPicker from '../member/FolderPicker.svelte';
  import Mount from '../Mount.svelte';
  import CodeCard from '../people/CodeCard.svelte';
  import ModelFields from '../model/ModelFields.svelte';
  import { listedModels } from '../model/model';
  import ProfileFields from '../profile/ProfileFields.svelte';
  import { computersOf, crossComputer, crossGuide, overLimit, shareRepo, split } from './create';

  /** The create-group dialog (contracts/commands.md 1.1): a name, the person's own name, the
   *  people already in one of their groups on the chosen computer, and their connected AIs, each
   *  with its folder, model, level and tier, sent in its `host.join`. The group is created first, then each person and each AI is added; a step
   *  that fails is said beside its person or AI. `open` shows it. */
  let { open = $bindable(false) }: { open?: boolean } = $props();
  const uid = $props.id();

  // A group is created on a node of the person's own that can be reached.
  const owned = $derived(homes.filter((home) => home.owner && home.ctl));
  let dialog: HTMLDialogElement;
  // The computer chosen as the home: the Home itself, not its place in a list that changes as
  // computers come and go.
  let chosen = $state.raw<Home>();
  let name = $state('');
  let member = $state('');
  let people = $state<Record<string, boolean>>({});
  type ChosenAI = { home: Home; name: string; workspace: string; follow: boolean; draft: Draft };
  /** The AIs ticked or added, by candidate key, with their computer, name, folder, follow flag, model, level and tier. */
  let ais = $state<Record<string, ChosenAI>>({});
  let extras = $state.raw<Candidate[]>([]);
  let extraN = 0;
  /** Further instances of a computer's CLI, each under the key of the one it was added from. */
  let copies = $state.raw<(Candidate & { base: string })[]>([]);
  let copyN = 0;
  /** The shared repository of a group across computers, set with `group set` once it exists. */
  let repo = $state('');
  let secretary = $state('');
  let busy = $state(false);
  let failed = $state('');
  /** Whether an invitation code is made with the group, and for how many hours. */
  let coded = $state(false);
  let hours = $state<number>(24);
  /** After the group exists, when one of its people, its AIs or its code was refused, or a code
   *  was made: what became of each person and AI, by user and by key, and of the code. */
  let outcome = $state.raw<{
    g: string;
    words: Record<string, { text: string; bad: boolean }>;
    code?: OpenCode;
    /** The refusal of `code new`. */
    codeFailed?: string;
    /** The refusal of the `group set` that sets the shared repository. */
    repoFailed?: string;
  }>();
  let clashing = $state(false);
  /** Where the code that was made, or why not, is shown. The footer sticks to the dialog's lower
   *  edge, so in a long dialog that place is scrolled into sight as soon as it is there. */
  let made = $state<HTMLElement>();
  $effect(() => made?.scrollIntoView({ block: 'nearest', behavior: 'instant' }));

  const known = $derived(chosen ? knownPeople(chosen) : []);
  const allListed = $derived(
    candidatesOf(
      undefined,
      homes.filter((home) => home.owner),
      nodes.infos,
    ),
  );
  // External AIs are added with + External AI; each is a new entry.
  const candidates = $derived(allListed.filter((candidate) => candidate.agent !== 'external'));
  const externalSlots = $derived(allListed.filter((candidate) => candidate.agent === 'external'));
  const allCandidates = $derived([...candidates, ...extras, ...copies]);
  const isExternalKey = (key: string) => extras.some((extra) => extra.key === key);
  const candidateByKey = (key: string) => allCandidates.find((each) => each.key === key);
  const sharedWorkspace = (home: Home) =>
    Object.values(ais).find((other) => other.home === home && other.workspace)?.workspace ?? '';

  const chosenList = $derived(
    Object.entries(ais).map(([key, ai]) => ({ home: ai.home, external: isExternalKey(key) })),
  );
  /** How many sessions `home` runs at once, when more of the chosen AIs are on it: the others take
   *  turns, which the dialog says once under the computer's CLIs and never refuses. */
  const turnsOn = (home: Home) => {
    const max = nodes.infos.get(home)?.max_open;
    return overLimit(chosenList, home, max) ? max : undefined;
  };
  const cross = $derived(crossComputer(chosenList));
  /** The computers of a group across computers, in the order their AIs were chosen. */
  const spanned = $derived(computersOf(Object.keys(ais).map(candidateByKey)));
  const copiesOf = (key: string) => copies.filter((copy) => copy.base === key);
  const repoExample = 'https://github.com/<you>/<project>';
  /** Whether the live region of the shared repository, in the page since the inset came, may speak. */
  let heard = $state(false);
  $effect(() => {
    if (!cross) return;
    const wait = setTimeout(() => (heard = true), 100);
    return () => {
      clearTimeout(wait);
      heard = false;
    };
  });

  const listed = () => owned.find((home) => home === chosen);
  /** The computer chosen before, when it is still to be had, or else the first. */
  const pick = () => (chosen = listed() ?? owned[0]);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      pick();
      nodes.sync(homes, true);
    });
    dialog.showModal();
  });
  // A computer that appears while there was none to choose from is chosen: the select shows it,
  // and what the select shows is what is sent to.
  let none = true;
  $effect(() => {
    const some = owned.length > 0;
    if (some && none) untrack(pick);
    none = !some;
  });

  /** Ticks or unticks a managed AI. While any managed AI is ticked, one of them is the secretary:
   *  the first one ticked, until the person chooses another. */
  function tick(candidate: Candidate, on: boolean) {
    // A newly ticked AI is named so that no other ticked AI has its name.
    if (on) choose(candidate.key, candidate);
    else drop(candidate.key);
    secretary = secretaryOf(Object.keys(ais), secretary, isExternalKey);
  }

  /** Takes back the CLI chosen under `key` with every instance added from it: an instance stands
   *  under its first and is not chosen on its own. */
  function drop(key: string) {
    for (const copy of copiesOf(key)) delete ais[copy.key];
    copies = copies.filter((copy) => copy.base !== key);
    delete ais[key];
  }

  /** Chooses `candidate`'s CLI under `key`, named so that no other chosen AI has its name. */
  function choose(key: string, candidate: Candidate) {
    const taken = Object.values(ais).map((ai) => ai.name);
    ais[key] = {
      home: candidate.home,
      name: freeName(taken, cliName(candidate.agent)),
      workspace: sharedWorkspace(candidate.home),
      follow: true,
      draft: draftOf(defaultsOf(candidate.home, candidate.agent)),
    };
  }

  /** Adds another instance of `candidate`'s CLI, with its own name, folder and settings; the first
   *  is ticked when it is not yet. Focus moves to the new name. */
  async function addCopy(candidate: Candidate) {
    if (!ais[candidate.key]) return tick(candidate, true);
    const key = `${candidate.key}:copy:${++copyN}`;
    copies = [...copies, { ...candidate, key, base: candidate.key }];
    choose(key, candidate);
    await nextTick();
    document.getElementById(`${uid}-name-${key}`)?.focus();
  }

  /** Removes an added instance and returns focus to the add button it came from. */
  async function removeCopy(copy: Candidate & { base: string }) {
    copies = copies.filter((each) => each.key !== copy.key);
    delete ais[copy.key];
    secretary = secretaryOf(Object.keys(ais), secretary, isExternalKey);
    await nextTick();
    document.getElementById(`${uid}-copy-add-${copy.base}`)?.focus();
  }

  /** Appends a new external AI entry on `slot`'s computer and moves focus to its name input. */
  async function addExternal(slot: Candidate) {
    const taken = Object.values(ais).map((ai) => ai.name);
    const key = `${slot.device}:external:${++extraN}`;
    extras = [...extras, { ...slot, key }];
    ais[key] = {
      home: slot.home,
      name: freeName(taken, cliName('external')),
      workspace: sharedWorkspace(slot.home),
      follow: false,
      draft: { ...draftOf(defaultsOf(slot.home, 'external')), account: '', tool: '' },
    };
    secretary = secretaryOf(Object.keys(ais), secretary, isExternalKey);
    await nextTick();
    document.getElementById(`${uid}-ext-name-${key}`)?.focus();
  }

  /** Removes an external AI entry and returns focus to its computer's add button. */
  async function removeExternal(extra: Candidate) {
    extras = extras.filter((each) => each.key !== extra.key);
    delete ais[extra.key];
    secretary = secretaryOf(Object.keys(ais), secretary, isExternalKey);
    await nextTick();
    document.getElementById(`${uid}-ext-add-${extra.device}`)?.focus();
  }

  /** Sets `candidate`'s folder and fills any ticked AI on the same computer with an empty folder. */
  function setWorkspace(candidate: Candidate, path: string) {
    const ai = ais[candidate.key];
    if (!ai) return;
    ai.workspace = path;
    if (!path) return;
    for (const other of Object.values(ais)) {
      if (other.home === candidate.home && !other.workspace) other.workspace = path;
    }
  }

  const cliOf = (key: string) => {
    const candidate = candidateByKey(key);
    return candidate ? cliName(candidate.agent) : '';
  };

  function whyNot(key: string, ai: ChosenAI): string | undefined {
    const cli = cliOf(key);
    const trimmed = ai.name.trim();
    const label = trimmed || cli;
    if (isExternalKey(key) && !ai.draft.account) {
      return t('groups.create.why.account').replace('{ai}', () => label);
    }
    if (!ai.workspace) return t('groups.create.why.folder').replace('{ai}', () => label);
    return trimmed ? undefined : t('groups.create.why.name').replace('{ai}', () => cli);
  }

  const firstWhy = $derived.by(() => {
    for (const [key, ai] of Object.entries(ais)) {
      const reason = whyNot(key, ai);
      if (reason) return reason;
    }
    return undefined;
  });
  const ready = $derived(!firstWhy);
  const submitWhy = $derived(outcome || busy || !owned.length ? undefined : firstWhy);
  const workingCount = $derived(Object.keys(ais).filter((key) => key !== secretary).length);
  const noSecretary = $derived(Object.keys(ais).length > 0 && !secretary);

  function chosenAIs(keys: string[]) {
    return keys.map((key) => ({
      candidate: candidateByKey(key)!,
      name: ais[key].name.trim(),
      secretary: secretary === key,
      workspace: ais[key].workspace,
      follow: ais[key].follow,
      draft: ais[key].draft,
    }));
  }

  async function settle(
    home: Home,
    made: { g: string; stopped?: Stop; code?: OpenCode },
    ids: string[],
    extNames: string[],
  ) {
    if (made.stopped?.step === 'group') {
      failed = made.stopped.err.code;
      return;
    }
    queueSetup(made.g, extNames);
    const repoFailed = cross ? await shared(home, made.g) : '';
    // A code that was made is shown before the dialog closes, so that it can be copied.
    if (!made.stopped && !made.code && !repoFailed) return close(made.g);
    outcome = { ...after(made, ids), repoFailed };
  }

  /** Sets the shared repository of a new group across computers, when one was given, and notes
   *  that this browser made such a group: the refusal code, or an empty string. */
  async function shared(home: Home, g: string) {
    crossGuide.value = 'seen';
    return repo.trim() ? shareRepo(home, g, repo.trim()) : '';
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (outcome) return close();
    failed = '';
    clashing = nameClash([member, ...Object.values(ais).map((ai) => ai.name)]);
    if (clashing) return;
    // The computer may have gone since it was chosen: nothing is sent to another in its place.
    // The first one left is chosen for the next try, and the person sees which.
    const home = listed();
    if (!home) {
      failed = 'lost';
      chosen = owned[0];
      return;
    }
    busy = true;
    const users = known.filter(({ user }) => people[user]);
    const keys = Object.keys(ais);
    const extNames = extras.map((extra) => ais[extra.key].name.trim());
    const made = await found(home, {
      name: name.trim(),
      member_name: member.trim(),
      people: users,
      ais: chosenAIs(keys),
      hours: coded ? hours : undefined,
    });
    await settle(home, made, [...users.map((each) => each.user), ...keys], extNames);
    busy = false;
  }

  /** What became of the people, the AIs and the code of a group that exists. */
  function after(made: { g: string; stopped?: Stop; code?: OpenCode }, ids: string[]) {
    const { g, stopped, code } = made;
    if (!stopped) return { g, words: {}, code };
    if (stopped.step === 'code') return { g, words: {}, codeFailed: stopped.err.code };
    return { g, words: told(ids, made) };
  }

  /** What became of each person and AI, by user and by key, when one of them was refused: those
   *  before it were added, those after it were not sent. */
  function told(ids: string[], { stopped }: { stopped?: Stop }) {
    const { step, index, err } = stopped!;
    const at = step === 'people' ? index : ids.length - Object.keys(ais).length + index;
    const said = (i: number) =>
      i === at
        ? refusal(err, step === 'people')
        : t(i < at ? 'groups.create.added' : 'groups.create.unsent');
    return Object.fromEntries(ids.map((id, i) => [id, { text: said(i), bad: i >= at }]));
  }

  /** Closes the dialog and opens the new group's chat, which shows as soon as it is listed. */
  function close(g = outcome!.g) {
    name = member = secretary = repo = '';
    people = {};
    ais = {};
    extras = [];
    copies = [];
    coded = false;
    outcome = undefined;
    dialog.close();
    location.hash = `#/groups/${g}`;
  }

  /** Why a person (`person`) or an AI was not added. */
  function refusal(err: Refusal, person: boolean) {
    const worded = person ? t(`groups.create.person.error.${err.code}` as Key) : joinError(err);
    return worded ?? `${t('chat.error.other')} ${err.code}`;
  }
</script>

<!-- The folder, name, settings and secretary choice of a chosen CLI. -->
{#snippet managed(candidate: Candidate, ai: ChosenAI)}
  {@const key = candidate.key}
  <div class="ai-fields">
    <FolderPicker
      home={candidate.home}
      agent={candidate.agent}
      ai={ai.name || cliName(candidate.agent)}
      computer={candidate.hostName}
      bind:workspace={() => ais[key]?.workspace ?? '', (path) => setWorkspace(candidate, path)}
    />
    <label class="field">
      <span>
        {t('groups.create.ai.name').replace('{ai}', () => cliName(candidate.agent))}
      </span>
      <input
        id={`${uid}-name-${key}`}
        class="input"
        bind:value={ai.name}
        required
        pattern=".*\S.*"
        maxlength="40"
        disabled={Boolean(outcome)}
      />
    </label>
    <FollowSwitch
      bind:follow={ai.follow}
      defaults={defaultsOf(candidate.home, candidate.agent)}
      models={listedModels(candidate.home, candidate.agent) ?? []}
      disabled={Boolean(outcome)}
      onchange={(on) => {
        if (!on) ai.draft = draftOf(defaultsOf(candidate.home, candidate.agent));
      }}
    />
    {#if !ai.follow}
      <div class="ai-custom">
        <ModelFields
          bind:draft={ai.draft}
          models={listedModels(candidate.home, candidate.agent) ?? []}
          suggest
          disabled={Boolean(outcome)}
        />
        <ProfileFields
          bind:draft={ai.draft}
          skills={false}
          share={secretary !== key}
          disabled={Boolean(outcome)}
        />
      </div>
    {/if}
    <label class="check">
      <input
        type="radio"
        name={`${uid}-secretary`}
        checked={secretary === key}
        disabled={Boolean(outcome)}
        onchange={() => (secretary = key)}
      />
      <span>
        {t('groups.create.ai.secretary').replace(
          '{ai}',
          () => ai.name.trim() || cliName(candidate.agent),
        )}
      </span>
    </label>
  </div>
{/snippet}

<dialog
  bind:this={dialog}
  class="dlg wide"
  aria-labelledby={`${uid}-title`}
  onclose={() => (open = false)}
>
  <form onsubmit={submit}>
    <header>
      <h2 id={`${uid}-title`}>{t('groups.new')}</h2>
      <p class="lead">{t('groups.create.lead')}</p>
    </header>

    <div class="two">
      <label class="field">
        <span>{t('groups.create.name')}</span>
        <!-- The pattern asks for one character that is no space. -->
        <input
          class="input"
          bind:value={name}
          required
          pattern=".*\S.*"
          maxlength="80"
          disabled={Boolean(outcome)}
        />
      </label>
      <label class="field">
        <span>{t('groups.create.member')}</span>
        <input
          class="input"
          bind:value={member}
          required
          pattern=".*\S.*"
          maxlength="40"
          disabled={Boolean(outcome)}
        />
      </label>
    </div>
    {#if owned.length > 1}
      <label class="field">
        <span id={`${uid}-home`}>{t('groups.create.home')}</span>
        <select
          class="input"
          aria-labelledby={`${uid}-home`}
          bind:value={chosen}
          disabled={Boolean(outcome)}
        >
          {#each owned as home (home)}
            <option value={home}>{home.name}</option>
          {/each}
        </select>
      </label>
    {/if}

    <fieldset class="part">
      <legend class="sec-title">{t('groups.create.people')} · {known.length}</legend>
      {#if known.length}<p class="hint">{t('groups.create.people.lead')}</p>{/if}
      {#each known as person (person.user)}
        {@const said = outcome?.words[person.user]}
        <label class="pick-row">
          <Avatar id={person.user} name={person.name} />
          <span class="grow">
            <b>{person.name}</b>
            {#if said}<small class:bad={said.bad}>{said.text}</small>{/if}
          </span>
          <input type="checkbox" bind:checked={people[person.user]} disabled={Boolean(outcome)} />
        </label>
      {:else}
        <p class="hint">{t('groups.create.people.none')}</p>
      {/each}
      <p class="hint">{t('groups.create.people.hint')}</p>
      <div class="code-pick">
        <label class="check">
          <input type="checkbox" bind:checked={coded} disabled={Boolean(outcome)} />
          <span>{t('groups.create.code')}</span>
        </label>
        {#if coded && !outcome?.code}
          <fieldset
            class="seg"
            style:--at={(lifetimes as readonly number[]).indexOf(hours)}
            disabled={Boolean(outcome)}
          >
            <legend class="sr">{t('people.code.hours')}</legend>
            {#each lifetimes as each (each)}
              <label>
                <input type="radio" name={`${uid}-hours`} value={each} bind:group={hours} />
                <span>{t(`people.code.hours.${each}`)}</span>
              </label>
            {/each}
          </fieldset>
        {/if}
      </div>
    </fieldset>

    <fieldset class="part">
      <legend class="sec-title">
        {t('groups.create.ais')} · {candidates.length + extras.length + copies.length}
      </legend>
      {#if workingCount < 1}
        <p class="hint three-ais">{t('groups.create.ais.need')}</p>
      {/if}
      {#if noSecretary}
        <p class="hint warn" role="status">{t('groups.create.ais.nosec')}</p>
      {/if}
      {#each candidates as candidate, at (candidate.key)}
        {@const why = unavailable(candidate)}
        {@const ai = ais[candidate.key]}
        {@const said = outcome?.words[candidate.key]}
        {@const label = cliName(candidate.agent)}
        {@const family = copiesOf(candidate.key)}
        {@const checkId = `${uid}-pick-${candidate.key}`}
        <!-- The head of a CLI is one row: who it is, "+ Add" for another instance of it, and its
             tick. The label names the tick and leaves the button out of the tick's name. -->
        <div class="ai" class:on={ai}>
          <div class="pick-row ai-head" class:dim={why}>
            <label class="who" for={checkId}>
              <Avatar id={candidate.key} name={label} cli={candidate.agent} />
              <span class="grow">
                <b>{label}</b>
                <small>
                  {candidate.hostName}{#if why ?? said}{' '}·
                    <span class:bad={said?.bad}>{why ?? said?.text}</span>{/if}
                </small>
              </span>
            </label>
            {#if !why}
              <button
                id={`${uid}-copy-add-${candidate.key}`}
                type="button"
                class="btn btn-sm btn-ghost add"
                aria-label={t('groups.create.copy.addOf')
                  .replace('{cli}', () => label)
                  .replace('{computer}', () => candidate.hostName)}
                disabled={Boolean(outcome)}
                onclick={() => void addCopy(candidate)}
              >
                <Icon name="plus" sm />{t('groups.create.copy.add')}
              </button>
            {/if}
            <input
              id={checkId}
              type="checkbox"
              checked={Boolean(ai)}
              disabled={Boolean(why || outcome)}
              onchange={(event) => tick(candidate, event.currentTarget.checked)}
            />
          </div>
          {#if ai}{@render managed(candidate, ai)}{/if}
        </div>
        <!-- Another instance of the CLI above: its own name, folder and settings, joined to the
             first by a thread down the column of the pictures. -->
        {#each family as copy (copy.key)}
          {@const twin = ais[copy.key]}
          {@const twinSaid = outcome?.words[copy.key]}
          {@const display = twin.name.trim() || label}
          <div class="ai on copy" role="group" aria-labelledby={`${uid}-copy-title-${copy.key}`}>
            <div class="pick-row">
              <Avatar id={copy.key} name={label} cli={copy.agent} />
              <span class="grow">
                <b id={`${uid}-copy-title-${copy.key}`}>{display}</b>
                <small>
                  {label} · {copy.hostName}{#if twinSaid}{' '}·
                    <span class:bad={twinSaid.bad}>{twinSaid.text}</span>{/if}
                </small>
              </span>
              <button
                type="button"
                class="icon-btn drop"
                aria-label={t('groups.create.ext.remove').replace('{ai}', () => display)}
                disabled={Boolean(outcome)}
                onclick={() => void removeCopy(copy)}
              >
                <Icon name="x" sm />
              </button>
            </div>
            {@render managed(copy, twin)}
          </div>
        {/each}
        <!-- Under the last CLI of a computer, once, when more of the chosen AIs are on it than it
             runs at once: they all join, and take turns. -->
        {#if candidates[at + 1]?.home !== candidate.home}
          {@const max = turnsOn(candidate.home)}
          {#if max !== undefined}
            <p class="hint turns">
              <Icon name="clock" sm />{t('groups.create.turns')
                .replace('{computer}', () => candidate.hostName)
                .replace('{max}', () => String(max))}
            </p>
          {/if}
        {/if}
      {/each}
      {#each extras as extra (extra.key)}
        {@const ai = ais[extra.key]}
        {@const said = outcome?.words[extra.key]}
        {@const display = ai.name.trim() || cliName('external')}
        <div class="ai on" role="group" aria-labelledby={`${uid}-ext-title-${extra.key}`}>
          <div class="pick-row">
            <Avatar id={extra.key} name={cliName('external')} cli="external" />
            <span class="grow">
              <b id={`${uid}-ext-title-${extra.key}`}>{display}</b>
              <small>
                {t('external.agent')} · {extra.hostName}{#if said}{' '}·
                  <span class:bad={said.bad}>{said.text}</span>{/if}
              </small>
            </span>
            <button
              type="button"
              class="icon-btn"
              aria-label={t('groups.create.ext.remove').replace('{ai}', () => display)}
              disabled={Boolean(outcome)}
              onclick={() => void removeExternal(extra)}
            >
              <Icon name="x" />
            </button>
          </div>
          <div class="ai-fields">
            <FolderPicker
              home={extra.home}
              agent="external"
              ai={display}
              computer={extra.hostName}
              bind:workspace={
                () => ais[extra.key]?.workspace ?? '', (path) => setWorkspace(extra, path)
              }
            />
            <label class="field">
              <span>
                {t('groups.create.ai.name').replace('{ai}', () => cliName('external'))}
              </span>
              <input
                id={`${uid}-ext-name-${extra.key}`}
                class="input"
                bind:value={ai.name}
                required
                pattern=".*\S.*"
                maxlength="40"
                disabled={Boolean(outcome)}
              />
            </label>
            <Mount
              at="group.create.ai"
              props={{
                candidate: extra,
                get draft() {
                  return ai.draft;
                },
                set draft(value) {
                  ai.draft = value;
                },
              }}
            />
            <p class="hint">{t('groups.create.ext.note')}</p>
          </div>
        </div>
      {/each}
      {#if !candidates.length && !extras.length}
        <p class="hint">{t('groups.create.ais.none')}</p>
      {/if}
      {#if externalSlots.length}
        <div class="ext-add">
          {#each externalSlots as slot (slot.device)}
            {@const away = !slot.home.ctl}
            {@const label =
              externalSlots.length === 1
                ? t('groups.create.ext.add')
                : t('groups.create.ext.addOn').replace('{computer}', () => slot.hostName)}
            <button
              id={`${uid}-ext-add-${slot.device}`}
              type="button"
              class="btn btn-sm btn-ghost"
              disabled={away || Boolean(outcome)}
              title={away ? t('member.join.away') : undefined}
              aria-describedby={away ? `${uid}-ext-away` : undefined}
              onclick={() => void addExternal(slot)}
            >
              <Icon name="plus" sm />{label}
            </button>
          {/each}
        </div>
        {#if externalSlots.some((slot) => !slot.home.ctl)}
          <p id={`${uid}-ext-away`} class="hint">{t('member.join.away')}</p>
        {/if}
        <p class="hint">{t('groups.create.ext.hint')}</p>
      {/if}
    </fieldset>

    <!-- The shared repository of a group across computers: an inset that comes with the second
         computer, naming the computers it joins. The first time it says why and what goes in it;
         after that, one line under the field. -->
    {#if cross}
      {@const guide = crossGuide.value === 'new'}
      {@const whyId = `${uid}-repo-why`}
      {@const unsetId = `${uid}-repo-unset`}
      <section class="repo" aria-labelledby={`${uid}-repo`}>
        <div class="repo-head">
          <label id={`${uid}-repo`} class="repo-title" for={`${uid}-repo-in`}>
            <Icon name="fork" sm /><span>{t('groups.create.repo')}</span>
          </label>
          <ul class="spans" aria-label={t('groups.create.repo.computers')}>
            {#each spanned as computer (computer.device)}
              <li><Icon name="pc" sm /><span>{computer.name}</span></li>
            {/each}
          </ul>
        </div>
        {#if guide}
          {@const [before, after] = split(t('groups.create.repo.guide'), '{example}')}
          <p id={whyId} class="repo-why">{before}<code>{repoExample}</code>{after}</p>
        {/if}
        <input
          id={`${uid}-repo-in`}
          class="input"
          bind:value={repo}
          maxlength="300"
          placeholder={repoExample}
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          aria-describedby={heard && !repo.trim() ? `${whyId} ${unsetId}` : whyId}
          disabled={Boolean(outcome)}
        />
        {#if !guide}<p id={whyId} class="hint">{t('groups.create.repo.hint')}</p>{/if}
        <!-- A live region is in the page before it speaks: it mounts empty with the inset and
             takes its words a moment later, so that screen readers announce them. -->
        <p id={unsetId} class="hint warn" role="status">
          {#if heard && !repo.trim()}{t('groups.create.repo.unset')}{/if}
        </p>
      </section>
    {/if}

    {#if failed}<Failure code={failed} />{/if}
    {#if clashing}<p class="hint bad" role="alert">{t('groups.create.names')}</p>{/if}
    <!-- Not when everyone was added and only the code was refused: that is said on its own. -->
    {#if outcome && !outcome.code && !outcome.codeFailed && !outcome.repoFailed}
      <p class="hint warn" role="status">{t('groups.create.partly')}</p>
    {/if}
    {#if outcome?.repoFailed}
      <p class="hint warn" role="status">{t('groups.create.repo.failed')}</p>
      <Failure code={outcome.repoFailed} />
    {/if}
    <!-- The code that was made, or why not, beside the button the person just pressed. -->
    {#if outcome?.code || outcome?.codeFailed}
      <div class="made" bind:this={made}>
        {#if outcome.code}
          <CodeCard code={outcome.code} group={name.trim()} />
        {:else}
          <Failure code={outcome.codeFailed!} />
        {/if}
      </div>
    {/if}
    <footer class="row">
      {#if submitWhy}
        <p id={`${uid}-why`} class="hint grow">{submitWhy}</p>
      {:else}
        <span class="grow"></span>
      {/if}
      {#if !outcome}
        <button type="button" class="btn btn-ghost" onclick={() => dialog.close()}>
          {t('groups.create.cancel')}
        </button>
      {/if}
      <button
        class="btn btn-primary"
        disabled={busy || !owned.length || !ready}
        aria-describedby={submitWhy ? `${uid}-why` : undefined}
      >
        {t(outcome ? 'groups.create.open' : 'groups.create.submit')}
      </button>
    </footer>
  </form>
</dialog>

<style>
  dialog {
    overflow: auto;
  }
  @media (min-width: 768px) {
    dialog {
      --top: clamp(16px, 8dvh - 40px, 56px);
      margin-top: var(--top);
      max-height: calc(100dvh - 2 * var(--top));
    }
  }
  .lead {
    margin-top: 4px;
    color: var(--text-2);
    font-size: var(--fs-ui);
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: var(--sp-4);
  }
  .part {
    display: grid;
    gap: 0;
    --av: 32px;
  }
  .part legend {
    margin-bottom: var(--sp-1);
  }
  .part > .hint {
    margin-top: var(--sp-1);
  }
  .three-ais {
    margin-bottom: var(--sp-3);
  }
  .three-ais:has(+ .warn) {
    margin-bottom: var(--sp-1);
  }
  .part > .warn {
    margin-bottom: var(--sp-3);
  }
  div.pick-row {
    cursor: default;
  }
  .ai + .ext-add {
    border-top: 1px solid var(--line);
    padding-top: var(--sp-2);
  }
  .ext-add {
    display: flex;
    flex-wrap: wrap;
    gap: var(--sp-2);
    margin-top: var(--sp-2);
  }
  .pick-row input {
    margin: 0 4px 0 0;
  }
  /* The head of a CLI: its label (picture and words) takes the press and the width, then "+ Add"
     and the tick. A name keeps one line, so that the picture stays where the thread meets it. */
  .who {
    display: flex;
    flex: 1;
    align-items: center;
    align-self: stretch;
    gap: var(--sp-3);
    min-width: 0;
    cursor: pointer;
  }
  .pick-row .grow {
    min-width: 0;
  }
  .pick-row b {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* "+ Add" is a quiet word beside the tick, not a second button bar: ghost, and once the group
     exists only the word stays, faded. */
  .add {
    gap: 4px;
    padding-inline: 8px 10px;
  }
  .add[disabled] {
    background: none;
    opacity: 0.6;
  }
  /* More AIs on a computer than it runs at once: a neutral line under its CLIs, in the column of
     their words, with the clock. It informs and blocks nothing. */
  .turns {
    padding: 0 var(--sp-1) var(--sp-3) calc(var(--av) + var(--sp-3) + var(--sp-1));
    animation: appear var(--dur-2) var(--ease-out);
  }
  .turns + .ai {
    border-top: 1px solid var(--line);
  }
  @media (max-width: 480px) {
    .turns {
      padding-left: var(--sp-1);
    }
  }
  /* A row that cannot be ticked fades its person or AI; the reason beside it stays in full. */
  .pick-row.dim,
  .pick-row.dim .who {
    cursor: not-allowed;
  }
  .pick-row.dim b,
  .pick-row.dim :global(.av) {
    opacity: 0.55;
  }
  .ai {
    position: relative;
    isolation: isolate;
  }
  .ai + .ai:not(.copy) {
    border-top: 1px solid var(--line);
  }
  /* Another instance of a CLI arrives under the one it came from, and a 2 px thread runs down
     the column of the pictures from the first to the last, behind them, through the empty
     margin beside the fields. It draws itself downward as the instance arrives. */
  .copy {
    animation:
      rise var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .copy::before,
  .ai:has(+ .copy)::after {
    content: '';
    position: absolute;
    z-index: -1;
    left: calc(var(--sp-1) + var(--av) / 2 - 1px);
    width: 2px;
    border-radius: 1px;
    background: var(--line);
    transform-origin: top;
    animation: thread var(--dur-3) var(--ease-out) backwards;
  }
  .copy::before {
    top: 0;
    height: 26px;
    animation-delay: var(--dur-1);
  }
  .ai:has(+ .copy)::after {
    top: 24px;
    bottom: 0;
  }
  @keyframes thread {
    from {
      transform: scaleY(0);
    }
  }
  /* The remove button of an instance stands where the tick of its first stands. */
  .drop {
    margin-right: -5px;
  }
  .ai-fields {
    display: grid;
    gap: var(--sp-3);
    padding: 0 var(--sp-1) var(--sp-3) calc(var(--av) + var(--sp-3) + var(--sp-1));
    animation:
      rise var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  /* On a phone the fields take the whole width, so there is no margin for the thread: the
     instances keep together by having no hairline between them. */
  @media (max-width: 480px) {
    .ai-fields {
      padding-left: var(--sp-1);
    }
    .copy::before,
    .ai:has(+ .copy)::after {
      display: none;
    }
  }
  /* The shared repository: an inset on the second surface that comes with the second
     computer, the computers it joins as pills on its head. */
  .repo {
    display: grid;
    gap: var(--sp-2);
    padding: var(--sp-3) var(--sp-4) var(--sp-4);
    border-radius: var(--r-lg);
    background: var(--surface-2);
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .repo-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--sp-2) var(--sp-3);
    min-height: 28px;
  }
  .repo-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--fs-ui);
    font-weight: 500;
  }
  .repo-title :global(.i) {
    color: var(--text-3);
  }
  .spans {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-1) 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    color: var(--text-2);
    font-size: var(--fs-xs);
  }
  /* Each computer a pill on the card colour; a short line joins one to the next. */
  .spans li {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 24px;
    padding: 0 9px 0 7px;
    border-radius: var(--r-full);
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--line);
    animation: land var(--dur-4) var(--spring) backwards;
  }
  .spans li :global(.i) {
    width: 14px;
    height: 14px;
    color: var(--text-3);
  }
  .spans li + li::before {
    content: '';
    position: absolute;
    right: calc(100% + 3px);
    width: 12px;
    height: 1px;
    background: var(--line-strong);
  }
  .repo-why {
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.6;
    text-wrap: pretty;
  }
  .repo-why code {
    padding: 1px 5px;
    border-radius: var(--r-sm);
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--line);
    font-family: var(--font-mono);
    font-size: 0.92em;
    overflow-wrap: anywhere;
  }
  /* The empty live region takes no room: its gap is taken back. */
  .repo .warn:empty {
    margin-top: calc(-1 * var(--sp-2));
  }
  .repo .input {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .bad {
    color: var(--danger);
  }
  .warn {
    color: var(--dawn-text);
  }
  .code-pick {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-2) var(--sp-4);
    min-height: 44px;
    margin-top: var(--sp-2);
  }
  /* Clear of the sticky footer: 69 px, 77 px on touch. */
  .made {
    margin-top: var(--sp-2);
    scroll-margin-bottom: 96px;
  }
  .code-pick .seg {
    animation:
      rise var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--sp-2);
    font-size: var(--fs-sm);
    cursor: pointer;
  }
  .ai-custom {
    display: grid;
    gap: var(--sp-3);
    animation: -global-appear var(--dur-2) var(--ease-out);
  }
  footer .hint {
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
</style>
