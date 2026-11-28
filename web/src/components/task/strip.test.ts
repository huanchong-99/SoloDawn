import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import { decode, Row, type TaskRow } from '../../lib/proto';
import TaskStrip from './TaskStrip.svelte';

const row = <T extends Row = Row>(name: string, changes: object = {}) =>
  ({ ...decode(Row, goldens[name]), ...changes }) as T;

let seq = 10_000;
const task = (id: string, num: number, changes: Partial<TaskRow> = {}) =>
  row<TaskRow>('row-task', {
    id,
    num,
    seq: (seq += 1),
    title: `Task ${num}`,
    state: 'active',
    step: 'work',
    review: undefined,
    wait: null,
    thread: { count: 0, rounds: 0 },
    ...changes,
  });

/** A group read by its owner, with Codex waiting and the given rows. */
function group(...rows: Row[]) {
  const owner = row<Extract<Row, { r: 'member'; kind: 'human' }>>('row-member-human');
  const made = new Group(
    new Home({ user: owner.user, sign: () => new Promise(() => {}) }),
    owner.g,
  );
  made.apply([
    row('row-group'),
    owner,
    row('row-member-ai', { state: 'waiting', task: undefined }),
    ...rows,
  ]);
  return { made, owner };
}

const chips = () => all<HTMLButtonElement>('.flight .chip');
const shown = () => texts('.flight .tray .card-head .mono');
const escape = (init: KeyboardEventInit = {}) => {
  const event = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true, ...init });
  window.dispatchEvent(event);
  flushSync();
  return event;
};

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

it('draws nothing while no task is in flight, and a chip for each one that is', () => {
  const { made } = group(task('done', 1, { state: 'done' }));
  show(TaskStrip, { group: made });
  expect(all('.flight')).toEqual([]);

  made.apply([task('b', 3, { state: 'paused' }), task('a', 2), task('c', 4, { state: 'failed' })]);
  flushSync();
  expect(texts('.flight .lead')).toEqual(['Tasks 3']);
  expect(chips().map((chip) => chip.querySelector('.mono')!.textContent)).toEqual([
    'T-2',
    'T-3',
    'T-4',
  ]);
  expect(chips().map((chip) => chip.querySelector('.st')!.getAttribute('data-st'))).toEqual([
    'waiting',
    'paused',
    'down',
  ]);
  expect(chips().map((chip) => chip.title)).toEqual([
    'T-2 Task 2: In progress',
    'T-3 Task 3: Paused',
    'T-4 Task 4: Stopped',
  ]);
  expect(all('.flight .tray')).toEqual([]);
});

it('opens the task that needs the reader first, swaps cards, and closes at the same chip', () => {
  const { made, owner } = group();
  const wait = { kind: 'approval', who: [owner.user], since: 1, msg: 'card-1' };
  made.apply([task('a', 2), task('b', 3, { wait })]);
  show(TaskStrip, { group: made });

  one<HTMLButtonElement>('.flight .toggle').click();
  flushSync();
  expect(shown()).toEqual(['T-3']);
  expect(texts('.flight .tray .card-head .badge')).toEqual(['Waiting for your approval']);
  expect(chips().map((chip) => chip.classList.contains('on'))).toEqual([false, true]);

  chips()[0].click();
  flushSync();
  expect(shown()).toEqual(['T-2']);
  // The card of another task is another card: its thread is its own.
  expect(one('.flight .tray .thread .composer textarea').getAttribute('aria-label')).toBe(
    "Message in T-2's thread",
  );
  chips()[0].click();
  flushSync();
  expect(all('.flight .tray')).toEqual([]);

  chips()[1].click();
  flushSync();
  one<HTMLButtonElement>('.flight .toggle').click();
  flushSync();
  expect(all('.flight .tray')).toEqual([]);
});

it('leaves Escape to a part of the card that used it, and takes it otherwise', async () => {
  const { made } = group(task('a', 2));
  show(TaskStrip, { group: made });
  chips()[0].click();
  flushSync();

  // A list of the card's composer closed with this key: the tray stays.
  const used = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true });
  used.preventDefault();
  window.dispatchEvent(used);
  flushSync();
  expect(shown()).toEqual(['T-2']);
  expect(escape({ key: 'Enter' }).defaultPrevented).toBe(false);
  expect(shown()).toEqual(['T-2']);

  expect(escape().defaultPrevented).toBe(true);
  expect(all('.flight .tray')).toEqual([]);
  await vi.waitFor(() => expect(document.activeElement).toBe(chips()[0]));
});

