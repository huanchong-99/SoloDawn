import 'fake-indexeddb/auto';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { IDBFactory } from 'fake-indexeddb';
import { flushSync, tick } from 'svelte';
import { expect, vi } from 'vitest';
import { find, Home, homes, type Link } from '../src/lib/groups.svelte';
import { runTx } from '../src/lib/idbtx';
import { decode as b64Decode } from '../src/lib/identity';
import { goldens } from '../src/lib/mock';
import type { Source } from '../src/lib/net.svelte';
import { preference, prefs } from '../src/lib/prefs.svelte';
import * as p from '../src/lib/proto';
import { reminderKinds } from '../src/lib/push';
import { bindServiceWorker, type SwClient, type SwScope } from '../src/sw';
import { example, TestHome, user } from './home';
import { all, closePage, go, one, openPage, texts } from './page';

const feature = await loadFeature('../features/web_reminder.feature');

const workstationDevice = 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q';
const miniDevice = 'VF4OWlN-6HJ2P8fiGMDohEEk9GO25IG3fVmrtyTlPOA';
const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const docsGroup = 'DrtCn6htSBwmMPrFPbHJHA';
const approvalId = 'netluHiPQf-UoheEIBfbLw';
const p256dh = Uint8Array.from({ length: 65 }, (_, i) => (i === 0 ? 4 : i + 2));
const auth = Uint8Array.from({ length: 16 }, (_, i) => i + 20);

function seedPushGroups(groups: Record<string, string[]>) {
  return runTx<void>(
    () => indexedDB,
    'readwrite',
    undefined,
    (store, set) => {
      store.put(groups, 'push-groups');
      set(undefined);
    },
  );
}

vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => ({
      net: { source, homes, path: () => ({ kind: 'direct' as const, rtt: 12, since: 1 }) },
      stop: () => {},
    }),
  };
});

interface PushHomeRig {
  home: TestHome;
  store: Home;
  device: string;
  pushes: (p.PushOn | p.PushOff)[];
  connect(): Promise<void>;
  /** The connection is gone. */
  drop(): void;
}

function makePushHome(name: string, device: string, g: string, groupName: string): PushHomeRig {
  const home = new TestHome(name);
  home.add(g, groupName);
  const sign = async (payload: string) => ({ p: payload, k: 'this-browser', s: 'signature' });
  const store = new Home({ user, sign });
  store.device = device;
  const pushes: (p.PushOn | p.PushOff)[] = [];
  let link: Link;

  return {
    home,
    store,
    device,
    pushes,
    async connect() {
      link = store.connect();
      const base = home.connect(link.push);
      const ctl = {
        request: async (req: { t: string; env?: p.Envelope }) => {
          if (req.t === 'cmd' && req.env) {
            const raw = JSON.parse(req.env.p) as { t: string; off?: unknown };
            if (raw.t === 'push') {
              pushes.push(
                raw.off === true ? p.decode(p.PushOff, req.env.p) : p.decode(p.PushOn, req.env.p),
              );
              return { re: 99, ok: true };
            }
          }
          return base.ctl.request(req as never);
        },
      } as p.Ctl;
      const welcome = (await base.ctl.request({
        t: 'hello',
        v: 1,
        kind: 'browser',
        name: 'test',
        addrs: [],
      })) as p.Welcome;
      link.online(ctl, { ...welcome, device });
      await vi.waitFor(() => expect(find(g)?.info).toBeDefined());
    },
    drop: () => link.offline(),
  };
}

