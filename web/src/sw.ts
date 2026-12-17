// Service worker for closed-page Web Push reminders (planning/contracts/commands.md section 1.7;
// planning/steps/step-1-acceptance.md A8.3). Decodes proto.Reminder payloads without message text
// or commands, verifies that the reminder's group belongs to this scope's home (when `?home=` is
// set; a legacy root worker without `?home=` shows reminders until migrated), shows
// "group · what happened" and "who: title" in the reader's language, and opens or focuses the
// group's chat at the card, or the task's thread, when clicked.
import { runTx } from './lib/idbtx';
import { decode, Reminder } from './lib/proto';

export type ReminderLang = 'en' | 'zh-CN';

export interface ReminderTarget {
  g: string;
  msg: string;
  kind: string;
}

export interface SwClient {
  readonly url: string;
  focus(): Promise<unknown>;
  postMessage(message: { t: 'reminder' } & ReminderTarget): void;
}

export interface SwNotification {
  readonly data: ReminderTarget;
  close(): void;
}

export interface SwPushEvent {
  readonly data?: { text(): string } | null;
  waitUntil(work: Promise<unknown>): void;
}

export interface SwClickEvent {
  readonly notification: SwNotification;
  waitUntil(work: Promise<unknown>): void;
}

export interface SwLifecycleEvent {
  waitUntil(work: Promise<unknown>): void;
}

export interface SwScope {
  readonly location: { readonly href: string; readonly search: string };
  readonly navigator: { readonly language: string };
  readonly indexedDB: IDBFactory;
  readonly registration: {
    readonly scope: string;
    showNotification(
      title: string,
      options: {
        body: string;
        icon: string;
        tag: string;
        renotify: boolean;
        data: ReminderTarget;
      },
    ): Promise<void>;
  };
  readonly clients: {
    claim(): Promise<void>;
    matchAll(options: { type: 'window'; includeUncontrolled: boolean }): Promise<SwClient[]>;
    openWindow(url: string): Promise<unknown>;
  };
  skipWaiting(): Promise<void>;
  addEventListener(type: 'install' | 'activate', listener: (ev: SwLifecycleEvent) => void): void;
  addEventListener(type: 'push', listener: (ev: SwPushEvent) => void): void;
  addEventListener(type: 'notificationclick', listener: (ev: SwClickEvent) => void): void;
}

// Of a reminder's `code`, else of its `kind`.
const labels: Record<ReminderLang, Record<string, string>> = {
  en: {
    approval: 'Approval',
    decision: 'Decision',
    brief: 'Task brief',
    confirm: 'Request for your AI',
    mention: 'Mention',
    done: 'Task done',
    meeting: 'Design meeting',
    login: 'A new device is signing in to your account',
    task_failed: 'Task stopped',
    login_invalid: 'No working sign-in or API key',
  },
  'zh-CN': {
    approval: '审批申请',
    decision: '请拍板',
    brief: '任务说明',
    confirm: '有人想用你的 AI',
    mention: '提及',
    done: '任务完成',
    meeting: '设计会议',
    login: '有新设备正在登录你的账号',
    task_failed: '任务已停下',
    login_invalid: '没有可用的登录或 API key',
  },
};

const appRoot = (scope: SwScope) => new URL('./', scope.location.href).href;

/** Resolves the notification language from the worker's `?lang=` parameter or browser locale. */
export function resolveReminderLang(search: string, browserLang: string): ReminderLang {
  const chosen = new URLSearchParams(search).get('lang');
  if (chosen === 'en' || chosen === 'zh-CN') return chosen;
  return browserLang.startsWith('zh') ? 'zh-CN' : 'en';
}

/** Without a code, only the notice of a task that stopped is a mention with a title. */
const plainOf = ({ kind, title }: Reminder) => (kind === 'mention' && title ? 'task_failed' : kind);

/** What happened, by the reminder's `code`. */
function labelOf(reminder: Reminder, words: Record<string, string>) {
  const { kind, code = plainOf(reminder) } = reminder;
  return words[code] ?? words[kind] ?? kind;
}

/** Formats a decoded `Reminder` summary into the notification title and body. */
export function formatReminder(reminder: Reminder, lang: ReminderLang) {
  const body = reminder.title ? `${reminder.who}: ${reminder.title}` : reminder.who;
  return {
    title: `${reminder.group} · ${labelOf(reminder, labels[lang])}`,
    body,
  };
}

async function homeHoldsGroup(scope: SwScope, g: string): Promise<boolean> {
  const home = new URLSearchParams(scope.location.search).get('home');
  if (!home) return true;
  const groups = await runTx<Record<string, string[]> | undefined>(
    () => scope.indexedDB,
    'readonly',
    undefined,
    (store, set) => {
      const req = store.get('push-groups');
      req.onsuccess = () => set(req.result as Record<string, string[]> | undefined);
    },
  );
  return Boolean(groups && Object.hasOwn(groups, home) && groups[home].includes(g));
}

async function onPush(scope: SwScope, raw: string | undefined): Promise<void> {
  let reminder: Reminder;
  try {
    reminder = decode(Reminder, raw!);
  } catch {
    return;
  }
  if (!(await homeHoldsGroup(scope, reminder.g))) return;
  const lang = resolveReminderLang(scope.location.search, scope.navigator.language);
  const { title, body } = formatReminder(reminder, lang);
  await scope.registration.showNotification(title, {
    body,
    icon: new URL('icon.svg', appRoot(scope)).href,
    tag: `${reminder.g}/${reminder.msg}`,
    // The next reminder of one thread takes the place of the last, and alerts again.
    renotify: true,
    data: { g: reminder.g, msg: reminder.msg, kind: reminder.kind },
  });
}

function clickUrl(base: string, target: ReminderTarget): string {
  if (!target.msg) return base;
  const query = `?msg=${encodeURIComponent(target.msg)}&kind=${encodeURIComponent(target.kind)}`;
  const hash = `#/groups/${encodeURIComponent(target.g)}`;
  return new URL(`${query}${hash}`, base).href;
}

async function onClick(scope: SwScope, notification: SwNotification): Promise<void> {
  notification.close();
  const target = notification.data;
  const base = appRoot(scope);
  const windows = await scope.clients.matchAll({ type: 'window', includeUncontrolled: true });
  const existing = windows.find((win) => win.url.startsWith(base));
  if (existing) {
    await existing.focus();
    if (target.msg) existing.postMessage({ t: 'reminder', ...target });
    return;
  }
  await scope.clients.openWindow(clickUrl(base, target));
}

/** Attaches lifecycle, `push`, and `notificationclick` listeners to a service worker scope. */
export function bindServiceWorker(scope: SwScope): void {
  scope.addEventListener('install', (ev) => ev.waitUntil(scope.skipWaiting()));
  scope.addEventListener('activate', (ev) => ev.waitUntil(scope.clients.claim()));
  scope.addEventListener('push', (ev) => ev.waitUntil(onPush(scope, ev.data?.text())));
  scope.addEventListener('notificationclick', (ev) =>
    ev.waitUntil(onClick(scope, ev.notification)),
  );
}

if ('ServiceWorkerGlobalScope' in globalThis) {
  bindServiceWorker(globalThis as unknown as SwScope);
}
