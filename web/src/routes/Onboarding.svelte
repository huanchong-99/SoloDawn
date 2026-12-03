<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import AccountFlow from '../components/account/AccountFlow.svelte';
  import StatusPanel from '../components/pairing/StatusPanel.svelte';
  import SystemAsks from '../components/permit/SystemAsks.svelte';
  import { accounts } from '../lib/account';
  import type { Net } from '../lib/net.svelte';
  import { isLocal, PairingSession, promptFor } from '../lib/onboard.svelte';
  import {
    announcement,
    isDark,
    otherLang,
    prefs,
    t,
    textIn,
    toggleLang,
    toggleTheme,
  } from '../lib/prefs.svelte';
  import { href } from '../lib/route.svelte';
  import '../styles/onboarding.css';

  let { net }: { params: Record<string, string | undefined>; net: Net } = $props();

  const maskedCode = '••••-••••-••••-••••';
  const local = isLocal(location.origin);
  const focusable = (el: HTMLElement) => {
    el.tabIndex = 0;
  };
  const session = new PairingSession(untrack(() => net.source));
  let copied = $state(false);
  let askBack = $state(true);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;

  onDestroy(() => {
    clearTimeout(copyTimer);
    session.destroy();
  });

  // On the official service the login comes first, except for a pairing link: a computer adds
  // this browser by its own key (the recovery path).
  const accountFirst = $derived(
    accounts.on && accounts.state.phase !== 'in' && session.role !== 'b',
  );

  // A computer of the account took this browser back by its own key (the recovery link of
  // `solodawn pair-browser`): the browser is in, with no number to confirm.
  let admitting = false;
  $effect(() => {
    if (admitting || !accounts.on || accounts.state.phase === 'in') return;
    if (session.role !== 'b' || session.stage !== 'ready') return;
    admitting = true;
    void accounts.admitted().finally(() => (admitting = false));
  });

  const promptText = $derived(promptFor(prefs.lang, session.code || maskedCode));

  const countdownText = $derived.by(() => {
    if (session.enrolled) return t('pairing.countdown.used');
    if (!session.code || session.stage === 'expired') return t('pairing.countdown.expired');
    const m = Math.floor(session.remaining / 60);
    const s = session.remaining % 60;
    if (m > 0) {
      return t('pairing.countdown.min_sec').replace('{m}', String(m)).replace('{s}', String(s));
    }
    return t('pairing.countdown.sec').replace('{s}', String(s));
  });

  async function copyPrompt() {
    await navigator.clipboard?.writeText(promptText).catch(() => undefined);
    copied = true;
    announcement.text = t('pairing.prompt.copied');
    clearTimeout(copyTimer);
    copyTimer = setTimeout(() => (copied = false), 1800);
  }
</script>

