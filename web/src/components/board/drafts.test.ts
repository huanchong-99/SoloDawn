import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { closePage, one, show } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import Section from './Section.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const req3 = 'req-3';
const alex = { id: 'alex-member', user: 'alex-user' };

const row = <T extends p.Row = p.Row>(name: string, changes: object = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

let seq = 2000;
const task = (id: string, num: number, changes: Partial<p.TaskRow> = {}) =>
  row<p.TaskRow>('row-task-req', {
    id,
    num,
    seq: (seq += 1),
    req: req3,
    assignee: 'atlas',
    reviewer: undefined,
    state: 'active',
    step: 'work',
    wait: null,
    review: undefined,
    branch: undefined,
    commit: undefined,
    ...changes,
  });

/** REQ-3 open on the board, with T-12 and T-13 worked on by Atlas. */
function board() {
  const request = vi.fn().mockResolvedValue({ re: 1, ok: true });
  const home = new Home({ user: alex.user, sign: async (p) => ({ p, k: 'k', s: 's' }) });
  home.ctl = { request: request as p.Ctl['request'] };
  const group = new Group(home, g);
  const req = row<p.ReqRow>('row-req', { id: req3, num: 3, requester: alex.id, cards: [] });
  group.apply([
    row('row-group', { id: g, secretary: 'sec' }),
    row('row-member-human', { id: alex.id, user: alex.user, name: 'Alex', role: 'owner' }),
    row('row-member-ai', { id: 'atlas', name: 'Atlas', user: alex.user, host: 'h1' }),
    req,
    task('t12', 12),
    task('t13', 13),
  ]);
  show(Section, { group, req, open: true, ontoggle: () => {} });
  return { group, request };
}

const partOf = (id: string) => one(`#b-${id}`).closest<HTMLElement>('[data-part]')!.dataset.part;
const field = (id: string) => document.querySelector<HTMLTextAreaElement>(`#b-${id} textarea`);

/** Opens or closes a task's card from its row. */
async function toggle(id: string) {
  one(`#b-${id} .row-btn`).click();
  await tick();
  flushSync();
}

function type(id: string, text: string) {
  const area = field(id)!;
  area.value = text;
  area.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
}

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

it("keeps a reply being written when the AI's submission moves the task to another group", async () => {
  const { group } = board();
  group.apply([
    row('row-msg-progress', { thread: 't12', by: 'atlas', seq: 3001 }),
    row('row-msg-report', { thread: 't12', by: 'atlas', seq: 3002 }),
    row('row-msg-review', { thread: 't12', by: 'atlas', seq: 3003 }),
    row('row-msg-system', { thread: 't12', seq: 3004 }),
  ]);
  expect(partOf('t12')).toBe('claims');
  await toggle('t12');
  type('t12', 'Also check the relayed path');

  group.apply([task('t12', 12, { state: 'done' })]);
  flushSync();
  // The entry was mounted again in Done, with its card folded.
  expect(partOf('t12')).toBe('done');
  expect(field('t12')).toBeNull();

  await toggle('t12');
  expect(field('t12')!.value).toBe('Also check the relayed path');
  expect(field('t12')!.disabled).toBe(true);
  expect(one<HTMLButtonElement>('#b-t12 .composer .send').disabled).toBe(true);
  expect(one<HTMLDetailsElement>('#b-t12 .thread-fold').open).toBe(true);
  expect(
    Array.from(document.querySelectorAll('#b-t12 .ti .text'), (line) => line.textContent?.trim()),
  ).toEqual([
    'Added the path indicator.',
    'Added the path indicator and its test; go test ./... passed. The work is on branch path-indicator at 9f2c1ab, pushed.',
  ]);
  expect(one('#b-t12 .ti.sys').textContent).toContain('Turn deadline reached.');
  // The draft is the task's: the card of another task has none.
  await toggle('t13');
  expect(field('t13')!.value).toBe('');
});

it('forgets the draft once it is sent', async () => {
  const { group, request } = board();
  await toggle('t13');
  type('t13', 'Ship it');
  one('#b-t13 .composer form').dispatchEvent(new Event('submit', { cancelable: true }));
  await vi.waitFor(() => expect(field('t13')!.value).toBe(''));
  expect(request).toHaveBeenCalledOnce();

  group.apply([task('t13', 13, { state: 'done' })]);
  flushSync();
  await toggle('t13');
  expect(field('t13')!.value).toBe('');
});
