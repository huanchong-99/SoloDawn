<script lang="ts">
  import { untrack } from 'svelte';
  import { homes, type Group } from '../../lib/groups.svelte';
  import {
    candidatesOf,
    canMakeSecretary,
    groupWorkspace,
    hasHostAgent,
    joinError,
    joinGroup,
    nameClash,
    selectableCandidates,
    suggestedName,
    type Candidate,
    type NewAI,
    type Refusal,
  } from '../../lib/members';
  import type { Points } from '../../lib/mounts.svelte';
  import { nodes } from '../../lib/nodes.svelte';
  import { accountLabel, cliName } from '../../lib/onboard.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';
  import FollowSwitch from '../defaults/FollowSwitch.svelte';
  import { defaultsOf, draftOf } from '../defaults/defaults';
  import SecretaryWarning from '../groupinfo/SecretaryWarning.svelte';
  import Mount from '../Mount.svelte';
  import { listedModels } from '../model/model';
  import ProfileFields from '../profile/ProfileFields.svelte';
  import FolderPicker from './FolderPicker.svelte';
  import { newDraft, tooLong } from '../profile/profile';

  /** The dialog that adds a registered AI from one of the owner's computers to the group, in a
   *  folder of that computer (contracts/commands.md section 2, `host.join`). */
  let {
    group,
    open = $bindable(false),
    onjoined,
  }: {
    group: Group;
    open?: boolean;
    onjoined?: (event: Points['member.joined']) => void;
  } = $props();
  const uid = $props.id();

  const owned = $derived(homes.filter((home) => home.owner && home.ctl));
  const loading = $derived(owned.some((home) => !nodes.infos.has(home)));
  const people = $derived(
    group.members.filter((member) => member.kind === 'human').map((member) => member.user),
  );

  let dialog: HTMLDialogElement;
  let name = $state('');
  let customName = $state(false);
  let secretary = $state(false);
  let busy = $state(false);
  let failed = $state.raw<Refusal>();
  let taken = $state(false);
  let draft = $state(newDraft());
  let follow = $state(false);
  let workspace = $state('');
  let customWorkspace = $state(false);

  const candidates = $derived(candidatesOf(group, owned, nodes.infos));
  const selectable = $derived(selectableCandidates(candidates));
  let chosen = $state.raw<Candidate>();
  const canSecretary = $derived(chosen?.agent !== 'external' && canMakeSecretary(group));
  const chosenDefaults = $derived(chosen ? defaultsOf(chosen.home, chosen.agent) : undefined);
  const chosenModels = $derived(chosen ? (listedModels(chosen.home, chosen.agent) ?? []) : []);
  const isSecond = $derived(
    Boolean(
      chosen && chosen.agent !== 'external' && hasHostAgent(group, chosen.device, chosen.agent),
    ),
  );
  const why = $derived.by(() => {
    if (busy || !chosen) return undefined;
    const cli = cliName(chosen.agent);
    const label = name.trim() || cli;
    if (!workspace) return t('groups.create.why.folder').replace('{ai}', () => label);
    if (!name.trim()) return t('groups.create.why.name').replace('{ai}', () => cli);
    if (!follow && tooLong(draft)) {
      return t('groups.create.why.skills').replace('{ai}', () => label);
    }
    return undefined;
  });

  function applyCandidate(candidate: Candidate) {
    chosen = candidate;
    if (candidate.agent === 'external') secretary = false;
    follow =
      candidate.agent !== 'external' && !hasHostAgent(group, candidate.device, candidate.agent);
    draft = draftOf(defaultsOf(candidate.home, candidate.agent));
    if (!customWorkspace) workspace = groupWorkspace(group, candidate.home, nodes.infos);
  }

  $effect(() => {
    if (!open) {
      if (dialog.open) dialog.close();
      return;
    }
    untrack(() => {
      chosen = undefined;
      name = '';
      customName = false;
      secretary = false;
      failed = undefined;
      taken = false;
      follow = false;
      workspace = '';
      customWorkspace = false;
      draft = newDraft();
      nodes.sync(homes, true);
    });
    if (!dialog.open) dialog.showModal();
  });

  $effect(() => {
    if (!open) return;
    nodes.sync(homes);
    if (!chosen && selectable.length) {
      const first = selectable[0];
      untrack(() => {
        applyCandidate(first);
        if (!customName) name = suggestedName(group, first.agent, secretary);
      });
    }
  });

  // Fill the group's default folder if `nodes.infos` arrives after opening before the user picks one.
  $effect(() => {
    if (!open || !chosen || customWorkspace || workspace) return;
    const fallback = groupWorkspace(group, chosen.home, nodes.infos);
    if (fallback) workspace = fallback;
  });

  function pickCandidate(candidate: Candidate) {
    if (candidate.home !== chosen?.home) customWorkspace = false;
    applyCandidate(candidate);
    if (!customName) name = suggestedName(group, candidate.agent, secretary);
  }

  function toggleFollow(on: boolean) {
    if (!on) draft.skills = chosenDefaults?.skills ?? '';
  }

  function toggleSecretary(checked: boolean) {
    secretary = checked;
    if (!customName) name = suggestedName(group, chosen?.agent, checked);
  }

  /** What the dialog sends, once an AI, its folder and a name are chosen. */
  function sendable(): NewAI | undefined {
    const candidate = chosen;
    const trimmed = name.trim();
    if (!candidate || !group.info || !trimmed || !workspace) return undefined;
    return { candidate, name: trimmed, secretary, workspace, follow, draft };
  }

  /** A computer that has gone leaves the choice to the first one left; a refusal keeps the dialog
   *  open, else it closes. */
  function settle({ candidate, name: joined }: NewAI) {
    if (failed) {
      if (failed.code === 'lost' && !candidate.home.ctl) chosen = selectable[0];
      return;
    }
    dialog.close();
    onjoined?.({ group, candidate, name: joined });
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    failed = undefined;
    const ai = sendable();
    if (!ai) return;
    // A name taken in the group is said here: the computer's `conflict` is about the folder.
    taken = nameClash([ai.name, ...group.members.map((member) => member.name)]);
    if (taken) return;
    busy = true;
    failed = await joinGroup(group.g, group.info!.home, ai);
    busy = false;
    settle(ai);
  }
