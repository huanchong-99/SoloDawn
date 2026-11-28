import { afterEach, beforeEach, expect, it } from 'vitest';
import { prefs } from './prefs.svelte';
import { awayText, tab } from './tab.svelte';
import { terminalDisabledReason } from './members';
import type { Net } from './net.svelte';
import type { AIMemberRow } from './proto';
import { linkBadgeOf, takeoverBarState } from './terminal.svelte';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(() => {
  tab.other = false;
});

// R27: an inactive tab holds no connection; every "cannot reach" text says that it is inactive.
it('says that the group is in use in another tab where a text says that a computer cannot be reached', () => {
  expect(awayText('kb.offline')).toBe('Cannot reach the group home. Documents are read-only.');
  tab.other = true;
  expect(awayText('kb.offline')).toBe('This group is in use in another tab.');
  prefs.lang = 'zh-CN';
  expect(awayText('approval.hint.offline')).toBe('这个群正在另一个标签页中使用。');
});

it('says that this tab is not the active one on the terminal bar, for a computer or AI it cannot see', () => {
  const idle = (online: boolean) =>
    takeoverBarState({
      phase: 'idle',
      ai: undefined,
      online,
      path: undefined,
      errorCode: '',
      startedAt: 0,
      nowMs: 0,
    }).title;
  expect(idle(false)).not.toBe('This group is in use in another tab.');
  tab.other = true;
  expect(idle(false)).toBe('This group is in use in another tab.');
});

it('says it on the terminal page for a known AI whose computer is not reached, on its link badge too', () => {
  const ai = { state: 'working' } as AIMemberRow;
  const bar = () =>
    takeoverBarState({
      phase: 'idle',
      ai,
      online: false,
      path: undefined,
      errorCode: '',
      startedAt: 0,
      nowMs: 0,
    }).title;
  expect(bar()).toBe('Computer offline');
  expect(linkBadgeOf(false, undefined).text).not.toBe('This group is in use in another tab.');
  tab.other = true;
  expect(bar()).toBe('This group is in use in another tab.');
  expect(linkBadgeOf(false, undefined).text).toBe('This group is in use in another tab.');
});

it('says it beside "Open terminal" of an AI whose computer is not reached', () => {
  const net = { source: 'mock', homes: [], path: () => undefined } as Net;
  const ai = { host: 'node-1', state: 'working' } as AIMemberRow;
  expect(terminalDisabledReason(net, ai)).toBe('Computer offline');
  tab.other = true;
  expect(terminalDisabledReason(net, ai)).toBe('This group is in use in another tab.');
});
