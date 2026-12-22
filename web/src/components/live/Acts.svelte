<script lang="ts">
  import type { LiveWork } from '../../lib/live.svelte';
  import type { LiveStep } from '../../lib/live_shapes';
  import { t } from '../../lib/prefs.svelte';
  import Icon, { type IconName } from '../Icon.svelte';
  import Self from './Acts.svelte';
  import Behind from './Behind.svelte';
  import { base, saying, type About } from './steps';

  /** Actions of one sort in a row, as one quiet line. It opens to what is behind the action, or
   *  to a line for each when there are several. `onopen` tells that a person opened it. */
  let {
    live,
    steps,
    about,
    onopen,
    named = false,
  }: {
    live: LiveWork;
    steps: LiveStep[];
    about: About;
    onopen: () => void;
    /** The line above says what was done: this one only names it. */
    named?: boolean;
  } = $props();
  const uid = $props.id();

  let open = $state(false);
  const one = $derived(steps.length === 1 ? steps[0] : undefined);
  const opens = $derived(!one || Boolean(one.has));
  const failed = $derived(steps.filter(({ ok }) => ok === false).length);
  const sum = (key: 'add' | 'del') => steps.reduce((all, step) => all + (step[key] ?? 0), 0);
  const [add, del] = $derived([sum('add'), sum('del')]);

  const icon = $derived.by((): IconName => {
    if (about !== 'look') return about === 'edit' ? 'edit' : 'terminal';
    const acts = new Set(steps.map(({ act }) => act));
    if (acts.has('read')) return 'eye';
    return acts.has('search') ? 'search' : 'sliders';
  });
  const text = $derived(
    named && one && (one.act === 'edit' || one.act === 'read') ? base(one.text!) : saying(steps),
  );
  const badly = $derived(
    one ? t('live.act.failed') : t('live.act.failed.many').replace('{n}', String(failed)),
  );

  function turn() {
    open = !open;
    if (open) onopen();
  }
</script>

{#snippet line()}
  <Icon name={icon} sm />
  <span class="cut" title={one?.text}>{text}</span>
  {#if about === 'edit'}
    <span class="sizes">
      {#if add}<span class="add">+{add}</span>{/if}
      {#if del}<span class="del">−{del}</span>{/if}
    </span>
  {/if}
  {#if failed}<span class="failed">{badly}</span>{/if}
{/snippet}

<div class="acts" class:open class:named>
  {#if opens}
    <button type="button" aria-expanded={open} aria-controls={uid} onclick={turn}>
      {@render line()}
      <span class="chev"><Icon name="down" sm /></span>
    </button>
  {:else}
    <div class="line">{@render line()}</div>
  {/if}
  <div id={uid} hidden={!open}>
    {#if open && one}
      <Behind {live} step={one} />
    {:else if open}
      <ul>
        {#each steps as step (step.n)}
          <li><Self {live} steps={[step]} {about} {onopen} named /></li>
        {/each}
      </ul>
    {/if}
  </div>
</div>

<style>
  .acts {
    margin: -4px -10px 16px;
    color: var(--text-3);
    font-size: var(--fs-sm);
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  .named {
    margin: 0;
    animation: none;
  }
  button,
  .line {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: 100%;
    min-height: 32px;
    padding: 0 10px;
    border: 0;
    border-radius: 8px;
    background: none;
    text-align: start;
  }
  button:hover {
    background: var(--surface-2);
    color: var(--text-2);
  }
  .named :is(button, .line) {
    min-height: 28px;
    color: var(--text-2);
  }
  .sizes {
    display: inline-flex;
    flex: none;
    gap: 6px;
  }
  .sizes:empty {
    display: none;
  }
  .add {
    color: var(--ok);
  }
  .del {
    color: var(--danger);
  }
  .failed {
    flex: none;
    padding: 0 8px;
    border-radius: var(--r-full);
    background: var(--surface-3);
    color: var(--text-2);
    font-size: var(--fs-xs);
    line-height: 20px;
  }
  .chev {
    display: grid;
    flex: none;
    transition: transform var(--dur-3) var(--spring);
  }
  .open > button > .chev {
    transform: rotate(180deg);
  }
  ul {
    margin: 2px 0 4px 23px;
    animation:
      rise var(--dur-3) var(--ease-out),
      appear var(--dur-2) var(--ease-out);
  }
  @media (pointer: coarse) {
    button,
    .named button {
      min-height: 40px;
    }
  }
</style>
