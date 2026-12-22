import { describe, expect, it, vi } from 'vitest';
// The tests load it afresh. Loaded here first, it is compiled before a test's time limit runs.
import './route.svelte';

/** A page load at the given address. */
async function loadModule(hash: string) {
  vi.resetModules();
  location.hash = hash;
  return await import('./route.svelte');
}

async function load(hash: string) {
  return (await loadModule(hash)).route;
}

/** The address changes, as the browser tells it. */
function go(hash: string) {
  location.hash = hash;
  dispatchEvent(new HashChangeEvent('hashchange', { newURL: location.href }));
}

describe('route', () => {
  it.each([
    ['#/nodes', 'nodes', {}],
    ['#/groups/a-group', 'chat', { g: 'a-group' }],
    ['#/nowhere', 'groups', {}],
  ])('opens %j on the %s page', async (hash, page, params) => {
    expect(await load(hash)).toEqual({ page, params, dir: 1 });
  });

  it('follows the address when it changes', async () => {
    const route = await load('');
    go('#/groups/g2');
    expect(route).toEqual({ page: 'chat', params: { g: 'g2' }, dir: 0 });
    go('#/settings');
    expect(route).toEqual({ page: 'settings', params: {}, dir: 1 });
  });

  it('knows which way along the navigation each change went', async () => {
    const route = await load('#/nodes');
    for (const [hash, dir] of [
      ['#/groups', -1],
      ['#/settings', 1],
      ['#/nodes', -1],
      ['#/nodes', 0],
      ['#/terminal/g/m', -1],
      ['#/groups/g', 0],
      ['#/onboarding', -1],
      ['#/groups', 1],
      ['#/states', 1],
      ['#/settings', -1],
    ] as const) {
      go(hash);
      expect([hash, route.dir]).toEqual([hash, dir]);
    }
  });

  it('follows each destination when two hash changes are queued', async () => {
    const route = await load('#/groups');
    location.hash = '#/settings';
    const first = new HashChangeEvent('hashchange', { newURL: location.href });
    location.hash = '#/nodes';
    const second = new HashChangeEvent('hashchange', { newURL: location.href });
    dispatchEvent(first);
    expect(route).toEqual({ page: 'settings', params: {}, dir: 1 });
    dispatchEvent(second);
    expect(route).toEqual({ page: 'nodes', params: {}, dir: -1 });
  });

  it('names the group of its chat, its board and its live work, and of no other page', async () => {
    const mod = await loadModule('#/groups/g1/board/2');
    expect(mod.groupOnPage()).toBe('g1');
    for (const [hash, g] of [
      ['#/groups/g2', 'g2'],
      ['#/groups/g3/board', 'g3'],
      ['#/groups/g4/live/a1', 'g4'],
      ['#/terminal/g3/m', undefined],
      ['#/groups', undefined],
    ] as const) {
      go(hash);
      expect([hash, mod.groupOnPage()]).toEqual([hash, g]);
    }
  });

  it('remembers the group last opened on its board for tabHref', async () => {
    const mod = await loadModule('#/groups/g1/board');
    expect(mod.lastChat).toEqual({ g: 'g1' });
    go('#/groups/g2/board/3');
    go('#/settings');
    expect(mod.lastChat).toEqual({ g: 'g2' });
    expect(mod.tabHref('groups', true, (g) => g === 'g2')).toBe('#/groups/g2');
  });

  it('remembers the last opened chat across load and hash changes for tabHref', async () => {
    let mod = await loadModule('#/groups/g1');
    expect(mod.lastChat).toEqual({ g: 'g1' });
    expect(mod.tabHref('groups', true, (g) => g === 'g1')).toBe('#/groups/g1');

    go('#/settings');
    expect(mod.lastChat).toEqual({ g: 'g1' });
    expect(mod.tabHref('groups', true, (g) => g === 'g1')).toBe('#/groups/g1');

    go('#/groups');
    expect(mod.lastChat).toEqual({ g: 'g1' });

    go('#/groups/g2');
    expect(mod.lastChat).toEqual({ g: 'g2' });
    expect(mod.tabHref('groups', true, (g) => g === 'g2')).toBe('#/groups/g2');
    expect(mod.tabHref('groups', true, () => false)).toBe('#/groups');
    expect(mod.tabHref('groups', false, () => true)).toBe('#/groups');

    mod = await loadModule('#/nodes');
    expect(mod.lastChat).toEqual({ g: undefined });
    expect(mod.tabHref('groups', true, () => true)).toBe('#/groups');
  });
});