</script>

<dialog
  bind:this={dialog}
  class="dlg"
  aria-labelledby={`${uid}-title`}
  onclose={() => (open = false)}
>
  <form onsubmit={submit}>
    <header>
      <h2 id={`${uid}-title`}>{t('member.join.title')}</h2>
      <p class="lead">{t('member.join.lead')}</p>
      <p class="lead seen"><Icon name="eye" sm />{t('live.added')}</p>
    </header>

    <fieldset class="field">
      <legend>{t('member.join.cli')}</legend>
      {#if candidates.length}
        <div class="choices">
          {#each candidates as candidate (candidate.key)}
            {@const external = candidate.agent === 'external'}
            {@const disabled = !selectable.includes(candidate)}
            <label class="choice" class:disabled>
              <input
                type="radio"
                name="candidate"
                checked={chosen?.key === candidate.key}
                {disabled}
                onchange={() => pickCandidate(candidate)}
              />
              <Avatar id={candidate.key} name={cliName(candidate.agent)} cli={candidate.agent} />
              <span class="grow">
                <b>{cliName(candidate.agent)} · {candidate.hostName}</b>
                <span class="sub">
                  {#if candidate.inGroup}
                    {t('member.join.joined')}
                  {:else if external}
                    {t('external.join.hint')}
                  {:else if candidate.account === null}
                    {t('member.join.unconfigured')}
                  {:else}
                    {accountLabel(
                      candidate.account,
                      candidate.agent,
                    )}{#if !candidate.loginOk}{' '}<span class="warn">
                        · {t('member.join.nologin')}
                      </span>{/if}
                  {/if}
                </span>
              </span>
            </label>
          {/each}
        </div>
      {:else}
        <p class="hint" role={loading ? 'status' : undefined}>
          {t(loading ? 'member.join.loading' : 'member.join.none')}
        </p>
      {/if}
    </fieldset>

    {#if chosen}
      <div class="field">
        <span>{t('member.folder')}</span>
        <FolderPicker
          home={chosen.home}
          agent={chosen.agent}
          ai={name.trim() || cliName(chosen.agent)}
          computer={chosen.hostName}
          {group}
          bind:workspace={
            () => workspace,
            (path) => {
              customWorkspace = true;
              workspace = path;
            }
          }
        />
      </div>
    {/if}

    <label class="field">
      <span>{t('member.join.name')}</span>
      <input
        class="input"
        bind:value={name}
        oninput={() => (customName = true)}
        required
        pattern=".*\S.*"
        maxlength="40"
      />
    </label>

    {#if chosen && chosen.agent !== 'external'}
      {@const aiLabel = cliName(chosen.agent)}
      <FollowSwitch
        bind:follow
        defaults={chosenDefaults}
        models={chosenModels}
        note={isSecond ? t('defaults.switch.second').replace('{ai}', () => aiLabel) : undefined}
        onchange={toggleFollow}
      />
    {/if}

    {#if !follow}
      <div class="custom-fields">
        <Mount
          at="member.add"
          props={{
            group,
            candidate: chosen,
            get draft() {
              return draft;
            },
            set draft(value) {
              draft = value;
            },
          }}
        />
        <ProfileFields bind:draft share={!secretary} />
      </div>
    {/if}

    {#if canSecretary}
      <div class="sec-opt">
        <label class="check">
          <input
            type="checkbox"
            checked={secretary}
            onchange={(e) => toggleSecretary(e.currentTarget.checked)}
          />
          <span>{t('member.join.secretary')}</span>
        </label>
        {#if secretary && chosen?.account}
          <SecretaryWarning account={chosen.account} owner={chosen.home.me.user} {people} />
        {/if}
        {#if group.info?.secretary}
          <p class="hint">{t('member.join.secretary.replace')}</p>
        {/if}
      </div>
    {/if}

    {#if taken}
      <p class="fail" role="alert">{t('member.join.error.conflict')}</p>
    {:else if failed}
      {@const message = joinError(failed)}
      {#if message}
        <p class="fail" role="alert">{message}</p>
      {:else}
        <Failure code={failed.code} />
      {/if}
    {/if}
    <footer class="row">
      {#if why}
        <p id={`${uid}-why`} class="hint grow">{why}</p>
      {:else}
        <span class="grow"></span>
      {/if}
      <button type="button" class="btn btn-ghost" onclick={() => dialog.close()}>
        {t('member.join.cancel')}
      </button>
      <button
        class="btn btn-primary"
        disabled={busy ||
          (!chosen && !selectable.length) ||
          !workspace ||
          !name.trim() ||
          (!follow && tooLong(draft))}
        aria-describedby={why ? `${uid}-why` : undefined}
      >
        {t('member.join.submit')}
      </button>
    </footer>
  </form>
</dialog>

<style>
  dialog {
    overflow: auto;
  }
  .lead {
    margin-top: 4px;
    color: var(--text-2);
    font-size: var(--fs-ui);
  }
  .seen {
    display: flex;
    align-items: flex-start;
    gap: 6px;
  }
  .seen :global(.i) {
    margin-top: 3px;
    color: var(--text-3);
  }
  legend {
    padding: 0;
    margin-bottom: 6px;
    font-weight: 500;
  }
  /* Each AI that can join is a radio card. */
  .choices {
    display: grid;
    gap: var(--sp-2);
    --av: 32px;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: var(--sp-3);
    min-height: 56px;
    padding: 10px 14px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    cursor: pointer;
    font-size: var(--fs-sm);
    line-height: 1.45;
    color: var(--text-2);
  }
  .choice:has(:checked) {
    border-color: var(--sky);
    background: var(--sky-soft);
    box-shadow: inset 0 0 0 0.5px var(--sky);
  }
  .choice.disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .choice b {
    display: block;
    color: var(--text);
    font-size: var(--fs-ui);
    font-weight: 500;
  }
  .sub {
    display: block;
    font-size: var(--fs-xs);
  }
  .warn {
    color: var(--dawn-text);
  }
  .sec-opt {
    display: grid;
    gap: 4px;
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--sp-2);
    font-size: var(--fs-sm);
    cursor: pointer;
  }
  .fail {
    color: var(--danger);
    font-size: var(--fs-sm);
  }
  .custom-fields {
    display: grid;
    gap: var(--sp-4);
    animation: -global-appear var(--dur-2) var(--ease-out);
  }
  footer .hint {
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
</style>
