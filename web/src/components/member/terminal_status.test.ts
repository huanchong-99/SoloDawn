// Beside "Open terminal" on an AI card: the way to the board card of the AI's current task, and,
// when the relay keeps the terminal closed, the mark whose tip says a self-hosted server may open it.
import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { all, closePage, one, read, show } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import type { Net } from '../../lib/net.svelte';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { href } from '../../lib/route.svelte';
import { relayTerminal } from '../../lib/terminal.svelte';
import MemberPanel from './MemberPanel.svelte';
import RelayHint from '../terminal/RelayHint.svelte';
import TaskStatusLink from './TaskStatusLink.svelte';

const human = p.decode(p.HumanMemberRow, goldens['row-member-human']);
const golden = p.decode(p.AIMemberRow, goldens['row-member-ai']);
const taskRow = p.decode(p.TaskRow, goldens['row-task']);
const relay = { kind: 'relay' as const, rtt: 120, since: 1 };
const direct = { kind: 'direct' as const, rtt: 5, since: 1 };

/** The owner's panel of a group whose AI is on a task, unless `onTask` is false, over `path`. */
function panel(path: Net['path'], onTask = true) {
  const home = new Home({ user: human.user, sign: async (s) => ({ p: s, k: 'k', s: 's' }) });
  home.device = golden.host;
  home.ctl = { request: (async () => ({ re: 1, ok: true })) as unknown as p.Ctl['request'] };
  nodes.infos.set(home, p.decode(p.HostInfoPush, goldens['host-info-push']));
  const group = new Group(home, human.g);
  const ai = { ...golden, user: human.user, task: onTask ? taskRow.id : undefined };
  group.apply([p.decode(p.GroupRow, goldens['row-group']), human, ai, taskRow]);
  home.groups = [group];
  show(MemberPanel, { group, net: { source: 'mock', homes: [home], path } });
  return group;
}

const foot = () => one('.member .card-foot');
const statusLink = () => foot().querySelector<HTMLAnchorElement>('a[href*="/board"]');
const hint = () => foot().querySelector<HTMLButtonElement>('.relay-hint button');

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(async () => {
  relayTerminal.allowed = false;
  nodes.infos.clear();
  await closePage();
});

it("opens the board card of the AI's current task beside Open terminal, also over a relay", () => {
  const group = panel(() => relay);
  expect(read(statusLink()!)).toBe('View current task status');
  expect(statusLink()!.getAttribute('href')).toBe(href('board', { g: group.g, task: taskRow.id }));
  const terminal = all<HTMLButtonElement>('.card-foot button').find(
    (each) => read(each) === 'Open terminal',
  )!;
  expect(terminal.disabled).toBe(true);
});

it('says the self-hosted case beside a terminal the relay keeps closed, by keyboard, pointer and touch', () => {
  panel(() => relay);
  const mark = hint()!;
  const tip = document.getElementById(mark.getAttribute('aria-describedby')!)!;
  expect(mark.getAttribute('aria-label')).toBe('Why the terminal cannot open');
  expect(tip.getAttribute('role')).toBe('tooltip');
  expect(read(tip)).toBe('If you use a self-hosted client, this option can be turned on.');
  expect(tip.hidden).toBe(true);

  mark.dispatchEvent(new FocusEvent('focus'));
  flushSync();
  expect(tip.hidden).toBe(false);
  mark.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  flushSync();
  expect(tip.hidden).toBe(true);
  mark.dispatchEvent(new FocusEvent('blur'));
  // The pointer is told by the box of the mark and its tip, so it may move onto the tip.
  const box = mark.closest('.relay-hint')!;
  box.dispatchEvent(new PointerEvent('pointerenter'));
  flushSync();
  expect(tip.hidden).toBe(false);
  expect(box.contains(tip)).toBe(true);
  box.dispatchEvent(new PointerEvent('pointerleave'));
  flushSync();
  expect(tip.hidden).toBe(true);
  mark.click();
  flushSync();
  expect(tip.hidden).toBe(false);
  mark.click();
  flushSync();
  expect(tip.hidden).toBe(true);

  // A pinned tip without focus on the mark, as Safari leaves a clicked button: a press on the tip
  // keeps it, Escape anywhere or a press elsewhere hides it.
  mark.click();
  flushSync();
  tip.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
  flushSync();
  expect(tip.hidden).toBe(false);
  document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  flushSync();
  expect(tip.hidden).toBe(true);
  mark.click();
  flushSync();
  document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
  flushSync();
  expect(tip.hidden).toBe(true);
  // Hidden, the window no longer hears it: Escape elsewhere leaves a later tip alone.
  document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  mark.click();
  flushSync();
  expect(tip.hidden).toBe(false);
  mark.click();
  flushSync();

  prefs.lang = 'zh-CN';
  flushSync();
  expect(read(tip)).toBe('如果您使用自部署的客户端，此选项可以选为打开。');
  expect(mark.getAttribute('aria-label')).toBe('为什么不能打开终端');
});

it('opens the terminal over a relay that carries it, without the mark', () => {
  relayTerminal.allowed = true;
  panel(() => relay);
  expect(hint()).toBeNull();
  expect(foot().querySelector('a[href*="/terminal/"]')).not.toBeNull();
});

it('shows no mark on a direct path, nor while the path is not known yet', async () => {
  panel(() => direct);
  expect(hint()).toBeNull();
  await closePage();
  panel(() => undefined);
  expect(hint()).toBeNull();
});

it('is disabled with the reason while the AI has no current task', () => {
  panel(() => direct, false);
  expect(statusLink()).toBeNull();
  const button = all<HTMLButtonElement>('.card-foot button').find(
    (each) => read(each) === 'View current task status',
  )!;
  expect(button.disabled).toBe(true);
  const why = document.getElementById(button.getAttribute('aria-describedby')!)!;
  expect(read(why)).toBe('No current task');
  prefs.lang = 'zh-CN';
  flushSync();
  expect([read(button), read(why)]).toEqual(['查看当前任务工作状态', '现在没有当前任务']);
});

it('renders on its own, as other places with Open terminal use it', () => {
  const home = new Home({ user: human.user, sign: async (s) => ({ p: s, k: 'k', s: 's' }) });
  const group = new Group(home, human.g);
  group.apply([p.decode(p.GroupRow, goldens['row-group']), taskRow]);
  show(TaskStatusLink, { group, ai: { ...golden, task: 'gone' } });
  expect(one<HTMLButtonElement>('button').disabled).toBe(true);
  show(RelayHint, {});
  expect(all('[role=tooltip]')).toHaveLength(1);
});
