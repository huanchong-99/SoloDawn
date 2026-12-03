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
  import { crossComputer, crossGuide, full, shareRepo } from './create';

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
  /** Whether `home` runs as many of the chosen AIs as its host may run at once. */
  const fullOf = (home: Home) => full(chosenList, home, nodes.infos.get(home)!.max_open);
  const cross = $derived(crossComputer(chosenList));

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
    else delete ais[candidate.key];
    secretary = secretaryOf(Object.keys(ais), secretary, isExternalKey);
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
        {t('groups.create.ais')} · {candidates.length + extras.length}
      </legend>
      {#if workingCount < 2}
        <p class="hint three-ais">{t('groups.create.ais.need')}</p>
      {/if}
      {#if noSecretary}
        <p class="hint warn" role="status">{t('groups.create.ais.nosec')}</p>
      {/if}
      {#each candidates as candidate (candidate.key)}
        {@const why = unavailable(candidate)}
        {@const ai = ais[candidate.key]}
        {@const said = outcome?.words[candidate.key]}
        {@const busyHere = fullOf(candidate.home)}
        {@const label = cliName(candidate.agent)}
        <div class="ai" class:on={ai}>
          <label class="pick-row" class:dim={why || (busyHere && !ai)}>
            <Avatar id={candidate.key} name={label} cli={candidate.agent} />
            <span class="grow">
              <b>{label}</b>
              <small>
                {candidate.hostName}{#if why ?? said}{' '}·
                  <span class:bad={said?.bad}>{why ?? said?.text}</span>{/if}
              </small>
            </span>
            <input
              type="checkbox"
              checked={Boolean(ai)}
              disabled={Boolean(why || outcome || (busyHere && !ai))}
              aria-describedby={busyHere && !ai ? `${uid}-full-${candidate.key}` : undefined}
              onchange={(event) => tick(candidate, event.currentTarget.checked)}
            />
          </label>
          <!-- design-pass: "+ Add" beside a computer's CLI, for another instance of it. -->
          <button
            id={`${uid}-copy-add-${candidate.key}`}
            type="button"
            class="btn btn-sm btn-ghost"
            aria-label={t('groups.create.copy.addOf')
              .replace('{cli}', () => label)
              .replace('{computer}', () => candidate.hostName)}
            aria-describedby={busyHere ? `${uid}-full-${candidate.key}` : undefined}
            disabled={Boolean(why || outcome || busyHere)}
            onclick={() => void addCopy(candidate)}
          >
            <Icon name="plus" sm />{t('groups.create.copy.add')}
          </button>
          {#if busyHere && !why}
            <!-- design-pass: why no further AI fits on this computer. -->
            <p id={`${uid}-full-${candidate.key}`} class="hint">
              {t('groups.create.full')
                .replace('{computer}', () => candidate.hostName)
                .replace('{max}', () => String(nodes.infos.get(candidate.home)!.max_open))}
            </p>
          {/if}
          {#if ai}{@render managed(candidate, ai)}{/if}
        </div>
        {#each copies.filter((copy) => copy.base === candidate.key) as copy (copy.key)}
          {@const twin = ais[copy.key]}
          {@const twinSaid = outcome?.words[copy.key]}
          {@const display = twin.name.trim() || label}
          <!-- design-pass: another instance of the CLI above, with its own fields. -->
          <div class="ai on" role="group" aria-labelledby={`${uid}-copy-title-${copy.key}`}>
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
                class="icon-btn"
                aria-label={t('groups.create.ext.remove').replace('{ai}', () => display)}
                disabled={Boolean(outcome)}
                onclick={() => void removeCopy(copy)}
              >
                <Icon name="x" />
              </button>
            </div>
            {@render managed(copy, twin)}
          </div>
        {/each}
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

    {#if cross}
      <!-- design-pass: the shared repository of a group across computers, with what goes in it. -->
      <label class="field">
        <span>{t('groups.create.repo')}</span>
        <input
          class="input"
          bind:value={repo}
          maxlength="300"
          placeholder="https://github.com/<you>/<project>"
          aria-describedby={`${uid}-repo-why`}
          disabled={Boolean(outcome)}
        />
      </label>
      <p id={`${uid}-repo-why`} class="hint">
        {t(crossGuide.value === 'new' ? 'groups.create.repo.guide' : 'groups.create.repo.hint')}
      </p>
      {#if !repo.trim()}
        <p class="hint warn" role="status">{t('groups.create.repo.unset')}</p>
      {/if}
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
  /* A row that cannot be ticked fades its person or AI; the reason beside it stays in full. */
  .pick-row.dim {
    cursor: not-allowed;
  }
  .pick-row.dim b,
  .pick-row.dim :global(.av) {
    opacity: 0.55;
  }
  .ai + .ai {
    border-top: 1px solid var(--line);
  }
  .ai-fields {
    display: grid;
    gap: var(--sp-3);
    padding: 0 var(--sp-1) var(--sp-3) calc(var(--av) + var(--sp-3) + var(--sp-1));
    animation:
      rise var(--dur-2) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  @media (max-width: 480px) {
    .ai-fields {
      padding-left: var(--sp-1);
    }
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
