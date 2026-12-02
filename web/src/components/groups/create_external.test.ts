import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, choose, closePage, fill, one, read, show, text, texts } from '../../../features/page';
import { Home, homes } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { nodes } from '../../lib/nodes.svelte';
import { prefs, t } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { takeSetup } from '../../lib/setup.svelte';
import CreateGroup from './CreateGroup.svelte';

const externalAgent = (): p.HostInfo['agents'][number] => ({
  agent: 'external',
  cli_version: '',
  account: null,
  login_ok: true,
  driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'none' },
  models: [],
  caps: {},
  groups: [],
});

interface NodeRig {
  home: Home;
  commands: Record<string, unknown>[];
  reply: (payload: Record<string, unknown>) => object;
}

function makeNode(
  device: string,
  name: string,
  opts: { managed?: string[]; withExternal?: boolean; online?: boolean } = {},
): NodeRig {
  const { managed = ['claude', 'codex'], withExternal = true, online = true } = opts;
  const me = {
    user: 'owner',
    sign: async (payload: string) => ({ p: payload, k: 'key', s: 'sig' }),
  };
  const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const folders = p.decode(p.HostWorkspaces, goldens['host-workspaces-answer']);
  info.device = device;
  info.name = name;
  info.agents = [
    ...managed.map((agent) => ({
      ...info.agents[0],
      agent,
      account: agent === 'codex' ? 'api_key' : 'personal',
      groups: [],
    })),
    ...(withExternal ? [externalAgent()] : []),
  ];

  const commands: Record<string, unknown>[] = [];
  const rig: NodeRig = {
    home: new Home(me),
    commands,
    reply: () => ({ ok: true }),
  };
  rig.home.owner = true;
  rig.home.device = device;
  rig.home.name = name;
  if (online) {
    rig.home.ctl = {
      request: vi.fn(async (req: { t: string; agent?: string; env?: p.Envelope }) => {
        if (req.t === 'host.info') return { ...info, re: 1, ok: true };
        if (req.t === 'host.workspaces') {
          return req.agent === 'external' ? { re: 1, ok: true, workspaces: [] } : folders;
        }
        if (req.t === 'cmd' && req.env) {
          const payload = JSON.parse(req.env.p) as Record<string, unknown>;
          commands.push(payload);
          return { re: 1, ...rig.reply(payload) };
        }
        return { re: 1, ok: true };
      }) as unknown as p.Ctl['request'],
    };
  }

  homes.push(rig.home);
  nodes.infos.set(rig.home, info);
  return rig;
}

async function pickFolder(aiRow: Element, path: string) {
  aiRow.querySelector<HTMLButtonElement>('.path-row .change')!.click();
  flushSync();
  await vi.waitFor(() =>
    expect(aiRow.querySelector<HTMLDialogElement>('dialog[open]')).not.toBeNull(),
  );
  const picker = aiRow.querySelector<HTMLDialogElement>('dialog[open]')!;
  fill(picker.querySelector<HTMLInputElement>('input.mono')!, path);
  flushSync();
  picker.querySelector<HTMLButtonElement>('footer .btn-primary')!.click();
  flushSync();
}

function fieldInputByLabel(row: Element, label: string): HTMLInputElement {
  const found = [...row.querySelectorAll('label.field')].find(
    (el) => read(el.querySelector('span')!) === label,
  );
  if (!found) throw new Error(`field "${label}" not found`);
  return found.querySelector<HTMLInputElement>('input')!;
}

beforeEach(() => {
  prefs.lang = 'en';
});

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
});

it('renders one add button per computer, with "on {computer}" for two, and disables unreachable slots with away hint', async () => {
  // Without an external slot, neither the add row nor its hint renders.
  makeNode('dev-old', 'old-box', { withExternal: false });
  show(CreateGroup, { open: true });
  expect(all('dialog .ext-add button')).toEqual([]);
  expect(document.querySelector('dialog')?.textContent).not.toContain('For an AI not listed above');
  await closePage();
  nodes.infos.clear();

  // One computer with external slot: button says "External AI".
  makeNode('dev-ws', 'workstation');
  show(CreateGroup, { open: true });
  expect(texts('dialog .ext-add button')).toEqual(['External AI']);
  expect(one<HTMLButtonElement>('dialog .ext-add button').disabled).toBe(false);
  expect(one<HTMLButtonElement>('dialog .ext-add button').hasAttribute('title')).toBe(false);
  expect(one<HTMLButtonElement>('dialog .ext-add button').hasAttribute('aria-describedby')).toBe(
    false,
  );
  await closePage();
  nodes.infos.clear();

  // Two computers, second unreachable: "External AI on {computer}" and disabled with member.join.away.
  makeNode('dev-ws', 'workstation', { online: true });
  makeNode('dev-lap', 'laptop', { online: false });
  show(CreateGroup, { open: true });
  const btns = all<HTMLButtonElement>('dialog .ext-add button');
  expect(btns.map(read)).toEqual(['External AI on workstation', 'External AI on laptop']);
  expect(btns[0].disabled).toBe(false);
  expect(btns[1].disabled).toBe(true);
  expect(btns[1].title).toBe(t('member.join.away'));
  const described = btns[1].getAttribute('aria-describedby');
  expect(described).toBeTruthy();
  expect(document.getElementById(described!)?.textContent?.trim()).toBe(t('member.join.away'));
});

