<script lang="ts">
  import { homes, type Group, type Home } from '../../lib/groups.svelte';
  import {
    addDisabledReason,
    aiMembers,
    humanMembers,
    isAdmin,
    pathLabel,
    personTags,
    terminalDisabledReason,
    watchDisabledReason,
  } from '../../lib/members';
  import type { Points } from '../../lib/mounts.svelte';
  import type { Net } from '../../lib/net.svelte';
  import { nodes } from '../../lib/nodes.svelte';
  import { accountLabel, cliName } from '../../lib/onboard.svelte';
  import { t } from '../../lib/prefs.svelte';
  import type { AIMemberRow } from '../../lib/proto';
  import { href } from '../../lib/route.svelte';
  import { isLoginInvalid, isOffline, statusIn } from '../../lib/stop';
  import { endTakeover, hostHomeOf, terminalTask } from '../../lib/terminal.svelte';
  import Avatar from '../Avatar.svelte';
  import Failure from '../Failure.svelte';
  import Icon from '../Icon.svelte';
  import AllowEditor from '../allow/AllowEditor.svelte';
  import Mount from '../Mount.svelte';
  import { offersTerminal } from '../driver/driver';
  import InvitationDialog from '../people/InvitationDialog.svelte';
  import PersonActions from '../people/PersonActions.svelte';
  import Profile from '../profile/Profile.svelte';
  import Quota from '../profile/Quota.svelte';
  import { suggestedTier } from '../profile/profile';
  import AskToWatch from '../watch/AskToWatch.svelte';
  import AddAI from './AddAI.svelte';
  import RemoveAI from './RemoveAI.svelte';

  /** The member column of a group's chat: AI member cards, people, and the add-AI dialog. */
  let { group, net }: { group: Group; net: Net } = $props();
  const uid = $props.id();

  let adding = $state(false);
  let joined = $state.raw<Points['member.joined']>();
  let inviting = $state(false);
  let rechecking = $state<Record<string, boolean>>({});
  let recheckFailed = $state<Record<string, string>>({});

  const ais = $derived(aiMembers(group));
  const humans = $derived(humanMembers(group));
  const admin = $derived(isAdmin(group));
  const addReason = $derived(addDisabledReason(group, homes));

  $effect(() => nodes.sync(net.homes));

  async function recheckAI(host: Home, ai: AIMemberRow) {
    const key = `${ai.host}:${ai.cli}`;
    rechecking[key] = true;
    recheckFailed[key] = '';
    const answer = await nodes.recheck(host, ai.host, ai.cli);
    if (answer.err) recheckFailed[key] = answer.err.code;
    rechecking[key] = false;
  }
</script>

