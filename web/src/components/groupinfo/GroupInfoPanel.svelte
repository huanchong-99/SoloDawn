<script lang="ts">
  import { parts } from '../../lib/compose';
  import {
    addNote,
    authorOf,
    editNote,
    Editing,
    forgetDisabledReason,
    groupNotes,
    MemoryView,
    previewText,
  } from '../../lib/groupinfo.svelte';
  import type { Group } from '../../lib/groups.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import { now, shortWhen } from '../../lib/when';
  import Icon from '../Icon.svelte';
  import EditButton from './EditButton.svelte';
  import EditField from './EditField.svelte';
  import ForgetDialog, { type ForgetTarget } from './ForgetDialog.svelte';

  /** Group info and project-memory section mounted in `chat.side` below the member list. A
   *  person writes and edits notes in place (commands.md 1.6); an admin deletes them. */
  let { group }: { group: Group } = $props();
  const uid = $props.id();
  const addId = `${uid}-add`;
  const editing = new Editing();
  const close = () => void editing.close();

  let open = $state(false);
  let notesHead = $state<HTMLElement>();
  let pending = $state.raw<ForgetTarget>();

  const memory = $derived(new MemoryView(group));
  const notes = $derived(groupNotes(group));
  const forgetReason = $derived(forgetDisabledReason(group));
  const noteStuck = $derived(memory.note.failed || (memory.note.more && !group.home.ctl));

  $effect(() => {
    if (open) memory.sync();
  });

  function askForget(id: string, label: string) {
    pending = {
      r: 'note',
      kind: 'note',
      id,
      label,
      heading: notesHead,
    };
  }
</script>

<section class="groupinfo" aria-labelledby={`${uid}-head`}>
  <h2 id={`${uid}-head`} class="sec-title">{t('groupinfo.title')}</h2>

  <details class="fold" bind:open>
    <summary>
      <Icon name="down" sm />
      <b>{t('groupinfo.memory')}</b>
      <span class="cut grow muted">{t('groupinfo.memory.lead')}</span>
    </summary>

    {#if open}
      <div class="fold-body mem-body">
        {#if forgetReason && notes.length > 0}
          <p id={`${uid}-why`} class="hint">{forgetReason}</p>
        {/if}

        <div class="mem-sec">
          <h3 bind:this={notesHead} id={`${uid}-notes`} class="sec-title" tabindex="-1">
            {t('groupinfo.notes')}
          </h3>
          {#if noteStuck}
            <p class="hint">{t('groupinfo.older.offline')}</p>
          {:else if memory.note.more}
            {#if notes.length > 0}
              <button
                type="button"
                class="btn btn-sm btn-ghost older"
                disabled={memory.note.busy}
                onclick={() => void memory.older('note')}
              >
                {t(memory.note.busy ? 'groupinfo.older.busy' : 'groupinfo.older')}
              </button>
            {:else if memory.note.busy}
              <p class="hint" role="status">{t('groupinfo.loading')}</p>
            {/if}
          {/if}
          {#if notes.length > 0}
            <ul class="mem-list" aria-labelledby={`${uid}-notes`}>
              {#each notes as note (note.id)}
                {@const task = note.task ? group.task(note.task) : undefined}
                {@const label = previewText(note.text)}
                {@const editId = `${uid}-edit-${note.id}`}
                <li class="mem-item">
                  <div class="mem-meta">
                    <b>{authorOf(group, note.by)}</b>
                    {#if task}<span class="mono muted">T-{task.num}</span>{/if}
                    <time datetime={new Date(note.ts).toISOString()}>
                      {shortWhen(note.ts, now(), prefs.lang)}
                    </time>
                    <span class="mem-acts">
                      {#if group.me}
                        <EditButton
                          id={editId}
                          label={t('groupinfo.note.edit').replace('{text}', label)}
                          {editing}
                          disabled={!group.home.ctl}
                        />
                      {/if}
                      <button
                        type="button"
                        class="btn btn-sm btn-ghost del"
                        disabled={!group.info || Boolean(forgetReason)}
                        aria-label={t('groupinfo.forget.note').replace('{text}', label)}
                        aria-describedby={forgetReason ? `${uid}-why` : undefined}
                        onclick={() => askForget(note.id, label)}
                      >
                        {t('groupinfo.forget')}
                      </button>
                    </span>
                  </div>
                  {#if editing.id === editId}
                    <EditField
                      fields={[
                        { label: t('groupinfo.note.text'), value: note.text, multiline: true },
                      ]}
                      reasons={{ not_found: t('groupinfo.edit.gone') }}
                      save={([text]) => editNote(group, note, text)}
                      onclose={close}
                    />
                  {:else}
                    <p class="mem-text">
                      {#each parts(note.text, []) as part, i (i)}
                        {#if part.kind === 'code'}<code>{part.text}</code>{:else}{part.text}{/if}
                      {/each}
                    </p>
                  {/if}
                </li>
              {/each}
            </ul>
          {:else if !memory.note.more && !noteStuck}
            <p class="hint">{t('groupinfo.notes.empty')}</p>
          {/if}
          {#if editing.id === addId}
            <div class="mem-item">
              <EditField
                fields={[{ label: t('groupinfo.note.text'), value: '', multiline: true }]}
                save={([text]) => addNote(group, text)}
                onclose={close}
              />
            </div>
          {:else if group.me}
            <button
              type="button"
              id={addId}
              class="btn btn-sm btn-ghost add"
              disabled={!group.home.ctl}
              onclick={() => (editing.id = addId)}
            >
              <Icon name="plus" sm />{t('groupinfo.note.add')}
            </button>
          {/if}
        </div>
      </div>
    {/if}
  </details>
</section>

{#if pending}
  <ForgetDialog {group} target={pending} onclose={() => (pending = undefined)} />
{/if}

<style>
  .groupinfo {
    display: flex;
    flex-direction: column;
    gap: var(--sp-2);
    padding: var(--sp-4) var(--sp-4) 14px;
    border-top: 1px solid var(--line);
  }
  .groupinfo > h2 + .fold {
    border-top: 0;
    margin-top: -4px;
  }
  .groupinfo > .fold > summary {
    border-radius: 0;
  }
  code {
    padding: 1px 5px;
    border-radius: var(--r-sm);
    background: var(--surface-3);
    overflow-wrap: anywhere;
  }
  .mem-body {
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
    padding-top: var(--sp-3);
  }
  .mem-sec {
    display: flex;
    flex-direction: column;
    gap: var(--sp-2);
  }
  h3.sec-title:focus {
    outline: none;
  }
  h3.sec-title:focus-visible {
    outline: var(--focus);
    outline-offset: 2px;
    border-radius: var(--r-sm);
  }
  .older {
    align-self: flex-start;
  }
  .mem-list {
    display: flex;
    flex-direction: column;
    gap: var(--sp-2);
  }
  .mem-item {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px var(--sp-3);
    border-radius: var(--r-md);
    background: var(--surface-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
    min-width: 0;
  }
  .mem-meta {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    font-size: var(--fs-xs);
    color: var(--text-3);
  }
  .mem-meta b {
    color: var(--text);
    font-size: var(--fs-sm);
  }
  .mem-acts {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    white-space: nowrap;
    margin-left: auto;
  }
  .add {
    align-self: flex-start;
    gap: 4px;
    color: var(--sky);
  }
  .add[disabled] {
    color: var(--text-3);
  }
  .del:not([disabled]) {
    color: var(--danger);
    --hover: var(--danger-soft);
  }
  .mem-text {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