it('adds an external entry, focuses its name, omits secretary/follow/model fields, shows no-secretary warning, and removes back to add button', async () => {
  makeNode('dev-ws', 'workstation');
  show(CreateGroup, { open: true });

  const legend = () => text('dialog fieldset.part:nth-of-type(2) legend');
  expect(legend()).toBe('AIs · 2');
  expect(all('dialog p.warn[role="status"]')).toEqual([]);

  const addBtn = one<HTMLButtonElement>('dialog .ext-add button');
  addBtn.click();
  await tick();
  flushSync();

  expect(legend()).toBe('AIs · 3');
  const extRow = one('dialog div.ai.on[role="group"]');
  const titleId = extRow.getAttribute('aria-labelledby')!;
  expect(document.getElementById(titleId)?.textContent?.trim()).toBe('External AI');

  // Head row is a div.pick-row (no checkbox), with subtitle and remove icon-btn.
  expect(extRow.querySelector('div.pick-row')).not.toBeNull();
  expect(extRow.querySelector('label.pick-row')).toBeNull();
  expect(extRow.querySelector('input[type="checkbox"]')).toBeNull();
  expect(read(extRow.querySelector('.pick-row small')!)).toBe('External AI · workstation');

  // Focus moved to the new entry's name input.
  const nameInput = fieldInputByLabel(extRow, 'Name of External AI in the group');
  await vi.waitFor(() => expect(document.activeElement).toBe(nameInput));

  // No secretary radio, no FollowSwitch, no model/profile fields; has account, tool, and note.
  expect(extRow.querySelectorAll('input[type="radio"]')).toHaveLength(0);
  expect(extRow.querySelectorAll('[role="switch"]')).toHaveLength(0);
  expect(extRow.querySelectorAll('select')).toHaveLength(1);
  expect(fieldInputByLabel(extRow, t('external.tool.label'))).not.toBeNull();
  expect(extRow.textContent).toContain(t('groups.create.ext.note'));

  // Only an external AI is added -> no-secretary role="status" warning shown.
  expect(texts('dialog p.hint.warn[role="status"]')).toEqual([t('groups.create.ais.nosec')]);

  // Removing the external entry removes it, clears warning, and returns focus to the add button.
  const removeBtn = extRow.querySelector<HTMLButtonElement>('.pick-row button.icon-btn')!;
  expect(removeBtn.getAttribute('aria-label')).toBe('Remove External AI');
  removeBtn.click();
  await tick();
  flushSync();

  expect(all('dialog div.ai.on[role="group"]')).toEqual([]);
  expect(legend()).toBe('AIs · 2');
  expect(all('dialog p.hint.warn[role="status"]')).toEqual([]);
  await vi.waitFor(() => expect(document.activeElement).toBe(addBtn));
});

it('checks account before folder and name in submitWhy', async () => {
  makeNode('dev-ws', 'workstation');
  show(CreateGroup, { open: true });

  const submit = () => one<HTMLButtonElement>('dialog > form > footer .btn-primary');
  const why = () => {
    const id = submit().getAttribute('aria-describedby');
    return id ? document.getElementById(id)?.textContent?.trim() : undefined;
  };

  one<HTMLButtonElement>('dialog .ext-add button').click();
  await tick();
  flushSync();

  const extRow = one('dialog div.ai.on[role="group"]');
  expect(submit().disabled).toBe(true);
  expect(why()).toBe('Choose an account type for External AI first');

  const nameInput = fieldInputByLabel(extRow, 'Name of External AI in the group');
  fill(nameInput, 'Scout');
  flushSync();
  expect(why()).toBe('Choose an account type for Scout first');

  choose(extRow.querySelector<HTMLSelectElement>('select')!, 'Personal subscription');
  expect(submit().disabled).toBe(true);
  expect(why()).toBe('Choose a folder for Scout first');

  await pickFolder(extRow, '/home/dev/website');
  expect(submit().disabled).toBe(false);
  expect(why()).toBeUndefined();

  fill(nameInput, '   ');
  flushSync();
  expect(submit().disabled).toBe(true);
  expect(why()).toBe('Enter a name for External AI first');
});

