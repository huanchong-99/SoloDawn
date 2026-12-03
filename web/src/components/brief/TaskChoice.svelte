<script lang="ts" module>
  import type { Draft } from '../../lib/members';
  import type { Choice } from '../../lib/secretary';

  /** A task's choice while the person changes it: the model picker's draft and the review method. */
  export type TaskDraft = Draft & Pick<Choice, 'check'>;
</script>

<script lang="ts">
  import { homes, type Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { checks, needsConsent } from '../../lib/secretary';
  import { hostHomeOf } from '../../lib/terminal.svelte';
  import ModelFields from '../model/ModelFields.svelte';
  import { listedModels } from '../model/model';

  /** The model, thinking level and review method the secretary chose for one task of a brief, and
   *  why; `draft`, once the person has changed them. While `editing`, the person changes them
   *  here, choosing from what the CLI of the task's AI lists on its computer. */
  let {
    group,
    title,
    assignee,
    why,
    choice,
    draft = $bindable(),
    editing = false,
    disabled = false,
    ontoggle,
  }: {
    group: Group;
    title: string;
    assignee: string;
    why: string | undefined;
    choice: Choice;
    draft?: TaskDraft;
    editing?: boolean;
    disabled?: boolean;
    /** Opens or closes the editor; none when the person may not change the task. */
    ontoggle?: () => void;
  } = $props();
  const uid = $props.id();

  const ai = $derived(group.member(assignee));
  const models = $derived(
    ai?.kind === 'ai' ? listedModels(hostHomeOf(homes, ai.host), ai.cli) : undefined,
  );
  const shown = $derived(draft ?? choice);
  const modelName = $derived(
    models?.find((model) => model.model === shown.model)?.name || shown.model || t('model.default'),
  );
  const known = (check: string): check is (typeof checks)[number] =>
    (checks as readonly string[]).includes(check);
  const checkName = (check: string) => (known(check) ? t(`brief.check.${check}`) : check);
</script>

<!-- design-pass: the secretary's settings of one task, its reason and the consent mark; and,
     while the person changes them, the model picker and the review method beside it. -->
<div class="choice">
  <dl class="settings">
    <dt>{t('model.model')}</dt>
    <dd>{modelName}</dd>
    <dt>{t('model.effort')}</dt>
    <dd>{shown.effort || t('model.default')}</dd>
    <dt>{t('brief.check')}</dt>
    <dd>
      {shown.check ? checkName(shown.check) : t('brief.check.none')}
      {#if needsConsent(shown.check)}
        <span class="badge" data-tone="dawn">{t('brief.check.consent')}</span>
      {/if}
    </dd>
  </dl>
  {#if why}<p class="why muted">{why}</p>{/if}
  {#if ontoggle}
    <button
      type="button"
      class="btn btn-sm btn-ghost"
      aria-label={`${t(editing ? 'brief.choice.done' : 'brief.choice.edit')} · ${title}`}
      aria-expanded={editing}
      aria-controls={editing ? `${uid}-edit` : undefined}
      {disabled}
      onclick={ontoggle}
    >
      {t(editing ? 'brief.choice.done' : 'brief.choice.edit')}
    </button>
  {/if}
  {#if editing && draft}
    <div class="edit" id={`${uid}-edit`}>
      <ModelFields bind:draft models={models ?? []} {disabled} />
      <label class="field">
        <span id={`${uid}-check`}>{t('brief.check')}</span>
        <select class="input" aria-labelledby={`${uid}-check`} bind:value={draft.check} {disabled}>
          {#if !known(draft.check)}
            <option value={draft.check}>{draft.check || t('brief.check.none')}</option>
          {/if}
          {#each checks as check (check)}<option value={check}>{checkName(check)}</option>{/each}
        </select>
      </label>
    </div>
  {/if}
</div>
