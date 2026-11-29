import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { browser, example, TestHome } from '../../../features/home';
import { closePage, one, openPage } from '../../../features/page';
import { homes } from '../../lib/groups.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const board = `#/groups/${g}/board`;

/** Every address the page went to since it opened. */
let went: string[];
const record = () => went.push(location.hash);
let deliver: (data: object) => void;

beforeEach(async () => {
  Element.prototype.scrollTo = () => {};
  Element.prototype.scrollIntoView = () => {};
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: {
      addEventListener: (_type: string, fn: (event: MessageEvent) => void) => {
        deliver = (data) => fn(new MessageEvent('message', { data }));
      },
      removeEventListener() {},
    },
  });
  const home = new TestHome('workstation');
  home.add(g, 'Website');
  home.write(g, example('row-task', { id: taskId }));
  home.write(g, example('row-msg-task', { id: taskId, body: { task: taskId } }));
  home.write(g, example('row-msg-text', { id: 'plain' }));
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
  history.replaceState(null, '', location.pathname);
  await closePage();
});

/** The task's card is open on the board, its thread's summary focused. */
const onTaskCard = () =>
  vi.waitFor(() => {
    flushSync();
    expect(location.hash).toBe(board);
    const card = one(`#b-${taskId} .tray section.card`);
    expect(document.activeElement).toBe(card.querySelector('.thread-fold > summary'));
  });

it("opens a card of the board on the group's board without going through its chat", async () => {
  openPage(board);
  deliver({ g, msg: taskId, kind: 'task' });
  await onTaskCard();
  expect(went.filter((hash) => hash !== board)).toEqual([]);
});

it("opens a card the board has no place for in the chat, from the group's board", async () => {
  openPage(board);
  deliver({ g, msg: 'plain', kind: 'text' });
  await vi.waitFor(() => {
    flushSync();
    expect(location.hash).toBe(`#/groups/${g}`);
    expect(document.activeElement).toBe(one('#m-plain'));
  });
});

it('opens the card that the address of a page loaded on the board names', async () => {
  history.replaceState(null, '', `?msg=${taskId}&kind=task`);
  openPage(board);
  await onTaskCard();
  expect(location.search).toBe('');
});
