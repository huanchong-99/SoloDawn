<script lang="ts">
  import { askedBesideWork, asksToCorrect } from '../../lib/confirm';
  import { subject, type Group } from '../../lib/groups.svelte';
  import { jumpToMessage } from '../../lib/jump';
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';
  import Quote from '../live/Quote.svelte';

  /** Pinned above a group's main line while cards in this group wait on the reader. */
  let { group }: { group: Group } = $props();
  const waiting = $derived(group.waiting.filter((msg) => !askedBesideWork(group, msg)));

  type Asked = 'brief' | 'approval' | 'decision' | 'confirm' | 'meeting';
</script>

{#if waiting.length}
  {@const first = waiting[0]}
  <nav class="needbar" aria-label={t('approval.waiting')}>
    <b>
      <a
        class="lead"
        href={`#m-${first.id}`}
        onclick={(event) => jumpToMessage(event, first.id, first.kind as Asked)}
      >
        <Icon name="alert" sm />
        <span>{t('approval.waiting.count').replace('{n}', String(waiting.length))}</span>
      </a>
    </b>
    {#each waiting as msg (msg.id)}
      {@const kind = msg.kind as Asked}
      {@const told = asksToCorrect(group, msg)}
      <a
        class:whole={told}
        href={`#m-${msg.id}`}
        onclick={(event) => jumpToMessage(event, msg.id, kind)}
      >
        {t(`approval.waiting.${kind}`)} · {subject(group, msg)}
        {#if told}<Quote at={told.body.at} />{/if}
      </a>
    {/each}
  </nav>
{/if}
