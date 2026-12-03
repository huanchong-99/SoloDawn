// The fix guide of the demo: a layer over the client that walks the owner through what the rc.16
// front-end preview fixed. A panel lists the fixes by group and number; for the current one it
// opens the right page, dialog or demo state, frames what changed, points an arrow at it with a
// one-line caption, and steps on. It never takes the client's clicks: the frame, the arrow and the
// caption let the pointer through, and the panel can be made small. The layer and the panel live
// in the top layer (`popover`), so that they stay above a dialog of the client; while a modal
// dialog is open the panel moves into it, since everything outside a modal dialog is inert. Plain
// DOM, like the demo panel, and only under `?demo` on a development server.
import { accounts } from '../../src/lib/account';
import { prefs } from '../../src/lib/prefs.svelte';
import type { Lang } from '../../src/messages/texts';
import type { Director } from './director';
import type { Events } from './events';
import { arrow, around, corner, grow, place, shown, type Rect, type Target } from './guide-find';
import {
  grouped,
  groups,
  items as allItems,
  say,
  stepFrom,
  unmet,
  type Ctx,
  type Item,
  type Outcome,
  type Prep,
} from './guide-items';
import { css } from './guide-style';
import { ids } from './ids';
import { accountSim } from './rc16-account';
import { setSelfHosted } from './rc16-nodes';
import { address, type World } from './world';

const stateKey = 'sd-demo-fix-guide';
const reloadKey = 'sd-demo-fix-guide-reloads';
const rejoinKey = 'sd-demo-fix-guide-rejoin';
const narrow = 768;
/** How long the guide looks for a fix before it says it is not on the page. */
const patience = 6000;

type View = 'intro' | 'item' | 'list';

interface State {
  on: boolean;
  at: number;
  view: View;
  min: boolean;
  /** Counts the person's moves to an item: what an item does once per visit keys on it. */
  visit: number;
}

type Status =
  | 'going'
  | 'reload'
  | 'looking'
  | 'found'
  | 'prep'
  | 'missing'
  | 'stuck'
  /** The way there cannot be taken now, for the reason `#why` gives. */
  | 'blocked';

/** What the guide needs of the demo. */
export interface Port {
  world: World;
  director: Director;
  events: Events;
  /** The panel's way back for a browser: a computer prints a pairing link, the page opens it.
   *  Whether it does, and so reloads the page: not without a computer online. */
  recover(): boolean;
}

const words = {
  name: { zh: '修复指引', en: 'Fix guide' },
  intro: (n: number) => ({
    zh: `本轮前端预览有 ${n} 处修复和新增。指引逐条带你看：打开对应的页面和状态，用箭头指着改动、框出范围，旁边一句话说明。`,
    en: `This front-end preview has ${n} fixes and additions. The guide walks them one by one: it opens the right page and state, points an arrow at each change, frames it and says what changed.`,
  }),
  start: { zh: '从第 1 条开始', en: 'Start with the first' },
  all: { zh: '看全部', en: 'See all' },
  list: { zh: '全部修复', en: 'All fixes' },
  prev: { zh: '上一条', en: 'Previous' },
  next: { zh: '下一条', en: 'Next' },
  min: { zh: '收小', en: 'Make small' },
  expand: { zh: '展开指引', en: 'Expand the guide' },
  close: { zh: '关闭指引（Esc）', en: 'Close the guide (Esc)' },
  finding: { zh: '发现', en: 'Finding' },
  fresh: { zh: '新', en: 'New' },
  keys: { zh: '← → 切换 · Esc 关闭', en: '← → to step · Esc to close' },
  going: { zh: '正在打开…', en: 'Opening…' },
  reload: {
    zh: '要切换演示的状态，页面会刷新一下…',
    en: 'The demo changes state; the page reloads…',
  },
  looking: { zh: '正在页面上找…', en: 'Looking on the page…' },
  missing: {
    zh: '页面上暂时没找到。可以再点一次这一条，或用演示面板把状态调回来。',
    en: 'Not on the page right now. Pick this item again, or set the state back with the demo panel.',
  },
  stuck: {
    zh: '页面刷新了几次还没到这里，指引先停下。可以用演示面板「重置演示」后再试。',
    en: 'The page reloaded several times without getting here, so the guide stopped. Reset the demo from the panel and try again.',
  },
  again: { zh: '再试一次', en: 'Try again' },
  offline: {
    zh: '没有在线的电脑能打印配对链接：先在演示面板「电脑」里给 MacBook Pro 恢复网络，再试一次。',
    en: 'No computer is online to print a pairing link: bring the MacBook Pro back online in the demo panel ("电脑"), then try again.',
  },
  narrow: {
    zh: '窄屏只显示清单：点一条会打开对应的页面；框和箭头要在更宽的屏幕上才显示。',
    en: 'On a narrow screen the guide is a list: an item opens its page; the frames and arrows show on a wider screen.',
  },
  broken: {
    zh: '指引在页面上找这一处时出了错，先跳过它。',
    en: 'The guide ran into an error looking for this on the page; skip it for now.',
  },
};

