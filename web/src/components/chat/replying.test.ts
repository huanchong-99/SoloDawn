import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { all, closePage, one, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import { decode, Row } from '../../lib/proto';
import Replying from './Replying.svelte';

const row = (name: string, changes: object = {}) =>
  ({ ...decode(Row, goldens[name]), ...changes }) as Row;

let seq = 10_000;
const ai = (id: string, name: string, changes: object = {}) =>
  row('row-member-ai', {
    id,
    name,
    seq: (seq += 1),
    state: 'working',
    task: undefined,
    since: Date.now(),
    ...changes,
  });

function group(...rows: Row[]) {
  const owner = row('row-member-human') as Extract<Row, { kind: 'human' }>;
  const made = new Group(
    new Home({ user: owner.user, sign: () => new Promise(() => {}) }),
    owner.g,
  );
  made.apply([row('row-group'), owner, ...rows]);
  return made;
}

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

it('draws nothing while no AI is in a turn of its group session', () => {
  const made = group(
    ai('idle', 'Idle', { state: 'waiting' }),
    ai('busy', 'Busy', { task: 'a-task' }),
    ai('off', 'Off', { state: 'offline' }),
  );
  show(Replying, { group: made });
  expect(all('.replying')).toEqual([]);
  expect(document.body.textContent?.trim()).toBe('');
});

it("shows the AI's picture, three dots and who is replying, as a status", () => {
  const made = group(ai('codex', 'Codex', { cli: 'codex' }));
  show(Replying, { group: made });
  const status = one('.replying');
  expect(status.getAttribute('role')).toBe('status');
  expect(texts('.replying .say')).toEqual(['Codex is replying']);
  // The picture is the AI's square with its vendor's mark, at the size of a message's.
  expect(all('.replying .av').map((av) => av.className.includes('sm'))).toEqual([false]);
  expect(one('.replying .av.ai svg')).toBeTruthy();
  expect(one('.replying .bubble').getAttribute('aria-hidden')).toBe('true');
  expect(all('.replying .bubble i')).toHaveLength(3);
  // The words alone are read out: the picture and the dots say nothing more.
  expect(status.textContent?.trim()).toBe('Codex is replying');
});

it('follows the member rows: who joins, how long, who has answered', () => {
  const made = group(ai('codex', 'Codex', { since: Date.now() - 3 * 60_000 - 1000 }));
  show(Replying, { group: made });
  expect(texts('.replying .say')).toEqual(['Codex is replying · 3 min']);

  made.apply([ai('sec', 'Secretary', { secretary: true })]);
  flushSync();
  expect(texts('.replying .say')).toEqual(['Secretary and Codex are replying · 3 min']);
  // The first has the picture of a message, the others a small one before the words.
  expect(all('.replying .av').map((av) => av.classList.contains('sm'))).toEqual([false, true]);

  made.apply([ai('codex', 'Codex', { state: 'waiting' })]);
  flushSync();
  expect(texts('.replying .say')).toEqual(['Secretary is replying']);
  made.apply([ai('sec', 'Secretary', { secretary: true, state: 'waiting' })]);
  flushSync();
  expect(all('.replying')).toEqual([]);

  prefs.lang = 'zh-CN';
  made.apply([ai('sec', '秘书', { secretary: true })]);
  flushSync();
  expect(texts('.replying .say')).toEqual(['秘书 正在回复']);
});