function installBrowserPush(options: {
  permission?: NotificationPermission;
  userAgent?: string;
  standalone?: boolean;
}) {
  let perm: NotificationPermission = options.permission ?? 'default';
  let unsubscribed = 0;
  let unregistered = 0;
  let seq = 0;
  type FakeSub = {
    endpoint: string;
    options: { applicationServerKey: ArrayBuffer | null };
    getKey(name: 'p256dh' | 'auth'): ArrayBuffer;
    unsubscribe(): Promise<boolean>;
  };
  type FakeReg = {
    readonly scope: string;
    readonly activeSub: FakeSub | null;
    pushManager: {
      getSubscription: ReturnType<typeof vi.fn>;
      subscribe: ReturnType<typeof vi.fn>;
    };
    unregister: ReturnType<typeof vi.fn>;
  };
  const regs = new Map<string, FakeReg>();
  const registered: { url: string; scope?: string }[] = [];
  const messageListeners = new Set<(ev: MessageEvent) => void>();

  const makeReg = (scope: string): FakeReg => {
    let activeSub: FakeSub | null = null;
    return {
      scope,
      get activeSub() {
        return activeSub;
      },
      pushManager: {
        getSubscription: vi.fn(async () => activeSub),
        subscribe: vi.fn(async (init: { applicationServerKey: Uint8Array<ArrayBuffer> }) => {
          seq += 1;
          activeSub = {
            endpoint: `https://push.example/send/browser-${seq}`,
            options: { applicationServerKey: init.applicationServerKey.slice().buffer },
            getKey: (name: 'p256dh' | 'auth') =>
              name === 'p256dh' ? p256dh.slice().buffer : auth.slice().buffer,
            unsubscribe: vi.fn(async () => {
              unsubscribed += 1;
              activeSub = null;
              return true;
            }),
          };
          return activeSub;
        }),
      },
      unregister: vi.fn(async () => {
        unregistered += 1;
        return regs.delete(scope);
      }),
    };
  };

  vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(
    options.userAgent ?? 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)',
  );
  Object.defineProperty(navigator, 'standalone', {
    configurable: true,
    value: options.standalone,
  });
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: {
      register: vi.fn(async (url: string, opts?: { scope?: string }) => {
        registered.push({ url, scope: opts?.scope });
        const scope = new URL(opts?.scope ?? './', location.href).href;
        let reg = regs.get(scope);
        if (!reg) {
          reg = makeReg(scope);
          regs.set(scope, reg);
        }
        return reg;
      }),
      getRegistration: vi.fn(async (clientURL?: string) =>
        regs.get(new URL(clientURL ?? './', location.href).href),
      ),
      getRegistrations: vi.fn(async () => [...regs.values()]),
      addEventListener: (type: string, fn: (ev: MessageEvent) => void) => {
        if (type === 'message') messageListeners.add(fn);
      },
      removeEventListener: (type: string, fn: (ev: MessageEvent) => void) => {
        if (type === 'message') messageListeners.delete(fn);
      },
    },
  });
  vi.stubGlobal('PushManager', class {});
  vi.stubGlobal('Notification', {
    get permission() {
      return perm;
    },
    requestPermission: vi.fn(async () => {
      perm = 'granted';
      return perm;
    }),
  });

  return {
    registered,
    regs,
    get unsubscribed() {
      return unsubscribed;
    },
    get unregistered() {
      return unregistered;
    },
    get activeSubs() {
      return [...regs.values()].filter((reg) => reg.activeSub !== null).length;
    },
    deliverSwMessage(data: unknown) {
      for (const fn of messageListeners) fn(new MessageEvent('message', { data }));
    },
  };
}

