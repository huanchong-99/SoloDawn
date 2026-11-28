<script lang="ts">
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import TaskView from './TaskView.svelte';

  /** Draws a `task` message in the main line from the live `TaskRow` of its group. */
  let { group, msg }: CardProps<'task'> = $props();
  const task = $derived(group.task(msg.body.task));
</script>

{#if !task}
  <section class="card" aria-label={t('chat.kind.task')}>
    <header class="card-head">
      <span class="kind">{t('chat.kind.task')}</span>
      <code class="cut">{msg.body.task}</code>
    </header>
  </section>
{:else}
  <TaskView {group} {task} />
{/if}

<style>
  code {
    padding: 2px 6px;
    border-radius: var(--r-sm);
    background: var(--surface-2);
    font-size: var(--fs-xs);
    overflow-wrap: anywhere;
  }
</style>
