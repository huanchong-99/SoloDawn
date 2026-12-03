// The create-group dialog adding another instance of a computer's CLI within the computer's
// limit, and, for AIs on two or more computers, asking for the shared repository.
import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, closePage, fill, one, read, show, texts } from '../../../features/page';
import { Home, homes } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import CreateGroup from './CreateGroup.svelte';
import { crossGuide } from './create';

interface Rig {
  home: Home;
  commands: Record<string, unknown>[];
  refuse: string;
}

function makeNode(device: string, name: string, agents: string[], max = 4): Rig {
  const me = { user: 'owner', sign: async (payload: string) => ({ p: payload, k: 'k', s: 's' }) };
  const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const folders = p.decode(p.HostWorkspaces, goldens['host-workspaces-answer']);
  info.device = device;
  info.name = name;
  info.max_open = max;
  info.agents = agents.map((agent) => ({
    ...info.agents[0],
    agent,
    account: 'personal',
    groups: [],
  }));
  const rig: Rig = { home: new Home(me), commands: [], refuse: '' };
  rig.home.owner = true;
  rig.home.device = device;
  rig.home.name = name;
  rig.home.ctl = {
    request: vi.fn(async (req: { t: string; env?: p.Envelope }) => {
      if (req.t === 'host.workspaces') return folders;
      if (req.t !== 'cmd' || !req.env) return { ...info, re: 1, ok: true };
      const payload = JSON.parse(req.env.p) as Record<string, unknown>;
      rig.commands.push(payload);
      const refused = rig.refuse && payload.op === 'set';
      return refused ? { re: 1, err: { code: rig.refuse, msg: '' } } : { re: 1, ok: true };
    }) as unknown as p.Ctl['request'],
  };
  homes.push(rig.home);
  nodes.infos.set(rig.home, info);
  return rig;
}

async function pickFolder(row: Element, path: string) {
  row.querySelector<HTMLButtonElement>('.path-row .change')!.click();
  flushSync();
  await vi.waitFor(() => expect(row.querySelector('dialog[open]')).not.toBeNull());
  const picker = row.querySelector<HTMLDialogElement>('dialog[open]')!;
  fill(picker.querySelector<HTMLInputElement>('input.mono')!, path);
  flushSync();
  picker.querySelector<HTMLButtonElement>('footer .btn-primary')!.click();
  flushSync();
}

const rows = () => all('dialog > form div.ai');
const addOf = (row: Element) => row.querySelector<HTMLButtonElement>('.ai-head > button.add')!;
const nameOf = (row: Element) => row.querySelector<HTMLInputElement>('.ai-fields input[id]')!;
const folderOf = (row: Element) => read(row.querySelector('.path-row code')!);
/** The text of everything that describes `el`, in the order its `aria-describedby` names it. */
const described = (el: Element) =>
  el
    .getAttribute('aria-describedby')!
    .split(' ')
    .map((id) => read(document.getElementById(id)!))
    .join(' ');

function named(group = 'Website') {
  const [groupName, member] = all<HTMLInputElement>('dialog > form > .two input.input');
  fill(groupName, group);
  fill(member, 'Alex');
}

function submit() {
  one('dialog > form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
}

const joins = (rig: Rig) => rig.commands.filter((cmd) => cmd.t === 'host.join');

beforeEach(() => {
  prefs.lang = 'en';
  crossGuide.value = 'new';
});

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
});

