<script lang="ts">
  import { tick } from 'svelte';
  import Avatar from '../components/Avatar.svelte';
  import AgentDefaults from '../components/defaults/AgentDefaults.svelte';
  import Failure from '../components/Failure.svelte';
  import Icon from '../components/Icon.svelte';
  import { needsKey, offeredAccounts } from '../components/driver/driver';
  import SetupDialog from '../components/external/SetupDialog.svelte';
  import PairBrowserDialog from '../components/nodes/PairBrowserDialog.svelte';
  import Permit from '../components/permit/Permit.svelte';
  import NodeOffline from '../components/stop/NodeOffline.svelte';
  import { creating, find, recent, type Group, type Home } from '../lib/groups.svelte';
  import type { Net } from '../lib/net.svelte';
  import { externalsOn, nodes, outdated, type Computer } from '../lib/nodes.svelte';
  import { accountLabel, cliName, fingerprintOf, type AccountKind } from '../lib/onboard.svelte';
  import { prefs, t } from '../lib/prefs.svelte';
  import type { AIMemberRow } from '../lib/proto';
  import { href } from '../lib/route.svelte';
  import { clockOn, now } from '../lib/when';

  const externalDocs =
    'https://github.com/huanchong-99/SoloDawn/blob/main/install.md#bringing-in-other-ais';

  let { net }: { net: Net } = $props();
  const uid = $props.id();

  $effect(() => nodes.sync(net.homes));

  const computers = $derived(nodes.list(net));
  const pairable = $derived(computers.filter((comp) => comp.online && comp.info !== undefined));
  const foundAgents = $derived(
    pairable.flatMap((comp) => comp.info!.agents).filter((agent) => agent.agent !== 'external'),
  );
  const readyForFirstGroup = $derived(
    foundAgents.length > 0 &&
      foundAgents.every((agent) => agent.account !== null && Boolean(agent.defaults)) &&
      recent().length === 0 &&
      computers.every((comp) => hostedGroups(comp).length === 0),
  );
  const browsers = $derived((net.devices ?? []).filter((device) => device.kind === 'browser'));
  let pairing = $state(false);
  let setupFor = $state<{ group: Group; ai: AIMemberRow; opener: HTMLElement }>();
  const setupAi = $derived.by(() => {
    if (!setupFor) return undefined;
    const live = setupFor.group.member(setupFor.ai.id);
    return live?.kind === 'ai' ? live : setupFor.ai;
  });
  let choosing = $state<Record<string, boolean>>({});
  let busyAcct = $state<Record<string, boolean>>({});
  let acctFailed = $state<Record<string, string>>({});
  let busyRecheck = $state<Record<string, boolean>>({});
  let recheckFailed = $state<Record<string, string>>({});

  // What `host.info` says of the homes is as old as its last read: a group this browser has since
  // followed to another computer is no longer this one's.
  function hostedGroups(comp: Computer) {
    const map = new Map<string, string>();
    if (comp.info) {
      for (const entry of comp.info.homes) {
        const moved = (find(entry.g)?.home ?? comp.home) !== comp.home;
        if (entry.home === comp.info.device && !moved) map.set(entry.g, entry.name);
      }
    }
    for (const group of comp.home.groups) map.set(group.g, group.name);
    return [...map].map(([g, name]) => ({ g, name }));
  }

  const stateTone = (state: string) => (state === 'dormant' ? 'sleeping' : state);

  function stateLabel(state: string) {
    const known = [
      'working',
      'waiting',
      'dormant',
      'limited',
      'offline',
      'takeover',
      'paused',
    ] as const;
    const match = known.find((each) => each === state);
    return match ? t(`nodes.ai.state.${match}`) : state;
  }

  function trackedCard(event: Event): HTMLElement | null {
    const card =
      event.currentTarget instanceof Element
        ? event.currentTarget.closest<HTMLElement>('.node')
        : null;
    return card?.contains(document.activeElement) ? card : null;
  }

  function focusNodeCard(card: HTMLElement | null) {
    if (!card) return;
    card.tabIndex = -1;
    card.focus({ preventScroll: true });
  }

  /** Declares the account type, then corrects the members of this CLI. The choice stays open. */
  async function chooseAccount(
    event: Event & { currentTarget: HTMLInputElement },
    comp: Computer,
    agent: string,
    before: string | null,
    account: AccountKind,
  ) {
    if (!comp.info) return;
    const { device } = comp.info;
    const radio = event.currentTarget;
    const card = trackedCard(event);
    const key = `${device}:${agent}`;
    choosing[key] = busyAcct[key] = true;
    acctFailed[key] = '';
    focusNodeCard(card);
    const answer = await nodes.setAccount(comp.home, device, agent, account);
    if (answer.err) {
      acctFailed[key] = answer.err.code;
      for (const each of radio.closest('fieldset')!.querySelectorAll('input'))
        each.checked = each.value === before;
    } else await correct(device, agent, account);
    busyAcct[key] = false;
    await tick();
    if (document.activeElement === card) radio.focus();
  }

  async function correct(device: string, agent: string, account: string) {
    const key = `${device}:${agent}`;
    busyAcct[key] = true;
    acctFailed[key] = (await nodes.correct(device, agent, account))?.code ?? '';
    busyAcct[key] = false;
  }

  async function recheckAgent(home: Home, device: string, agent: string) {
    const key = `${device}:${agent}`;
    busyRecheck[key] = true;
    recheckFailed[key] = '';
    const answer = await nodes.recheck(home, device, agent);
    if (answer.err) recheckFailed[key] = answer.err.code;
    busyRecheck[key] = false;
  }

  function openSetup(group: Group, ai: AIMemberRow, opener: HTMLElement) {
    setupFor = { group, ai, opener };
  }

  function closeSetup() {
    const opener = setupFor?.opener;
    setupFor = undefined;
    opener?.focus();
  }
