import 'fake-indexeddb/auto';
import { IDBFactory } from 'fake-indexeddb';
import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { browser, example, TestHome } from '../../../features/home';
import { closePage, one, openPage, show } from '../../../features/page';
import { homes } from '../../lib/groups.svelte';
import { runTx } from '../../lib/idbtx';
import type { Net } from '../../lib/net.svelte';
import { preference } from '../../lib/prefs.svelte';
import ReminderSync from './ReminderSync.svelte';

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
  preference('reminder', ['off', 'on'] as const, 'off').value = 'off';
  localStorage.clear();
  Object.defineProperty(globalThis, 'indexedDB', {
    configurable: true,
    writable: true,
    value: new IDBFactory(),
  });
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

it('keeps stored per-home subscriptions and push-groups when Use here mounts ReminderSync with loading false and homes empty', async () => {
  const idb = new IDBFactory();
  Object.defineProperty(globalThis, 'indexedDB', {
    configurable: true,
    writable: true,
    value: idb,
  });
  await runTx<void>(
    () => idb,
    'readwrite',
    undefined,
    (store, set) => {
      store.put({ pub: 'p1', priv: 'k1' }, 'vapid:dev-1');
      store.put({ 'dev-1': [g] }, 'push-groups');
      set(undefined);
    },
  );

  let unsubscribed = 0;
  let unregistered = 0;
  const sub = {
    endpoint: 'https://push.example/send/dev-1',
    options: { applicationServerKey: new ArrayBuffer(65) },
    getKey: () => new ArrayBuffer(16),
    unsubscribe: vi.fn(async () => {
      unsubscribed += 1;
      return true;
    }),
  };
  const reg = {
    scope: new URL('./push/dev-1/', location.href).href,
    pushManager: {
      getSubscription: vi.fn(async () => sub),
      subscribe: vi.fn(async () => sub),
    },
    unregister: vi.fn(async () => {
      unregistered += 1;
      return true;
    }),
  };
  const getRegistrations = vi.fn(async () => [reg]);
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: {
      register: vi.fn(async () => reg),
      getRegistrations,
      addEventListener() {},
      removeEventListener() {},
    },
  });
  vi.stubGlobal('PushManager', class {});
  vi.stubGlobal('Notification', {
    permission: 'granted',
    requestPermission: vi.fn(async () => 'granted'),
  });
  preference('reminder', ['off', 'on'] as const, 'off').value = 'on';

  homes.length = 0;
  // Mirrors net.svelte.ts:415-424 right after clicking "Use here" in a second tab:
  // loading is false and otherTab is false while homes is still empty.
  const net: Net = {
    source: 'live',
    homes,
    path: () => undefined,
    devices: [],
    otherTab: false,
    tabPending: false,
    loading: false,
    join: () => Promise.reject(new Error('unused')),
  };
  show(ReminderSync, { net });

  await vi.waitFor(() => expect(getRegistrations).toHaveBeenCalledTimes(1));
  // Let deleteStoredKeys settle after getRegistrations.
  await new Promise((done) => setTimeout(done, 10));

  const read = (name: string) =>
    runTx<unknown>(
      () => idb,
      'readonly',
      undefined,
      (store, set) => {
        const req = store.get(name);
        req.onsuccess = () => set(req.result);
      },
    );
  expect(unsubscribed).toBe(0);
  expect(unregistered).toBe(0);
  expect(await read('vapid:dev-1')).toEqual({ pub: 'p1', priv: 'k1' });
  expect(await read('push-groups')).toEqual({ 'dev-1': [g] });
});
