import 'fake-indexeddb/auto';
import { IDBFactory } from 'fake-indexeddb';
import { describe, expect, it, vi } from 'vitest';
import { runTx } from './lib/idbtx';
import { goldens } from './lib/mock';
import { decode, Reminder } from './lib/proto';
import {
  bindServiceWorker,
  formatReminder,
  resolveReminderLang,
  type SwClient,
  type SwScope,
} from './sw';

const sampleGroup = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const otherGroup = 'DrtCn6htSBwmMPrFPbHJHA';

function seedPushGroups(idb: IDBFactory, groups: Record<string, string[]>) {
  return runTx<void>(
    () => idb,
    'readwrite',
    undefined,
    (store, set) => {
      store.put(groups, 'push-groups');
      set(undefined);
    },
  );
}

const defaultScopeOpts = {
  href: 'https://app.example/sub/sw.js',
  search: '?lang=en&home=dev-1',
  language: 'en-US',
  scope: 'https://app.example/sub/push/dev-1/',
  windows: [] as SwClient[],
  idb: undefined as IDBFactory | undefined,
};

function makeScope(opts: Partial<typeof defaultScopeOpts> = {}) {
  const cfg = { ...defaultScopeOpts, ...opts };
  const idb = cfg.idb ?? new IDBFactory();
  const listeners = new Map<string, (ev: unknown) => void>();
  const shown: { title: string; options: Record<string, unknown> }[] = [];
  const opened: string[] = [];
  const claimed = vi.fn(() => Promise.resolve());
  const skipped = vi.fn(() => Promise.resolve());
  const matchAll = vi.fn(() => Promise.resolve(cfg.windows));

  const scope: SwScope = {
    location: { href: `${cfg.href}${cfg.search}`, search: cfg.search },
    navigator: { language: cfg.language },
    indexedDB: idb,
    registration: {
      scope: cfg.scope,
      showNotification: vi.fn((title, options) => {
        shown.push({ title, options });
        return Promise.resolve();
      }),
    },
    clients: {
      claim: claimed,
      matchAll,
      openWindow: vi.fn((url: string) => {
        opened.push(url);
        return Promise.resolve(null);
      }),
    },
    skipWaiting: skipped,
    addEventListener: ((type: string, listener: (ev: unknown) => void) => {
      listeners.set(type, listener);
    }) as SwScope['addEventListener'],
  };

  bindServiceWorker(scope);

  async function fire(type: string, event: Record<string, unknown> = {}) {
    let pending: Promise<unknown> = Promise.resolve();
    const waitUntil = vi.fn((work: Promise<unknown>) => {
      pending = work;
    });
    listeners.get(type)!({ ...event, waitUntil });
    await pending;
    return waitUntil;
  }

  return { idb, shown, opened, claimed, skipped, matchAll, fire };
}

describe('resolveReminderLang', () => {
  it('prefers a valid lang query parameter and falls back to browser locale prefix', () => {
    expect(resolveReminderLang('?lang=en', 'zh-CN')).toBe('en');
    expect(resolveReminderLang('?lang=zh-CN', 'en-US')).toBe('zh-CN');
    expect(resolveReminderLang('', 'zh')).toBe('zh-CN');
    expect(resolveReminderLang('?lang=fr', 'zh-TW')).toBe('zh-CN');
    expect(resolveReminderLang('', 'en-zh')).toBe('en');
    expect(resolveReminderLang('?lang=other', 'fr-FR')).toBe('en');
  });
});