describe('another instance of a CLI', () => {
  it('ticks the CLI first, then adds an instance with its own name, folder and settings', async () => {
    const ws = makeNode('dev-ws', 'workstation', ['claude', 'codex']);
    show(CreateGroup, { open: true });
    named();
    const [claude] = rows();
    expect(read(addOf(claude))).toBe('Add');
    expect(addOf(claude).getAttribute('aria-label')).toBe('Add another Claude Code on workstation');
    addOf(claude).click();
    flushSync();
    expect(rows()[0].querySelector<HTMLInputElement>('input[type=checkbox]')!.checked).toBe(true);
    expect(rows()).toHaveLength(2);

    addOf(claude).click();
    await tick();
    flushSync();
    const copy = rows()[1];
    expect(copy.getAttribute('role')).toBe('group');
    // The instance stands right under its first, and the count of the AIs counts it.
    expect(copy.classList.contains('copy')).toBe(true);
    expect(read(all('dialog legend.sec-title')[1])).toBe('AIs · 3');
    expect(read(document.getElementById(copy.getAttribute('aria-labelledby')!)!)).toBe(
      'Claude Code 2',
    );
    await vi.waitFor(() => expect(document.activeElement).toBe(nameOf(copy)));
    expect([nameOf(rows()[0]).value, nameOf(copy).value]).toEqual(['Claude Code', 'Claude Code 2']);

    await pickFolder(rows()[0], '/home/dev/site');
    expect(folderOf(copy)).toBe('/home/dev/site');
    await pickFolder(copy, '/home/dev/docs');
    expect([folderOf(rows()[0]), folderOf(copy)]).toEqual(['/home/dev/site', '/home/dev/docs']);
    fill(nameOf(copy), 'Reviewer');
    flushSync();
    copy.querySelector<HTMLInputElement>('.ai-fields input[type=radio]')!.click();
    flushSync();

    submit();
    await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
    expect(
      joins(ws).map(({ agent, name, workspace, secretary }) => [agent, name, workspace, secretary]),
    ).toEqual([
      ['claude', 'Claude Code', '/home/dev/site', false],
      ['claude', 'Reviewer', '/home/dev/docs', true],
    ]);
  });

  it('never stops at max_open: past it, one line under the computer says the others take turns', async () => {
    const ws = makeNode('dev-ws', 'workstation', ['claude', 'codex'], 2);
    show(CreateGroup, { open: true });
    named();
    const turns = () => document.querySelector('dialog .turns');
    const claude = rows()[0];
    addOf(claude).click();
    flushSync();
    addOf(claude).click();
    await tick();
    flushSync();
    expect(turns()).toBeNull();
    const codex = rows()[2];
    const codexTick = codex.querySelector<HTMLInputElement>('input[type=checkbox]')!;
    expect([addOf(claude).disabled, addOf(codex).disabled, codexTick.disabled]).toEqual([
      false,
      false,
      false,
    ]);
    codexTick.click();
    flushSync();
    expect(read(turns()!)).toBe('workstation runs at most 2 AIs at once; the others take turns');
    // Once, after the last CLI of the computer, and nothing waits on it.
    expect(all('dialog .turns')).toHaveLength(1);
    expect(turns()!.previousElementSibling).toBe(rows().at(-1)!);
    expect(turns()!.getAttribute('role')).toBeNull();
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(turns()!)).toBe('workstation 最多同时跑 2 个 AI，超出的会轮流工作');
    expect(read(addOf(claude))).toBe('添加');
    expect(addOf(claude).getAttribute('aria-label')).toBe('再添加一个 Claude Code（workstation）');
    prefs.lang = 'en';
    flushSync();

    for (const [row, path] of [
      [0, '/home/dev/site'],
      [2, '/home/dev/docs'],
    ] as const)
      await pickFolder(rows()[row], path);
    submit();
    await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
    expect(joins(ws).map(({ agent, name }) => [agent, name])).toEqual([
      ['claude', 'Claude Code'],
      ['codex', 'Codex'],
      ['claude', 'Claude Code 2'],
    ]);
  });

  it('takes an instance back to its add button, and the line away with it', async () => {
    makeNode('dev-ws', 'workstation', ['claude'], 1);
    show(CreateGroup, { open: true });
    addOf(rows()[0]).click();
    flushSync();
    addOf(rows()[0]).click();
    await tick();
    flushSync();
    expect(document.querySelector('dialog .turns')).not.toBeNull();
    rows()[1].querySelector<HTMLButtonElement>('.pick-row .icon-btn')!.click();
    await tick();
    flushSync();
    expect(rows()).toHaveLength(1);
    await vi.waitFor(() => expect(document.activeElement).toBe(addOf(rows()[0])));
    expect(document.querySelector('dialog .turns')).toBeNull();
  });

  it('takes the instances away with the CLI they came from when it is unticked', async () => {
    const ws = makeNode('dev-ws', 'workstation', ['claude', 'codex']);
    show(CreateGroup, { open: true });
    named();
    addOf(rows()[0]).click();
    flushSync();
    addOf(rows()[0]).click();
    await tick();
    flushSync();
    addOf(rows()[0]).click();
    await tick();
    flushSync();
    expect(rows()).toHaveLength(4);
    rows()[0].querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
    flushSync();
    expect(rows()).toHaveLength(2);
    expect(all('dialog div.copy')).toEqual([]);
    expect(read(all('dialog legend.sec-title')[1])).toBe('AIs · 2');

    // The next instance starts afresh from the CLI, ticked again.
    rows()[1].querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
    flushSync();
    addOf(rows()[0]).click();
    flushSync();
    await pickFolder(rows()[0], '/home/dev/site');
    await pickFolder(rows()[1], '/home/dev/site');
    submit();
    await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
    expect(joins(ws).map(({ agent, name }) => [agent, name])).toEqual([
      ['claude', 'Claude Code'],
      ['codex', 'Codex'],
    ]);
  });

  it('refuses two instances under one name', async () => {
    const ws = makeNode('dev-ws', 'workstation', ['claude']);
    show(CreateGroup, { open: true });
    named();
    addOf(rows()[0]).click();
    flushSync();
    addOf(rows()[0]).click();
    await tick();
    flushSync();
    await pickFolder(rows()[0], '/home/dev/site');
    fill(nameOf(rows()[1]), 'Claude Code');
    flushSync();
    submit();
    flushSync();
    expect(read(one('dialog [role=alert]'))).toBe(
      'Two members cannot have one name: change one of the names.',
    );
    expect(ws.commands).toEqual([]);
  });
});

