import { tick } from 'svelte';
import { prefersReducedMotion } from 'svelte/motion';
import { cardsOf } from './board';
import { homes, type Group } from './groups.svelte';
import type { MsgRow, Row, TaskRow } from './proto';
import { href, route } from './route.svelte';

const controls = 'button:not([disabled])';
const fields = 'input:not([disabled]), textarea:not([disabled])';
/** What the person does to scroll the main line while the jump's smooth scroll is on its way,
 *  whose own scroll events do not tell theirs apart: a key that scrolls, or a press on the
 *  scrollbar, counts only then. */
const scrolls = ['wheel', 'touchmove'] as const;
const scrollKeys = /^(Arrow(Up|Down)|Page(Up|Down)|Home|End| )$/;

interface Held {
  el: HTMLElement;
  /** The main line's reversed scroller, and its one child. */
  scroller: HTMLElement;
  line: HTMLElement;
  /** Where the message's top is kept, below the scroller's top. */
  y: number;
  /** The offset the scroller was last sent to. */
  top: number;
  /** How far the message's top was from the line's end then. */
  end: number;
  /** Whether the message has been at `y` since the jump. */
  landed: boolean;
  stop: () => void;
}

interface BoardMatch {
  group: Group;
  g: string;
  taskId: string;
  reqId: string;
  targetId: string;
  kind?: string;
}

/** The message last jumped to, until the person scrolls the main line or jumps elsewhere. */
let held: Held | undefined;

/** Lets the message jumped to go: the main line follows the browser's scroll anchoring again. */
export function release() {
  held?.stop();
  held = undefined;
}

/** Address of a group's board, or one numbered requirement on it (`reqId === group.g` means General). */
export function boardHash(group: Group, reqId?: string): string {
  const req = reqId && reqId !== group.g ? group.reqs.find((row) => row.id === reqId) : undefined;
  return req && req.num > 0
    ? href('board', { g: group.g, num: String(req.num) })
    : href('board', { g: group.g });
}

// How far the message's top is from the line's end. The scroller's offset counts from its bottom,
// so what the line gains above the message moves nothing and what it gains below moves the message
// up. Layout offsets, not boxes: those of a message that still rises (`rise`) are moved.
const fromEnd = ({ el, line }: Held) => line.offsetTop + line.offsetHeight - el.offsetTop;

// Scrolls the held message's top to `y` below the scroller's top, as far as the line reaches.
function place(h: Held, behavior: ScrollBehavior) {
  const { scroller } = h;
  h.end = fromEnd(h);
  const room = scroller.scrollHeight - scroller.clientHeight;
  h.top = Math.min(0, Math.max(-room, scroller.clientHeight - h.y - h.end));
  h.y = scroller.clientHeight - h.top - h.end;
  h.landed ||= behavior === 'auto';
  scroller.scrollTo({ top: h.top, behavior });
}

// The line changed size: the message is put back at once if the change moved it, and else left
// alone: the observer also calls once when it starts, in the jump's first frame, where a scroll
// would end a smooth jump at once.
function keep(h: Held) {
  if (!h.el.isConnected) return release();
  if (fromEnd(h) !== h.end) place(h, 'auto');
}

// A scroll to where the hold sent the scroller is its own, also when the line grew again before
// the hold saw it; one that leaves the message at `y` is the browser's, when the line grows below
// the message at its top. Once the message has landed, any other is the person's, by key,
// scrollbar, focus, assistive technology or find, and lets it go. Offsets are rounded to a pixel.
function scrolled(h: Held) {
  const { scroller } = h;
  const y = scroller.clientHeight - scroller.scrollTop - fromEnd(h);
  if (Math.abs(scroller.scrollTop - h.top) < 2 || Math.abs(y - h.y) < 2) h.landed = true;
  else if (h.landed) release();
}

// Keeps a message of the main line where the jump puts it, the middle, while pages and messages
// arrive above and below it; `y` is taken before its thread opens. The browser's scroll anchoring
// cannot: it picks a row above the message as its anchor, and stops while a row rises; Safari has
// none.
function hold(el: HTMLElement, scroller: HTMLElement) {
  release();
  const line = scroller.firstElementChild as HTMLElement;
  const sizes = new ResizeObserver(() => keep(held!));
  const scroll = () => scrolled(held!);
  const press = () => held!.landed || release();
  const key = (event: KeyboardEvent) => scrollKeys.test(event.key) && press();
  for (const type of scrolls) scroller.addEventListener(type, release, { passive: true });
  scroller.addEventListener('scroll', scroll);
  scroller.addEventListener('pointerdown', press);
  scroller.addEventListener('keydown', key);
  scroller.style.overflowAnchor = 'none';
  const stop = () => {
    sizes.disconnect();
    for (const type of scrolls) scroller.removeEventListener(type, release);
    scroller.removeEventListener('scroll', scroll);
    scroller.removeEventListener('pointerdown', press);
    scroller.removeEventListener('keydown', key);
    scroller.style.overflowAnchor = '';
  };
  const y = (scroller.clientHeight - el.offsetHeight) / 2;
  held = { el, scroller, line, y, top: 0, end: 0, landed: false, stop };
  sizes.observe(line);
  return held;
}

