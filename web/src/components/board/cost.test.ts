import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, expect, it } from 'vitest';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import * as p from '../../lib/proto';
import CostTable from './CostTable.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const row = (name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as p.Row;

let shown: Record<string, unknown> | undefined;
afterEach(async () => {
  if (shown) await unmount(shown);
  shown = undefined;
  document.body.innerHTML = '';
});

function open(cost: p.ReqRow['cost']) {
  const group = new Group(new Home({ user: 'u', sign: async (p) => ({ p, k: 'k', s: 's' }) }), g);
  const req = { ...(row('row-req', { cost, over: false, cap: 200 }) as p.ReqRow), num: 3 };
  group.apply([row('row-group', { id: g }), req]);
  shown = mount(CostTable, { target: document.body, props: { group, req, mayEdit: true } });
  flushSync();
  // The test DOM has no popovers: opening one tells its listeners, as a browser does.
  const pop = document.querySelector<HTMLElement>('.pop')!;
  pop.showPopover = () => {
    pop.dispatchEvent(Object.assign(new Event('beforetoggle'), { newState: 'open' }));
    pop.dataset.open = '';
  };
  return shown as unknown as { show: (edit?: boolean, from?: HTMLElement) => Promise<void> };
}

it('opens "Remind at" under the menu that asked, for a requirement with no wake-up yet', async () => {
  const table = open([]);
  expect(document.querySelector('.wakes')).toBeNull();
  const from = document.createElement('button');
  from.getBoundingClientRect = () => ({ bottom: 40, left: 120 }) as DOMRect;
  document.body.append(from);
  await table.show(true, from);
  await tick();
  const pop = document.querySelector<HTMLElement>('.pop')!;
  expect(pop.dataset.open).toBe('');
  expect(pop.style.top).toBe('44px');
  expect(pop.style.left).toBe('120px');
  expect(document.activeElement?.matches('input[type=number]')).toBe(true);
});

it('opens under its own button once there are wake-ups', async () => {
  const table = open([{ ai: 'atlas', meet: 3, work: 17 }]);
  const button = document.querySelector<HTMLElement>('.wakes')!;
  expect(button.textContent).toContain('20 wake-ups');
  button.getBoundingClientRect = () => ({ bottom: 10, left: 30 }) as DOMRect;
  await table.show();
  await tick();
  const pop = document.querySelector<HTMLElement>('.pop')!;
  expect(pop.style.top).toBe('14px');
  expect(pop.style.left).toBe('30px');
});