it('closes at a press outside and when focus goes elsewhere, not at either inside', () => {
  const { made, owner } = group();
  const wait = { kind: 'approval', who: [owner.user], since: 1, msg: 'card-1' };
  made.apply([task('a', 2, { wait })]);
  show(TaskStrip, { group: made });
  const press = (el: Element) => {
    el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    flushSync();
  };
  const focus = (el: HTMLElement) => {
    el.focus();
    flushSync();
  };
  const elsewhere = document.body.appendChild(document.createElement('button'));

  chips()[0].click();
  flushSync();
  press(one('.flight .tray h3'));
  press(one('.flight .lead'));
  focus(one<HTMLElement>('.flight .tray textarea'));
  focus(one<HTMLElement>('.flight .tray .more'));
  expect(shown()).toEqual(['T-2']);
  // "Waiting for your approval" leads to the card in the main line, which takes the focus
  // (lib/jump.ts): the tray gives way to it.
  expect(one('.flight .tray .kv a').getAttribute('href')).toBe('#m-card-1');
  focus(elsewhere);
  expect(all('.flight .tray')).toEqual([]);

  chips()[0].click();
  flushSync();
  press(document.body);
  expect(all('.flight .tray')).toEqual([]);
  // With nothing open a press and a focus are nobody's.
  press(document.body);
  focus(chips()[0]);
  focus(elsewhere);
  expect(chips()).toHaveLength(1);
  elsewhere.remove();
});

it('moves the keyboard into the tray when a chip or the button opens it', async () => {
  const { made } = group(task('a', 2), task('b', 3));
  show(TaskStrip, { group: made });
  const tray = () => one<HTMLElement>('.flight .tray');

  chips()[0].focus();
  chips()[0].click();
  flushSync();
  expect(tray().tabIndex).toBe(-1);
  await vi.waitFor(() => expect(document.activeElement).toBe(tray()));
  // Another chip shows another card: the keyboard is in the tray again.
  chips()[1].focus();
  chips()[1].click();
  await vi.waitFor(() => expect(shown()).toEqual(['T-3']));
  await vi.waitFor(() => expect(document.activeElement).toBe(tray()));

  // The button that closes it keeps the focus; when it opens it, the tray has it.
  const button = one<HTMLButtonElement>('.flight .toggle');
  button.focus();
  button.click();
  await vi.waitFor(() => expect(all('.flight .tray')).toEqual([]));
  expect(document.activeElement).toBe(button);
  button.click();
  await vi.waitFor(() => expect(document.activeElement).toBe(tray()));
});

it('scrolls the chips sideways by a wheel that goes up and down, and marks the edges that hide more', () => {
  const { made } = group(...Array.from({ length: 12 }, (_, i) => task(`t${i}`, i + 2)));
  show(TaskStrip, { group: made });
  const row = one<HTMLElement>('.flight .chips');
  // The test DOM lays nothing out: the row is 500 px wide and its chips take 2000 px.
  Object.defineProperties(row, {
    scrollWidth: { value: 2000 },
    clientWidth: { value: 500 },
  });
  const wheel = (init: WheelEventInit) => {
    const event = new WheelEvent('wheel', { bubbles: true, cancelable: true, ...init });
    row.dispatchEvent(event);
    row.dispatchEvent(new Event('scroll'));
    flushSync();
    return event.defaultPrevented;
  };

  expect(row.getAttribute('data-more')).toBe('');
  expect(wheel({ deltaY: 120 })).toBe(true);
  expect(row.scrollLeft).toBe(120);
  expect(row.getAttribute('data-more')).toBe('start end');
  expect(wheel({ deltaY: -120 })).toBe(true);
  expect([row.scrollLeft, row.getAttribute('data-more')]).toEqual([0, 'end']);
  // A wheel that goes sideways is the browser's own.
  expect(wheel({ deltaX: 90 })).toBe(false);
  expect(row.scrollLeft).toBe(0);
  row.scrollLeft = 1500;
  row.dispatchEvent(new Event('scroll'));
  flushSync();
  expect(row.getAttribute('data-more')).toBe('start');

  // A task more or less is measured again, without a scroll.
  row.scrollLeft = 0;
  made.apply([task('one-more', 40)]);
  flushSync();
  expect(row.getAttribute('data-more')).toBe('end');
});

it('keeps the chip of a task that ends while its card is shown, until the tray closes', () => {
  const { made } = group(task('a', 2));
  show(TaskStrip, { group: made });
  chips()[0].click();
  flushSync();
  made.apply([task('a', 2, { state: 'cancelled' })]);
  flushSync();
  expect(shown()).toEqual(['T-2']);
  expect(texts('.flight .tray .card-head .badge')).toEqual(['Cancelled']);
  expect(chips()).toHaveLength(1);

  escape();
  expect(all('.flight')).toEqual([]);

  // A task whose row the home removes while it is shown goes at once, with its tray.
  made.apply([task('b', 3)]);
  flushSync();
  chips()[0].click();
  flushSync();
  made.apply([{ r: 'task', id: 'b', seq: (seq += 1), gone: true } as Row]);
  flushSync();
  expect(all('.flight')).toEqual([]);
});
