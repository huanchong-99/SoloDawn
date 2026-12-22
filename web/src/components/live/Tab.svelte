<script lang="ts">
  import type { Group } from '../../lib/groups.svelte';
  import type { LiveWork } from '../../lib/live.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { href } from '../../lib/route.svelte';
  import Avatar from '../Avatar.svelte';
  import { nowLine } from './steps';

  /** An AI of the group: whose it is, and in one line what it does now. A dot says that it did
   *  something since the person last looked at it. */
  let {
    group,
    live,
    ai,
    on,
    stop,
    panel,
  }: {
    group: Group;
    live: LiveWork;
    ai: AIMemberRow;
    on: boolean;
    /** The one tab that the Tab key stops at. */
    stop: boolean;
    panel: string;
  } = $props();

  const work = $derived(live.work(ai.id));
  $effect(() => work.follow());
  const line = $derived(nowLine(group, ai, work.steps));

  const last = $derived(work.steps.findLast(({ k }) => k !== 'msg' && k !== 'end')?.n ?? 0);
  /** The last step the person has seen: what was there when the page opened counts. */
  let seen = $state<number>();
  $effect(() => {
    if (on || (seen === undefined && ['ready', 'silent'].includes(work.state))) seen = last;
  });
  const news = $derived(!on && seen !== undefined && last > seen);

  const mine = $derived(ai.user === group.me?.user);
  const owner = $derived(group.personName(ai.user) ?? t('chat.gone'));
  let link = $state<HTMLElement>();
  $effect(() => {
    if (on) link!.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });
</script>

<a
  class="ai"
  id="live-{ai.id}"
  href={href('live', { g: group.g, ai: ai.id })}
  role="tab"
  aria-selected={on}
  aria-controls={panel}
  tabindex={stop ? 0 : -1}
  bind:this={link}
>
  <Avatar id={ai.id} name={ai.name} cli={ai.cli} />
  <span class="name">
    <span class="cut" title={ai.name}>{ai.name}</span>
    <span class="own">
      <Avatar id={ai.user} name={owner} size="sm" />
      <span class="cut">
        {mine ? t('live.yours') : t('live.owner').replace('{name}', () => owner)}
      </span>
    </span>
  </span>
  <span class="st" data-st={line.st}>
    <i></i>{#key line.text}<span class="cut" title={line.text}>{line.text}</span>{/key}
  </span>
  {#if news}<i class="news"></i><span class="sr">{t('live.news')}</span>{/if}
</a>

<style>
  .ai {
    --av: 38px;
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 0 11px;
    min-width: 0;
    min-height: 60px;
    padding: 8px 14px 8px 10px;
    border: 1px solid transparent;
    border-radius: var(--r-lg);
    color: var(--text);
    user-select: none;
    -webkit-user-select: none;
  }
  .ai:hover {
    background: var(--surface-2);
    text-decoration: none;
  }
  .ai[aria-selected='true'] {
    border-color: var(--line);
    background: var(--raised);
    box-shadow: var(--shadow-1);
  }
  .ai:focus-visible {
    outline-offset: -2px;
  }
  .ai > :global(.av) {
    grid-row: 1 / span 2;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    font-weight: 600;
    line-height: 1.4;
  }
  .name > .cut {
    flex: 0 4 auto;
    min-width: 2em;
  }
  .own {
    --av-sm: 14px;
    display: inline-flex;
    flex: 0 1 auto;
    align-items: center;
    gap: 4px;
    min-width: 0;
    max-width: 70%;
    height: 20px;
    padding: 0 8px 0 3px;
    border-radius: var(--r-full);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
    line-height: 20px;
  }
  .ai[aria-selected='true'] .own {
    background: var(--surface-3);
  }
  .st {
    grid-column: 2;
    overflow: hidden;
  }
  .st .cut {
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .news {
    grid-column: 3;
    grid-row: 1 / span 2;
  }
  @media (max-width: 767px) {
    .ai {
      --av: 32px;
      gap: 0 8px;
      min-height: 54px;
      padding: 6px 8px;
      border-radius: 12px;
    }
    .name {
      gap: 5px;
      font-size: var(--fs-ui);
    }
    .own {
      height: 18px;
      padding: 0 6px 0 2px;
      font-size: 11px;
      line-height: 18px;
    }
    .st {
      font-size: var(--fs-xs);
    }
    .news {
      position: absolute;
      top: 8px;
      right: 8px;
    }
  }
</style>
