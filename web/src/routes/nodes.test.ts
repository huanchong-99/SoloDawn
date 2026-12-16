import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, show } from '../../features/page';
import { creating, Group, Home, homes } from '../lib/groups.svelte';
import { goldens } from '../lib/mock';
import type { Net } from '../lib/net.svelte';
import { fingerprintOf } from '../lib/onboard.svelte';
import { nodes } from '../lib/nodes.svelte';
import { prefs } from '../lib/prefs.svelte';
import * as p from '../lib/proto';
import { href } from '../lib/route.svelte';
import { clockOn } from '../lib/when';
import Nodes from './Nodes.svelte';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(async () => {
  await closePage();
  creating.open = false;
  homes.length = 0;
  nodes.infos.clear();
});

const me = { user: 'alex', sign: async (payload: string) => ({ p: payload, k: 'k', s: 's' }) };

function computer(device: string, name: string) {
  const home = new Home(me);
  Object.assign(home, { device, name, owner: true });
  return home;
}

it('lists a group that moved on the computer it moved to, and not on the one it left', () => {
  const old = computer('old-node', 'Old computer');
  const fresh = computer('new-node', 'New computer');
  const human = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const group = new Group(fresh, human.g);
  group.name = 'Website';
  fresh.groups = [group];
  // Both computers still hold the `host.info` read before the move: it says the old one is the home.
  const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const homed = [{ g: human.g, home: 'old-node', name: 'Website' }];
  nodes.infos.set(old, { ...info, device: 'old-node', name: 'Old computer', homes: homed });
  nodes.infos.set(fresh, { ...info, device: 'new-node', name: 'New computer', homes: homed });
  homes.push(old, fresh);
  const net: Net = { source: 'mock', homes, path: () => undefined };
  show(Nodes, { net });
  const hosted = all('section.node').map((card) => card.querySelector('.kv dd')?.textContent);
  expect(hosted).toEqual([undefined, 'Website']);
});

it("follows each AI's member row live, not the state of the last host.info read", () => {
  const box = computer('node-1', 'Workstation');
  // Online, with no `host.info` read after the one below.
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const entry = info.agents[0].groups[0];
  const task = p.decode(p.TaskRow, goldens['row-task']);
  const ai = p.decode(p.AIMemberRow, goldens['row-member-ai']);
  const group = new Group(box, entry.g);
  group.name = 'Website';
  // The last read said that the AI works on T-12; since then the group has seen its turn end.
  group.apply([task, { ...ai, id: entry.member, state: 'dormant', task: undefined }]);
  box.groups = [group];
  nodes.infos.set(box, {
    ...info,
    offline: false,
    agents: [{ ...info.agents[0], groups: [{ ...entry, state: 'working', task: task.id }] }],
  });
  homes.push(box);
  show(Nodes, { net: { source: 'mock', homes, path: () => undefined } });
  const state = () => all('.perm .st').map((el) => el.textContent!.replace(/\s+/g, ' ').trim());
  expect(state()).toEqual(['Dormant']);
  group.apply([{ ...ai, id: entry.member, state: 'working', task: task.id, seq: ai.seq + 1 }]);
  flushSync();
  expect(state()).toEqual(['Working · T-12']);
});

