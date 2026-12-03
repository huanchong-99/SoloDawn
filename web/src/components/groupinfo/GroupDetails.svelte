<script lang="ts">
  import { Editing, setGroup } from '../../lib/groupinfo.svelte';
  import { homes, type Group } from '../../lib/groups.svelte';
  import { groupSet } from '../../lib/groupset';
  import { isAdmin } from '../../lib/members';
  import { t } from '../../lib/prefs.svelte';
  import { hostHomeOf } from '../../lib/terminal.svelte';
  import { listedModels } from '../model/model';
  import EditButton from './EditButton.svelte';
  import EditField from './EditField.svelte';
  import EditGroup from './EditGroup.svelte';
  import SecretaryWarning from './SecretaryWarning.svelte';
  import { homeOwner, secretaryCandidates } from './trust';

  /** The group's name and secretary, which an admin changes where they are shown (commands.md
   *  1.1 `group set`), its home, and the dialog of the rest of its settings. "Group details" of
   *  the member panel moves focus here. */
  let { group }: { group: Group } = $props();
  const uid = $props.id();
  const nameId = `${uid}-name`;
  const secretaryId = `${uid}-secretary`;
  const effortId = `${uid}-secretary-effort`;
  const repoId = `${uid}-repo`;
  let dialog = $state(false);
  const editing = new Editing();
  const owner = $derived(homeOwner(group));
  const ownerName = $derived(
    owner ? (group.personName(owner) ?? owner) : t('groupinfo.home.unknown'),
  );
  const info = $derived(group.info);
  const admin = $derived(isAdmin(group));
  const secretary = $derived(info?.secretary ? group.member(info.secretary) : undefined);
  /** The levels the secretary's model lists: with the way back to its own default once a level
   *  is set, and a set level the model no longer lists, so that the choice shows it. */
  const efforts = $derived.by(() => {
    if (secretary?.kind !== 'ai') return [];
    const models = listedModels(hostHomeOf(homes, secretary.host), secretary.cli);
    const model = models?.find((each) => each.model === (secretary.model || 'default'));
    const listed = model?.efforts ?? [];
    if (!listed.length) return [];
    const set = info?.secretary_effort ?? '';
    const values = set && !listed.includes(set) ? [...listed, set] : listed;
    const options = values.map((effort) => ({ value: effort, label: effort }));
    return set
      ? [{ value: '', label: t('groupinfo.secretary_effort.unset') }, ...options]
      : options;
  });
  const candidates = $derived(
    secretaryCandidates(group).map((ai) => ({ value: ai.id, label: ai.name })),
  );
  const people = $derived(
    group.members.filter((member) => member.kind === 'human').map((member) => member.user),
  );
  const close = () => void editing.close();
  const saveRepo = (value: string) => {
    const repo = value.trim();
    return repo === (info?.repo ?? '') ? Promise.resolve('') : groupSet(group, { repo });
  };
</script>

