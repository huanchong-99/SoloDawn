<script lang="ts">
  // The neutral mark of a login provider: no brand artwork, only what the login is. Google logs
  // in by an e-mail address (the at sign), GitHub by a code account (a branch).
  import type { Provider } from '../../lib/account';
  import Icon from '../Icon.svelte';

  let { provider, size = 'md' }: { provider: Provider; size?: 'sm' | 'md' } = $props();
</script>

<span class="pmark {size}" data-provider={provider} aria-hidden="true">
  <Icon name={provider === 'google' ? 'at' : 'fork'} sm />
</span>

<style>
  /* A quiet rounded square on the inset fill; the glyph in the secondary text. */
  .pmark {
    display: inline-grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 8px;
    background: var(--surface-2);
    color: var(--text-2);
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .sm {
    width: 16px;
    height: 16px;
    border-radius: 4px;
    background: none;
    box-shadow: none;
    color: inherit;
  }
  .sm :global(.i) {
    width: 12px;
    height: 12px;
    stroke-width: 2;
  }
</style>
