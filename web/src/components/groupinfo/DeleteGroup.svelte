<script lang="ts">
  import { deleteGroup } from '../../lib/groupinfo.svelte';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Failure from '../Failure.svelte';

  /** Owner-only control at the bottom of the group info side panel to permanently delete the
   *  group (commands.md 1.1). */
  let { group }: { group: Group } = $props();
  const uid = $props.id();
  const owner = $derived(group.me?.role === 'owner');
  const offline = $derived(!group.home.ctl);

  let confirming = $state(false);
  let dialog = $state<HTMLDialogElement>();
  let busy = $state(false);
  let failed = $state('');

  $effect(() => {
    if (confirming && dialog && !dialog.open) dialog.showModal();
  });

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    failed = '';
    busy = true;
    const code = await deleteGroup(group);
    busy = false;
    if (code) {
      failed = code;
      return;
    }
    dialog?.close();
  }

  function handleClose() {
    confirming = false;
    failed = '';
  }
</script>

{#if owner}
  <section class="delete-group field" aria-labelledby={`${uid}-btn`}>
    <button
      id={`${uid}-btn`}
      type="button"
      class="btn btn-sm btn-danger"
      disabled={offline}
      aria-describedby={offline ? `${uid}-why` : undefined}
      onclick={() => (confirming = true)}
    >
      {t('groupinfo.delete')}
    </button>
    {#if offline}
      <p id={`${uid}-why`} class="hint">{t('groupinfo.delete.offline')}</p>
    {/if}
  </section>

  {#if confirming}
    <dialog bind:this={dialog} class="dlg" aria-labelledby={`${uid}-title`} onclose={handleClose}>
      <form onsubmit={submit}>
        <header>
          <h2 id={`${uid}-title`}>{t('groupinfo.delete.title').replace('{name}', group.name)}</h2>
          <p class="hint">{t('groupinfo.delete.body')}</p>
        </header>

        {#if failed}<Failure code={failed} />{/if}

        <footer class="row">
          <span class="grow"></span>
          <button type="button" class="btn btn-ghost" onclick={() => dialog?.close()}>
            {t('groupinfo.confirm.cancel')}
          </button>
          <button class="btn btn-danger solid" disabled={busy || offline}>
            {t('groupinfo.delete')}
          </button>
        </footer>
      </form>
    </dialog>
  {/if}
{/if}

<style>
  .delete-group {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--sp-2);
    padding: var(--sp-4) var(--sp-4) 14px;
    border-top: 1px solid var(--line);
  }
</style>
