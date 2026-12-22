import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, fill, one, read, show } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { nodes, type Folder } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { shortWhen } from '../../lib/when';
import FolderPicker from './FolderPicker.svelte';

const LONG_PATH =
  '/Users/someone/very/long/nested/workspace/folder/with/a/deep/path/that/overflows/a/narrow/dialog/project';
const SHORT_PATH = '/Users/someone/short-project';

function makeHome() {
  const home = new Home({
    user: 'owner',
    sign: async (payload: string) => ({ p: payload, k: 'key', s: 'sig' }),
  });
  home.owner = true;
  home.device = 'dev-ws';
  home.name = 'workstation';
  return home;
}

function mountPicker(folders: Folder[] | Promise<Folder[]>) {
  const home = makeHome();
  const spy = vi.spyOn(nodes, 'folders').mockImplementation(async () => folders);
  let workspace = '';
  const props = {
    home,
    agent: 'claude',
    ai: 'Claude Code',
    computer: 'workstation',
    get workspace() {
      return workspace;
    },
    set workspace(value: string) {
      workspace = value;
    },
  };
  show(FolderPicker, props);
  return {
    spy,
    get workspace() {
      return workspace;
    },
  };
}

beforeEach(() => {
  prefs.lang = 'zh-CN';
});

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
});

it('R7: keeps the full path in title on every folder option', async () => {
  const folders: Folder[] = [
    { path: LONG_PATH, used: Date.now() - 10_000 },
    { path: SHORT_PATH, used: Date.now() - 60_000 },
  ];
  mountPicker(folders);
  await vi.waitFor(() => expect(one('.folder .path').textContent?.trim()).toBe('还没选文件夹'));

  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  const pathEls = all<HTMLElement>('dialog[open] fieldset.list code.path');
  expect(pathEls.map((el) => el.getAttribute('title'))).toEqual([LONG_PATH, SHORT_PATH]);
});

it('R8: typing in 其他文件夹 clears radio selection, and clicking a radio clears typed input', async () => {
  const folders: Folder[] = [
    { path: LONG_PATH, used: Date.now() - 10_000 },
    { path: SHORT_PATH, used: Date.now() - 60_000 },
  ];
  const state = mountPicker(folders);
  await vi.waitFor(() => expect(one('.folder .path').textContent?.trim()).toBe('还没选文件夹'));

  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  // Initially the newest folder radio is checked.
  const radios = () => all<HTMLInputElement>('dialog[open] input[type="radio"]');
  const checkedRadios = () => all<HTMLInputElement>('dialog[open] input[type="radio"]:checked');
  expect(checkedRadios()).toHaveLength(1);
  expect(checkedRadios()[0].value).toBe(LONG_PATH);

  // Typing into 其他文件夹 clears all radio selections.
  const typedInput = () => {
    const field = all<HTMLLabelElement>('dialog[open] label.field').find((el) =>
      el.textContent?.includes('其他文件夹'),
    )!;
    return field.querySelector<HTMLInputElement>('input.mono')!;
  };
  fill(typedInput(), '/tmp/custom');
  flushSync();
  expect(checkedRadios()).toEqual([]);

  // Confirming uses the typed path.
  one<HTMLButtonElement>('dialog[open] footer .btn-primary').click();
  await vi.waitFor(() => expect(state.workspace).toBe('/tmp/custom'));
  expect(document.querySelector('dialog[open]')).toBeNull();

  // Reopen, type into 其他文件夹, then click a radio in the list: typed input clears and radio wins.
  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  fill(typedInput(), '/tmp/another-custom');
  flushSync();
  expect(checkedRadios()).toEqual([]);

  radios()[1].click();
  flushSync();
  expect(typedInput().value).toBe('');
  expect(checkedRadios().map((el) => el.value)).toEqual([SHORT_PATH]);

  one<HTMLButtonElement>('dialog[open] footer .btn-primary').click();
  await vi.waitFor(() => expect(state.workspace).toBe(SHORT_PATH));
});

// DSH gives no time for its sessions, so its folders come with `used` 0 (planning/contracts/
// local.md section 7): a row then says nothing of when, not a day of 1970.
it('says no time for a folder whose CLI gives none', async () => {
  const shared = '/Users/someone/shared';
  vi.spyOn(nodes, 'holder').mockImplementation((_home, path) =>
    path === SHORT_PATH || path === shared ? { ais: ['Claude Code'] } : {},
  );
  const used = Date.now() - 10_000;
  mountPicker([
    { path: LONG_PATH, used: 0 },
    { path: SHORT_PATH, used: 0 },
    { path: shared, used },
  ]);
  await vi.waitFor(() => expect(one('.folder .path').textContent?.trim()).toBe('还没选文件夹'));

  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  const rows = all('dialog[open] fieldset.list .pick-row');
  expect(
    rows.map((row) => row.querySelector('small') && read(row.querySelector('small')!)),
  ).toEqual([
    null,
    'Claude Code 也在这里',
    `上次使用 ${shortWhen(used, Date.now(), 'zh-CN')} · Claude Code 也在这里`,
  ]);
  expect(read(one('dialog[open] fieldset.list'))).not.toContain('1970');
});