it('sends distinct host.join payloads for two external entries and queues their trimmed names for setup', async () => {
  const ws = makeNode('dev-ws', 'workstation');
  show(CreateGroup, { open: true });

  const [groupName, memberName] = all<HTMLInputElement>('dialog > form > .two input.input');
  fill(groupName, 'Website');
  fill(memberName, 'Alex');

  const addBtn = one<HTMLButtonElement>('dialog .ext-add button');
  addBtn.click();
  await tick();
  addBtn.click();
  await tick();
  flushSync();

  const extRows = all('dialog div.ai.on[role="group"]');
  expect(extRows).toHaveLength(2);
  // Distinct keys produce distinct labelledby IDs and distinct auto-numbered names.
  expect(extRows[0].getAttribute('aria-labelledby')).not.toBe(
    extRows[1].getAttribute('aria-labelledby'),
  );
  const name0 = fieldInputByLabel(extRows[0], 'Name of External AI in the group');
  const name1 = fieldInputByLabel(extRows[1], 'Name of External AI in the group');
  expect([name0.value, name1.value]).toEqual(['External AI', 'External AI 2']);

  fill(name0, ' Scout ');
  fill(name1, ' Atlas ');
  choose(extRows[0].querySelector<HTMLSelectElement>('select')!, 'Personal subscription');
  choose(extRows[1].querySelector<HTMLSelectElement>('select')!, 'API key');
  fill(fieldInputByLabel(extRows[0], t('external.tool.label')), 'Cursor');
  await pickFolder(extRows[0], '/home/dev/website');
  // Second entry on same computer gets the shared folder automatically.
  expect(read(extRows[1].querySelector('.path-row code')!)).toBe('/home/dev/website');

  one('dialog > form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
  const createdG = location.hash.split('/')[2];

  const joins = ws.commands.filter((cmd) => cmd.t === 'host.join');
  expect(joins).toHaveLength(2);
  expect(joins[0]).toMatchObject({
    t: 'host.join',
    g: createdG,
    agent: 'external',
    name: 'Scout',
    workspace: '/home/dev/website',
    account: 'personal',
    tool: 'Cursor',
    secretary: false,
  });
  expect('follow' in joins[0]).toBe(false);
  expect(joins[1]).toMatchObject({
    t: 'host.join',
    g: createdG,
    agent: 'external',
    name: 'Atlas',
    workspace: '/home/dev/website',
    account: 'api_key',
    secretary: false,
  });
  expect('tool' in joins[1]).toBe(false);
  expect('follow' in joins[1]).toBe(false);

  // queueSetup was called with the trimmed external names before close.
  expect(takeSetup(createdG)).toEqual(['Scout', 'Atlas']);
});

it('queues external setup when an invitation code keeps the dialog open, and skips queueing if group creation fails', async () => {
  const homeDevice = (JSON.parse(goldens['welcome']) as { device: string }).device;
  const ws = makeNode(homeDevice, 'workstation');
  ws.reply = (payload) =>
    payload.t === 'group' ? { err: { code: 'internal', msg: 'disk' } } : { ok: true };
  show(CreateGroup, { open: true });

  const [groupName, memberName] = all<HTMLInputElement>('dialog > form > .two input.input');
  fill(groupName, 'Website');
  fill(memberName, 'Alex');
  one<HTMLButtonElement>('dialog .ext-add button').click();
  await tick();
  flushSync();

  const extRow = one('dialog div.ai.on[role="group"]');
  fill(fieldInputByLabel(extRow, 'Name of External AI in the group'), 'Scout');
  choose(extRow.querySelector<HTMLSelectElement>('select')!, 'Personal subscription');
  await pickFolder(extRow, '/home/dev/website');

  // Failed group creation must not queue setup.
  one('dialog > form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(ws.commands).toHaveLength(1));
  const failedG = ws.commands[0].g as string;
  expect(takeSetup(failedG)).toEqual([]);

  // With invitation code, setup is queued before outcome is shown.
  const coded = JSON.parse(goldens['cmd-code']) as { code: string; expires: number };
  ws.reply = (payload) =>
    payload.t === 'code' ? { ok: true, code: coded.code, expires: coded.expires } : { ok: true };
  one<HTMLInputElement>('dialog .code-pick input[type="checkbox"]').click();
  flushSync();
  one('dialog > form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(one('dialog .made .code-card')).not.toBeNull());
  const madeG = ws.commands.findLast((cmd) => cmd.t === 'group')!.g as string;
  expect(takeSetup(madeG)).toEqual(['Scout']);
});