<div class="onboarding">
  <header class="top">
    <a class="brand grow" href={href('groups')}>
      <img class="logo-mark" src="icon.svg" alt="" />SoloDawn
    </a>
    <button class="icon-btn" onclick={toggleLang}>
      {#key prefs.lang}<span class="swap" lang={otherLang()}>{t('bar.lang.other')}</span>{/key}
      <span class="sr">
        <span lang="en">{textIn('en', 'bar.lang')}</span> /
        <span lang="zh-CN">{textIn('zh-CN', 'bar.lang')}</span>
      </span>
    </button>
    <button class="icon-btn" onclick={toggleTheme} aria-label={t('bar.theme')}>
      {#key isDark()}<span class="swap"><Icon name={isDark() ? 'sun' : 'moon'} /></span>{/key}
    </button>
    {#if !accountFirst}
      <a class="btn btn-sm only-wide" href={href('groups')}>{t('pairing.have_node')}</a>
    {/if}
  </header>

  {#if accountFirst}
    <!-- The account flow has no hero or columns: one card under the line of first light. -->
    <div class="account-flow"><AccountFlow /></div>
  {:else}
    <section class="hero">
      {#if session.role === 'b'}
        <span class="badge">{t('pairing.browser.step')}</span>
        <h1>{t('pairing.browser.title')}</h1>
        <p>{t('pairing.browser.body')}</p>
      {:else}
        <span class="badge">{t('pairing.hero.step')}</span>
        <h1>{t('pairing.hero.title')}</h1>
        <p>{t(local ? 'pairing.hero.body_local' : 'pairing.hero.body')}</p>
      {/if}
    </section>

    <div class="wrap">
      <div>
        {#if session.role === 'b'}
          <section class="card browser-card" aria-labelledby="browser-h">
            <h2 class="kind" id="browser-h">{t('pairing.browser.card')}</h2>
            {#if session.browserFingerprint}
              <p class="muted">
                <span>{t('pairing.step.fingerprint')}</span>
                <code>{session.browserFingerprint}</code>
              </p>
            {/if}
            <p class="hint">{t('pairing.browser.hint')}</p>
          </section>
        {:else}
          <section class="card prompt" aria-labelledby="prompt-h">
            <header class="row">
              <h2 class="kind grow" id="prompt-h">{t('pairing.prompt.title')}</h2>
              {#if session.code || !session.enrolled}
                <button
                  type="button"
                  class="btn btn-dawn"
                  onclick={() => void (session.code ? copyPrompt() : session.start())}
                >
                  {#if session.code}<Icon name={copied ? 'check' : 'copy'} sm />{/if}
                  <span>
                    {t(
                      session.code
                        ? copied
                          ? 'pairing.prompt.copied'
                          : 'pairing.prompt.copy'
                        : 'pairing.prompt.renew',
                    )}
                  </span>
                </button>
              {/if}
            </header>
            <!-- Under the copy button: the AI may stop in its own chat to ask. It can be put away. -->
            {#if askBack}
              <p class="note ask-back">
                <Icon name="chat" sm /><span class="grow">{t('pairing.prompt.ask_back')}</span>
                <button
                  type="button"
                  class="icon-btn"
                  aria-label={t('pairing.prompt.ask_back_hide')}
                  onclick={() => (askBack = false)}
                >
                  <Icon name="x" sm />
                </button>
              </p>
            {/if}
            <pre
              id="prompt"
              use:focusable
              role="region"
              aria-labelledby="prompt-h"
              class:muted={!session.code}>{promptText}</pre>
            <footer class="hint">
              <Icon name="clock" sm />
              <span>{countdownText}</span>
            </footer>
          </section>

          <ol class="howto" aria-label={t('pairing.howto.label')}>
            <li>
              <div>
                <b>{t('pairing.howto.1.title')}</b>
                <span>{t('pairing.howto.1.body')}</span>
              </div>
            </li>
            <li>
              <div>
                <b>{t('pairing.howto.2.title')}</b>
                <span>{t('pairing.howto.2.body')}</span>
              </div>
            </li>
            <li>
              <div>
                <b>{t(local ? 'pairing.howto.3.title_local' : 'pairing.howto.3.title')}</b>
                <span>{t(local ? 'pairing.howto.3.body_local' : 'pairing.howto.3.body')}</span>
              </div>
            </li>
            <li>
              <div>
                <b>{t('pairing.howto.4.title')}</b>
                <span>{t('pairing.howto.4.body')}</span>
              </div>
            </li>
          </ol>
          <section class="which" aria-labelledby="which-h">
            <h2 class="kind" id="which-h">{t('pairing.which.title')}</h2>
            <ul>
              <li>
                <span class="which-mark"><Icon name="check" sm /></span>
                <div>
                  <b>{t('pairing.which.auto.title')}</b>
                  <span>{t('pairing.which.auto.body')}</span>
                </div>
              </li>
              <li>
                <span class="which-mark"><Icon name="plus" sm /></span>
                <div>
                  <b>{t('pairing.which.ext.title')}</b>
                  <span>{t('pairing.which.ext.body')}</span>
                </div>
              </li>
            </ul>
          </section>
          <SystemAsks {local} />
        {/if}
      </div>

      <div>
        <StatusPanel {session} />
      </div>

      <ul class="trust">
        <li>
          <b><Icon name="home" sm /><span>{t('pairing.trust.1.title')}</span></b>
          <span>{t('pairing.trust.1.body')}</span>
        </li>
        <li>
          <b><Icon name="direct" sm /><span>{t('pairing.trust.2.title')}</span></b>
          <span>{t(accounts.on ? 'pairing.trust.2.body' : 'pairing.trust.2.body_self')}</span>
        </li>
        <li>
          <b><Icon name="key" sm /><span>{t('pairing.trust.3.title')}</span></b>
          <span>{t('pairing.trust.3.body')}</span>
        </li>
      </ul>
    </div>
  {/if}
</div>

<style>
  .kind {
    font-weight: 600;
    font-size: var(--fs-ui);
    color: var(--text);
  }
  /* The prompt: a card with its title and the copy button, the text in mono on the second
     surface, and a line that says how long it holds. */
  .prompt {
    padding: 0;
    gap: 0;
    overflow: hidden;
  }
  .prompt > header {
    padding: var(--sp-3) var(--sp-3) var(--sp-3) var(--sp-4);
  }
  /* The reminder sits between the head and the prompt, inset like the prompt, its close button
     small in its corner. */
  .ask-back {
    align-items: flex-start;
    margin: 0 var(--sp-3) var(--sp-2);

    .icon-btn {
      width: 24px;
      height: 24px;
      margin: -2px -4px 0 0;
      color: var(--text-3);
    }
  }
  /* On the official service the account comes first: one narrow column, under the same line of
     first light as the hero. */
  .account-flow {
    position: relative;
    overflow: clip;
  }
  .account-flow::before {
    content: '';
    position: absolute;
    left: 50%;
    top: 96px;
    width: 2400px;
    height: 2400px;
    translate: -50% 0;
    border-radius: 50%;
    border-top: 1px solid color-mix(in srgb, var(--dawn) 45%, transparent);
    background: radial-gradient(
      closest-side at 50% 0,
      color-mix(in srgb, var(--dawn) 8%, transparent),
      transparent 18%
    );
    mask-image: linear-gradient(90deg, transparent 36%, #000 46%, #000 54%, transparent 64%);
    pointer-events: none;
  }
  .account-flow > :global(*) {
    position: relative;
  }
  .prompt pre {
    margin: 0 var(--sp-3);
    padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-md);
    background: var(--surface-2);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-size: var(--fs-sm);
    line-height: 1.7;
  }
  .prompt pre:focus-visible {
    outline-offset: 2px;
  }
  .prompt footer {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 10px var(--sp-4) var(--sp-3);
  }
  .browser-card p {
    font-size: var(--fs-ui);
  }
  .howto {
    counter-reset: n;
    display: flex;
    flex-direction: column;
    gap: var(--sp-4);
    padding-inline: var(--sp-1);
  }
  .howto li {
    counter-increment: n;
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: var(--sp-3);
  }
  .howto li::before {
    content: counter(n);
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--surface-3);
    font-size: var(--fs-xs);
    font-weight: 500;
    color: var(--text-2);
  }
  .howto b {
    display: block;
    font-size: var(--fs-ui);
    font-weight: 500;
  }
  .howto span {
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  .which {
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
    padding-top: var(--sp-4);
    padding-inline: var(--sp-1);
    border-top: 1px solid var(--line);
  }
  .which ul {
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
  }
  .which li {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: var(--sp-3);
  }
  .which-mark {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--surface-3);
    color: var(--text-3);
  }
  .which b {
    display: block;
    font-size: var(--fs-ui);
    font-weight: 500;
  }
  .which li > div > span {
    color: var(--text-2);
    font-size: var(--fs-sm);
  }
  /* What the person can count on: three columns, each under a small glyph. */
  .trust {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--sp-6);
    padding-top: var(--sp-6);
    border-top: 1px solid var(--line);
    font-size: var(--fs-sm);
    line-height: 1.5;
    color: var(--text-2);
  }
  .trust b {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    color: var(--text);
    font-size: var(--fs-ui);
    font-weight: 500;
    margin-bottom: 4px;
  }
  .trust b :global(.i) {
    color: var(--text-3);
  }
  @media (max-width: 860px) {
    .trust {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--sp-4);
    }
  }
</style>
