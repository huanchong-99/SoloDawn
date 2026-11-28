<script lang="ts">
  import { awayText } from '../../lib/tab.svelte';
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { find, homes, type Group } from '../../lib/groups.svelte';
  import { nodes } from '../../lib/nodes.svelte';
  import { prefs, t } from '../../lib/prefs.svelte';
  import { route } from '../../lib/route.svelte';
  import { computers, mayPause, names, setPaused, working } from '../../lib/stop';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';

  /** The emergency stop. Its panel is the confirmation: each action in it says what it does. It is
   *  in the top bar, or in the head of a chat where that hides the top bar (`group`). */
  let { group: headOf }: { group?: Group } = $props();
  const uid = $props.id();

  let button = $state<HTMLButtonElement>();
  let panel = $state<HTMLElement>();
  let busy = $state('');
  let failed = $state('');

  const narrow = new MediaQuery('max-width: 767px');
  const inChat = $derived(route.page === 'chat');
  const here = $derived(headOf ? narrow.current : !(inChat && narrow.current));
  const group = $derived(headOf ?? (inChat ? find(route.params.g) : undefined));
  const toPause = $derived(group && mayPause(group) && !group.info?.paused ? group : undefined);
  const running = $derived(computers(homes).running);
  const reached = $derived(running.filter((home) => home.ctl));
  const away = $derived(running.filter((home) => !home.ctl));
  const busyAIs = $derived(toPause ? working(toPause) : 0);

  /** Under the button, which a banner above may have pushed down. */
  function place(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    failed = '';
    panel!.style.top = `${button!.getBoundingClientRect().bottom + 8}px`;
  }

  function opened(event: ToggleEvent) {
    if (event.newState !== 'open') return;
    nodes.sync(homes, true);
    panel!.focus();
  }

  /** Runs one action. On a refusal the panel stays open, or opens again to say so; a person who
   *  left it keeps their place otherwise. */
  async function act(name: string, run: () => Promise<string>) {
    busy = name;
    failed = '';
    // The pressed button is about to be disabled, and would let go of the focus.
    panel!.focus();
    const code = await run();
    busy = '';
    if (code) {
      panel?.togglePopover(true);
      failed = code;
      return;
    }
    const at = document.activeElement;
    if (panel ? !panel.contains(at) : at !== document.body) return;
    panel?.hidePopover();
    await tick();
    (button ?? document.querySelector('main')!).focus();
  }

  const pause = (target: Group) =>
    act('group', async () => (await setPaused(target, true)).err?.code ?? '');

  const takeOffline = () =>
    act('mine', async () => {
      const answers = await Promise.all(reached.map((home) => nodes.setOffline(home, true)));
      return answers.find((answer) => answer.err)?.err?.code ?? '';
    });
</script>

{#if here && (toPause || running.length)}
  <button
    type="button"
    class="btn btn-sm btn-danger estop"
    bind:this={button}
    popovertarget={uid}
    aria-label={t('stop.button')}
  >
    <Icon name="pause" sm /><span>{t('stop.button')}</span>
  </button>
  <div
    class="panel"
    id={uid}
    popover="auto"
    role="group"
    aria-labelledby={`${uid}-h`}
    tabindex="-1"
    bind:this={panel}
    onbeforetoggle={place}
    ontoggle={opened}
  >
    <h2 class="sec-title" id={`${uid}-h`}>{t('stop.panel')}</h2>
    {#if toPause}
      <section>
        <div>
          <h3>{t('stop.group.title')}</h3>
          <p>
            {t('stop.group.body')}
            {#if busyAIs}
              <b>
                {t(busyAIs === 1 ? 'stop.group.working.one' : 'stop.group.working').replace(
                  '{n}',
                  String(busyAIs),
                )}
              </b>
            {/if}
          </p>
          {#if !toPause.home.ctl}<p class="away">{awayText('stop.group.away')}</p>{/if}
        </div>
        <button
          type="button"
          class="btn btn-danger"
          disabled={Boolean(busy) || !toPause.home.ctl}
          aria-busy={busy === 'group'}
          onclick={() => void pause(toPause)}
        >
          <Icon name="pause" sm />{t('stop.group.action')}
        </button>
      </section>
    {/if}
    {#if running.length}
      <section>
        <div>
          <h3>{t('stop.mine.title')}</h3>
          {#if reached.length}
            <p>{t('stop.mine.body').replace('{names}', () => names(reached, prefs.lang))}</p>
          {/if}
          {#if away.length}
            <p class="away">
              {awayText('stop.mine.away').replace('{names}', () => names(away, prefs.lang))}
            </p>
          {/if}
        </div>
        <button
          type="button"
          class="btn btn-danger"
          disabled={Boolean(busy) || !reached.length}
          aria-busy={busy === 'mine'}
          onclick={() => void takeOffline()}
        >
          <Icon name="power" sm />{t(busy === 'mine' ? 'stop.mine.busy' : 'stop.mine.action')}
        </button>
      </section>
    {/if}
    {#if failed}<Failure code={failed} />{/if}
  </div>
{/if}

<style>
  /* The one framed part of the top bar: small, outlined in red, with its pause glyph. */
  .estop {
    background: none;
    box-shadow: none;
  }
  /* The panel opens from the button, at the top right. */
  .panel {
    position: fixed;
    inset: auto var(--sp-4) auto auto;
    width: min(360px, calc(100vw - 2 * var(--sp-3)));
    margin: 0;
    padding: var(--sp-4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--raised);
    color: var(--text);
    box-shadow: var(--shadow-pop);
    outline: none;
    transform-origin: top right;
  }
  .panel:popover-open {
    display: grid;
    gap: var(--sp-3);
    animation: popin 160ms var(--ease-out);
  }
  section {
    display: grid;
    justify-items: start;
    gap: 10px;
  }
  section + section {
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
  }
  h3 {
    font-size: var(--fs-ui);
  }
  p {
    margin-top: 2px;
    color: var(--text-2);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  p b {
    color: var(--text);
    font-weight: 500;
  }
  .away {
    color: var(--danger);
  }
  @media (max-width: 767px) {
    .panel {
      right: var(--sp-3);
    }
    .estop {
      width: 36px;
      padding: 0;
    }
    .estop span {
      display: none;
    }
  }
  @media (pointer: coarse) {
    .estop {
      min-width: 44px;
    }
  }
</style>
