import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { browser, example, TestHome } from '../../../features/home';
import { closePage, one, openPage } from '../../../features/page';
import { homes } from '../../lib/groups.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const codex = '1PC8WineBrUQ-apCjx7tug';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const board = `#/groups/${g}/board`;

let home: TestHome;
/** Every address the page went to since it opened. */
let went: string[];
const record = () => went.push(location.hash);

beforeEach(async () => {
  Element.prototype.scrollTo = () => {};
  Element.prototype.scrollIntoView = () => {};
  home = new TestHome('workstation');
  home.add(g, 'Website');
  home.write(g, example('row-member-ai', { id: codex, name: 'Codex', cli: 'codex' }));
  home.write(g, example('row-task', { id: taskId }));
  home.write(g, example('row-msg-task', { id: taskId, body: { task: taskId } }));
  const reader = browser(home);
  homes.push(reader.store);
  const target = home.synced + home.groups.size;
  await reader.connect();
  await vi.waitFor(() => expect(home.synced).toBe(target));
  went = [];
  addEventListener('hashchange', record);
});

afterEach(async () => {
  removeEventListener('hashchange', record);
  await closePage();
});

it("hangs under the group's head on the group's board", () => {
  openPage(board);
  expect(one('.notify').classList.contains('chat')).toBe(true);
});

it("is out of reach while the group's side panel lies over its board", async () => {
  openPage(board, 820);
  expect(one('.notify').hasAttribute('inert')).toBe(false);
  one<HTMLButtonElement>('.side-open').click();
  await tick();
  flushSync();
  expect(one('.notify').hasAttribute('inert')).toBe(true);
});

it("opens a card of the board from the group's board without going through its chat", async () => {
  openPage(board);
  await vi.waitFor(() => {
    flushSync();
    expect(one(`#b-${taskId}`)).not.toBeNull();
  });
  const pending = example('row-msg-approval-pending') as { body: object };
  home.write(
    g,
    example('row-msg-approval-pending', {
      id: 'ap-board',
      by: codex,
      thread: taskId,
      body: { ...pending.body, task: taskId },
    }),
  );
  flushSync();
  one<HTMLAnchorElement>('.toast a.btn').click();
  await vi.waitFor(() => {
    flushSync();
    expect(document.activeElement).toBe(one('#b-ap-board button.btn-dawn'));
  });
  expect(went.filter((hash) => hash !== board)).toEqual([]);
});