it('R8: async folder load does not re-check a radio after the user already started typing', async () => {
  let resolveFolders!: (folders: Folder[]) => void;
  const pending = new Promise<Folder[]>((resolve) => {
    resolveFolders = resolve;
  });
  const state = mountPicker(pending);

  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  const typedInput = one<HTMLInputElement>('dialog[open] input.mono');
  fill(typedInput, '/tmp/typed-early');
  flushSync();

  resolveFolders([
    { path: LONG_PATH, used: Date.now() - 10_000 },
    { path: SHORT_PATH, used: Date.now() - 60_000 },
  ]);
  await vi.waitFor(() => expect(all('dialog[open] input[type="radio"]')).toHaveLength(2));
  flushSync();

  expect(all('dialog[open] input[type="radio"]:checked')).toEqual([]);
  one<HTMLButtonElement>('dialog[open] footer .btn-primary').click();
  await vi.waitFor(() => expect(state.workspace).toBe('/tmp/typed-early'));
});

it('unlocks a folder as soon as nodes.infos clears its former group', async () => {
  const home = makeHome();
  const group = new Group(home, 'g-new');
  const base = p.decode(p.HostInfoPush, goldens['host-info-push']);
  const staleInfo: p.HostInfoPush = {
    ...base,
    device: home.device,
    name: home.name,
    homes: [{ g: 'g-old', home: home.device, name: '旧群' }],
    agents: [
      {
        ...base.agents[0],
        agent: 'claude',
        groups: [
          {
            g: 'g-old',
            member: 'ai-old',
            workspace: SHORT_PATH,
            level: 3,
            state: 'dormant',
            queued: 0,
            watchers: [],
          },
        ],
      },
    ],
  };
  nodes.infos.set(home, staleInfo);
  home.ctl = {
    request: vi.fn(async () => ({
      re: 1,
      ok: true,
      workspaces: [{ path: SHORT_PATH, used: Date.now() - 10_000 }],
    })) as unknown as p.Ctl['request'],
  };

  let workspace = '';
  show(FolderPicker, {
    home,
    agent: 'claude',
    ai: 'Claude Code',
    computer: 'workstation',
    group,
    get workspace() {
      return workspace;
    },
    set workspace(value: string) {
      workspace = value;
    },
  });
  await vi.waitFor(() => expect(one('.folder .path').textContent?.trim()).toBe('还没选文件夹'));

  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  const radio = () => one<HTMLInputElement>('dialog[open] input[type="radio"]');
  expect(radio().disabled).toBe(true);
  expect(one('dialog[open] fieldset.list small').textContent?.trim()).toBe('「旧群」群在用');

  // Once refreshed host.info clears the removed AI from the old group, the folder becomes selectable.
  nodes.infos.set(home, {
    ...staleInfo,
    agents: [{ ...staleInfo.agents[0], groups: [] }],
  });
  flushSync();

  expect(radio().disabled).toBe(false);
  expect(radio().checked).toBe(true);
  expect(one('dialog[open] fieldset.list small').textContent).not.toContain('「旧群」群在用');

  one<HTMLButtonElement>('dialog[open] footer .btn-primary').click();
  await vi.waitFor(() => expect(workspace).toBe(SHORT_PATH));
  expect(document.querySelector('dialog[open]')).toBeNull();
});

it('keeps the Enter of an input method from the outer form without taking the folder', async () => {
  const state = mountPicker([{ path: SHORT_PATH, used: Date.now() }]);
  await vi.waitFor(() => expect(one('.folder .path').textContent?.trim()).toBe('还没选文件夹'));
  one<HTMLButtonElement>('.folder button.change').click();
  flushSync();
  await vi.waitFor(() => expect(document.querySelector('dialog[open]')).not.toBeNull());

  const enter = new KeyboardEvent('keydown', {
    key: 'Enter',
    keyCode: 229,
    bubbles: true,
    cancelable: true,
  });
  one('dialog[open] input.mono').dispatchEvent(enter);
  flushSync();
  expect(enter.defaultPrevented).toBe(true);
  expect(document.querySelector('dialog[open]')).not.toBeNull();
  expect(state.workspace).toBe('');
});