</script>

<div class="page">
  <div class="page-head">
    <div class="grow">
      <h2>{t('page.nodes')}</h2>
      <p>{t('nodes.lead')}</p>
    </div>
    <a class="btn" href={href('onboarding')}>
      <Icon name="plus" sm /><span>{t('nodes.add.computer')}</span>
    </a>
    <button type="button" class="btn" disabled={!pairable.length} onclick={() => (pairing = true)}>
      <Icon name="phone" sm /><span>{t('nodes.add.browser')}</span>
    </button>
  </div>

  {#if readyForFirstGroup}
    <div class="next-step">
      <button
        type="button"
        class="btn btn-primary"
        onclick={() => {
          creating.open = true;
          location.hash = href('groups');
        }}
      >
        <span>{t('nodes.next.group')}</span><Icon name="arrow" sm />
      </button>
    </div>
  {/if}

  {#if computers.length}
    {#each computers as comp, idx (comp.info?.device ?? comp.home)}
      {@const hosted = hostedGroups(comp)}
      {@const stopped = comp.online && comp.info?.offline}
      {@const relayed = comp.online && comp.path?.kind === 'relay'}
      <section class="card node" aria-labelledby={`${uid}-n-${idx}`}>
        <header class="row">
          <span class="node-ico"><Icon name="pc" /></span>
          <div class="grow">
            <h3 id={`${uid}-n-${idx}`}>{comp.info?.name ?? comp.home.name ?? ''}</h3>
            {#if comp.info}
              <p class="muted sub">
                {comp.info.os} · {t('nodes.node')}
                {comp.info.version}{#if comp.online}
                  {' '}· {t('nodes.sessions')
                    .replace('{open}', String(comp.info.open))
                    .replace('{max}', String(comp.info.max_open))}{/if}
              </p>
            {/if}
          </div>
          <span
            class="st"
            data-st={comp.online && !stopped ? 'ok' : comp.connecting ? 'linking' : 'offline'}
          >
            <i></i>{t(
              stopped
                ? 'stop.node.status'
                : comp.online
                  ? 'nodes.status.online'
                  : comp.connecting
                    ? 'nodes.status.connecting'
                    : 'nodes.status.offline',
            )}
          </span>
        </header>

        {#if comp.online || hosted.length}
          <dl class="kv">
            {#if comp.online}
              <dt>{t('nodes.link')}</dt>
              <dd>
                {#if comp.path?.kind === 'direct'}
                  <span class="who">
                    <span class="ok-ico"><Icon name="direct" sm /></span>
                    <span>
                      {t('nodes.conn.ok')}{#if comp.path.rtt !== undefined}<span class="muted">
                          {' '}· {comp.path.rtt} ms
                        </span>{/if}
                    </span>
                  </span>
                {:else if comp.path?.kind === 'relay'}
                  {@const mins = Math.max(1, Math.round((now() - comp.path.since) / 60_000))}
                  <span class="who relay-who">
                    <Icon name="relay" sm /><span>
                      <b>{t('nodes.relay')}</b><span class="muted">
                        {#if comp.path.rtt !== undefined}{' '}· {comp.path.rtt} ms{/if}{' '}· {t(
                          'nodes.relay.for',
                        ).replace('{n}', String(mins))}
                      </span>
                    </span>
                  </span>
                {:else}
                  <span class="muted">{t('nodes.conn.linking')}</span>
                {/if}
              </dd>
            {/if}
            {#if hosted.length}
              <dt>{t('nodes.hosts')}</dt>
              <dd>{hosted.map((group) => group.name).join(' · ')}</dd>
            {/if}
          </dl>
        {/if}

        {#if relayed}
          <div class="note" data-tone="dawn">
            <Icon name="alert" sm />
            <div class="grow">
              <b>{t('nodes.relay.title')}</b>
              {' '}{t('nodes.relay.body')}
            </div>
          </div>
        {/if}

        {#if hosted.length}
          <p class="note" data-tone="dawn">
            <Icon name="home" sm />
            <span>
              <b>
                {t(hosted.length === 1 ? 'nodes.hosts.warnOne' : 'nodes.hosts.warn').replace(
                  '{n}',
                  String(hosted.length),
                )}
              </b>
              {' '}{t('nodes.hosts.body')}
            </span>
          </p>
        {/if}

        {#if comp.online && comp.info}
          {#key comp.home.ctl}
            <Permit
              name={comp.info.name}
              os={comp.info.os}
              relayed={comp.path?.kind === 'relay'}
              permissions={comp.info.permissions}
              ask={(body) => nodes.permit(comp.home, body)}
              plain
            />
          {/key}
          <NodeOffline home={comp.home} />
        {/if}

        {#if comp.info}
          {#each comp.info.agents.filter((entry) => entry.agent !== 'external') as agent (agent.agent)}
            {@const label = cliName(agent.agent)}
            {@const acctKey = `${comp.info.device}:${agent.agent}`}
            {@const open = agent.account === null || choosing[acctKey] === true}
            {@const behind = agent.account
              ? outdated(comp.info.device, agent.agent, agent.account)
              : []}
            <div class="ai-row">
              <div class="row">
                <Avatar id={agent.agent} name={label} cli={agent.agent} />
                <div class="grow">
                  <div class="row ai-title">
                    <b>{label}</b>
                    <span class="mono hint">v{agent.cli_version}</span>
                    <span class="badge" data-tone={agent.account ? undefined : 'dawn'}>
                      {agent.account ? accountLabel(agent.account) : t('nodes.account.unset')}
                    </span>
                  </div>
                  {#if !comp.online}
                    <p class="st" data-st="offline"><i></i>{t('nodes.ai.offline')}</p>
                  {:else if stopped}
                    <p class="st" data-st="offline"><i></i>{t('stop.ai.offline')}</p>
                  {:else if !agent.login_ok}
                    <p class="st" data-st="down">
                      <i></i>{t(
                        needsKey(agent.driver)
                          ? 'nodes.ai.nokey'
                          : agent.account !== null
                            ? 'nodes.ai.loginExpired'
                            : 'nodes.ai.notSignedIn',
                      )}
                    </p>
                  {:else}
                    <p class="st"><i></i>{t('nodes.ai.signedIn')}</p>
                  {/if}
                </div>
                {#if agent.account !== null}
                  <button
                    type="button"
                    class="btn btn-sm btn-ghost turn"
                    aria-expanded={open}
                    aria-label={`${t('nodes.account.change')} · ${label}`}
                    onclick={() => (choosing[acctKey] = !open)}
                  >
                    {t('nodes.account.change')}<Icon name="down" sm />
                  </button>
                {/if}
              </div>

              {#if comp.online && !stopped && !agent.login_ok && (agent.account !== null || needsKey(agent.driver))}
                {@const device = comp.info.device}
                {@const recheckErr = recheckFailed[acctKey]}
                {@const texts = needsKey(agent.driver) ? 'nodes.ai.nokey' : 'nodes.ai.reauth'}
                <div class="note" data-tone="danger" role="status">
                  <Icon name="alert" sm />
                  <div class="grow reauth">
                    <p>
                      <b>{t(`${texts}.title`).replace('{cli}', label)}</b>
                      {' '}{t(`${texts}.body`).replace('{name}', comp.info.name)}
                    </p>
                    <button
                      type="button"
                      class="btn btn-sm"
                      disabled={Boolean(busyRecheck[acctKey])}
                      onclick={() => void recheckAgent(comp.home, device, agent.agent)}
                    >
                      {t(`${texts}.check`)}
                    </button>
                    {#if recheckErr}
                      <Failure code={recheckErr} />
                    {/if}
                  </div>
                </div>
              {/if}

              {#if open}
                <header class="card-head">
                  <h4 class="kind">{t('pairing.acct.title').replace('{name}', label)}</h4>
                </header>
                <fieldset class="acct" disabled={!comp.online || busyAcct[acctKey]}>
                  <legend class="sr">{t('pairing.acct.legend')} · {label}</legend>
                  {#each offeredAccounts(agent.driver) as acct (acct)}
                    <label>
                      <input
                        type="radio"
                        name={`${uid}-acct-${idx}-${agent.agent}`}
                        value={acct}
                        checked={agent.account === acct}
                        onchange={(event) =>
                          void chooseAccount(event, comp, agent.agent, agent.account, acct)}
                      />
                      <span>
                        <b>{accountLabel(acct)}</b>
                        <span>{t(`pairing.acct.${acct}_body`)}</span>
                      </span>
                    </label>
                  {/each}
                </fieldset>
                <p class="hint">{t('pairing.acct.hint')}</p>
              {/if}
              {#if behind.length && !busyAcct[acctKey]}
                {@const device = comp.info.device}
                <div class="note behind" data-tone="dawn">
                  <Icon name="alert" sm />
                  <span class="grow">
                    {t('nodes.account.behind').replace('{groups}', () =>
                      behind.map(({ group }) => group.name).join(' · '),
                    )}
                  </span>
                  <button
                    type="button"
                    class="btn btn-sm"
                    onclick={() => void correct(device, agent.agent, agent.account!)}
                  >
                    {t('nodes.account.again')}
                  </button>
                </div>
              {/if}
              {#if acctFailed[acctKey]}<Failure code={acctFailed[acctKey]} />{/if}
              {#if agent.account !== null}<AgentDefaults {comp} {agent} />{/if}

              {#if agent.groups.length}
                {#each agent.groups as entry (entry.member)}
                  {@const group = find(entry.g)}
                  {@const groupName =
                    group?.name ?? comp.info.homes.find((h) => h.g === entry.g)?.name ?? entry.g}
                  {@const member = group?.member(entry.member)}
                  {@const isSec = member?.kind === 'ai' && member.secretary}
                  <!-- The member row follows every change; `host.info` is as old as its last read. -->
                  {@const live = member?.kind === 'ai' ? member : entry}
                  {@const state = comp.online ? live.state : 'offline'}
                  {@const taskRow = group?.task(live.task)}
                  <div class="perm">
                    <span class="row">
                      <span>
                        <a href={href('chat', { g: entry.g })}>{groupName}</a>{#if member}<span
                            class="muted"
                          >
                            {' '}· {member.name}
                          </span>{/if}
                      </span>
                      {#if isSec}
                        <span class="badge">{t('nodes.ai.secretary')}</span>
                      {/if}
                    </span>
                    <span class="st" data-st={stateTone(state)}>
                      <i></i>{stateLabel(state)}{#if taskRow}
                        {' '}· T-{taskRow.num}{/if}
                    </span>
                    {#if member?.kind === 'ai'}
                      <span class="perm-def">
                        {#if member.follow}
                          <span class="def-follow">{t('defaults.follow')}</span>
                        {:else}
                          <span class="badge">{t('defaults.own')}</span>
                        {/if}
                      </span>
                    {/if}
                    <p class="path-row">
                      <Icon name="folder" sm />
                      <span class="sr">{t('nodes.ai.folder')}</span>
                      <code>{entry.workspace}</code>
                    </p>
                  </div>
                {/each}
              {:else}
                <p class="hint">{t('nodes.ai.nogroups')}</p>
              {/if}
            </div>
          {/each}
          {#if comp.info.agents.some((entry) => entry.agent === 'external')}
            {@const externals = externalsOn(comp)}
            <section class="ai-row ext" aria-labelledby={`${uid}-ext-${idx}`}>
              <div class="row ext-head">
                <Avatar id="external" name={t('external.agent')} cli="external" />
                <div class="grow ext-copy">
                  <h4 class="ext-title" id={`${uid}-ext-${idx}`}>{t('nodes.ext.title')}</h4>
                  <p class="hint">{t('nodes.ext.lead')}</p>
                  <p class="hint">
                    {t('nodes.ext.how')}{' '}
                    <a class="ext-docs" href={externalDocs} target="_blank" rel="noopener">
                      {t('nodes.ext.docs')}<Icon name="arrow" sm /><span class="sr">
                        {t('nodes.ext.newTab')}
                      </span>
                    </a>
                  </p>
                </div>
              </div>
              {#if externals.length}
                <ul class="ext-list">
                  {#each externals as item (item.member)}
                    <li class="perm">
                      <span>
                        <a href={href('chat', { g: item.g })}>
                          {item.groupName}
                        </a>{#if item.name}<span class="muted">
                            {' '}· {item.name}{#if item.tool}{' '}· {item.tool}{/if}
                          </span>{:else}<span class="muted">
                            {' '}· {t('nodes.ext.unknown')}
                          </span>{/if}
                      </span>
                      <span class="st" data-st={stateTone(item.state)}>
                        <i></i>{stateLabel(item.state)}{#if item.task}
                          {' '}· T-{item.task.num}{/if}
                      </span>
                      {#if item.group && item.ai && item.ai.user === item.group.home.me.user}
                        <button
                          type="button"
                          class="btn btn-sm"
                          aria-label={t('nodes.ext.setup.of')
                            .replace('{name}', () => item.name!)
                            .replace('{group}', () => item.groupName)}
                          onclick={(event) => openSetup(item.group!, item.ai!, event.currentTarget)}
                        >
                          {t('external.setup.open')}
                        </button>
                      {/if}
                      <p class="path-row">
                        <Icon name="folder" sm />
                        <span class="sr">{t('nodes.ai.folder')}</span>
                        <code>{item.workspace}</code>
                      </p>
                    </li>
                  {/each}
                </ul>
              {:else}
                <p class="hint ext-none">{t('nodes.ext.none')}</p>
              {/if}
            </section>
          {/if}
        {/if}
      </section>
    {/each}
  {:else if !net.loading}
    <div class="empty blank">
      <span class="blank-mark"><Icon name="pc" /></span>
      <h3>{t('nodes.empty.title')}</h3>
      <p>{t('nodes.empty.body')}</p>
    </div>
  {/if}

  {#if browsers.length}
    <section class="card browsers" aria-labelledby={`${uid}-browsers`}>
      <header class="row">
        <span class="node-ico"><Icon name="phone" /></span>
        <div class="grow">
          <h3 id={`${uid}-browsers`}>{t('nodes.browsers.title')}</h3>
          <p class="muted sub">{t('nodes.browsers.lead')}</p>
        </div>
        <!-- The way to the settings page, where devices are removed: a link in the accent whose
             arrow leans forward under the pointer. -->
        <a class="btn btn-sm btn-ghost manage" href={href('settings')}>
          <span>{t('nodes.browsers.manage')}</span><Icon name="arrow" sm />
        </a>
      </header>
      <ul>
        {#each browsers as device (device.id)}
          <li class="row">
            <b>{device.name}</b>
            {#if device.self}<span class="badge">{t('pairing.browser.card')}</span>{/if}
            <span class="muted print">
              {t('pairing.step.fingerprint')}
              {#await fingerprintOf(device.id) then print}<code>{print}</code>{/await}
            </span>
            <span class="grow"></span>
            {#if device.added}
              <span class="hint">
                {t('nodes.browsers.added').replace(
                  '{time}',
                  clockOn(device.added, now(), prefs.lang),
                )}
              </span>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
</div>

<PairBrowserDialog bind:open={pairing} {net} />

{#if setupFor && setupAi}
  {#key `${setupFor.group.g}:${setupFor.ai.id}`}
    <SetupDialog group={setupFor.group} ai={setupAi} onclose={closeSetup} />
  {/key}
{/if}

<style>
  /* The page's actions are small and plain. */
  .page-head .btn {
    height: var(--ctl-sm);
    padding: 0 10px;
    border-radius: 8px;
    font-size: var(--fs-sm);
  }
  .next-step {
    display: flex;
  }
  /* A computer is a card: its head, what is known of it, and its AIs as a list under hairlines.
     The owner's browsers are one such card, a browser to a line. */
  .node,
  .browsers {
    padding: 0;
    gap: 0;
  }
  :is(.node, .browsers) > header {
    gap: var(--sp-3);
    padding: var(--sp-4);
  }
  .manage {
    padding-inline: 10px 8px;
    color: var(--sky);
    --hover: var(--sky-soft);
  }
  .manage :global(.i) {
    transition: transform var(--dur-2) var(--ease-out);
  }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) {
    .manage:hover :global(.i) {
      transform: translateX(2px);
    }
  }
  .browsers li {
    border-top: 1px solid var(--line);
    padding: var(--sp-3) var(--sp-4);
    font-size: var(--fs-sm);
  }
  .browsers b {
    font-weight: 500;
  }
  .print {
    white-space: nowrap;
  }
  .node > header h3 {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    flex-wrap: wrap;
  }
  .sub {
    font-size: var(--fs-xs);
    margin-top: 2px;
  }
  /* Online or not, as a pill: told by the shape of its dot and by its words. */
  .node > header .st {
    height: 22px;
    padding: 0 10px 0 8px;
    border-radius: var(--r-full);
    background: var(--surface-2);
    font-size: var(--fs-xs);
  }
  .node > .kv,
  .node > .note {
    margin: 0 var(--sp-4) var(--sp-4);
  }
  /* This computer is the home of groups: it asks for attention, so it stands on dawn. */
  .node > p.note {
    background: var(--dawn-soft);
  }
  .node-ico {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: var(--r-md);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    vertical-align: middle;
  }
  .ok-ico {
    display: inline-grid;
    color: var(--ok);
  }
  .relay-who {
    color: var(--dawn-text);
  }
  .ai-row {
    border-top: 1px solid var(--line);
    padding: var(--sp-4);
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
  }
  .ai-row > .row {
    gap: var(--sp-3);
  }
  .ai-title {
    gap: 6px;
  }
  .ai-title b {
    font-weight: 500;
  }
  .ai-row p.st {
    margin-top: 1px;
    font-size: var(--fs-xs);
  }
  .ext-head {
    align-items: flex-start;
    flex-wrap: nowrap;
  }
  .ext-copy {
    display: flex;
    flex-direction: column;
    gap: var(--sp-1);
  }
  .ext-copy p {
    max-width: 72ch;
  }
  .ext-title {
    font-size: var(--fs-ui);
    font-weight: 500;
    color: var(--text);
  }
  .ext p.hint {
    display: block;
    font-size: var(--fs-sm);
    color: var(--text-2);
    line-height: 1.5;
  }
  .ext-docs {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    white-space: nowrap;
  }
  .ext-list,
  .ext-none {
    padding-left: calc(var(--av, 36px) + var(--sp-3));
  }
  .ext-list {
    display: flex;
    flex-direction: column;
    gap: var(--sp-3);
  }
  .ext p.hint.ext-none {
    color: var(--text-3);
  }
  .behind {
    align-items: center;
  }
  .reauth {
    display: grid;
    gap: var(--sp-2);
    justify-items: start;
  }
  .turn {
    margin-right: -6px;
  }
  .turn :global(.i) {
    transition: transform var(--dur-2) var(--ease);
  }
  .turn[aria-expanded='true'] :global(.i) {
    transform: rotate(180deg);
  }
  .perm {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-2) var(--sp-3);
    font-size: var(--fs-sm);
  }
  .perm > span:first-child {
    flex: 1;
    min-width: 0;
  }
  .perm-def {
    flex-basis: 100%;
    margin-top: calc(2px - var(--sp-2));
  }
  .def-follow {
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  /* The folder of the membership above it: a quiet line right under it, no fill. */
  .perm .path-row {
    flex-basis: 100%;
    align-self: stretch;
    min-height: 0;
    margin-top: calc(2px - var(--sp-2));
    padding: 0;
    background: none;
    color: var(--text-3);
    font-size: var(--fs-xs);
  }
  .perm .path-row code {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .empty {
    margin-top: var(--sp-8);
  }
  @media (max-width: 640px) {
    .perm {
      flex-direction: column;
      align-items: flex-start;
      gap: 4px;
    }
    .perm-def {
      flex-basis: auto;
      margin-top: 0;
    }
    .perm .path-row {
      flex-basis: auto;
      margin-top: -2px;
    }
  }
</style>
