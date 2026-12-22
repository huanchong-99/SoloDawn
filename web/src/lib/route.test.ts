import { describe, expect, it, vi } from 'vitest';
import { href, pages, parse, routes, tabHref, tabs } from './route.svelte';

describe('the table', () => {
  it('has the design pages and invitation entry point', () => {
    expect(pages).toEqual([
      'onboarding',
      'join',
      'groups',
      'board',
      'live',
      'chat',
      'terminal',
      'nodes',
      'settings',
      'states',
    ]);
  });

  it('puts every page of a navigation entry under that entry', () => {
    expect(tabs).toEqual(['groups', 'nodes', 'settings']);
    for (const tab of tabs) expect(routes[tab]).toMatchObject({ path: tab, tab });
  });
});

describe('parse', () => {
  it.each([
    ['#/onboarding', 'onboarding', {}],
    ['#join=secret&g=group&home=node', 'join', { link: '#join=secret&g=group&home=node' }],
    ['#/join', 'join', {}],
    ['#/groups', 'groups', {}],
    ['#/groups/', 'groups', {}],
    ['#/groups/a-group', 'chat', { g: 'a-group' }],
    // Current behaviour, not a requirement: only the board and the live work read `?task=`; on a
    // chat address the query stays part of the group id.
    ['#/groups/a-group?task=t1', 'chat', { g: 'a-group?task=t1' }],
    ['#/groups/a-group/board', 'board', { g: 'a-group' }],
    ['#/groups/a-group/board?task=t1', 'board', { g: 'a-group', task: 't1' }],
    ['#/groups/a-group/board?task=', 'board', { g: 'a-group' }],
    ['#/groups/a-group/board/3?task=t1', 'board', { g: 'a-group', num: '3', task: 't1' }],
    ['#/groups/a-group/board/', 'board', { g: 'a-group' }],
    ['#/groups/a-group/board/3', 'board', { g: 'a-group', num: '3' }],
    ['#/groups/a-group/board/3/', 'board', { g: 'a-group', num: '3' }],
    ['#/groups/a-group/board/3/more', 'groups', {}],
    ['#/groups/a-group/board?task=t1?2', 'board', { g: 'a-group', task: 't1?2' }],
    ['#/groups/a-group/live', 'live', { g: 'a-group' }],
    ['#/groups/a-group/live?task=t1', 'live', { g: 'a-group', task: 't1' }],
    ['#/groups/a-group/live/m1', 'live', { g: 'a-group', ai: 'm1' }],
    ['#/groups/a-group/live/m1?task=t1', 'live', { g: 'a-group', ai: 'm1', task: 't1' }],
    ['#/groups/a-group/live/m1/more', 'groups', {}],
    ['#/groups/a-group/more', 'groups', {}],
    ['#/groups/a-group/', 'chat', { g: 'a-group' }],
    ['#/groups//', 'groups', {}],
    ['#/terminal/g1/m1', 'terminal', { g: 'g1', member: 'm1' }],
    ['#/terminal/g1/m1/', 'terminal', { g: 'g1', member: 'm1' }],
    ['#/terminal/g1/m1/t1', 'terminal', { g: 'g1', member: 'm1', task: 't1' }],
    ['#/terminal/g1/m1/t1/', 'terminal', { g: 'g1', member: 'm1', task: 't1' }],
    ['#/terminal/g1', 'groups', {}],
    ['#/terminal//m1', 'groups', {}],
    ['#/nodes', 'nodes', {}],
    ['#/nodes/a-node', 'groups', {}],
    ['#/nodes/', 'nodes', {}],
    ['#/settings/', 'settings', {}],
    ['#/onboarding/', 'onboarding', {}],
    ['#/terminal/g1/m1/t1/more', 'groups', {}],
    ['#/settings', 'settings', {}],
    ['#/states', 'states', {}],
    ['', 'groups', {}],
    ['#/', 'groups', {}],
    ['#/nowhere', 'groups', {}],
    ['#settings', 'groups', {}],
    ['x/settings', 'groups', {}],
    ['#xnodes', 'groups', {}],
    ['#xgroups/a-group', 'groups', {}],
    ['#/settingsx', 'groups', {}],
    ['#/groups/%E2%9C%93%20ok', 'chat', { g: '✓ ok' }],
    ['#/groups/%E0%A4%A', 'groups', {}],
  ])('opens %j on the page %s with %j', (hash, page, params) => {
    expect(parse(hash)).toStrictEqual({ page, params });
  });

  it('opens the page of a development server in the build as the chats', () => {
    expect(parse('#/states', false)).toStrictEqual({ page: 'groups', params: {} });
    expect(parse('#/settings', false)).toStrictEqual({ page: 'settings', params: {} });
  });

  it('opens the development page in a development build by default', () => {
    expect(import.meta.env.DEV).toBe(true);
    expect(parse('#/states').page).toBe('states');
  });
});