it('distinguishes expired login from unconfigured account across pushed host.info without re-fetching on open', async () => {
  const box = computer('node-1', 'Workstation');
  const { permissions: _permissions, ...answer } = p.decode(
    p.HostInfo,
    goldens['host-info-answer'],
  );
  let calls = 0;
  box.ctl = {
    request: vi.fn(async () => {
      calls += 1;
      return answer;
    }) as unknown as p.Ctl['request'],
  };
  homes.push(box);

  nodes.sync([box]);
  await vi.waitFor(() => expect(nodes.infos.get(box)).toBeDefined());
  expect(calls).toBe(1);

  const net: Net = { source: 'mock', homes, path: () => undefined };
  show(Nodes, { net });
  flushSync();
  expect(calls).toBe(1);
  const initialClaudeSt = all('.card.node .ai-row')
    .find((el) => el.textContent?.includes('Claude Code'))
    ?.querySelector('.st');
  expect(initialClaudeSt?.textContent?.trim()).toBe('No sign-in problem seen');
  expect(initialClaudeSt?.hasAttribute('data-st')).toBe(false);

  const push = p.decode(p.HostInfoPush, goldens['host-info-push']);
  nodes.receive(box, {
    ...push,
    device: answer.device,
    name: answer.name,
    offline: false,
    agents: answer.agents.map((a) =>
      a.agent === 'claude' ? { ...a, account: 'personal', login_ok: false } : a,
    ),
  });
  flushSync();

  const cards = all('.card.node .ai-row');
  const claudeRow = cards.find((el) => el.textContent?.includes('Claude Code'))!;
  const codexRow = cards.find((el) => el.textContent?.includes('Codex'))!;
  expect(claudeRow.querySelector('.st')!.textContent!.trim()).toBe('Sign-in expired');
  expect(claudeRow.querySelector('.note[data-tone="danger"]')?.textContent).toContain(
    'Claude Code needs to sign in again.',
  );
  expect(claudeRow.querySelector('.note[data-tone="danger"]')?.textContent).toContain(
    'Run it directly on workstation',
  );
  // Codex has account: null and login_ok: false -> stays Not signed in without reauth alert.
  expect(codexRow.querySelector('.st')!.textContent!.trim()).toBe('Not signed in');
  expect(codexRow.querySelector('.note[data-tone="danger"]')).toBeNull();

  // Pushing updated host.info with login_ok = true clears the alert immediately.
  nodes.receive(box, {
    ...push,
    device: answer.device,
    name: answer.name,
    offline: false,
  });
  flushSync();
  const updatedClaude = all('.card.node .ai-row').find((el) =>
    el.textContent?.includes('Claude Code'),
  )!;
  expect(updatedClaude.querySelector('.st')!.textContent!.trim()).toBe('No sign-in problem seen');
  expect(updatedClaude.querySelector('.st')!.hasAttribute('data-st')).toBe(false);
  expect(updatedClaude.querySelector('.note[data-tone="danger"]')).toBeNull();
});

