<script lang="ts" module>
  import type { Draft } from '../../lib/members';
  import type { Choice } from '../../lib/secretary';

  /** A task's choice while the person changes it: the model picker's draft and the review method. */
  export type TaskDraft = Draft & Pick<Choice, 'check'>;
</script>

<script lang="ts">
  import { homes, type Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { checks, needsConsent, sameChoice } from '../../lib/secretary';
  import { hostHomeOf } from '../../lib/terminal.svelte';
  import Icon from '../Icon.svelte';
  import ModelFields from '../model/ModelFields.svelte';
  import { listedModels } from '../model/model';

  /** The model, thinking level and review method the secretary chose for one task of a brief, and
   *  why; `draft`, once the person has changed them. While `editing`, the person changes them
   *  here, in the places the values stood, choosing from what the CLI of the task's AI lists on
   *  its computer, or typing them when nothing is listed. An empty value is "not set", and means
   *  what contracts/step-3/profiles.md section 9 says: the AI's own setting, or for a level
   *  under a chosen model, that CLI's default. */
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
  /** What may be chosen for the task's AI: what its CLI lists in `host.info`, known for this
   *  person's own computers, else the `offers` of its member row, as for a colleague's AI
   *  (contracts/rows.md section 2). Neither, and the fields are typed. */
  const models = $derived.by(() => {
    if (ai?.kind !== 'ai') return undefined;
    const listed = listedModels(hostHomeOf(homes, ai.host), ai.cli);
    return listed?.length ? listed : ai.offers?.map((offer) => ({ ...offer, tier: '' }));
  });
  const known = (check: string): check is (typeof checks)[number] =>
    (checks as readonly string[]).includes(check);
  const checkName = (check: string) =>
    known(check) ? t(`brief.check.${check}`) : check || t('brief.check.none');
  const shown = $derived(draft ?? choice);
  const open = $derived(editing && draft !== undefined);
  const changed = $derived(draft !== undefined && !sameChoice(draft, choice));
  const nameOf = (model: string) =>
    models?.find((each) => each.model === model)?.name || model || t('brief.choice.unset');
  const modelName = $derived(nameOf(shown.model));
  /** What an empty level means: the AI's own setting when no model is set either, else the
   *  default of the chosen model's CLI. */
  const levelMeans = (model: string) => (model ? 'brief.choice.cli' : 'brief.choice.own');
  const unset = $derived({
    model: t('brief.choice.own.option'),
    effort: t(`${levelMeans(draft?.model ?? '')}.option`),
  });
  /** The secretary's own choice, in one line, for a task the person changed. */
  const was = $derived(
    [nameOf(choice.model), choice.effort || t('brief.choice.unset'), checkName(choice.check)].join(
      ' · ',
    ),
  );
  const glyphs = { read: 'eye', test: 'play', browser: 'compass' } as const;

  /** The editor opens where the person asked for it: on its first field, so that the keyboard
   *  goes through the fields and then to the button that closes them. */
  const takeFocus = (el: HTMLElement) => {
    el.querySelector<HTMLElement>('select, input')?.focus({ preventScroll: true });
  };
</script>

{#snippet means(key: 'brief.choice.own' | 'brief.choice.cli')}
  <!-- What an unset value means, on a line of its own under it. -->
  <small>{t(key)}</small>
{/snippet}

<div class="choice" class:open>
  <!-- While the editor is open its fields stand where these values stood; the values stay for
       a screen reader as the summary of the task. -->
  <dl class="settings" class:sr={open}>
    <div>
      <dt>{t('model.model')}</dt>
      <dd class:muted={!shown.model}>
        {modelName}
        {#if !shown.model}{@render means('brief.choice.own')}{/if}
      </dd>
    </div>
    <div>
      <dt>{t('model.effort')}</dt>
      <dd class:muted={!shown.effort}>
        {shown.effort || t('brief.choice.unset')}
        {#if !shown.effort}{@render means(levelMeans(shown.model))}{/if}
      </dd>
    </div>
    <div>
      <dt>{t('brief.check')}</dt>
      <dd class="check" class:consent={needsConsent(shown.check)} class:muted={!shown.check}>
        {#if known(shown.check)}<Icon name={glyphs[shown.check]} sm />{/if}
        <span>{checkName(shown.check)}</span>
      </dd>
    </div>
  </dl>
  {#if open && draft}
    <div class="edit" id={`${uid}-edit`} use:takeFocus>
      <ModelFields bind:draft models={models ?? []} {unset} {disabled} />
      <label class="field">
        <span id={`${uid}-check`}>{t('brief.check')}</span>
        <select class="input" aria-labelledby={`${uid}-check`} bind:value={draft.check} {disabled}>
          {#if !known(draft.check)}
            <option value={draft.check}>{checkName(draft.check)}</option>
          {/if}
          {#each checks as check (check)}<option value={check}>{checkName(check)}</option>{/each}
        </select>
      </label>
      {#if !models?.length}<p class="typed">{t('brief.choice.blank')}</p>{/if}
    </div>
  {/if}
  {#if ontoggle}
    <div class="act">
      <button
        type="button"
        class="btn btn-sm btn-ghost"
        aria-label={`${t(editing ? 'brief.choice.done' : 'brief.choice.edit')} · ${title}`}
        aria-expanded={editing}
        aria-controls={editing ? `${uid}-edit` : undefined}
        {disabled}
        onclick={ontoggle}
      >
        <Icon name={editing ? 'check' : 'sliders'} sm />
        {t(editing ? 'brief.choice.done' : 'brief.choice.edit')}
      </button>
    </div>
  {/if}
  {#if changed}
    <p class="was">
      <span class="badge" data-tone="sky">{t('brief.choice.changed')}</span>
      <span>{t('brief.choice.was').replace('{choice}', () => was)}</span>
    </p>
  {/if}
  {#if needsConsent(shown.check)}
    <p class="consent-note"><Icon name="shield" sm />{t('brief.check.consent')}</p>
  {/if}
  {#if why}<p class="why">{why}</p>{/if}
</div>

<style>
  /* The three settings of a task in three columns of one width in every task, so that the
     tasks of a brief read down as a table: models under models, levels under levels. A label
     is small and quiet above its value; the editor puts its fields in the same columns. */
  .choice {
    --cols: minmax(0, 1.15fr) minmax(0, 0.85fr) minmax(0, 1.25fr);
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 6px var(--sp-3);
    margin-top: 6px;
  }
  .settings,
  .edit {
    grid-column: 1;
    grid-row: 1;
    display: grid;
    grid-template-columns: var(--cols);
    gap: 2px var(--sp-3);
  }
  .settings {
    dt {
      color: var(--text-3);
      font-size: var(--fs-xs);
      line-height: 1.4;
    }
    dd {
      min-width: 0;
      color: var(--text);
      font-size: var(--fs-sm);
      font-weight: 500;
      line-height: 1.45;
      overflow-wrap: anywhere;
    }
    dd.muted {
      color: var(--text-2);
      font-weight: 400;
    }
    /* What an unset value means, under it: the AI's own setting, or the CLI's default. */
    small {
      display: block;
      color: var(--text-3);
      font-size: var(--fs-xs);
      line-height: 1.4;
    }
  }
  .check {
    display: flex;
    align-items: flex-start;
    gap: 5px;

    :global(.i) {
      flex: none;
      margin-top: 2px;
      color: var(--text-3);
    }
  }
  /* A method that uses the person's own browser or screen needs their consent: dawn, the colour
     of "a person is needed", on its glyph and on the line that says so. */
  .check.consent :global(.i),
  .consent-note :global(.i) {
    color: var(--dawn-text);
  }
  .consent-note {
    grid-column: 1 / -1;
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--dawn-text);
    font-size: var(--fs-xs);
    font-weight: 500;
    line-height: 1.45;

    :global(.i) {
      flex: none;
      margin-top: 1px;
    }
  }
  .why {
    grid-column: 1 / -1;
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .act {
    grid-column: 2;
    grid-row: 1;
    display: flex;
    align-items: center;
    gap: var(--sp-1);
    align-self: center;
    margin-right: -6px;
  }
  /* Open, the editor has the whole width, and the button that closes it stands under it. */
  .open {
    .edit {
      grid-column: 1 / -1;
      grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) minmax(0, 1.2fr);
    }
    .act {
      grid-column: 1 / -1;
      grid-row: 2;
      justify-self: end;
    }
  }
  /* A task the person changed says so, with what the secretary had chosen. */
  .was {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px var(--sp-2);
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.45;
  }
  /* The editor's fields take the places of the values, their labels as quiet as the values'. */
  .edit {
    gap: var(--sp-3);
    align-items: start;
    animation:
      -global-appear var(--dur-2) var(--ease-out),
      settle var(--dur-3) var(--ease-out);

    :global(.pair) {
      display: contents;
    }
    :global(.field) {
      gap: 4px;
      font-size: var(--fs-sm);
    }
    :global(.field > span:first-child) {
      color: var(--text-3);
      font-size: var(--fs-xs);
      font-weight: 400;
    }
  }
  /* Typed fields say once what leaving one empty does; a list says it in its first option. */
  .typed {
    grid-column: 1 / -1;
    color: var(--text-3);
    font-size: var(--fs-xs);
    line-height: 1.45;
  }
  @keyframes settle {
    from {
      transform: translateY(-4px);
    }
  }
  /* On a phone the action goes under the reason, and the editor's fields stack. */
  @media (max-width: 640px) {
    .choice {
      grid-template-columns: minmax(0, 1fr);
    }
    .act {
      grid-column: 1;
      grid-row: auto;
      justify-self: start;
      order: 1;
      margin: 0 0 0 -10px;
    }
    .edit,
    .open .edit {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