describe('href', () => {
  it('writes the address of a page', () => {
    expect(href('groups')).toBe('#/groups');
    expect(href('settings')).toBe('#/settings');
    expect(href('chat', { g: 'abc' })).toBe('#/groups/abc');
    expect(href('board', { g: 'abc' })).toBe('#/groups/abc/board');
    expect(href('board', { g: 'abc', num: '3' })).toBe('#/groups/abc/board/3');
    expect(href('terminal', { g: 'g1', member: 'm1' })).toBe('#/terminal/g1/m1');
    expect(href('terminal', { g: 'g1', member: 'm1', task: 't1' })).toBe('#/terminal/g1/m1/t1');
  });

  it('escapes what a parameter holds, and parse reads it back', () => {
    const address = href('chat', { g: 'a/b c?' });
    expect(address).toBe('#/groups/a%2Fb%20c%3F');
    expect(parse(address)).toStrictEqual({ page: 'chat', params: { g: 'a/b c?' } });
    const boardAddress = href('board', { g: 'a/b', num: '3#x' });
    expect(boardAddress).toBe('#/groups/a%2Fb/board/3%23x');
    expect(parse(boardAddress)).toStrictEqual({ page: 'board', params: { g: 'a/b', num: '3#x' } });
  });

  it('is read back as the same page for every page', () => {
    const params = { g: 'g1', member: 'm1', task: 't1' };
    for (const page of pages) {
      const address = href(page as 'terminal', params);
      expect(parse(address).page).toBe(page);
    }
  });

  it('writes and reads a task deep link with escaped IDs', () => {
    const params = { g: 'a/b', task: 'x/y?&+' };
    const address = href('board', params);
    expect(address).toBe('#/groups/a%2Fb/board?task=x%2Fy%3F%26%2B');
    expect(parse(address)).toStrictEqual({ page: 'board', params });
    const live = { g: 'a/b', ai: 'm1', task: 'x/y?&+' };
    expect(href('live', live)).toBe('#/groups/a%2Fb/live/m1?task=x%2Fy%3F%26%2B');
    expect(parse(href('live', live))).toStrictEqual({ page: 'live', params: live });
  });
});

describe('tabHref', () => {
  it('reopens the remembered group only on wide screens while it still exists', () => {
    expect(tabHref('groups', true, (g) => g === 'g1', 'g1')).toBe('#/groups/g1');
    expect(tabHref('groups', true, () => true, 'a/b c?')).toBe('#/groups/a%2Fb%20c%3F');
    expect(tabHref('groups', true, () => false, 'g1')).toBe('#/groups');
    expect(tabHref('groups', false, () => true, 'g1')).toBe('#/groups');
    const hasGroup = vi.fn(() => true);
    expect(tabHref('groups', true, hasGroup, undefined)).toBe('#/groups');
    expect(hasGroup).not.toHaveBeenCalled();
    expect(tabHref('nodes', true, () => true, 'g1')).toBe('#/nodes');
    expect(tabHref('settings', true, () => true, 'g1')).toBe('#/settings');
  });

  it('initializes lastChat.g only when opening on a chat page, not on a terminal page with g', async () => {
    const savedHash = location.hash;
    try {
      location.hash = '#/terminal/g1/m1';
      vi.resetModules();
      const fromTerminal = await import('./route.svelte');
      expect(fromTerminal.lastChat.g).toBeUndefined();

      location.hash = '#/groups/g1';
      vi.resetModules();
      const fromChat = await import('./route.svelte');
      expect(fromChat.lastChat.g).toBe('g1');
    } finally {
      location.hash = savedHash;
      vi.resetModules();
    }
  });
});