it('re-checks an expired AI sign-in on Nodes, handles bad_request, and clears on host.info push', async () => {
  const box = computer('node-recheck', 'Workstation');
  const { permissions: _permissions, ...answer } = p.decode(
    p.HostInfo,
    goldens['host-info-answer'],
  );
  const expired: p.HostInfoPush = {
    ...p.decode(p.HostInfoPush, goldens['host-info-push']),
    device: answer.device,
    name: answer.name,
    offline: false,
    agents: answer.agents.map((a) =>
      a.agent === 'claude' ? { ...a, account: 'personal', login_ok: false } : a,
    ),
  };
  let resolveRecheck!: (value: unknown) => void;
  const request = vi.fn(async (req: { t: string; env?: p.Envelope }): Promise<any> => {
    if (req.t === 'host.info') return { re: 1, ok: true, ...expired };
    return new Promise((resolve) => {
      resolveRecheck = resolve;
    });
  });
  box.ctl = { request: request as unknown as p.Ctl['request'] };
  homes.push(box);

  const claudeRow = () =>
    all('.card.node .ai-row').find((el) => el.textContent?.includes('Claude Code'))!;
  const checkBtn = () => claudeRow().querySelector<HTMLButtonElement>('.note button')!;

  show(Nodes, { net: { source: 'mock', homes, path: () => undefined } });
  await vi.waitFor(() => {
    flushSync();
    expect(claudeRow()?.querySelector('.note[data-tone="danger"]')).toBeInstanceOf(HTMLElement);
  });

  expect(checkBtn().textContent!.trim()).toBe('I signed in again — check');

  // First click: disabled while in flight, sends signed agent.recheck, does not re-read host.info.
  checkBtn().click();
  flushSync();
  expect(checkBtn().disabled).toBe(true);
  await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
  expect(p.decode(p.AgentRecheck, request.mock.calls[1][0].env!.p)).toMatchObject({
    t: 'agent.recheck',
    to: answer.device,
    agent: 'claude',
  });
  resolveRecheck({ re: 2, err: { code: 'bad_request', msg: 'bad' } });
  await vi.waitFor(() => {
    flushSync();
    expect(checkBtn().disabled).toBe(false);
    expect(claudeRow().querySelector('.note [role=alert]')?.textContent?.trim()).toBe(
      'Not sent: the home refused it as too long or malformed.',
    );
  });
  expect(request).toHaveBeenCalledTimes(2);

  // Retry clears the prior error immediately while in flight, then completes.
  let resolveRetry!: (value: unknown) => void;
  request.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        resolveRetry = resolve;
      }),
  );
  checkBtn().click();
  flushSync();
  expect(checkBtn().disabled).toBe(true);
  expect(claudeRow().querySelector('.note [role=alert]')).toBeNull();
  await vi.waitFor(() => expect(resolveRetry).toBeTypeOf('function'));
  resolveRetry({ re: 3, ok: true });
  await vi.waitFor(() => expect(checkBtn().disabled).toBe(false));

  // Pushing host.info with login_ok = true clears the alert.
  nodes.receive(box, {
    ...expired,
    agents: expired.agents.map((a) => (a.agent === 'claude' ? { ...a, login_ok: true } : a)),
  });
  flushSync();
  expect(claudeRow().querySelector('.note[data-tone="danger"]')).toBeNull();
  expect(claudeRow().querySelector('.st')!.textContent!.trim()).toBe('No sign-in problem seen');
});

it('says that a CLI which runs with an API key only has none, not that it must sign in', async () => {
  prefs.lang = 'en';
  const box = computer('node-nokey', 'Workstation');
  const { permissions: _permissions, ...answer } = p.decode(
    p.HostInfo,
    goldens['host-info-answer'],
  );
  box.ctl = {
    request: vi.fn(async () => ({
      ...answer,
      agents: answer.agents.map((a) =>
        a.agent === 'claude'
          ? { ...a, account: null, login_ok: false, driver: { ...a.driver, accounts: ['api_key'] } }
          : a,
      ),
    })) as unknown as p.Ctl['request'],
  };
  homes.push(box);
  show(Nodes, { net: { source: 'mock', homes, path: () => undefined } });
  const row = () => all('.card.node .ai-row').find((el) => el.textContent?.includes('Claude Code'));
  await vi.waitFor(() => {
    flushSync();
    expect(row()?.querySelector('.st')?.textContent?.trim()).toBe('No working API key');
  });
  const note = row()!.querySelector('.note[data-tone="danger"]')!;
  expect(note.textContent).toContain('Claude Code has no working API key.');
  expect(note.textContent).not.toContain('sign in again');
  expect(note.querySelector('button')!.textContent!.trim()).toBe('I added a key — check');
});

