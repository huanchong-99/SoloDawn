import { flushSync, tick } from 'svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { closePage, go, one, openPage } from '../../../features/page';
import { example, owner, user } from '../../../features/home';
import { Group, Home, homes } from '../../lib/groups.svelte';
import { href } from '../../lib/route.svelte';

const g = 'group-id';
const req = 'requirement-id';
const taskHash = (task: string) => href('board', { g, task });
const row = (name: string, changes: Parameters<typeof example>[1] = {}) =>
  example(name, { g, ...changes });

function board() {
  const home = new Home({ user, sign: async (p) => ({ p, k: 'k', s: 's' }) });
  const group = new Group(home, g);
  home.groups = [group];
  homes.push(home);
  group.apply([
    row('row-group', { id: g }),
    row('row-member-human', { id: owner }),
    row('row-req', { id: req, num: 3 }),
    row('row-task', { id: 'active-task', num: 1, req: null, state: 'active' }),
    row('row-task', { id: 'closed-task', num: 2, req, state: 'cancelled' }),
    ...[3, 4, 5, 6].map((num) => row('row-task', { id: `done-${num}`, num, req, state: 'done' })),
  ]);
}

const entry = (id: string) => one<HTMLButtonElement>(`#b-${id} .row-btn`);
afterEach(closePage);

// jsdom draws no CSS: at each width it checks the address and that the way back is not the
// `.back` link (hidden from 1280 px), so it shows at every width.
it.each([390, 1440])('returns from the board to the same chat at %ipx', (width) => {
  board();
  openPage(href('board', { g }), width);
  const back = one<HTMLAnchorElement>('a[aria-label="Back to the chat"]');
  expect(back.getAttribute('href')).toBe(`#/groups/${g}`);
  expect(back.classList.contains('back')).toBe(false);
  go(back.hash);
  const listBack = one<HTMLAnchorElement>('a[aria-label="Back to the group list"]');
  expect(listBack.getAttribute('href')).toBe('#/groups');
  expect(listBack.classList.contains('back')).toBe(true);
});

it('reveals, expands, and focuses the target even when it is behind a board fold', async () => {
  board();
  const scroll = vi.spyOn(HTMLElement.prototype, 'scrollIntoView');
  openPage(taskHash('done-3'));
  await vi.waitFor(() => expect(document.activeElement).toBe(entry('done-3')));
  expect(entry('done-3').getAttribute('aria-expanded')).toBe('true');
  expect(scroll.mock.instances).toContain(entry('done-3'));
  expect(scroll).toHaveBeenCalledWith({ block: 'center' });

  go(taskHash('closed-task'));
  await vi.waitFor(() => expect(document.activeElement).toBe(entry('closed-task')));
  expect(entry('closed-task').getAttribute('aria-expanded')).toBe('true');

  go(taskHash('active-task'));
  await vi.waitFor(() => expect(document.activeElement).toBe(entry('active-task')));
  expect(entry('active-task').getAttribute('aria-expanded')).toBe('true');
});

it('opens the linked card once per address: when it moves to another group it stays as it is', async () => {
  board();
  openPage(taskHash('active-task'));
  await vi.waitFor(() => expect(document.activeElement).toBe(entry('active-task')));
  entry('active-task').click();
  flushSync();
  expect(entry('active-task').getAttribute('aria-expanded')).toBe('false');
  entry('active-task').blur();

  const group = homes.at(-1)!.groups[0];
  group.apply([row('row-task', { id: 'active-task', num: 1, req: null, state: 'done', seq: 900 })]);
  flushSync();
  await tick();
  expect(entry('active-task').getAttribute('aria-expanded')).toBe('false');
  expect(document.activeElement).not.toBe(entry('active-task'));
});

it('opens a linked card of an archived requirement once its entries have been read', async () => {
  board();
  const group = homes.at(-1)!.groups[0];
  let entries!: (rows: []) => void;
  vi.spyOn(group, 'archived').mockReturnValue(new Promise((resolve) => (entries = resolve)));
  group.apply([
    row('row-req', { id: 'old-req', num: 1, stage: 'archived', seq: 950 }),
    row('row-task', { id: 'old-task', num: 7, req: 'old-req', state: 'done', seq: 951 }),
  ]);
  openPage(taskHash('old-task'));
  await vi.waitFor(() => expect(group.archived).toHaveBeenCalledWith('old-req'));
  expect(document.getElementById('b-old-task')).toBeNull();
  entries([]);
  await vi.waitFor(() => expect(document.activeElement).toBe(entry('old-task')));
  expect(entry('old-task').getAttribute('aria-expanded')).toBe('true');
});
