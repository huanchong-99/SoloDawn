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

it.each([390, 1440])('returns from the board to the same conversation at %ipx', (width) => {
  board();
  openPage(href('board', { g }));
  const back = one<HTMLAnchorElement>('a[aria-label="Back to the conversation"]');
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