it("lists the owner's browsers, each with its fingerprint and when it was added", async () => {
  const [web, phone, node] = [
    'akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs',
    'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q',
    'rZNvy-1jH6Z-BcPqA5U5BQrZNvy-1jH6Z-BcPqA5U5BQ',
  ];
  const added = 1763600000000;
  const net: Net = {
    source: 'live',
    homes,
    path: () => undefined,
    devices: [
      { id: web, kind: 'browser', name: 'Browser', by: web, self: true },
      { id: node, kind: 'node', name: 'workstation', by: web, added, self: false },
      { id: phone, kind: 'browser', name: 'Phone', by: node, added, self: false },
    ],
  };
  show(Nodes, { net });
  const prints = [await fingerprintOf(web), await fingerprintOf(phone)];
  await vi.waitFor(() => expect(all('.browsers code').map((el) => el.textContent)).toEqual(prints));
  const rows = all('.browsers li').map((row) => row.textContent!.replace(/\s+/g, ' ').trim());
  expect(rows).toEqual([
    `Browser This browser Fingerprint ${prints[0]}`,
    `Phone Fingerprint ${prints[1]} Added ${clockOn(added, Date.now(), 'en')}`,
  ]);
  expect(all('.browsers h3').map((el) => el.textContent)).toEqual(['Browsers and phones']);
  const manage = one<HTMLAnchorElement>('.browsers header a');
  expect([manage.textContent!.trim(), manage.getAttribute('href')]).toEqual([
    'Manage my devices',
    href('settings'),
  ]);
  prefs.lang = 'zh-CN';
  flushSync();
  expect(manage.textContent!.trim()).toBe('管理我的设备');
  prefs.lang = 'en';
});

it('shows no list of browsers before the owner has devices', () => {
  show(Nodes, { net: { source: 'live', homes, path: () => undefined, devices: [] } });
  expect(all('.browsers')).toEqual([]);
});

it('suppresses the empty-computers state while net.loading is true', async () => {
  const state = { loading: true };
  const net: Net = {
    source: 'live',
    homes,
    path: () => undefined,
    get loading() {
      return state.loading;
    },
  };
  show(Nodes, { net });
  expect(all('.empty.blank')).toEqual([]);

  state.loading = false;
  await closePage();
  show(Nodes, { net });
  expect(all('.empty.blank')).toHaveLength(1);
  expect(one('.empty.blank h3').textContent).toBe('No computers connected yet');
});

it('shows the Next: create your first group button only when all found non-external CLIs have account and defaults and no group exists', () => {
  const box = computer('node-ready', 'Workstation');
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const readyDefaults = { model: 'sonnet', effort: 'medium', tier: 'standard', skills: 'coding' };
  const makeInfo = (
    agents: p.HostInfoPush['agents'],
    homed: p.HostInfoPush['homes'] = [],
  ): p.HostInfoPush => ({
    ...base,
    device: 'node-ready',
    name: 'Workstation',
    homes: homed,
    agents,
  });

  // External-only CLI -> no next-step button.
  nodes.infos.set(
    box,
    makeInfo([{ ...base.agents[0], agent: 'external', account: null, defaults: undefined }]),
  );
  homes.push(box);
  show(Nodes, { net: { source: 'live', homes, path: () => undefined } });
  expect(all('.next-step')).toEqual([]);

  // Account set, defaults missing -> hidden.
  nodes.infos.set(
    box,
    makeInfo([{ ...base.agents[0], agent: 'claude', account: 'personal', defaults: undefined }]),
  );
  flushSync();
  expect(all('.next-step')).toEqual([]);

  // Account null, defaults set -> hidden.
  nodes.infos.set(
    box,
    makeInfo([{ ...base.agents[0], agent: 'claude', account: null, defaults: readyDefaults }]),
  );
  flushSync();
  expect(all('.next-step')).toEqual([]);

  // Non-external CLI ready (external ignored) and no groups -> shown in en and zh-CN.
  nodes.infos.set(
    box,
    makeInfo([
      { ...base.agents[0], agent: 'claude', account: 'personal', defaults: readyDefaults },
      { ...base.agents[0], agent: 'external', account: null, defaults: undefined },
    ]),
  );
  flushSync();
  const btn = one<HTMLButtonElement>('.page-head + .next-step button.btn-primary');
  expect(btn.textContent?.trim()).toBe('Next: create your first group');

  prefs.lang = 'zh-CN';
  flushSync();
  expect(btn.textContent?.trim()).toBe('下一步：建第一个群');
  prefs.lang = 'en';
  flushSync();

  // Clicking sets creating.open and navigates to #/groups.
  btn.click();
  expect(creating.open).toBe(true);
  expect(location.hash).toBe('#/groups');
  creating.open = false;

  // Once a hosted group exists on a computer, the button hides.
  nodes.infos.set(
    box,
    makeInfo(
      [{ ...base.agents[0], agent: 'claude', account: 'personal', defaults: readyDefaults }],
      [{ g: 'g-1', home: 'node-ready', name: 'Website' }],
    ),
  );
  flushSync();
  expect(all('.next-step')).toEqual([]);

  // Clear hosted group but add a group in recent() -> stays hidden.
  nodes.infos.set(
    box,
    makeInfo([
      { ...base.agents[0], agent: 'claude', account: 'personal', defaults: readyDefaults },
    ]),
  );
  const g = new Group(box, 'g-2');
  g.name = 'Team';
  box.groups = [g];
  flushSync();
  expect(all('.next-step')).toEqual([]);
});