<div class="members">
  <div class="head">
    <div class="row">
      <h2 class="sec-title grow">{t('member.ai')} · {ais.length}</h2>
      <button
        class="btn btn-sm"
        data-guide="add-ai"
        onclick={() => (adding = true)}
        disabled={!group.info || Boolean(addReason)}
        aria-describedby={addReason ? `${uid}-add-why` : undefined}
      >
        <Icon name="plus" sm /><span>{t('member.add')}</span>
      </button>
    </div>
    {#if addReason}
      <p id={`${uid}-add-why`} class="hint add-why">{addReason}</p>
    {/if}
  </div>

  {#each ais as ai (ai.id)}
    {@const host = hostHomeOf(net.homes, ai.host)}
    {@const status = statusIn(group, ai, host)}
    {@const mine = ai.user === group.home.me.user}
    {@const owner = mine ? undefined : group.personName(ai.user)}
    {@const termWhy = mine ? terminalDisabledReason(net, ai) : undefined}
    {@const terminal = offersTerminal(host, ai.cli)}
    {@const watchWhy = watchDisabledReason(net, ai)}
    <section class="card member">
      <header class="row">
        <span
          class="av-wrap"
          class:sec={ai.secretary}
          data-sec={t('member.sec.mark')}
          data-st={status.st}
          aria-hidden="true"
        >
          <Avatar id={ai.id} name={ai.name} cli={ai.cli} />
        </span>
        <div class="grow">
          <h3>
            {ai.name}{#if owner}{' '}<span class="owner">· {owner}</span>{/if}
          </h3>
          <p class="st" data-st={status.st}><i></i><span>{status.text}</span></p>
        </div>
      </header>
      {#if mine && ai.state === 'limited' && !isOffline(host) && isLoginInvalid(host, ai.cli)}
        {@const recheckKey = `${ai.host}:${ai.cli}`}
        {@const recheckErr = recheckFailed[recheckKey]}
        <div class="note" data-tone="danger" role="status">
          <Icon name="alert" sm />
          <div class="grow reauth">
            <p>
              <b>{t('member.reauth.title').replace('{cli}', cliName(ai.cli))}</b>
              {' '}{t('member.reauth.body').replace('{computer}', ai.host_name)}
            </p>
            <button
              type="button"
              class="btn btn-sm"
              disabled={Boolean(rechecking[recheckKey])}
              onclick={() => void recheckAI(host!, ai)}
            >
              {t('member.reauth.check')}
            </button>
            {#if recheckErr}
              <Failure code={recheckErr} />
            {/if}
          </div>
        </div>
      {/if}
      <Profile {group} {ai} suggested={suggestedTier(host, ai)}>
        {#snippet children(share, skillsRow, editProfile)}
          <div
            class="work"
            role="group"
            aria-label={t(ai.secretary ? 'profile.quota' : 'profile.work')}
          >
            {#if !ai.secretary}<dl class="share">{@render share()}</dl>{/if}
            <Quota {ai} />
          </div>
          <AllowEditor {group} {ai} {humans}>
            {#snippet children(accessRows, editAccess)}
              <dl class="kv">
                <dt>{t('member.computer')}</dt>
                <dd>{ai.host_name} <span class="muted">· {pathLabel(ai)}</span></dd>
                <dt>{t('member.folder')}</dt>
                <dd class="ws">
                  <Icon name="folder" sm />
                  <code>{ai.workspace}</code>
                </dd>
                <dt>{t('member.account')}</dt>
                <dd>
                  {accountLabel(ai.account)}{#if ai.account === 'personal'}{' '}<span class="muted">
                      · {t('member.account.personal.note')}
                    </span>{/if}
                </dd>
                <Mount at="member.ai" props={{ group, ai }} />
                {@render skillsRow()}
                {@render accessRows()}
              </dl>
              {#if mine}
                <footer class="card-foot">
                  {#if ai.state === 'takeover'}
                    <button
                      type="button"
                      class="btn btn-sm btn-dawn"
                      onclick={() =>
                        endTakeover(hostHomeOf(net.homes, ai.host), ai.host, group.g, ai.id)}
                    >
                      {t('member.handback')}
                    </button>
                  {:else if terminal && !termWhy}
                    <a
                      class="btn btn-sm"
                      href={href('terminal', {
                        g: group.g,
                        member: ai.id,
                        task: terminalTask(group, ai),
                      })}
                    >
                      <Icon name="terminal" sm /><span>{t('member.terminal')}</span>
                    </a>
                  {:else if terminal}
                    <button
                      type="button"
                      class="btn btn-sm"
                      disabled
                      aria-describedby={`${uid}-term-${ai.id}`}
                    >
                      <Icon name="terminal" sm /><span>{t('member.terminal')}</span>
                    </button>
                  {/if}
                  {@render editProfile()}
                  {@render editAccess()}
                  {#if ai.state === 'takeover'}
                    <span class="hint">{t('member.handback.queued')}</span>
                  {:else if terminal && termWhy}
                    <span id={`${uid}-term-${ai.id}`} class="hint">{termWhy}</span>
                  {/if}
                  <RemoveAI {group} {ai} />
                </footer>
              {:else if ai.state === 'takeover' || admin}
                <footer class="card-foot">
                  {#if ai.state === 'takeover'}
                    <AskToWatch {group} {ai} />
                    {#if watchWhy}
                      <button
                        type="button"
                        class="btn btn-sm"
                        disabled
                        aria-describedby={`${uid}-watch-${ai.id}`}
                      >
                        {t('watch.open')}
                      </button>
                      <span id={`${uid}-watch-${ai.id}`} class="hint">{watchWhy}</span>
                    {:else}
                      <a class="btn btn-sm" href={href('terminal', { g: group.g, member: ai.id })}>
                        {t('watch.open')}
                      </a>
                    {/if}
                  {/if}
                  {#if admin}<RemoveAI {group} {ai} />{/if}
                </footer>
              {/if}
            {/snippet}
          </AllowEditor>
        {/snippet}
      </Profile>
    </section>
  {:else}
    <p class="hint">{t('member.ai.empty')}</p>
  {/each}

  <div class="row people-head">
    <h2 class="sec-title grow">{t('member.people')} · {humans.length}</h2>
    {#if admin}
      <button
        type="button"
        class="btn btn-sm"
        disabled={!group.home.ctl}
        onclick={() => (inviting = true)}
      >
        <Icon name="plus" sm /><span>{t('people.invite.action')}</span>
      </button>
    {/if}
  </div>
  <ul class="people">
    {#each humans as person (person.id)}
      {@const tags = personTags(group, person)}
      <li class="person">
        <Avatar id={person.user} name={person.name} />
        <span class="person-name grow">
          {person.name}{#if tags}{' '}<span class="muted">· {tags}</span>{/if}
        </span>
        <PersonActions {group} {person} />
      </li>
    {/each}
  </ul>
</div>

{#if adding}
  <AddAI {group} bind:open={adding} onjoined={(event) => (joined = event)} />
{/if}
{#if joined}
  {#key joined}
    <Mount at="member.joined" props={joined} />
  {/key}
{/if}
{#if inviting}
  <InvitationDialog {group} bind:open={inviting} />
{/if}

<style>
  /* The folder of an AI: one line in the mono face, cut at its end, whole in its title. */
  .ws {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: var(--fs-xs);
  }
  .ws :global(.i) {
    flex: none;
    color: var(--text-3);
  }
  /* The whole path, on as many lines as it takes. */
  .ws code {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  /* Sections, not boxed cards: a head with its count and one small action, then the AIs one
     under another with a hairline between them. */
  .members {
    display: flex;
    flex-direction: column;
    padding: var(--sp-2) var(--sp-4) var(--sp-4);
  }
  .head {
    display: grid;
    gap: 4px;
    padding-block: var(--sp-2) var(--sp-1);
  }
  .head .row,
  .people-head {
    min-height: 36px;
  }
  .add-why {
    text-align: right;
  }
  .member {
    gap: var(--sp-3);
    padding: var(--sp-4) 0;
    border: 0;
    border-radius: 0;
    background: none;
    box-shadow: none;
  }
  .member + .member {
    border-top: 1px solid var(--line);
  }
  .member header {
    flex-wrap: nowrap;
    align-items: center;
    gap: var(--sp-3);
  }
  .member h3 {
    font-size: var(--fs-md);
  }
  .member p.st {
    margin-top: 1px;
    align-items: baseline;
    line-height: 1.4;
  }
  .member p.st i {
    align-self: center;
  }
  .reauth {
    display: grid;
    gap: var(--sp-2);
    justify-items: start;
  }
  .owner {
    color: var(--text-3);
    font-weight: 400;
  }
  .av-wrap {
    position: relative;
    display: inline-grid;
    flex: none;
    align-self: flex-start;
  }
  /* The secretary's badge on its picture. */
  .av-wrap.sec::before {
    content: attr(data-sec);
    position: absolute;
    top: -5px;
    right: -5px;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    box-shadow: 0 0 0 2px var(--surface);
    background: var(--text);
    color: var(--surface);
    font-size: 10px;
    font-weight: 600;
    line-height: 1;
  }
  .kv {
    --kv-w: 72px;
    gap: 6px var(--sp-3);
    font-size: var(--fs-sm);
    line-height: 1.5;
  }
  .kv :global(dt) {
    font-size: var(--fs-xs);
    line-height: calc(var(--fs-sm) * 1.5);
  }
  /* How much work the AI is given, beside how much of its quota is used: the first thing under
     its name. A secretary takes no tasks: its block holds the quota alone. */
  .work {
    display: grid;
    gap: var(--sp-2);
    padding: 10px var(--sp-3);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface-2);
  }
  .share {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--sp-3);
    font-size: var(--fs-sm);
  }
  .share :global(dt) {
    color: var(--text-2);
    font-size: var(--fs-xs);
    font-weight: 500;
  }
  .member :global(.card-foot) {
    gap: 6px;
  }
  /* Removing an AI is quiet until it is asked for, but it says what it is. */
  .member :global(.card-foot .btn-ghost) {
    color: var(--danger);
    --hover: var(--danger-soft);
  }
  .people-head {
    margin-top: var(--sp-2);
    padding-top: var(--sp-3);
    border-top: 1px solid var(--line);
    min-height: 48px;
  }
  .people {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    --av: 28px;
  }
  .person {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: center;
    gap: 2px 10px;
    min-height: 44px;
    padding: 4px 0;
  }
  .person-name {
    font-size: var(--fs-ui);
    overflow-wrap: anywhere;
  }
  .person-name .muted {
    font-size: var(--fs-xs);
  }
</style>