describe('formatReminder', () => {
  const sample = decode(Reminder, goldens['push-reminder']);

  it('formats each reminder kind and a stopped task in English and Chinese and passes unknown kinds through', () => {
    const cases = [
      ['approval', 'Approval', '审批申请'],
      ['decision', 'Decision', '请拍板'],
      ['brief', 'Task brief', '任务说明'],
      ['confirm', 'Request for your AI', '有人想用你的 AI'],
      ['mention', 'Task stopped', '任务已停下'],
      ['done', 'Task done', '任务完成'],
      ['meeting', 'Design meeting', '设计会议'],
      ['login', 'A new device is signing in to your account', '有新设备正在登录你的账号'],
      ['custom', 'custom', 'custom'],
    ] as const;
    for (const [kind, enLabel, zhLabel] of cases) {
      const item = { ...sample, kind };
      expect(formatReminder(item, 'en')).toEqual({
        title: `Website · ${enLabel}`,
        body: 'Codex: Time the path change in a browser.',
      });
      expect(formatReminder(item, 'zh-CN')).toEqual({
        title: `Website · ${zhLabel}`,
        body: 'Codex: Time the path change in a browser.',
      });
    }
  });

  it('says what happened by the code, and keeps to the kind without one it knows', () => {
    const of = (code: string | undefined, title: string, lang: 'en' | 'zh-CN') =>
      formatReminder(
        decode(Reminder, JSON.stringify({ ...sample, kind: 'mention', title, code })),
        lang,
      ).title;
    expect(of('task_failed', 'Login page', 'en')).toBe('Website · Task stopped');
    expect(of('task_failed', 'Login page', 'zh-CN')).toBe('Website · 任务已停下');
    expect(of('login_invalid', '', 'en')).toBe('Website · No working sign-in or API key');
    expect(of('login_invalid', '', 'zh-CN')).toBe('Website · 没有可用的登录或 API key');
    expect(of('unheard_of', '', 'en')).toBe('Website · Mention');
    expect(of('unheard_of', 'Login page', 'en')).toBe('Website · Mention');
    expect(of('unheard_of', 'Login page', 'zh-CN')).toBe('Website · 提及');
    expect(of(undefined, '', 'en')).toBe('Website · Mention');
    expect(of(undefined, 'Login page', 'zh-CN')).toBe('Website · 任务已停下');
  });

  it('shows only who in the body when title is absent or empty', () => {
    const { title: _dropped, ...withoutTitle } = sample;
    expect(formatReminder(withoutTitle, 'en')).toEqual({
      title: 'Website · Approval',
      body: 'Codex',
    });
    for (const title of [undefined, ''])
      expect(formatReminder({ ...sample, kind: 'mention', title }, 'en')).toEqual({
        title: 'Website · Mention',
        body: 'Codex',
      });
    expect(formatReminder({ ...withoutTitle, kind: 'mention' }, 'zh-CN').title).toBe(
      'Website · 提及',
    );
    expect(formatReminder({ ...sample, title: '' }, 'zh-CN')).toEqual({
      title: 'Website · 审批申请',
      body: 'Codex',
    });
  });
});

describe('the wire example of a confirm reminder', () => {
  it('names the group, the kind and the AI', () => {
    const reminder = decode(Reminder, goldens['push-reminder-confirm']);
    expect(formatReminder(reminder, 'en')).toEqual({
      title: 'Website · Request for your AI',
      body: 'Codex',
    });
    expect(formatReminder(reminder, 'zh-CN')).toEqual({
      title: 'Website · 有人想用你的 AI',
      body: 'Codex',
    });
  });
});

describe('the wire example of a login reminder', () => {
  it('shows the sign-in notice in English and Chinese with an empty body', () => {
    const reminder = decode(Reminder, goldens['push-reminder-login']);
    expect(formatReminder(reminder, 'en')).toEqual({
      title: 'Website · A new device is signing in to your account',
      body: '',
    });
    expect(formatReminder(reminder, 'zh-CN')).toEqual({
      title: 'Website · 有新设备正在登录你的账号',
      body: '',
    });
  });
});

