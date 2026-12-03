<script lang="ts">
  import { t } from '../../lib/prefs.svelte';
  import Icon from '../Icon.svelte';

  /** The exclamation mark beside an "Open terminal" that a relayed path keeps closed. Its tip says
   *  that a self-hosted server may carry the terminal over its relay. The tip shows while the
   *  pointer is on the mark or the mark has focus; a click or a tap keeps it shown until the next
   *  one or until focus leaves, and Escape hides it. */
  const uid = $props.id();
  let hover = $state(false);
  let focus = $state(false);
  let pinned = $state(false);
  const shown = $derived(hover || focus || pinned);

  function key(event: KeyboardEvent) {
    if (event.key === 'Escape') hover = focus = pinned = false;
  }
</script>

<!-- design-pass: the mark beside the disabled "Open terminal", and its tip as a tooltip. -->
<span class="relay-hint">
  <button
    type="button"
    class="icon-btn"
    aria-label={t('member.terminal.selfHosted.label')}
    aria-describedby={`${uid}-tip`}
    onpointerenter={() => (hover = true)}
    onpointerleave={() => (hover = false)}
    onfocus={() => (focus = true)}
    onblur={() => (focus = pinned = false)}
    onclick={() => (pinned = !pinned)}
    onkeydown={key}
  >
    <Icon name="alert" sm />
  </button>
  <span id={`${uid}-tip`} role="tooltip" class="tip" hidden={!shown}>
    {t('member.terminal.selfHosted')}
  </span>
</span>

<style>
  /* design-pass: only keeps the tip out of the flow, so that showing it does not move the mark
     from under the pointer; the look reuses the tokens of the existing pop-up menus. */
  .relay-hint {
    position: relative;
    display: inline-flex;
  }
  .tip {
    position: absolute;
    bottom: calc(100% + 4px);
    left: 50%;
    transform: translateX(-50%);
    z-index: 10;
    width: max-content;
    max-width: 220px;
    padding: 6px 10px;
    border-radius: var(--r-lg);
    background: var(--raised);
    color: var(--text);
    box-shadow: var(--shadow-pop);
    font-size: var(--fs-xs);
  }
  .tip[hidden] {
    display: none;
  }
</style>