<section class="group-details field" aria-labelledby={`${uid}-title`} tabindex="-1">
  <h2 class="sec-title" id={`${uid}-title`}>{t('groupinfo.details')}</h2>
  <dl class="kv">
    {#if info}
      <dt>{t('groupinfo.name')}</dt>
      <dd>
        {#if editing.id === nameId}
          <EditField
            fields={[{ label: t('groupinfo.name'), value: info.name, maxlength: 80 }]}
            save={([name]) => setGroup(group, { name: name.trim() })}
            onclose={close}
          />
        {:else}
          <span class="value">
            <span class="grow">{info.name}</span>
            {#if admin}
              <EditButton
                id={nameId}
                label={t('groupinfo.name.edit')}
                {editing}
                disabled={!group.home.ctl}
              />
            {/if}
          </span>
        {/if}
      </dd>
      {#if secretary?.kind === 'ai' || (admin && candidates.length)}
        <dt>{t('groupinfo.secretary')}</dt>
        <dd>
          {#if editing.id === secretaryId}
            <EditField
              fields={[
                {
                  label: t('groupinfo.secretary'),
                  value: secretary?.id ?? '',
                  options: candidates,
                  placeholder: t('groupinfo.secretary.choose'),
                },
              ]}
              reasons={{ conflict: t('groupinfo.secretary.conflict') }}
              save={([id]) => setGroup(group, { secretary: id })}
              onclose={close}
            />
          {:else}
            <span class="value">
              <span class="grow">{secretary?.name ?? t('groupinfo.secretary.none')}</span>
              {#if admin && candidates.length}
                <EditButton
                  id={secretaryId}
                  label={t('groupinfo.secretary.edit')}
                  {editing}
                  disabled={!group.home.ctl}
                />
              {/if}
            </span>
          {/if}
        </dd>
      {/if}
      {#if secretary?.kind === 'ai'}
        <dt>{t('groupinfo.secretary_effort')}</dt>
        <dd>
          {#if editing.id === effortId}
            <EditField
              fields={[
                {
                  label: t('groupinfo.secretary_effort'),
                  value: info.secretary_effort ?? '',
                  maxlength: 40,
                  allowEmpty: true,
                  ...(efforts.length ? { options: efforts } : {}),
                  placeholder: t('groupinfo.secretary_effort.unset'),
                },
              ]}
              save={([effort]) => setGroup(group, { secretary_effort: effort.trim() })}
              onclose={close}
            />
          {:else}
            <span class="value">
              <span class="grow" class:muted={!info.secretary_effort}>
                {info.secretary_effort || t('groupinfo.secretary_effort.unset')}
              </span>
              {#if admin}
                <EditButton
                  id={effortId}
                  label={t('groupinfo.secretary_effort.edit')}
                  {editing}
                  disabled={!group.home.ctl}
                />
              {/if}
            </span>
            <small class="hint effort-hint">{t('groupinfo.secretary_effort.hint')}</small>
          {/if}
        </dd>
      {/if}
      <dt>{t('groupinfo.repo')}</dt>
      <dd>
        {#if editing.id === repoId}
          <EditField
            fields={[
              {
                label: t('groupinfo.repo'),
                value: info.repo ?? '',
                maxlength: 300,
                allowEmpty: true,
              },
            ]}
            save={([repo]) => saveRepo(repo)}
            onclose={close}
          />
        {:else}
          <span class="value">
            <span class="grow" class:muted={!info.repo}>
              {info.repo || t('groupinfo.repo.unset')}
            </span>
            {#if admin}
              <EditButton
                id={repoId}
                label={t('groupinfo.repo.edit')}
                {editing}
                disabled={!group.home.ctl}
              />
            {/if}
          </span>
        {/if}
      </dd>
    {/if}
    {#if group.home.name}
      <dt>{t('groupinfo.home')}</dt>
      <dd>{group.home.name}</dd>
    {/if}
    <dt>{t('groupinfo.home.owner')}</dt>
    <dd>{ownerName}</dd>
  </dl>
  {#if !group.home.owner}<p class="hint">{t('groupinfo.home.foreign')}</p>{/if}
  {#if secretary?.kind === 'ai'}
    <SecretaryWarning account={secretary.account} owner={secretary.user} {people} />
  {/if}
  {#if info}
    {#if admin}
      <button
        type="button"
        class="btn btn-sm"
        disabled={!group.home.ctl}
        onclick={() => (dialog = true)}
      >
        {t('groupinfo.edit')}
      </button>
    {/if}
    {#if dialog}<EditGroup {group} {info} onclose={() => (dialog = false)} />{/if}
  {/if}
</section>

<style>
  .group-details {
    position: relative;
    isolation: isolate;
    display: flex;
    flex-direction: column;
    gap: var(--sp-2);
    padding: var(--sp-4) var(--sp-4) 14px;
    border-top: 1px solid var(--line);
  }
  /* The ring of keyboard focus stays inside the column, which cuts what is past its edges. */
  .group-details:focus-visible {
    outline-offset: -2px;
  }
  /* A tint that the member panel lets fade away when it has brought the reader here. */
  .group-details::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    background: var(--sky-soft);
    opacity: 0;
  }
  /* A value and the button that changes it share the line. */
  .value {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
  }
  /* What the level is for, under it: the secretary keeps its own default when @-mentioned. */
  .effort-hint {
    display: block;
    margin-top: 2px;
  }
  .grow {
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
