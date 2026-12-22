<script lang="ts">
  import type { Correcting } from '../../lib/confirm';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import { leads } from './corrections.svelte';
  import Far from './Far.svelte';
  import Quote from './Quote.svelte';

  /** What a person said is wrong, in the process of the AI where they said it. The quote leads to
   *  the words that are meant. */
  let { group, msg }: { group: Group; msg: Correcting } = $props();
  const who = $derived(group.member(msg.by));
  const mine = $derived(msg.by === group.me?.id);
</script>

<aside class="told" class:mine data-told={msg.id}>
  <Avatar id={who?.kind === 'human' ? who.user : msg.by} name={group.nameOf(msg.by)} />
  <div>
    <p class="head">
      <span>
        {t(mine ? 'live.fix.from.you' : 'live.fix.from')
          .replace('{who}', () => group.nameOf(msg.by))
          .replace('{ai}', () => group.nameOf(msg.mentions[0]))}
      </span>
      <Far {group} {msg} on />
    </p>
    <a class="place" {...leads(group, msg)} title={t('live.fix.go')}><Quote at={msg.body.at} /></a>
    <p class="text">{msg.text}</p>
  </div>
</aside>

<style>
  .told {
    --av: 28px;
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 0 10px;
    margin: 0 -12px 20px;
    padding: 12px 14px 12px 12px;
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: inset 0 0 0 1px var(--line);
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .mine {
    background: var(--mine);
    box-shadow: none;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 8px;
    min-height: 28px;
    color: var(--text-2);
    font-size: var(--fs-sm);
    font-weight: 500;
    line-height: 1.4;
  }
  .place {
    display: block;
    width: fit-content;
    max-width: 100%;
    color: inherit;
  }
  .place:hover {
    text-decoration: underline;
    text-decoration-color: var(--line-strong);
    text-underline-offset: 3px;
  }
  .text {
    margin-top: 2px;
    font-weight: 500;
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