describe('service worker events', () => {
  it('skips waiting on install and claims clients on activate', async () => {
    const rig = makeScope();
    expect(await rig.fire('install')).toHaveBeenCalledTimes(1);
    expect(rig.skipped).toHaveBeenCalledTimes(1);
    expect(await rig.fire('activate')).toHaveBeenCalledTimes(1);
    expect(rig.claimed).toHaveBeenCalledTimes(1);
  });

  it('shows a localized notification for a valid push owned by its home and ignores invalid ones', async () => {
    const idb = new IDBFactory();
    await seedPushGroups(idb, { 'dev-1': [sampleGroup] });
    const rig = makeScope({
      href: 'https://app.example/client/sw.js',
      search: '?lang=zh-CN&home=dev-1',
      scope: 'https://app.example/client/push/dev-1/',
      idb,
    });
    await rig.fire('push', {});
    await rig.fire('push', { data: null });
    await rig.fire('push', { data: { text: () => '' } });
    await rig.fire('push', { data: { text: () => '{not json' } });
    await rig.fire('push', { data: { text: () => '{"g":"bad"}' } });
    expect(rig.shown).toEqual([]);

    const waitUntil = await rig.fire('push', { data: { text: () => goldens['push-reminder'] } });
    expect(waitUntil).toHaveBeenCalledTimes(1);
    expect(rig.shown).toEqual([
      {
        title: 'Website · 审批申请',
        options: {
          body: 'Codex: Time the path change in a browser.',
          icon: 'https://app.example/client/icon.svg',
          tag: 'rZNvy-1jH6Z-BcPqA5U5BQ/netluHiPQf-UoheEIBfbLw',
          renotify: true,
          data: {
            g: 'rZNvy-1jH6Z-BcPqA5U5BQ',
            msg: 'netluHiPQf-UoheEIBfbLw',
            kind: 'approval',
          },
        },
      },
    ]);
  });

  it('shows pushes on a legacy worker without ?home= and drops pushes when the scope home or map does not hold the group', async () => {
    const payload = { data: { text: () => goldens['push-reminder'] } };

    // Missing push-groups entry in IndexedDB
    const emptyIdb = makeScope({ search: '?lang=en&home=dev-1' });
    await emptyIdb.fire('push', payload);
    expect(emptyIdb.shown).toEqual([]);

    const idb = new IDBFactory();
    await seedPushGroups(idb, { 'dev-1': [sampleGroup], 'dev-2': [otherGroup] });

    // Missing or empty ?home= (legacy root worker before migration) shows the notification without opening IndexedDB
    const openSpy = vi.spyOn(idb, 'open');
    try {
      for (const search of ['?lang=en', '?lang=en&home=']) {
        const noHome = makeScope({ search, scope: 'https://app.example/sub/', idb });
        await noHome.fire('push', payload);
        expect(noHome.shown).toHaveLength(1);
        expect(noHome.shown[0].title).toBe('Website · Approval');
      }
      expect(openSpy).not.toHaveBeenCalled();
    } finally {
      openSpy.mockRestore();
    }

    // Home not in push-groups, including an inherited Object.prototype property name
    for (const home of ['dev-unknown', 'toString']) {
      const foreign = makeScope({ search: `?lang=en&home=${home}`, idb });
      await foreign.fire('push', payload);
      expect(foreign.shown).toEqual([]);
    }

    // Home dev-2 pushing a reminder naming dev-1's group
    const spoofed = makeScope({
      search: '?lang=en&home=dev-2',
      scope: 'https://app.example/sub/push/dev-2/',
      idb,
    });
    await spoofed.fire('push', payload);
    expect(spoofed.shown).toEqual([]);
  });

  it('focuses an open window at the app root (not the push scope) and posts the reminder target', async () => {
    const outside: SwClient = {
      url: 'https://other.example/?ref=https://app.example/sub/',
      focus: vi.fn(() => Promise.resolve()),
      postMessage: vi.fn(),
    };
    const inside: SwClient = {
      url: 'https://app.example/sub/#/settings',
      focus: vi.fn(() => Promise.resolve()),
      postMessage: vi.fn(),
    };
    const rig = makeScope({
      href: 'https://app.example/sub/sw.js',
      search: '?lang=en&home=dev-1',
      scope: 'https://app.example/sub/push/dev-1/',
      windows: [outside, inside],
    });
    const close = vi.fn();

    await rig.fire('notificationclick', {
      notification: {
        data: { g: 'rZNvy-1jH6Z-BcPqA5U5BQ', msg: 'netluHiPQf-UoheEIBfbLw', kind: 'approval' },
        close,
      },
    });

    expect(close).toHaveBeenCalledTimes(1);
    expect(rig.matchAll).toHaveBeenCalledWith({ type: 'window', includeUncontrolled: true });
    expect(outside.focus).not.toHaveBeenCalled();
    expect(inside.focus).toHaveBeenCalledTimes(1);
    expect(inside.postMessage).toHaveBeenCalledWith({
      t: 'reminder',
      g: 'rZNvy-1jH6Z-BcPqA5U5BQ',
      msg: 'netluHiPQf-UoheEIBfbLw',
      kind: 'approval',
    });
    expect(rig.opened).toEqual([]);
  });

  it('opens a new window at the app root (not the push scope) when no window is open', async () => {
    const rig = makeScope({
      href: 'https://app.example/sub/sw.js',
      search: '?lang=en&home=dev-1',
      scope: 'https://app.example/sub/push/dev-1/',
    });
    const close = vi.fn();
    await rig.fire('notificationclick', {
      notification: { data: { g: 'g/1', msg: 'm/2', kind: 'k/3' }, close },
    });
    expect(close).toHaveBeenCalledTimes(1);
    expect(rig.opened).toEqual(['https://app.example/sub/?msg=m%2F2&kind=k%2F3#/groups/g%2F1']);
  });

  it('opens the app start page when clicking a login reminder with no window open, and focuses without jumping when one is open', async () => {
    const idb = new IDBFactory();
    await seedPushGroups(idb, { 'dev-1': [sampleGroup] });
    const closedRig = makeScope({
      href: 'https://app.example/sub/sw.js',
      search: '?lang=en&home=dev-1',
      scope: 'https://app.example/sub/push/dev-1/',
      idb,
    });
    await closedRig.fire('push', { data: { text: () => goldens['push-reminder-login'] } });
    expect(closedRig.shown).toEqual([
      {
        title: 'Website · A new device is signing in to your account',
        options: {
          body: '',
          icon: 'https://app.example/sub/icon.svg',
          tag: `${sampleGroup}/`,
          renotify: true,
          data: { g: sampleGroup, msg: '', kind: 'login' },
        },
      },
    ]);

    const closeClosed = vi.fn();
    await closedRig.fire('notificationclick', {
      notification: { data: { g: sampleGroup, msg: '', kind: 'login' }, close: closeClosed },
    });
    expect(closeClosed).toHaveBeenCalledTimes(1);
    expect(closedRig.opened).toEqual(['https://app.example/sub/']);

    const inside: SwClient = {
      url: 'https://app.example/sub/#/settings',
      focus: vi.fn(() => Promise.resolve()),
      postMessage: vi.fn(),
    };
    const openRig = makeScope({
      href: 'https://app.example/sub/sw.js',
      search: '?lang=en&home=dev-1',
      scope: 'https://app.example/sub/push/dev-1/',
      windows: [inside],
    });
    const closeOpen = vi.fn();
    await openRig.fire('notificationclick', {
      notification: { data: { g: sampleGroup, msg: '', kind: 'login' }, close: closeOpen },
    });
    expect(closeOpen).toHaveBeenCalledTimes(1);
    expect(inside.focus).toHaveBeenCalledTimes(1);
    expect(inside.postMessage).not.toHaveBeenCalled();
    expect(openRig.opened).toEqual([]);
  });

  it('binds globalThis automatically only when ServiceWorkerGlobalScope exists', async () => {
    const spy = vi.spyOn(globalThis, 'addEventListener');
    vi.resetModules();
    await import('./sw');
    expect(spy).not.toHaveBeenCalledWith('push', expect.any(Function));

    vi.stubGlobal('ServiceWorkerGlobalScope', class {});
    try {
      vi.resetModules();
      await import('./sw');
      expect(spy).toHaveBeenCalledWith('install', expect.any(Function));
      expect(spy).toHaveBeenCalledWith('activate', expect.any(Function));
      expect(spy).toHaveBeenCalledWith('push', expect.any(Function));
      expect(spy).toHaveBeenCalledWith('notificationclick', expect.any(Function));
    } finally {
      vi.unstubAllGlobals();
      spy.mockRestore();
    }
  });
});