it('renders the External AIs block after managed rows, excludes external from account pickers, and hides the block on older nodes', () => {
  const box = computer('node-ext', 'Workstation');
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const extAgent = base.agents.find((a) => a.agent === 'external')!;
  const managed = base.agents.filter((a) => a.agent !== 'external');

  // Older node without external agent -> no External AIs section.
  nodes.infos.set(box, { ...base, device: 'node-ext', offline: false, agents: managed });
  homes.push(box);
  show(Nodes, { net: { source: 'live', homes, path: () => undefined } });
  expect(all('section.ai-row.ext')).toEqual([]);

  // Node with external entry (empty groups) -> renders after managed rows with empty hint and no fieldset.acct.
  nodes.infos.set(box, {
    ...base,
    device: 'node-ext',
    offline: false,
    agents: [...managed, { ...extAgent, groups: [] }],
  });
  flushSync();
  const rows = all('.card.node .ai-row');
  expect(rows).toHaveLength(managed.length + 1);
  const extSection = rows.at(-1)!;
  expect(extSection.tagName).toBe('SECTION');
  expect(extSection.classList.contains('ext')).toBe(true);
  expect(extSection.querySelector('h4.ext-title')?.textContent).toBe('External AIs');
  expect(extSection.getAttribute('aria-labelledby')).toBe(
    extSection.querySelector('h4.ext-title')?.id,
  );
  expect(extSection.querySelector('fieldset.acct')).toBeNull();
  expect(extSection.textContent).toContain('None added on this computer yet.');
  const docs = extSection.querySelector<HTMLAnchorElement>('a.ext-docs')!;
  expect(docs.getAttribute('href')).toBe(
    'https://github.com/huanchong-99/SoloDawn/blob/main/install.md#bringing-in-other-ais',
  );
  expect(docs.getAttribute('target')).toBe('_blank');
  expect(docs.getAttribute('rel')).toBe('noopener');
  expect(docs.querySelector('.sr')?.textContent).toBe('(opens in a new tab)');
});

