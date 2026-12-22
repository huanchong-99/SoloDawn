<script lang="ts">
  import { asksToCorrect, confirmSentence, confirmStatus } from '../../lib/confirm';
  import type { CardProps } from '../../lib/mounts.svelte';
  import { t } from '../../lib/prefs.svelte';
  import { changed } from '../changed';
  import Icon from '../Icon.svelte';
  import { letsDo } from '../live/corrections.svelte';
  import Quote from '../live/Quote.svelte';
  import Decide from './Decide.svelte';

  let { group, msg }: CardProps<'confirm'> = $props();
  /** The correction that the card asks about, which the owner sees whole before they answer. */
  const told = $derived(asksToCorrect(group, msg));
  const status = $derived(msg.state.status);
  const needsMe = $derived(status === 'pending' && msg.body.to.includes(group.home.me.user));
  const tones = { pending: undefined, expired: undefined, confirmed: 'ok', denied: 'danger' };
</script>

<section
  class="card"
  class:need={needsMe}
  class:settled={status !== 'pending'}
  use:changed={status}
  aria-label={t('chat.kind.confirm')}
>
  <header class="card-head">
    <Icon name="shield" />
    <span class="kind">{t('chat.kind.confirm')}</span>
    {#if needsMe}
      <span class="badge solid" data-tone="dawn">{t('confirm.needs_you')}</span>
    {:else}
      <span class="badge" class:refused={status === 'denied'} data-tone={tones[status]}>
        {#if status === 'confirmed'}<Icon name="check" sm />{/if}
        {#if status === 'denied'}<Icon name="x" sm />{/if}
        {confirmStatus(group, msg)}
      </span>
    {/if}
  </header>

  <p>{confirmSentence(group, msg)}</p>
  {#if told}
    <Quote at={told.body.at} />
    <p>{told.text}</p>
  {/if}

  {#if needsMe}
    <Decide
      {group}
      {msg}
      yes={told ? letsDo(group, msg) : t('confirm.yes')}
      no={t(told ? 'live.fix.no' : 'confirm.no')}
    />
  {/if}
</section>