const icons = {
  mark: '<path d="M4 12h3l2-6 4 12 2-6h5"/>',
  list: '<path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01"/>',
  min: '<path d="M6 12h12"/>',
  expand: '<path d="m7 14 5-5 5 5"/>',
  close: '<path d="M18 6 6 18M6 6l12 12"/>',
  prev: '<path d="m15 18-6-6 6-6"/>',
  next: '<path d="m9 18 6-6-6-6"/>',
  hand: '<path d="M12 5v14M5 12l7 7 7-7"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/>',
};

function icon(name: keyof typeof icons) {
  const span = document.createElement('span');
  span.setAttribute('aria-hidden', 'true');
  span.style.display = 'contents';
  span.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${icons[name]}</svg>`;
  return span;
}

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls = '',
  ...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
  const made = document.createElement(tag);
  if (cls) made.className = cls;
  made.append(...children);
  return made;
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/** Whether a key press belongs to what the person is typing or choosing on the page. */
function busyKey(target: EventTarget | null) {
  if (!(target instanceof Element)) return false;
  if (target.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"]'))
    return true;
  return Boolean(
    target.closest(
      'summary, [role=radiogroup], [role=radio], [role=tablist], [role=tab], [role=menu], [role=listbox], [role=slider], [role=grid], [role=switch], [role=spinbutton]',
    ),
  );
}

function read(storage: Storage): State | undefined {
  try {
    return JSON.parse(storage.getItem(stateKey) ?? 'null') ?? undefined;
  } catch {
    return undefined;
  }
}

/** Shows an element in the top layer, above what is there now; a browser without `popover`
 *  keeps it in the page, above everything by its z-index. */
function raise(element: HTMLElement) {
  if (!('showPopover' in element)) return;
  try {
    if (element.matches(':popover-open')) element.hidePopover();
    element.showPopover();
  } catch {}
}

/** Whether a dialog is modal, as the browser has it. */
function modal(dialog: Element) {
  try {
    return dialog.matches(':modal');
  } catch {
    return false;
  }
}

/** The ancestors of an element that scroll, and so clip it. */
function scrollers(element: Element) {
  const found: Element[] = [];
  for (let at = element.parentElement; at && at !== document.body; at = at.parentElement) {
    const { overflowX, overflowY, position } = getComputedStyle(at);
    if (/auto|scroll/.test(overflowX + overflowY)) found.push(at);
    // A fixed part (a modal dialog, a popover, a sheet: the top layer) is drawn over the page,
    // not inside its parents: what scrolls around it in the document does not clip it. The
    // invitation dialog stands in the side column's markup, yet shows in the middle of the window.
    if (position === 'fixed') break;
  }
  return found;
}

/** The part of a box that shows inside every one of the scrolled parts around it. */
function within(box: Rect, parts: Element[]): Rect {
  let { x, y } = box;
  let right = box.x + box.w;
  let bottom = box.y + box.h;
  for (const part of parts) {
    const clip = part.getBoundingClientRect();
    if (!clip.width || !clip.height) continue;
    x = Math.max(x, clip.left - 2);
    y = Math.max(y, clip.top - 2);
    right = Math.min(right, clip.right + 2);
    bottom = Math.min(bottom, clip.bottom + 2);
  }
  return { x, y, w: Math.max(0, right - x), h: Math.max(0, bottom - y) };
}

export class Guide {
  readonly items: Item[];
  state: State;
  status: Status = 'going';
  /** What the guide frames now, and the step that is missing while the fix is not there. */
  elements: Element[] = [];
  prep: Prep | undefined;

  #storage: Storage;
  #session: Storage;
  #layer = el('div', 'sdfg-layer');
  #frame = el('div', 'sdfg-frame');
  #tab = el('span', 'sdfg-tab');
  #caption = el('div', 'sdfg-caption');
  #svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  #line = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  #head = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  #dock = el('div', 'sdfg-dock');
  #pill = el('button', 'sdfg-pill');
  #token = 0;
  #since = 0;
  #shownFor: Element | undefined;
  /** The parts of the page that scroll around the framed elements: the frame stays inside them. */
  #scrollers: Element[] = [];
  #lang: Lang = prefs.lang;
  #timer: ReturnType<typeof setInterval> | undefined;
  #frameId = 0;
  #modal: Element | null = null;
  /** Why the way to the current item cannot be taken now (`blocked`). */
  #why: { zh: string; en: string } | undefined;
  #listeners: (() => void)[] = [];
  #isModal: (dialog: Element) => boolean;
  #wide = true;
  /** Where the focus was in the panel, and whether it was there at the last look. */
  #lastFocus: HTMLElement | undefined;
  #hadFocus = false;
  #onKey = (event: KeyboardEvent) => this.#key(event, false);

  constructor(
    readonly port: Port,
    options: {
      storage?: Storage;
      session?: Storage;
      items?: Item[];
      start?: boolean;
      /** Whether a dialog is modal; the browser's `:modal` unless a test says otherwise. */
      modal?: (dialog: Element) => boolean;
    } = {},
  ) {
    this.#isModal = options.modal ?? modal;
    this.items = options.items ?? allItems;
    this.#storage = options.storage ?? localStorage;
    this.#session = options.session ?? sessionStorage;
    const kept = read(this.#storage);
    this.state = kept ?? { on: true, at: 0, view: 'intro', min: false, visit: 0 };
    this.state.at = Math.min(Math.max(0, this.state.at), this.items.length - 1);
    this.#build();
    if (options.start === false) return;
    if (this.state.on) this.#show();
    if (this.state.on && this.state.view !== 'intro') void this.#arrive();
  }

  get lang(): Lang {
    return prefs.lang;
  }

  get item() {
    return this.items[this.state.at];
  }

  /** The entry point the demo panel shows beside its own button. */
  pill() {
    return this.#pill;
  }

  #save() {
    this.#storage.setItem(stateKey, JSON.stringify(this.state));
  }

  #build() {
    if (!document.getElementById('sdfg-style')) {
      const style = el('style');
      style.id = 'sdfg-style';
      style.textContent = css;
      document.head.append(style);
    }
    this.#layer.dataset.demo = 'fix-guide-layer';
    this.#layer.setAttribute('aria-hidden', 'true');
    this.#layer.setAttribute('popover', 'manual');
    this.#svg.append(this.#line, this.#head);
    this.#frame.append(this.#tab);
    this.#layer.append(this.#svg, this.#frame, this.#caption);
    this.#dock.dataset.demo = 'fix-guide';
    this.#dock.setAttribute('popover', 'manual');
    this.#dock.setAttribute('role', 'region');
    this.#dock.tabIndex = -1;
    this.#dock.addEventListener('keydown', (event) => this.#key(event, true));
    this.#dock.addEventListener('focusin', (event) => {
      this.#lastFocus = event.target as HTMLElement;
    });
    this.#pill.type = 'button';
    this.#pill.onclick = () => this.toggle();
    this.#renderPill();
  }

  #renderPill() {
    const count = el('span', 'sdfg-count', String(this.items.length));
    count.style.color = 'inherit';
    count.style.opacity = '0.75';
    this.#pill.replaceChildren(el('i'), say(words.name, this.lang), count);
    this.#pill.setAttribute('aria-pressed', String(this.state.on));
    // While the guide is open its panel is the entry: the pill would stand under it.
    this.#pill.hidden = this.state.on;
    this.#pill.title = say(words.name, this.lang);
    for (const changed of this.#listeners) changed();
  }

  /** Calls `changed` whenever the guide opens or closes (the demo panel's switch). */
  listen(changed: () => void) {
    this.#listeners.push(changed);
  }

  // The person's moves.

  toggle() {
    if (this.state.on) this.close();
    else this.open();
  }

  open() {
    this.state.on = true;
    this.state.min = false;
    this.#save();
    this.#show();
    if (this.state.view !== 'intro') void this.#arrive();
    this.#dock.focus();
  }

  close() {
    this.state.on = false;
    this.#save();
    this.#token++;
    clearInterval(this.#timer);
    cancelAnimationFrame(this.#frameId);
    this.#timer = undefined;
    this.elements = [];
    document.removeEventListener('keydown', this.#onKey);
    this.#dock.remove();
    this.#layer.remove();
    this.#renderPill();
    if (this.#pill.isConnected) this.#pill.focus();
  }

  /** Opens the item at `index`: its page, its state, its frame. */
  go(index: number) {
    this.state.at = stepFrom(index, 0, this.items.length);
    this.state.view = 'item';
    this.state.visit++;
    this.#save();
    void this.#arrive();
  }

  next() {
    this.go(stepFrom(this.state.at, this.state.view === 'intro' ? 0 : 1, this.items.length));
  }

  prev() {
    this.go(stepFrom(this.state.at, -1, this.items.length));
  }

  #view(view: View) {
    this.state.view = view;
    this.#save();
    this.#render();
  }

  #minimise(min: boolean) {
    this.state.min = min;
    this.#save();
    this.#render();
    this.#dock.focus();
  }

  #key(event: KeyboardEvent, inDock: boolean) {
    if (!this.state.on || event.defaultPrevented) return;
    const fromDock = this.#dock.contains(event.target as Node);
    if (!inDock && fromDock) return;
    if (event.key === 'Escape') {
      const free =
        fromDock || !document.querySelector('dialog[open], [role=tooltip]:not([hidden])');
      if (!free || (!fromDock && event.target !== document.body)) return;
      event.preventDefault();
      event.stopPropagation();
      this.close();
      return;
    }
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (!fromDock && busyKey(event.target)) return;
    event.preventDefault();
    if (event.key === 'ArrowRight') this.next();
    else this.prev();
  }

  // Getting there.

  #now() {
    const sim = accountSim();
    return {
      mode: this.port.world.mode,
      accounts: Boolean(sim),
      identity: sim?.saved.identity,
      // In on the server, and past the account screens (a confirmed device still shows its card).
      in: sim?.saved.in && accounts.state.phase === 'in',
    };
  }

  /** Reloads the page on the way to the current item, unless it has done so three times within
   *  20 s already: then it stops, as something keeps the page from getting there. */
  #reload(change: () => void) {
    const key = this.item.id;
    let seen: { key: string; n: number; at: number } | undefined;
    try {
      seen = JSON.parse(this.#session.getItem(reloadKey) ?? 'null') ?? undefined;
    } catch {}
    const n = seen && seen.key === key && Date.now() - seen.at < 20_000 ? seen.n + 1 : 1;
    if (n > 3) {
      this.#session.removeItem(reloadKey);
      this.#set('stuck');
      return false;
    }
    this.#session.setItem(reloadKey, JSON.stringify({ key, n, at: Date.now() }));
    this.#set('reload');
    change();
    return true;
  }

  #meet(change: ReturnType<typeof unmet>) {
    const sim = accountSim();
    const mode = this.port.world.mode;
    return this.#reload(() => {
      if (change === 'full') return location.assign(address('full'));
      if (change === 'noaccounts') return location.assign(`${address(mode)}&noaccounts`);
      if (change === 'accounts' || !sim) return location.assign(address(mode));
      sim.become(change === 'signedout' ? 'signedout' : 'signedin');
      location.reload();
    });
  }

  ctx(token: number): Ctx {
    const live = () => token === this.#token;
    const wait = async (target: Target, ms = 5000) => {
      const end = Date.now() + ms;
      for (;;) {
        const found = target(document);
        if (found.length || !live() || Date.now() > end) return found;
        await sleep(100);
      }
    };
    return {
      route: async (hash) => {
        if (!live()) return;
        if (location.hash !== hash) location.hash = hash;
        await sleep(80);
      },
      wait,
      click: async (target, ms) => {
        // Only once it can take the click: a page that just opened holds some controls disabled
        // until it has what they act on (the invitation button, before the group's details),
        // and a click on a disabled control is lost without a trace.
        const usable: Target = (root) =>
          target(root).filter((each) => !each.matches(':disabled') && !each.closest('[inert]'));
        const [found] = await wait(usable, ms);
        if (!found || !live()) return false;
        (found as HTMLElement).click();
        await sleep(160);
        return true;
      },
      side: async () => {
        const aside = await wait((root) => [...root.querySelectorAll('#chat-side')], 3000);
        const box = aside[0]?.getBoundingClientRect();
        if (box && box.width && box.left < innerWidth - 8) return;
        const toggle = document.querySelector<HTMLElement>('.chat-head .side-open');
        toggle?.click();
        await sleep(360);
      },
      siteTasks: () =>
        this.port.director.tasksOf(ids.site).map((each) => ({ id: each.id, state: each.state })),
      phase: () => (accountSim() ? accounts.state.phase : undefined),
      outcome: () => accountSim()?.saved.outcome,
      setOutcome: (outcome: Outcome) => accountSim()?.setOutcome(outcome),
      toLogin: () => {
        const sim = accountSim();
        if (!sim) return false;
        if (accounts.state.phase === 'login' && sim.saved.identity === 'signedout') return true;
        this.#reload(() => (sim.become('signedout'), location.reload()));
        return false;
      },
      someoneLogsIn: () => accountSim()?.someoneLogsIn(),
      newCard: () => this.port.events.minaAsks(),
      selfHosted: (on) => setSelfHosted(this.#storage, on),
      rejoin: () => {
        const visit = String(this.state.visit);
        if (this.#session.getItem(rejoinKey) === visit || !live()) return;
        // The page reloads only when a computer is there to print the link; say so only then.
        if (!this.port.recover()) return this.#block(words.offline);
        this.#session.setItem(rejoinKey, visit);
        this.#set('reload');
      },
      resetAccount: () => {
        const sim = accountSim();
        if (sim) this.#reload(() => (sim.become('signedin'), location.reload()));
      },
    };
  }

  /** Closes a dialog of the client that the current item does not use, as the person would. */
  #closeDialogs() {
    for (const dialog of document.querySelectorAll<HTMLDialogElement>('dialog[open]')) {
      if (this.#dock.parentElement === dialog) document.body.append(this.#dock);
      if (this.item.keeps?.(dialog)) continue;
      dialog.dispatchEvent(new Event('cancel', { cancelable: true }));
      if (dialog.open) dialog.close();
    }
  }

  async #arrive() {
    const token = ++this.#token;
    const item = this.item;
    this.elements = [];
    this.prep = undefined;
    this.#why = undefined;
    this.#shownFor = undefined;
    this.#set('going');
    this.#closeDialogs();
    const change = unmet(item.need, this.#now());
    if (change) return void this.#meet(change);
    try {
      await item.go?.(this.ctx(token));
    } catch (error) {
      console.warn('fix guide:', item.id, error);
    }
    if (token !== this.#token || ['reload', 'stuck', 'blocked'].includes(this.status)) return;
    this.#session.removeItem(reloadKey);
    this.#since = Date.now();
    this.#set('looking');
    this.resolve();
  }

  // What is on the page.

  /** Finds the current item's elements, or the step still missing, and says so. A lookup that
   *  throws is not tried again four times a second: the item is skipped, with one warning. */
  resolve() {
    try {
      this.#look();
    } catch (error) {
      if (this.status !== 'blocked') console.warn('fix guide:', this.item.id, error);
      this.#block(words.broken);
    }
  }

  #look() {
    if (!this.state.on || this.state.view === 'intro') return;
    if (['going', 'reload', 'stuck', 'blocked'].includes(this.status)) return;
    const item = this.item;
    const found = item.target(document);
    let prep: Prep | undefined;
    let elements = found;
    if (!found.length) {
      prep = item.preps?.find((each) => each.target(document).length);
      elements = prep ? prep.target(document) : [];
    }
    const status: Status = found.length
      ? 'found'
      : prep
        ? 'prep'
        : Date.now() - this.#since > patience
          ? 'missing'
          : 'looking';
    const changed = status !== this.status || prep !== this.prep;
    this.elements = elements;
    this.prep = prep;
    if (changed) this.#set(status);
    if (elements[0] && elements[0] !== this.#shownFor) this.#land(elements);
  }

  /** A new frame: in view, and drawn in. */
  #land(elements: Element[]) {
    this.#shownFor = elements[0];
    this.#scrollers = scrollers(elements[0]);
    const box = around(elements);
    const smooth = !matchMedia('(prefers-reduced-motion: reduce)').matches;
    const behavior: ScrollBehavior = smooth ? 'smooth' : 'auto';
    // Out of the window: to its middle. Otherwise only as far as a scrolled part of the page (a
    // dialog's body) needs to show it, which is nothing when it shows already.
    if (box && (box.y < 56 || box.y + Math.min(box.h, innerHeight * 0.6) > innerHeight - 24))
      elements[0].scrollIntoView({ block: 'center', behavior });
    else elements[0].scrollIntoView({ block: 'nearest', inline: 'nearest', behavior });
    for (const part of [this.#frame, this.#caption, this.#svg]) {
      part.classList.remove('sdfg-in', 'sdfg-arrow-in');
      void part.getBoundingClientRect();
      part.classList.add(part === this.#svg ? 'sdfg-arrow-in' : 'sdfg-in');
    }
  }

  /** The way to the current item cannot be taken now, for `why`. */
  #block(why: { zh: string; en: string }) {
    this.#why = why;
    this.elements = [];
    this.#set('blocked');
  }

  #set(status: Status) {
    this.status = status;
    this.#render();
  }

  // Drawing.

  #show() {
    if (!this.#dock.isConnected) document.body.append(this.#dock);
    if (!this.#layer.isConnected) document.body.append(this.#layer);
    raise(this.#layer);
    raise(this.#dock);
    document.removeEventListener('keydown', this.#onKey);
    document.addEventListener('keydown', this.#onKey);
    this.#render();
    this.#renderPill();
    clearInterval(this.#timer);
    this.#timer = setInterval(() => this.#tick(), 250);
    cancelAnimationFrame(this.#frameId);
    const loop = () => {
      this.draw();
      this.#frameId = requestAnimationFrame(loop);
    };
    this.#frameId = requestAnimationFrame(loop);
  }

  /** Four times a second: the language, the dialogs of the client, and what is on the page. */
  #tick() {
    if (!this.state.on) return;
    if (this.#lang !== prefs.lang) {
      this.#lang = prefs.lang;
      this.#render();
      this.#renderPill();
    }
    if (this.#wide !== innerWidth >= narrow) {
      this.#wide = innerWidth >= narrow;
      this.#render();
    }
    this.#stack();
    this.resolve();
  }

  /** Keeps the layer and the panel above the newest modal dialog, and the panel inside it, where
   *  alone it can be used. */
  #stack() {
    const modals = [...document.querySelectorAll('dialog[open]')].filter(this.#isModal);
    const modal = modals.at(-1) ?? null;
    const home = modal ?? document.body;
    const focused = this.#dock.contains(document.activeElement);
    if (focused) this.#lastFocus = document.activeElement as HTMLElement;
    if (this.#dock.parentElement !== home || !this.#dock.isConnected) {
      // A closed or removed dialog took the focus with the panel: it comes back to where it was.
      const back = focused || this.#hadFocus ? this.#lastFocus : undefined;
      home.append(this.#dock);
      raise(this.#dock);
      if (back) (this.#dock.contains(back) ? back : this.#dock).focus();
    }
    this.#hadFocus = this.#dock.contains(document.activeElement);
    if (!this.#layer.isConnected) document.body.append(this.#layer);
    if (modal !== this.#modal) {
      this.#modal = modal;
      raise(this.#layer);
      raise(this.#dock);
    }
  }

  /** The frame, its caption and the arrow, where the elements are now. */
  draw() {
    const view = { w: innerWidth, h: innerHeight };
    const box = this.elements.length ? around(this.elements) : undefined;
    const visible =
      this.state.on &&
      innerWidth >= narrow &&
      box &&
      this.elements.every((each) => each.isConnected && shown(each));
    const seen = visible ? within(grow(box, 6), this.#scrollers) : undefined;
    const frame = seen && seen.h > 12 && seen.w > 12 ? seen : undefined;
    this.#corner(frame);
    if (!frame) {
      this.#layer.hidden = true;
      return;
    }
    this.#layer.hidden = false;
    Object.assign(this.#frame.style, {
      left: `${frame.x}px`,
      top: `${frame.y}px`,
      width: `${frame.w}px`,
      height: `${frame.h}px`,
    });
    const dock = this.#dock.getBoundingClientRect();
    const dockBox: Rect = { x: dock.left, y: dock.top, w: dock.width, h: dock.height };
    const size = { w: this.#caption.offsetWidth, h: this.#caption.offsetHeight };
    const spot = place(frame, size, view, dock.width ? [grow(dockBox, 8)] : []);
    Object.assign(this.#caption.style, { left: `${spot.x}px`, top: `${spot.y}px` });
    const path = arrow({ ...spot, ...size }, frame, spot.side);
    this.#line.setAttribute('d', path?.line ?? '');
    this.#head.setAttribute('d', path?.head ?? '');
  }

  /** Moves the panel to the corner where it covers neither the frame nor the demo panel's sheet. */
  #corner(frame: Rect | undefined) {
    if (innerWidth < narrow) return this.#dock.classList.remove('sdfg-right');
    const avoid = frame ? [frame] : [];
    const panel = document.querySelector('[data-demo=panel]')?.getBoundingClientRect();
    // The panel's own button row is beside the rail; only its open sheet reaches the corner.
    if (panel && panel.height > 80)
      avoid.push({ x: panel.left, y: panel.top, w: panel.width, h: panel.height });
    const size = { w: this.#dock.offsetWidth, h: this.#dock.offsetHeight };
    const side = corner(size, { w: innerWidth, h: innerHeight }, avoid);
    this.#dock.classList.toggle('sdfg-right', side === 'right');
  }

  #render() {
    const lang = this.lang;
    const item = this.item;
    const number = this.state.at + 1;
    const ofAll = `${number} / ${this.items.length}`;
    // The frame's name tab and caption.
    const finding = item.finding ? `${say(words.finding, lang)} #${item.finding}` : '';
    const fresh = groups[item.group].fresh ? say(words.fresh, lang) : '';
    this.#tab.textContent = `#${number}`;
    const lead = this.prep ? say(this.prep.say, lang) : say(item.title, lang);
    const under = this.prep ? say(item.title, lang) : [finding, fresh].filter(Boolean).join(' · ');
    this.#caption.replaceChildren(el('b', '', lead), ...(under ? [el('small', '', under)] : []));
    // The panel.
    this.#dock.setAttribute('aria-label', say(words.name, lang));
    const focusKey = (document.activeElement as HTMLElement | null)?.dataset?.key;
    if (this.state.min) this.#dock.replaceChildren(this.#small(ofAll));
    else {
      // On a narrow screen the guide is its list (web/README.md): no frame would show there.
      const view = innerWidth < narrow ? 'list' : this.state.view;
      const body =
        view === 'intro' ? this.#intro() : view === 'list' ? this.#list() : this.#current();
      this.#dock.replaceChildren(this.#top(ofAll), ...body);
    }
    if (focusKey && this.#dock.contains(document.activeElement) === false) {
      this.#dock.querySelector<HTMLElement>(`[data-key="${focusKey}"]`)?.focus();
    }
  }

  #button(
    cls: string,
    key: string,
    label: string,
    act: () => void,
    ...children: (Node | string)[]
  ) {
    const made = el('button', cls, ...children);
    made.type = 'button';
    made.dataset.key = key;
    if (cls.includes('sdfg-icon')) {
      made.setAttribute('aria-label', label);
      made.title = label;
    }
    made.onclick = act;
    return made;
  }

  #top(ofAll: string) {
    const lang = this.lang;
    const list = this.#button(
      'sdfg-icon',
      'list',
      say(words.list, lang),
      () => this.#view(this.state.view === 'list' ? 'item' : 'list'),
      icon('list'),
    );
    list.setAttribute('aria-pressed', String(this.state.view === 'list'));
    return el(
      'div',
      'sdfg-head',
      el('span', 'sdfg-mark', icon('mark')),
      el('span', 'sdfg-name', say(words.name, lang)),
      el('span', 'sdfg-count sdfg-grow', this.state.view === 'intro' ? '' : ofAll),
      list,
      this.#button(
        'sdfg-icon',
        'min',
        say(words.min, lang),
        () => this.#minimise(true),
        icon('min'),
      ),
      this.#button('sdfg-icon', 'close', say(words.close, lang), () => this.close(), icon('close')),
    );
  }

  #small(ofAll: string) {
    const lang = this.lang;
    return el(
      'div',
      'sdfg-min',
      el('span', 'sdfg-mark', icon('mark')),
      el('span', 'sdfg-name', say(words.name, lang)),
      el('span', 'sdfg-count', ofAll),
      this.#button('sdfg-icon', 'prev', say(words.prev, lang), () => this.prev(), icon('prev')),
      this.#button('sdfg-icon', 'next', say(words.next, lang), () => this.next(), icon('next')),
      this.#button(
        'sdfg-icon',
        'expand',
        say(words.expand, lang),
        () => this.#minimise(false),
        icon('expand'),
      ),
    );
  }

  #intro() {
    const lang = this.lang;
    return [
      el(
        'div',
        'sdfg-body',
        el('p', 'sdfg-note', say(words.intro(this.items.length), lang)),
        el(
          'div',
          'sdfg-acts',
          this.#button('sdfg-btn sdfg-ink', 'start', '', () => this.go(0), say(words.start, lang)),
          this.#button('sdfg-btn', 'all', '', () => this.#view('list'), say(words.all, lang)),
        ),
      ),
      el('div', 'sdfg-keys', say(words.keys, lang)),
    ];
  }

  #chips(item: Item) {
    const lang = this.lang;
    const chips: HTMLElement[] = [];
    if (item.finding)
      chips.push(el('span', 'sdfg-chip', `${say(words.finding, lang)} #${item.finding}`));
    if (groups[item.group].fresh)
      chips.push(el('span', 'sdfg-chip sdfg-new', say(words.fresh, lang)));
    return chips;
  }

  #current() {
    const lang = this.lang;
    const item = this.item;
    const status = this.#statusLine();
    const live = el(
      'div',
      'sdfg-body',
      el('div', 'sdfg-meta', el('span', '', say(groups[item.group], lang)), ...this.#chips(item)),
      el('h2', 'sdfg-title', say(item.title, lang)),
      el('p', 'sdfg-note', say(item.note, lang)),
      ...status,
    );
    live.setAttribute('aria-live', 'polite');
    const track = el('div', 'sdfg-track');
    track.setAttribute('aria-hidden', 'true');
    for (let i = 0; i < this.items.length; i++)
      track.append(
        el('i', i === this.state.at ? 'sdfg-cur' : i < this.state.at ? 'sdfg-seen' : ''),
      );
    return [
      live,
      el(
        'div',
        'sdfg-foot',
        this.#button(
          'sdfg-btn',
          'prev',
          '',
          () => this.prev(),
          icon('prev'),
          say(words.prev, lang),
        ),
        track,
        this.#button(
          'sdfg-btn sdfg-ink',
          'next',
          '',
          () => this.next(),
          say(words.next, lang),
          icon('next'),
        ),
      ),
      el('div', 'sdfg-keys', say(words.keys, lang)),
    ];
  }

  #statusLine(): HTMLElement[] {
    const lang = this.lang;
    const acts: HTMLElement[] = [];
    const act = this.prep?.act ?? (this.status === 'found' ? this.item.act : undefined);
    if (act)
      acts.push(
        this.#button(
          'sdfg-btn sdfg-ink',
          'act',
          '',
          () => void this.#run(act.run),
          say(act.label, lang),
        ),
      );
    if (['missing', 'stuck', 'blocked'].includes(this.status))
      acts.push(
        this.#button('sdfg-btn', 'again', '', () => this.go(this.state.at), say(words.again, lang)),
      );
    if (this.status === 'found' && !acts.length) return [];
    if (this.status === 'found') return acts.length ? [el('div', 'sdfg-acts', ...acts)] : [];
    const text =
      this.status === 'prep' && this.prep
        ? say(this.prep.say, lang)
        : this.status === 'blocked' && this.#why
          ? say(this.#why, lang)
          : say(
              words[this.status === 'prep' || this.status === 'blocked' ? 'looking' : this.status],
              lang,
            );
    const line = el('p', `sdfg-status${this.status === 'prep' ? ' sdfg-todo' : ''}`);
    line.append(icon(this.status === 'prep' ? 'hand' : 'info'), el('span', '', text));
    return [line, ...(acts.length ? [el('div', 'sdfg-acts', ...acts)] : [])];
  }

  async #run(run: (ctx: Ctx) => Promise<void> | void) {
    const token = this.#token;
    try {
      await run(this.ctx(token));
    } catch (error) {
      console.warn('fix guide:', this.item.id, error);
    }
    // What the step brings may take a moment: look for it with fresh patience.
    this.#since = Date.now();
    this.resolve();
  }

  #list() {
    const lang = this.lang;
    const body = el('div', 'sdfg-body');
    if (innerWidth < narrow) body.append(el('p', 'sdfg-status', say(words.narrow, lang)));
    for (const { key, items } of grouped(this.items)) {
      const head = el('h3', 'sdfg-sec', say(groups[key], lang));
      if (groups[key].fresh) head.append(el('span', 'sdfg-chip sdfg-new', say(words.fresh, lang)));
      head.append(el('span', 'sdfg-count', String(items.length)));
      const list = el('ol', 'sdfg-list');
      for (const item of items) {
        const index = this.items.indexOf(item);
        const row = this.#button(
          'sdfg-row',
          `row-${index}`,
          '',
          () => this.go(index),
          el('span', 'sdfg-num', String(index + 1).padStart(2, '0')),
          el('span', '', say(item.title, lang)),
          el('span', '', ...(item.finding ? [el('span', 'sdfg-chip', `#${item.finding}`)] : [])),
        );
        if (index === this.state.at && (this.state.view !== 'intro' || innerWidth < narrow))
          row.setAttribute('aria-current', 'step');
        list.append(el('li', '', row));
      }
      body.append(head, list);
    }
    requestAnimationFrame(() =>
      body.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' }),
    );
    return [body];
  }
}