it('opens SetupDialog from the External AIs block and returns focus on close', async () => {
  const extAi = p.decode(p.AIMemberRow, goldens['row-member-ai-external']);
  const ownerMe = {
    user: extAi.user,
    sign: async (payload: string) => ({ p: payload, k: 'k', s: 's' }),
  };
  const box = new Home(ownerMe);
  Object.assign(box, { device: extAi.host, name: 'Workstation', owner: true });
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const group = new Group(box, extAi.g);
  group.name = 'Website';
  group.apply([{ ...extAi, name: 'Scout', tool: 'Cursor', state: 'waiting' }]);
  box.groups = [group];

  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const extAgent = base.agents.find((a) => a.agent === 'external')!;
  nodes.infos.set(box, {
    ...base,
    device: extAi.host,
    offline: false,
    agents: [
      ...base.agents.filter((a) => a.agent !== 'external'),
      {
        ...extAgent,
        groups: [
          {
            g: extAi.g,
            member: extAi.id,
            workspace: '/home/dev/website',
            level: 3,
            state: 'waiting',
            queued: 0,
            watchers: [],
          },
        ],
      },
    ],
  });
  homes.push(box);
  show(Nodes, { net: { source: 'live', homes, path: () => undefined } });

  const item = one('section.ai-row.ext ul.ext-list li.perm');
  const first = item.querySelector(':scope > span:first-child')!;
  expect(first.classList.contains('row')).toBe(false);
  expect(first.textContent).toBe('Website · Scout · Cursor');
  const setupBtn = one<HTMLButtonElement>('section.ai-row.ext button[aria-label]');
  expect(setupBtn.textContent?.trim()).toBe('Setup');
  expect(setupBtn.getAttribute('aria-label')).toBe('Set up Scout in Website');
  setupBtn.focus();
  setupBtn.click();
  flushSync();

  const dialog = one<HTMLDialogElement>('dialog.setup');
  expect(dialog.open).toBe(true);
  expect(dialog.querySelector('h2')?.textContent).toBe('External AI setup · Scout');
  expect(dialog.querySelector('textarea')?.value).toContain(extAi.id);

  one<HTMLButtonElement>('dialog.setup header button').click();
  flushSync();
  expect(all('dialog.setup')).toEqual([]);
  expect(document.activeElement).toBe(setupBtn);
});

it('shows unknown member fallback without a Setup button for an unreadable group or another owner', () => {
  const box = computer('node-unreadable', 'Workstation');
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const extAi = p.decode(p.AIMemberRow, goldens['row-member-ai-external']);
  const otherGroup = new Group(box, 'BBBBBBBBBBBBBBBBBBBBBA');
  otherGroup.name = 'Shared';
  otherGroup.apply([
    {
      ...extAi,
      id: '222222222222222222222A',
      g: otherGroup.g,
      user: 'someone-else',
      name: 'PeerBot',
      tool: undefined,
      state: 'waiting',
    },
  ]);
  box.groups = [otherGroup];

  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const extAgent = base.agents.find((a) => a.agent === 'external')!;
  nodes.infos.set(box, {
    ...base,
    device: 'node-unreadable',
    offline: false,
    homes: [{ g: extAi.g, home: 'node-unreadable', name: 'Private' }],
    agents: [
      {
        ...extAgent,
        groups: [
          {
            g: extAi.g,
            member: extAi.id,
            workspace: '/home/dev/private',
            level: 3,
            state: 'waiting',
            queued: 0,
            watchers: [],
          },
          {
            g: otherGroup.g,
            member: '222222222222222222222A',
            workspace: '/home/dev/shared',
            level: 3,
            state: 'waiting',
            queued: 0,
            watchers: [],
          },
        ],
      },
    ],
  });
  homes.push(box);
  show(Nodes, { net: { source: 'live', homes, path: () => undefined } });

  const items = all('section.ai-row.ext ul.ext-list li.perm');
  expect(items).toHaveLength(2);
  expect(items[0].querySelector(':scope > span:first-child')?.textContent).toBe(
    'Private · an external AI',
  );
  expect(items[0].querySelector('button')).toBeNull();
  expect(items[1].querySelector(':scope > span:first-child')?.textContent).toBe('Shared · PeerBot');
  expect(items[1].querySelector('button')).toBeNull();
});

