<script lang="ts">
  import { slide } from 'svelte/transition';
  import { prefersReducedMotion } from 'svelte/motion';
  import type { Confirm, Correcting } from '../../lib/confirm';
  import type { Group } from '../../lib/groups.svelte';
  import { t } from '../../lib/prefs.svelte';
  import Avatar from '../Avatar.svelte';
  import Decide from '../confirm/Decide.svelte';
  import { letsDo } from './corrections.svelte';
  import Quote from './Quote.svelte';

  /** Somebody wants to correct an AI of the person who reads this: all that the AI will be told,
   *  and the two answers, over the work itself. */
  let { group, card, msg }: { group: Group; card: Confirm; msg: Correcting } = $props();
  const uid = $props.id();
  const who = $derived(group.member(msg.by));
</script>

<div
  class="ask"
  role="group"
  aria-labelledby={uid}
  transition:slide={{ duration: prefersReducedMotion.current ? 0 : 320 }}
>
  <div class="need">
    <Avatar id={who?.kind === 'human' ? who.user : msg.by} name={group.nameOf(msg.by)} />
    <div class="told">
      <div class="head">
        <h3 id={uid}>
          {t('live.fix.wants')
            .replace('{who}', () => group.nameOf(msg.by))
            .replace('{ai}', () => group.nameOf(card.body.ai))}
        </h3>
        <span class="pill">{t('live.fix.asked.you')}</span>
      </div>
      <Quote at={msg.body.at} />
      <p>{msg.text}</p>
    </div>
    <div class="answer">
      <Decide {group} msg={card} yes={letsDo(group, card)} no={t('live.fix.no')} />
    </div>
  </div>
</div>

<style>
  .ask {
    padding: 0 16px 0 12px;
  }
  .need {
    --av: 34px;
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    margin-top: 12px;
    padding: 14px 16px;
    border: 1px solid var(--need-line);
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: var(--shadow-1);
  }
  /* It lands with one ring of dawn, so that the eye finds it. */
  .need::after {
    content: '';
    position: absolute;
    inset: -1px;
    border: 2px solid var(--dawn);
    border-radius: inherit;
    opacity: 0;
    pointer-events: none;
    animation: ask 1.8s var(--ease) 200ms;
  }
  @keyframes ask {
    18%,
    55% {
      opacity: 1;
    }
  }
  .need > :global(.av) {
    align-self: start;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
    margin-bottom: 4px;
  }
  h3 {
    font-size: var(--fs-md);
  }
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 20px;
    padding: 0 8px;
    border-radius: var(--r-full);
    background: var(--dawn-soft);
    color: var(--dawn-text);
    font-size: var(--fs-xs);
    font-weight: 500;
    white-space: nowrap;
  }
  .pill::before {
    content: '';
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--dawn);
  }
  p {
    margin-top: 2px;
    font-weight: 500;
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .answer :global(.card-foot) {
    padding: 0;
    border: 0;
  }
  @media (max-width: 859px) {
    .need {
      grid-template-columns: auto minmax(0, 1fr);
      gap: 10px 12px;
      padding: 14px;
    }
    .answer {
      grid-column: 1 / -1;
    }
    .answer :global(.btn) {
      flex: 1;
      height: 44px;
    }
  }
  @media (max-width: 767px) {
    .ask {
      padding: 0 10px;
    }
    .need {
      margin-top: 8px;
    }
  }
</style>