/** What takes the focus in a message: of a task's card its thread, which opens. */
function controlIn(el: HTMLElement, kind?: string) {
  const thread = el.querySelector<HTMLDetailsElement>('.thread-fold');
  if (!thread) return el.querySelector<HTMLElement>(kind === 'decision' ? fields : controls);
  if (!thread.open) {
    thread.open = true;
    thread.dispatchEvent(new Event('toggle'));
  }
  return thread.querySelector('summary');
}

// The main line keeps the message where the jump puts it, unless that is its end, where the line
// already keeps it and the newest in view; elsewhere, as on the terminal page, nothing arrives
// around it.
function show(el: HTMLElement, h: Held | undefined, behavior: ScrollBehavior) {
  if (!h) return el.scrollIntoView({ behavior, block: 'center' });
  place(h, behavior);
  if (h.top === 0) release();
}

// A jump from the waiting strip marks the card it lands on for a moment, so the eye finds it.
// Each such jump holds its own token, and one that lands nowhere gives it up (`unmark`); each mark
// has its own number, so the timer of an earlier mark never ends a later one.
let marking: object | undefined;
let marks = 0;
const markMs = 1600;

function mark(el: HTMLElement): void {
  if (!marking) return;
  marking = undefined;
  const id = String(++marks);
  // Off and on again across a layout, so that a second mark lights the card again.
  delete el.dataset.landing;
  void el.offsetWidth;
  el.dataset.landing = id;
  setTimeout(() => {
    if (el.dataset.landing === id) delete el.dataset.landing;
  }, markMs);
}

function unmark(token: object | undefined): void {
  if (marking === token) marking = undefined;
}

function focusElement(el: HTMLElement, kind?: string): void {
  mark(el);
  // At once where a thread opens: the card grows while a smooth scroll is under way, whose end
  // Firefox does not correct.
  const jump = prefersReducedMotion.current || el.querySelector('.thread-fold:not([open])');
  const scroller = el.closest<HTMLElement>('.scroller');
  const h = scroller ? hold(el, scroller) : undefined;
  const control = controlIn(el, kind);
  show(el, h, jump ? 'auto' : 'smooth');
  if (control) {
    control.focus({ preventScroll: true });
    return;
  }
  el.tabIndex = -1;
  el.focus({ preventScroll: true });
}

function jumpInDom(id: string, kind?: string): void {
  const el = document.getElementById(`m-${id}`);
  if (!el) return;
  focusElement(el, kind);
}

function msgRow(group: Group, id: string): MsgRow | undefined {
  const row = group.rows.get(`msg ${id}`);
  return row && row.r === 'msg' && !('gone' in row) ? row : undefined;
}

function isLiveTask(row: Row): row is TaskRow {
  return row.r === 'task' && !('gone' in row);
}

function waitingTaskId(group: Group, msgId: string): string | undefined {
  for (const row of group.rows.values()) {
    if (isLiveTask(row) && row.wait?.msg === msgId) return row.id;
  }
  return undefined;
}

function confirmTaskId(
  group: Group,
  msg: Extract<MsgRow, { kind: 'confirm' }>,
): string | undefined {
  if (msg.body.what === 'watch') return undefined;
  return msg.thread || waitingTaskId(group, msg.id);
}

function askedTaskId(group: Group, msg: MsgRow): string | undefined {
  if (msg.kind === 'approval' || msg.kind === 'decision') {
    return msg.body.task || msg.thread || undefined;
  }
  if (msg.kind === 'confirm') return confirmTaskId(group, msg);
  return undefined;
}

function taskIdForMsg(group: Group, msg: MsgRow): string | undefined {
  const asked = askedTaskId(group, msg);
  if (asked) return asked;
  if (msg.kind === 'task') return msg.body.task;
  return msg.thread && !msg.main ? msg.thread : undefined;
}

function reqOfTask(group: Group, taskId: string): string {
  const task = group.task(taskId);
  return task && task.req ? task.req : group.g;
}

// The task a message belongs to, when this browser holds its row: else the board has no entry.
function heldTaskId(group: Group, msg: MsgRow): string | undefined {
  const taskId = taskIdForMsg(group, msg);
  return taskId && group.task(taskId) ? taskId : undefined;
}

const cardKinds = new Set(['approval', 'decision', 'confirm']);

// A card of the main line has its place on the board while it waits; an answered one is found in
// the chat alone.
const cardOnBoard = (group: Group, msg: MsgRow, reqId: string) =>
  !msg.main || !cardKinds.has(msg.kind) || cardsOf(group, reqId).includes(msg);

// The board shows a message only where it has a place for it: in the entry of a task this browser
// holds, or as a waiting card of that entry's section.
function boardMatchIn(group: Group, id: string, kind?: string): BoardMatch | undefined {
  const msg = msgRow(group, id);
  const taskId = msg && heldTaskId(group, msg);
  if (!taskId) return undefined;
  const reqId = reqOfTask(group, taskId);
  if (!cardOnBoard(group, msg, reqId)) return undefined;
  return { group, g: group.g, taskId, reqId, targetId: id, kind: kind ?? msg.kind };
}

