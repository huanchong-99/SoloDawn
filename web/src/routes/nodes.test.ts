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