describe('a group across computers', () => {
  async function crossed() {
    const ws = makeNode('dev-ws', 'workstation', ['claude']);
    makeNode('dev-lap', 'laptop', ['codex']);
    show(CreateGroup, { open: true });
    named();
    const repo = () => document.querySelector<HTMLInputElement>('dialog input[maxlength="300"]');
    rows()[0].querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
    flushSync();
    expect(repo()).toBeNull();
    rows()[1].querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
    flushSync();
    // What the live region holds the moment it comes into the page.
    const mounted = read(one('dialog .repo [role=status]'));
    await pickFolder(rows()[0], '/home/dev/site');
    await pickFolder(rows()[1], '/home/dev/site');
    return { ws, repo: repo()!, mounted };
  }

  it('asks for the shared repository, explains it the first time, and sets it on the new group', async () => {
    const { ws, repo, mounted } = await crossed();
    const field = one(`label[for="${repo.id}"]`);
    expect(read(field)).toBe('Shared repository');
    expect(texts('dialog .repo .spans li')).toEqual(['workstation', 'laptop']);
    expect(repo.placeholder).toBe('https://github.com/<you>/<project>');
    expect(described(repo)).toContain("cannot see each other's folders");
    expect(described(repo)).toContain(
      'a private GitHub repository https://github.com/<you>/<project>.',
    );
    expect(described(repo)).toContain('own git or gh login');
    // The live region is in the page empty, and speaks a moment later.
    const status = one('dialog .repo [role=status]');
    expect(mounted).toBe('');
    await vi.waitFor(() =>
      expect(read(status)).toBe(
        'You can create the group without it, but the secretary will refuse cross-computer tasks until it is set.',
      ),
    );
    expect(described(repo)).toContain('the secretary will refuse cross-computer tasks');
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(field)).toBe('共享代码库');
    expect(described(repo)).toContain('看不到彼此的文件夹');
    prefs.lang = 'en';
    flushSync();

    fill(repo, ' https://github.com/you/project ');
    flushSync();
    expect(read(status)).toBe('');
    expect(described(repo)).not.toContain('the secretary will refuse');
    submit();
    await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
    const g = location.hash.split('/')[2];
    const set = ws.commands.filter((cmd) => cmd.op === 'set');
    expect(set).toEqual([
      expect.objectContaining({ t: 'group', g, op: 'set', repo: 'https://github.com/you/project' }),
    ]);
    expect(crossGuide.value).toBe('seen');
  });

  it('shows only a one-line hint once this browser made such a group, and sends no repository when none is given', async () => {
    crossGuide.value = 'seen';
    const { ws, repo } = await crossed();
    await vi.waitFor(() => expect(read(one('dialog .repo [role=status]'))).not.toBe(''));
    expect(described(repo)).toBe(
      'AIs on different computers hand work over through this repository; every computer must be able to reach it. You can create the group without it, but the secretary will refuse cross-computer tasks until it is set.',
    );
    expect(document.querySelector('dialog .repo-why')).toBeNull();
    submit();
    await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
    expect(ws.commands.filter((cmd) => cmd.op === 'set')).toEqual([]);
  });

  it('keeps the dialog open with the refusal when the repository was not set', async () => {
    const { ws, repo } = await crossed();
    ws.refuse = 'forbidden';
    fill(repo, 'https://github.com/you/project');
    flushSync();
    location.hash = '#/nodes';
    submit();
    await vi.waitFor(() =>
      expect(document.querySelector('dialog')!.textContent).toContain(
        'The group was created, but the shared repository was not set: set it in the group details.',
      ),
    );
    expect(location.hash).toBe('#/nodes');
    expect(read(one('dialog footer .btn-primary'))).toBe('Open the group');
  });
});