function findBoardMatch(id: string, kind?: string): BoardMatch | undefined {
  for (const home of homes) {
    for (const group of home.groups) {
      const match = boardMatchIn(group, id, kind);
      if (match) return match;
    }
  }
  return undefined;
}

function findChatGroup(id: string): Group | undefined {
  for (const home of homes) {
    for (const group of home.groups) {
      if (msgRow(group, id)) return group;
    }
  }
  return undefined;
}

async function navigateHash(targetHash: string): Promise<void> {
  if (location.hash === targetHash) return;
  const moved = new Promise<void>((resolve) =>
    window.addEventListener('hashchange', () => resolve(), { once: true }),
  );
  location.hash = targetHash;
  await moved;
  await tick();
}

async function clickAndTick(el: HTMLElement | null | undefined): Promise<boolean> {
  if (!el) return false;
  el.click();
  await tick();
  return true;
}

async function openSection(reqId: string): Promise<HTMLElement | null> {
  let sec = document.getElementById(`req-${reqId}`);
  if (!sec) {
    const archBtn = document.querySelector<HTMLButtonElement>(
      '.board .archived[aria-expanded="false"]',
    );
    if (await clickAndTick(archBtn)) sec = document.getElementById(`req-${reqId}`);
  }
  if (!sec) return null;
  await clickAndTick(
    sec.querySelector<HTMLButtonElement>('.sec-head .chev[aria-expanded="false"]'),
  );
  return sec;
}

async function openFolds(sec: HTMLElement, selector: string): Promise<void> {
  const folds = sec.querySelectorAll<HTMLButtonElement>(selector);
  for (const btn of folds) btn.click();
  if (folds.length) await tick();
}

async function revealFoldedTarget(sec: HTMLElement, match: BoardMatch): Promise<void> {
  if (!document.getElementById(`b-${match.taskId}`)) {
    await openFolds(sec, '.fold-btn[aria-expanded="false"]');
  }
}

async function openTaskEntry(taskId: string): Promise<HTMLElement | null> {
  const entry = document.getElementById(`b-${taskId}`);
  if (!entry) return null;
  const toggle = entry.querySelector<HTMLButtonElement>('.row-btn[aria-expanded="false"]');
  if (await clickAndTick(toggle)) await tick();
  return entry;
}

// The task's card in its open entry: `controlIn` opens its thread and takes its summary.
function focusTaskTarget(entry: HTMLElement | null, kind?: string): void {
  const targetEl = entry?.querySelector<HTMLElement>('.tray section.card') ?? entry;
  if (targetEl) focusElement(targetEl, kind);
}

// A card the board mounts has its own `#b-<id>`. A message of a task's thread has none on the
// board (only the main line's messages carry `#m-<id>`), so the jump lands on that thread, open.
function focusBoardTarget(match: BoardMatch, entry: HTMLElement | null): void {
  const cardEl =
    match.targetId === match.taskId ? null : document.getElementById(`b-${match.targetId}`);
  if (cardEl) return focusElement(cardEl, match.kind);
  focusTaskTarget(entry, match.kind);
}

async function jumpToBoard(match: BoardMatch): Promise<void> {
  release();
  await navigateHash(boardHash(match.group, match.reqId));
  await tick();
  const sec = await openSection(match.reqId);
  if (sec) await revealFoldedTarget(sec, match);
  const entry = await openTaskEntry(match.taskId);
  focusBoardTarget(match, entry);
}

/** Whether the main line is out of view: the board has its place, or the live work folds it. */
const lineAway = () =>
  route.page === 'board' ||
  (route.page === 'live' &&
    !document.querySelector('.scroller')!.checkVisibility({ visibilityProperty: true }));

async function jumpToChat(g: string, id: string, kind?: string): Promise<void> {
  await navigateHash(href('chat', { g }));
  await tick();
  jumpInDom(id, kind);
}

/** Routes task cards, approvals, decisions, task-bound confirmations, and thread messages to the
 *  board (`#/groups/<g>/board[/<num>]`), opens the requirement section and task entry, then scrolls
 *  and focuses the target. Plain chat messages, briefs, watch confirmations, and unmounted DOM
 *  tests keep chat behavior: the jump stays on the page where the main line is in view, and goes
 *  to the chat from one where it is not. A jump from the waiting strip (`.needbar`) marks its target with
 *  `data-landing` for a moment. */
export function jumpToMessage(event: Event, id: string, kind?: string): void {
  event.preventDefault();
  const token = fromStrip(event) ? {} : undefined;
  marking = token;
  const match = findBoardMatch(id, kind);
  if (match) {
    void jumpToBoard(match).finally(() => unmark(token));
    return;
  }
  const chatGroup = lineAway() ? findChatGroup(id) : undefined;
  if (chatGroup) {
    void jumpToChat(chatGroup.g, id, kind).finally(() => unmark(token));
    return;
  }
  jumpInDom(id, kind);
  unmark(token);
}

const fromStrip = (event: Event) =>
  event.currentTarget instanceof Element && event.currentTarget.closest('.needbar') !== null;
