import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { closePage, one, show } from '../../../features/page';
import { draftOf } from '../../lib/drafts';
import { Group, Home, homes } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import Composer from './Composer.svelte';

beforeEach(() => {
  prefs.lang = 'en';
});

afterEach(closePage);

function setupComposer(opts: { withTask?: boolean; done?: boolean } = {}) {
  const human = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const cody = {
    ...p.decode(p.AIMemberRow, goldens['row-member-ai']),
    id: 'ai-cody',
    name: 'Cody',
    secretary: false,
  };
  const clau = {
    ...p.decode(p.AIMemberRow, goldens['row-member-ai']),
    id: 'ai-clau',
    name: 'Clau',
    cli: 'claude',
    secretary: true,
  };
  const groupRow = { ...p.decode(p.GroupRow, goldens['row-group']), secretary: clau.id };
  const row = p.decode(p.TaskRow, goldens['row-task']);
  const task = opts.withTask
    ? { ...row, ...(opts.done ? { state: 'done' as const } : {}) }
    : undefined;

  let resolvePost: ((value: p.CmdResult | p.ErrorResponse) => void) | undefined;
  const home = new Home({
    user: human.user,
    sign: async (payload) => ({ p: payload, k: 'key', s: 'sig' }),
  });
  home.ctl = { request: vi.fn() as unknown as p.Ctl['request'] };
  const group = new Group(home, human.g);
  group.apply([groupRow, human, cody, clau, ...(task ? [task] : [])]);
  const post = vi.spyOn(group, 'post').mockImplementation(
    () =>
      new Promise((resolve) => {
        resolvePost = resolve;
      }),
  );
  homes.push(home);

  show(Composer, { group, ...(task ? { task } : {}) });
  const field = one<HTMLTextAreaElement>('.composer textarea');
  return {
    field,
    group,
    task,
    post,
    resolvePost: () => resolvePost!({ re: 1, ok: true } as p.CmdResult),
    hasResolver: () => resolvePost !== undefined,
  };
}

it('clears the textarea synchronously on send so keyup before tick cannot restore stale text', async () => {
  const { field, resolvePost, hasResolver } = setupComposer();
  const first = '@Cody reply with the single word read';
  const second = '@Clau reply with the single word ready';

  field.focus();
  field.value = first;
  field.setSelectionRange(first.length, first.length);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();

  // Press Enter to start async send (Enter keyup happens right as post resolves, before tick()).
  field.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
  );
  expect(hasResolver()).toBe(true);
  flushSync();

  resolvePost();
  // Wait for send() to resume after await group.post() and enter put() BEFORE Svelte's tick() flushes DOM.
  await Promise.resolve();
  await Promise.resolve();

  // At this exact moment (before tick()), field.value must already be cleared synchronously.
  field.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true }));
  await tick();
  flushSync();

  expect(field.value).toBe('');

  // Typing the next message must not keep the previous sent text.
  field.value += second;
  field.setSelectionRange(field.value.length, field.value.length);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
  expect(field.value).toBe(second);
});

it('preserves text typed while a post is in flight even if keyup fires immediately on resolve', async () => {
  const { field, resolvePost, hasResolver } = setupComposer();
  const first = '@Cody reply with the single word read';
  const typedDuringSend = '@Clau next';

  field.focus();
  field.value = first;
  field.setSelectionRange(first.length, first.length);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();

  field.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
  );
  expect(hasResolver()).toBe(true);

  // Writer keeps typing while group.post is in flight.
  field.value = first + typedDuringSend;
  field.setSelectionRange(field.value.length, field.value.length);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();

  resolvePost();
  await Promise.resolve();
  await Promise.resolve();

  field.dispatchEvent(new KeyboardEvent('keyup', { key: 't', bubbles: true }));
  await tick();
  flushSync();

  expect(field.value).toBe(typedDuringSend);
  expect(field.selectionStart).toBe(typedDuringSend.length);
});

it('keeps the inserted @ caret position when clicking the mention button mid-text', () => {
  const { field } = setupComposer();
  field.focus();
  field.value = 'hello';
  field.setSelectionRange(2, 2);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();

  // Clicking the @ button blurs textarea first; put() must preserve caret = 3, not end of text.
  const mentionBtn = one<HTMLButtonElement>(
    '.composer button[aria-label="Mention a person or an AI"]',
  );
  mentionBtn.focus();
  mentionBtn.click();
  flushSync();

  expect(field.value).toBe('he@llo');
  expect(field.selectionStart).toBe(3);
  expect(document.activeElement).toBe(field);
  // Empty mention query offers both AIs (not filtered by "llo").
  expect(document.querySelectorAll('.composer [role="option"]')).toHaveLength(2);
});

it('clears the thread reply draft after sending even with immediate keyup before tick', async () => {
  const { field, task, resolvePost, hasResolver } = setupComposer({ withTask: true });

  field.focus();
  field.value = 'looks good';
  field.setSelectionRange(10, 10);
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
  expect(draftOf(task!.id, 'reply')).toBe('looks good');

  field.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
  );
  expect(hasResolver()).toBe(true);
  flushSync();

  resolvePost();
  await Promise.resolve();
  await Promise.resolve();
  field.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true }));
  await tick();
  flushSync();

  expect(field.value).toBe('');
  expect(draftOf(task!.id, 'reply')).toBe('');
});

it("says in a finished task's field that its thread is read, and keeps a reply from being sent", () => {
  const { field, task } = setupComposer({ withTask: true, done: true });
  expect(field.disabled).toBe(true);
  expect(field.placeholder).toBe(`T-${task!.num} is done: its thread can be read, not written to`);
  expect(one<HTMLButtonElement>('.composer .send').disabled).toBe(true);
});

it('keeps the thread hint in the field of a task that is not done', () => {
  const { field, task } = setupComposer({ withTask: true });
  expect(field.disabled).toBe(false);
  expect(field.placeholder).toContain(`T-${task!.num}`);
  expect(field.placeholder).not.toContain('is done');
});