function makeSwHarness(search: string, windows: SwClient[], scopePath = '/') {
  const listeners = new Map<string, (ev: unknown) => void>();
  const shown: { title: string; body: string; data: Record<string, string> }[] = [];
  const opened: string[] = [];

  const scope: SwScope = {
    location: { href: `${location.origin}/sw.js${search}`, search },
    navigator: { language: 'en-US' },
    indexedDB,
    registration: {
      scope: `${location.origin}${scopePath}`,
      showNotification: vi.fn(async (title, opts) => {
        shown.push({
          title,
          body: opts.body,
          data: opts.data as unknown as Record<string, string>,
        });
      }),
    },
    clients: {
      claim: async () => {},
      matchAll: async () => windows,
      openWindow: async (url) => {
        opened.push(url);
        return null;
      },
    },
    skipWaiting: async () => {},
    addEventListener: ((type: string, fn: (ev: unknown) => void) => {
      listeners.set(type, fn);
    }) as SwScope['addEventListener'],
  };
  bindServiceWorker(scope);

  async function fire(type: string, payload: Record<string, unknown>) {
    let work = Promise.resolve();
    listeners.get(type)!({
      ...payload,
      waitUntil: (p: Promise<unknown>) => {
        work = p as Promise<void>;
      },
    });
    await work;
  }

  return { shown, opened, fire };
}

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let workstation: PushHomeRig;
  let mini: PushHomeRig;
  let pushRig: ReturnType<typeof installBrowserPush>;
  let swHarness: ReturnType<typeof makeSwHarness>;

  AfterEachScenario(async () => {
    await closePage();
    localStorage.clear();
    preference('reminder', ['off', 'on'] as const, 'off').value = 'off';
    for (const kind of reminderKinds)
      preference(`reminder-${kind}`, ['on', 'off'] as const, 'on').value = 'on';
    localStorage.clear();
    Object.defineProperty(globalThis, 'indexedDB', {
      configurable: true,
      writable: true,
      value: new IDBFactory(),
    });
    history.replaceState(null, '', '/');
    delete (navigator as { standalone?: unknown }).standalone;
  });

  Background(({ Given }) => {
    Given('a browser set to English', () => {
      prefs.lang = 'en';
    });
  });

  Scenario(
    'Enabling notifications subscribes the browser, syncs homes, updates choices, and turns off',
    ({ Given, And, When, Then }) => {
      Given('a browser that allows Web Push notifications', () => {
        pushRig = installBrowserPush({ permission: 'default' });
      });
      And('the home "workstation" holds the group "Website"', async () => {
        workstation = makePushHome('workstation', workstationDevice, website, 'Website');
        homes.push(workstation.store);
        await workstation.connect();
      });
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      Then('the browser notifications status reads "Off in this browser"', () => {
        expect(texts('[aria-labelledby="s-noti"] .st')).toEqual(['Off in this browser']);
      });
      And('the Home Screen note is not shown on a desktop browser', () => {
        expect(all('[aria-labelledby="s-noti"] .note.ios')).toEqual([]);
      });
      And(
        'the choices read "I am @mentioned, A decision is needed, An approval is needed, A brief awaits confirmation, Someone wants to use my AI, A task is done, Design meeting"',
        () => {
          expect(texts('[aria-labelledby="s-noti"] .check').join(', ')).toBe(
            'I am @mentioned, A decision is needed, An approval is needed, A brief awaits confirmation, Someone wants to use my AI, A task is done, Design meeting',
          );
        },
      );
      When('the person turns browser notifications on', async () => {
        const toggle = one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch');
        toggle.checked = true;
        toggle.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => expect(workstation.pushes).toHaveLength(1));
        flushSync();
      });
      Then('the browser notifications status reads "Allowed in this browser"', () => {
        expect(texts('[aria-labelledby="s-noti"] .st')).toEqual(['Allowed in this browser']);
        expect(one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch').checked).toBe(true);
      });
      And(
        `the service worker "./sw.js?lang=en&home=${workstationDevice}" is registered at "./push/${workstationDevice}/" with a valid VAPID subscription`,
        () => {
          expect(pushRig.registered).toContainEqual({
            url: `./sw.js?lang=en&home=${workstationDevice}`,
            scope: `./push/${workstationDevice}/`,
          });
          const first = workstation.pushes[0] as p.PushOn;
          expect(b64Decode(first.vapid.pub)?.length).toBe(65);
          expect(b64Decode(first.vapid.priv)?.length).toBe(32);
        },
      );
      And(
        'the home "workstation" received a push subscription for "mention, approval, decision, brief, confirm, done, meeting"',
        () => {
          const first = workstation.pushes[0] as p.PushOn;
          expect(first.on.join(', ')).toBe(
            'mention, approval, decision, brief, confirm, done, meeting',
          );
        },
      );
      When(
        'the person navigates to "#/groups" and a second home "mini" connects with group "Docs"',
        async () => {
          go('#/groups');
          mini = makePushHome('mini', miniDevice, docsGroup, 'Docs');
          homes.push(mini.store);
          await mini.connect();
          flushSync();
          await vi.waitFor(() => expect(mini.pushes).toHaveLength(1));
        },
      );
      Then('the home "mini" received its own push subscription', () => {
        const wsPush = workstation.pushes[0] as p.PushOn;
        const miniPush = mini.pushes[0] as p.PushOn;
        expect(pushRig.registered).toContainEqual({
          url: `./sw.js?lang=en&home=${miniDevice}`,
          scope: `./push/${miniDevice}/`,
        });
        expect(miniPush.sub.endpoint).not.toBe(wsPush.sub.endpoint);
        expect(miniPush.vapid.pub).not.toBe(wsPush.vapid.pub);
        expect(miniPush.vapid.priv).not.toBe(wsPush.vapid.priv);
        expect(miniPush.on).toEqual(wsPush.on);
      });
      When('the person returns to "#/settings" and unchecks "A task is done"', async () => {
        go('#/settings');
        const box = all<HTMLInputElement>('[aria-labelledby="s-noti"] .check input').find((el) =>
          el.closest('label')!.textContent!.includes('A task is done'),
        )!;
        box.checked = false;
        box.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => {
          expect(workstation.pushes).toHaveLength(2);
          expect(mini.pushes).toHaveLength(2);
        });
      });
      Then(
        'both homes received a push subscription for "mention, approval, decision, brief, confirm, meeting"',
        () => {
          expect((workstation.pushes[1] as p.PushOn).on.join(', ')).toBe(
            'mention, approval, decision, brief, confirm, meeting',
          );
          expect((mini.pushes[1] as p.PushOn).on.join(', ')).toBe(
            'mention, approval, decision, brief, confirm, meeting',
          );
        },
      );
      When('the person turns browser notifications off', async () => {
        const toggle = one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch');
        toggle.checked = false;
        toggle.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => {
          expect(workstation.pushes).toHaveLength(3);
          expect(mini.pushes).toHaveLength(3);
        });
        flushSync();
      });
      Then('the browser notifications status reads "Off in this browser" again', () => {
        expect(texts('[aria-labelledby="s-noti"] .st')).toEqual(['Off in this browser']);
      });
      And('both browser subscriptions are unsubscribed and both homes received push off', () => {
        expect(pushRig.unsubscribed).toBe(2);
        expect(pushRig.unregistered).toBe(2);
        expect(pushRig.activeSubs).toBe(0);
        expect(workstation.pushes[2]).toMatchObject({ t: 'push', g: website, off: true });
        expect(mini.pushes[2]).toMatchObject({ t: 'push', g: docsGroup, off: true });
      });
    },
  );

  Scenario(
    'A reminder from one home naming a group of another home is not shown',
    ({ Given, And, When, Then }) => {
      let miniSw: ReturnType<typeof makeSwHarness>;
      let workstationSw: ReturnType<typeof makeSwHarness>;
      Given('a browser that allows Web Push notifications', () => {
        pushRig = installBrowserPush({ permission: 'default' });
      });
      And('the home "workstation" holds the group "Website"', async () => {
        workstation = makePushHome('workstation', workstationDevice, website, 'Website');
        homes.push(workstation.store);
        await workstation.connect();
      });
      And('the home "mini" holds the group "Docs"', async () => {
        mini = makePushHome('mini', miniDevice, docsGroup, 'Docs');
        homes.push(mini.store);
        await mini.connect();
      });
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      And('the person turns browser notifications on', async () => {
        const toggle = one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch');
        toggle.checked = true;
        toggle.dispatchEvent(new Event('change', { bubbles: true }));
        await vi.waitFor(() => {
          expect(workstation.pushes).toHaveLength(1);
          expect(mini.pushes).toHaveLength(1);
        });
        flushSync();
      });
      And(
        'the service worker for "mini" receives a reminder naming the group "Website"',
        async () => {
          miniSw = makeSwHarness(`?lang=en&home=${miniDevice}`, [], `/push/${miniDevice}/`);
          await miniSw.fire('push', { data: { text: () => goldens['push-reminder'] } });
        },
      );
      Then('no browser notification is shown', () => {
        expect(miniSw.shown).toEqual([]);
      });
      When('the service worker for "workstation" receives the same reminder', async () => {
        workstationSw = makeSwHarness(
          `?lang=en&home=${workstationDevice}`,
          [],
          `/push/${workstationDevice}/`,
        );
        await workstationSw.fire('push', { data: { text: () => goldens['push-reminder'] } });
      });
      Then(
        'the browser notification reads "Website · Approval" and "Codex: Time the path change in a browser."',
        () => {
          expect(workstationSw.shown).toEqual([
            {
              title: 'Website · Approval',
              body: 'Codex: Time the path change in a browser.',
              data: { g: website, msg: approvalId, kind: 'approval' },
            },
          ]);
        },
      );
    },
  );

  Scenario(
    'A closed-page push reminder holds no command or message text, shows the summary, and opens the card',
    ({ Given, And, When, Then }) => {
      let approvalMsg: p.MsgRow & { kind: 'approval' };
      Given(
        'the home "workstation" holds the group "Website" with a pending approval card',
        async () => {
          pushRig = installBrowserPush({ permission: 'granted' });
          workstation = makePushHome('workstation', workstationDevice, website, 'Website');
          workstation.home.write(website, example('row-member-ai', { g: website }));
          workstation.home.write(website, example('row-task', { g: website }));
          approvalMsg = example('row-msg-approval-pending', {
            g: website,
            thread: null,
            text: 'Need a quick check before running Playwright.',
          }) as p.MsgRow & { kind: 'approval' };
          workstation.home.write(website, approvalMsg);
          homes.push(workstation.store);
          await workstation.connect();
          await seedPushGroups({ [workstationDevice]: [website] });
        },
      );
      And(
        'the service worker receives the wire approval reminder while no window is open',
        async () => {
          swHarness = makeSwHarness(
            `?lang=en&home=${workstationDevice}`,
            [],
            `/push/${workstationDevice}/`,
          );
          await swHarness.fire('push', { data: { text: () => goldens['push-reminder'] } });
        },
      );
      Then('the pushed payload holds neither message text nor approval command', () => {
        const raw = goldens['push-reminder'];
        expect(raw).not.toContain(approvalMsg.text);
        expect(raw).not.toContain(approvalMsg.body.command);
        expect(Object.keys(JSON.parse(raw)).sort()).toEqual([
          'g',
          'group',
          'kind',
          'msg',
          'title',
          'who',
        ]);
      });
      And(
        'the browser notification reads "Website · Approval" and "Codex: Time the path change in a browser."',
        () => {
          expect(swHarness.shown).toEqual([
            {
              title: 'Website · Approval',
              body: 'Codex: Time the path change in a browser.',
              data: { g: website, msg: approvalId, kind: 'approval' },
            },
          ]);
        },
      );
      When('the person clicks the notification to open the closed client', async () => {
        await swHarness.fire('notificationclick', {
          notification: { data: swHarness.shown[0].data, close: () => {} },
        });
        expect(swHarness.opened).toHaveLength(1);
        const target = new URL(swHarness.opened[0]);
        history.replaceState(null, '', `${target.pathname}${target.search}${target.hash}`);
        openPage(target.hash);
        await tick();
        flushSync();
      });
      Then(
        'the client opens the board of "Website" with focus on the approval card\'s "Approve" button',
        async () => {
          await vi.waitFor(() => {
            expect(location.hash).toBe(`#/groups/${website}/board`);
            const cardEl = document.getElementById(`b-${approvalId}`);
            expect(cardEl).not.toBeNull();
            expect(document.activeElement?.textContent?.trim()).toBe('Approve');
            expect(cardEl!.contains(document.activeElement)).toBe(true);
          });
          expect(location.search).toBe('');
        },
      );
    },
  );

  Scenario(
    'Clicking a reminder while SoloDawn is open in Chinese focuses the tab and jumps to the card',
    ({ Given, And, When, Then }) => {
      let focused = 0;
      Given(
        'the home "workstation" holds the group "Website" with a pending approval card',
        async () => {
          pushRig = installBrowserPush({ permission: 'granted' });
          workstation = makePushHome('workstation', workstationDevice, website, 'Website');
          workstation.home.write(website, example('row-member-ai', { g: website }));
          workstation.home.write(website, example('row-task', { g: website }));
          workstation.home.write(
            website,
            example('row-msg-approval-pending', { g: website, thread: null }),
          );
          homes.push(workstation.store);
          await workstation.connect();
          await seedPushGroups({ [workstationDevice]: [website] });
        },
      );
      And('the person opens the client at "#/settings" in Chinese', () => {
        openPage('#/settings');
        prefs.lang = 'zh-CN';
        flushSync();
      });
      When(
        'the service worker receives the wire approval reminder in Chinese and the person clicks it',
        async () => {
          const openWin: SwClient = {
            url: `${location.origin}/#/settings`,
            focus: async () => {
              focused += 1;
            },
            postMessage: (msg) => pushRig.deliverSwMessage(msg),
          };
          swHarness = makeSwHarness(
            `?lang=zh-CN&home=${workstationDevice}`,
            [openWin],
            `/push/${workstationDevice}/`,
          );
          await swHarness.fire('push', { data: { text: () => goldens['push-reminder'] } });
          await swHarness.fire('notificationclick', {
            notification: { data: swHarness.shown[0].data, close: () => {} },
          });
          await tick();
          flushSync();
        },
      );
      Then(
        'the browser notification reads "Website · 审批申请" and "Codex: Time the path change in a browser."',
        () => {
          expect(swHarness.shown[0]).toMatchObject({
            title: 'Website · 审批申请',
            body: 'Codex: Time the path change in a browser.',
          });
        },
      );
      And(
        'the open window moves to the board of "Website" with focus on the approval card\'s "批准" button',
        async () => {
          expect(focused).toBe(1);
          expect(swHarness.opened).toEqual([]);
          await vi.waitFor(() => {
            expect(location.hash).toBe(`#/groups/${website}/board`);
            const cardEl = document.getElementById(`b-${approvalId}`);
            expect(cardEl).not.toBeNull();
            expect(document.activeElement?.textContent?.trim()).toBe('批准');
            expect(cardEl!.contains(document.activeElement)).toBe(true);
          });
        },
      );
    },
  );

  /** The home with a task, without its message; the client opened by a reminder of that task. */
  const task = example('row-task', { g: website });
  const taskMsg = () => workstation.home.write(website, example('row-msg-task', { g: website }));
  const line = () =>
    document.querySelector<HTMLElement>(`#b-${task.id} .tray .card .thread-fold > summary`);
  const withTask = () => {
    pushRig = installBrowserPush({ permission: 'granted' });
    workstation = makePushHome('workstation', workstationDevice, website, 'Website');
    workstation.home.write(website, task);
    homes.push(workstation.store);
  };
  const openClosed = async () => {
    history.replaceState(null, '', `/?msg=${task.id}&kind=mention#/groups/${website}`);
    // Known by its name until the home can be reached.
    workstation.store.expect(website, 'Website');
    openPage(location.hash);
    await tick();
    await workstation.connect();
  };
  const threadOpen = () =>
    vi.waitFor(() => {
      flushSync();
      expect(location.hash).toBe(`#/groups/${website}/board`);
      const target = line();
      expect(target).not.toBeNull();
      expect(document.activeElement).toBe(target);
      expect(all(`#b-${task.id} .tray .card .thread`)).toHaveLength(1);
    });
  const withOlderTask = () => {
    withTask();
    taskMsg();
    for (let i = 0; i < 60; i += 1)
      workstation.home.write(website, example('row-msg-text', { id: `m${i}`, thread: null }));
  };
  const openClient = async () => {
    openPage(`#/groups/${website}`);
    await workstation.connect();
    await vi.waitFor(() => expect(find(website)?.live).toBe(true));
  };
  const clickInWindow = () => {
    pushRig.deliverSwMessage({ t: 'reminder', g: website, msg: task.id, kind: 'mention' });
    flushSync();
  };
  const askedOnce = () =>
    vi.waitFor(() => {
      flushSync();
      expect(workstation.home.asked.filter((req) => req.r === 'msg')).toEqual([
        { t: 'fetch', g: website, r: 'msg', row: task.id, before: 0, limit: 1 },
      ]);
    });

  Scenario(
    'Clicking the reminder of a task that stopped opens its thread',
    ({ Given, When, Then, And }) => {
      Given('the home "workstation" holds the group "Website" with a task', async () => {
        withTask();
        taskMsg();
        await workstation.connect();
        await seedPushGroups({ [workstationDevice]: [website] });
      });
      When(
        'the service worker receives the reminder that the task stopped and the person clicks it',
        async () => {
          openPage('#/settings');
          swHarness = makeSwHarness(
            `?lang=en&home=${workstationDevice}`,
            [
              {
                url: `${location.origin}/#/settings`,
                focus: async () => {},
                postMessage: (msg) => pushRig.deliverSwMessage(msg),
              },
            ],
            `/push/${workstationDevice}/`,
          );
          const reminder = {
            ...{ g: website, msg: task.id, group: 'Website', kind: 'mention', who: 'Codex' },
            ...{ title: 'Login page', code: 'task_failed' },
          };
          await swHarness.fire('push', { data: { text: () => JSON.stringify(reminder) } });
          await swHarness.fire('notificationclick', {
            notification: { data: swHarness.shown[0].data, close: () => {} },
          });
          await tick();
          flushSync();
        },
      );
      Then(
        'the browser notification reads "Website · Task stopped" and "Codex: Login page"',
        () => {
          expect(swHarness.shown[0]).toMatchObject({
            title: 'Website · Task stopped',
            body: 'Codex: Login page',
          });
        },
      );
      And(
        'the client opens the board of "Website" with the task\'s thread open and focus on its line',
        async () => {
          await threadOpen();
          expect(workstation.home.asked.filter((req) => req.r === 'msg')).toEqual([]);
        },
      );
    },
  );

  Scenario(
    'A reminder opens the closed client at a task older than what the client reads at first',
    ({ Given, When, Then, And }) => {
      Given(
        'the home "workstation" holds the group "Website" with a task and 60 newer messages',
        withOlderTask,
      );
      When(
        'the person clicks the reminder that the task stopped, with the client closed, and the first read breaks off',
        async () => {
          workstation.home.batch = 10;
          workstation.home.breakAfter = 1;
          await openClosed();
          await new Promise((later) => setTimeout(later));
          flushSync();
        },
      );
      Then("the client has not asked for the task's message", () =>
        expect(workstation.home.asked.filter((req) => req.r === 'msg')).toEqual([]),
      );
      When('the connection is back', () => {
        workstation.drop();
        return workstation.connect();
      });
      Then("the client asks the home for the task's message once", askedOnce);
      And("the task's thread is open with focus on its line", threadOpen);
    },
  );

  Scenario(
    'A reminder of what the home no longer has leaves the person alone',
    ({ Given, When, Then }) => {
      Given(
        'the home "workstation" holds the group "Website" without the task\'s message',
        withTask,
      );
      When(
        'the person clicks the reminder that the task stopped, with the client closed',
        openClosed,
      );
      Then("the client asks the home for the task's message once", askedOnce);
      When(
        "the person writes in the composer, the task's message arrives after all and the connection is renewed",
        async () => {
          one('.dock textarea').focus();
          taskMsg();
          await vi.waitFor(() => {
            flushSync();
            expect(all('.task-row')).toHaveLength(1);
          });
          workstation.drop();
          await workstation.connect();
          await vi.waitFor(() => expect(workstation.home.synced).toBe(2));
          await new Promise((later) => setTimeout(later));
        },
      );
      Then('focus stays in the composer and the thread is closed', () => {
        expect(location.hash).toBe(`#/groups/${website}`);
        expect(document.activeElement).toBe(one('.dock textarea'));
        expect(all('.card .thread')).toEqual([]);
      });
    },
  );

  Scenario(
    'A reminder clicked in an open window whose connection is gone opens once it is back',
    ({ Given, And, When, Then }) => {
      Given('the home "workstation" holds the group "Website" with a task', withTask);
      And('the client is open and its connection is gone', async () => {
        await openClient();
        workstation.drop();
        flushSync();
      });
      When('the person clicks the reminder of a task whose message came meanwhile', async () => {
        taskMsg();
        clickInWindow();
        await new Promise((later) => setTimeout(later));
      });
      And('the connection is back', () => workstation.connect());
      Then("the task's thread is open with focus on its line", threadOpen);
    },
  );

  Scenario(
    'A reminder whose message was asked for on a dead connection opens on the next one',
    ({ Given, And, When, Then }) => {
      const asked: { t: string }[] = [];
      let lose: (error: Error) => void;
      Given(
        'the home "workstation" holds the group "Website" with a task and 60 newer messages',
        withOlderTask,
      );
      And('the client is open and its connection is dead without its knowing', async () => {
        await openClient();
        const dead = new Promise<never>((_, reject) => (lose = reject));
        workstation.store.ctl = {
          request: (req: { t: string }) => {
            asked.push(req);
            return dead;
          },
        } as p.Ctl;
        flushSync();
      });
      When('the person clicks the reminder that the task stopped', clickInWindow);
      And('the request is lost', async () => {
        workstation.home.say(website, 'mina', 'Meanwhile');
        await tick();
        lose(new Error('connection closed'));
        await new Promise((later) => setTimeout(later));
        flushSync();
      });
      Then('the client has asked once, whatever else arrived, and the chat has no task', () => {
        expect(asked.filter((req) => req.t === 'fetch')).toHaveLength(1);
        expect(line()).toBeNull();
        expect(all('.task-row')).toEqual([]);
      });
      When('the connection is back', async () => {
        workstation.drop();
        flushSync();
        await workstation.connect();
      });
      Then("the task's thread is open with focus on its line", threadOpen);
    },
  );

  Scenario(
    'iPhone and iPad require adding SoloDawn to the Home Screen before enabling notifications',
    ({ Given, When, Then, And }) => {
      Given('an iPhone browser tab that has not been added to the Home Screen', () => {
        pushRig = installBrowserPush({
          permission: 'default',
          userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X)',
          standalone: false,
        });
      });
      When('the person opens the client at "#/settings"', () => openPage('#/settings'));
      Then(
        'the browser notifications switch is disabled with status "Add to Home Screen first"',
        () => {
          const toggle = one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch');
          expect(toggle.disabled).toBe(true);
          expect(texts('[aria-labelledby="s-noti"] .st')).toEqual(['Add to Home Screen first']);
        },
      );
      And(
        'the highlighted Home Screen note explains notifications and keeping the browser key after seven days without a visit',
        () => {
          const note = one('[aria-labelledby="s-noti"] .note.ios');
          expect(note.getAttribute('data-tone')).toBe('dawn');
          expect(note.textContent).toContain('add SoloDawn to your Home Screen first');
          expect(note.textContent).toContain('after seven days without a visit');
        },
      );
      When(
        'the same iPhone opens SoloDawn from the Home Screen with Web Push allowed',
        async () => {
          await closePage();
          pushRig = installBrowserPush({
            permission: 'default',
            userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X)',
            standalone: true,
          });
          openPage('#/settings');
        },
      );
      Then('the browser notifications switch is enabled and the Home Screen note is hidden', () => {
        const toggle = one<HTMLInputElement>('[aria-labelledby="s-noti"] .switch');
        expect(toggle.disabled).toBe(false);
        expect(all('[aria-labelledby="s-noti"] .note.ios')).toEqual([]);
      });
    },
  );
});