it('keeps managed AI group · member inline inside span.row while preserving flex gap before the Secretary badge', () => {
  const box = computer('node-managed-dot', 'Workstation');
  box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const ai = p.decode(p.AIMemberRow, goldens['row-member-ai']);
  const claude = base.agents.find((a) => a.agent === 'claude')!;
  const templateEntry = claude.groups[0];

  const groupSec = new Group(box, '111111111111111111111A');
  groupSec.name = 'Website';
  groupSec.apply([
    {
      ...ai,
      id: 'sec-member',
      g: groupSec.g,
      name: 'Claude',
      secretary: true,
      state: 'waiting',
    },
  ]);

  const groupPlain = new Group(box, '222222222222222222222A');
  groupPlain.name = 'Website';
  groupPlain.apply([
    {
      ...ai,
      id: 'plain-member',
      g: groupPlain.g,
      name: 'Claude',
      secretary: false,
      state: 'waiting',
    },
  ]);

  box.groups = [groupSec, groupPlain];
  nodes.infos.set(box, {
    ...base,
    device: 'node-managed-dot',
    offline: false,
    homes: [
      { g: groupSec.g, home: 'node-managed-dot', name: 'Website' },
      { g: groupPlain.g, home: 'node-managed-dot', name: 'Website' },
      { g: '333333333333333333333A', home: 'node-managed-dot', name: 'Website' },
    ],
    agents: [
      {
        ...claude,
        groups: [
          { ...templateEntry, g: groupSec.g, member: 'sec-member' },
          { ...templateEntry, g: groupPlain.g, member: 'plain-member' },
          { ...templateEntry, g: '333333333333333333333A', member: 'missing-member' },
        ],
      },
    ],
  });
  homes.push(box);
  show(Nodes, { net: { source: 'live', homes, path: () => undefined } });

  const perms = all('.card.node .ai-row .perm');
  expect(perms).toHaveLength(3);

  // Member + Secretary badge: first child is inline <span>, second child is <span class="badge">.
  const secRow = perms[0].querySelector(':scope > span.row')!;
  expect(secRow.children).toHaveLength(2);
  expect(secRow.children[0].tagName).toBe('SPAN');
  expect(secRow.querySelector(':scope > span:first-child')?.textContent).toBe('Website · Claude');
  expect(secRow.children[1].classList.contains('badge')).toBe(true);
  expect(secRow.children[1].textContent).toBe('Secretary');

  // Member without Secretary badge.
  const plainRow = perms[1].querySelector(':scope > span.row')!;
  expect(plainRow.children).toHaveLength(1);
  expect(plainRow.querySelector(':scope > span:first-child')?.textContent).toBe('Website · Claude');

  // Unloaded member: group name only, no stray dot.
  const noMemberRow = perms[2].querySelector(':scope > span.row')!;
  expect(noMemberRow.children).toHaveLength(1);
  expect(noMemberRow.querySelector(':scope > span:first-child')?.textContent).toBe('Website');
});

it('keeps direct and relay link text inline after the leading icon with symmetric middot spacing', async () => {
  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const since = Date.now() - 26 * 60_000;
  const cases = [
    {
      id: 'node-direct-rtt',
      path: { kind: 'direct' as const, rtt: 4, since },
      selector: '.kv dd .who',
      expected: 'Direct · 4 ms',
    },
    {
      id: 'node-direct-no-rtt',
      path: { kind: 'direct' as const, rtt: undefined, since },
      selector: '.kv dd .who',
      expected: 'Direct',
    },
    {
      id: 'node-relay-rtt',
      path: { kind: 'relay' as const, rtt: 210, since },
      selector: '.kv dd .who.relay-who',
      expected: 'Relay · 210 ms · 26 min',
    },
    {
      id: 'node-relay-no-rtt',
      path: { kind: 'relay' as const, rtt: undefined, since },
      selector: '.kv dd .who.relay-who',
      expected: 'Relay · 26 min',
    },
  ];

  for (const item of cases) {
    const box = computer(item.id, item.id);
    box.ctl = { request: () => new Promise(() => {}) } as unknown as p.Ctl;
    nodes.infos.set(box, { ...base, device: item.id, name: item.id, offline: false, agents: [] });
    homes.push(box);
    show(Nodes, { net: { source: 'live', homes, path: () => item.path } });

    const who = one(item.selector);
    expect(who.children).toHaveLength(2);
    expect(who.querySelector(':scope > span:last-child')?.textContent).toBe(item.expected);

    await closePage();
    homes.length = 0;
    nodes.infos.clear();
  }
});
