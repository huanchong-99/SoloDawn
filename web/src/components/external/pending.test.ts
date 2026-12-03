import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, show, text } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { mounts } from '../../lib/mounts.svelte';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { queueSetup, takeSetup } from '../../lib/setup.svelte';
import AddExternal from './AddExternal.svelte';
import PendingSetup from './PendingSetup.svelte';
import { checkText } from './setup';

const member = p.decode(p.AIMemberRow, goldens['row-member-ai-external']);
const person = p.decode(p.HumanMemberRow, goldens['row-member-human']);
const owner = { ...person, user: member.user };

let group: Group;
let request: ReturnType<typeof vi.fn>;

beforeEach(() => {
  prefs.lang = 'en';
  const home = new Home({
    user: owner.user,
    sign: async (payload) => ({ p: payload, k: 'key', s: 'signature' }),
  });
  group = new Group(home, member.g);
  group.name = 'Website';
  group.apply([{ ...owner, g: member.g }]);
  request = vi.fn(async () => ({ re: 1, ok: true }));
  home.ctl = { request: request as p.Ctl['request'] };
  home.device = member.host;
});

afterEach(async () => {
  takeSetup(member.g);
  nodes.infos.clear();
  await closePage();
});

it('mounts PendingSetup at chat.top and AddExternal at group.create.ai', () => {
  expect(mounts['chat.top']).toContainEqual({
    area: 'external',
    order: 5,
    component: PendingSetup,
  });
  expect(mounts['group.create.ai']).toContainEqual({
    area: 'external',
    order: 5,
    component: AddExternal,
  });
});

it('opens SetupDialog once a queued external row appears, posts check once, and advances to the next on close', async () => {
  queueSetup(member.g, ['Scout', 'Atlas']);
  show(PendingSetup, { group });
  expect(all('dialog')).toEqual([]);
  expect(request).not.toHaveBeenCalled();

  const scout: p.AIMemberRow = { ...member, id: 'ext-scout', name: 'Scout', seq: member.seq + 1 };
  const atlas: p.AIMemberRow = { ...member, id: 'ext-atlas', name: 'Atlas', seq: member.seq + 2 };

  // Applying both rows opens only the first queued external AI and posts its check once.
  group.apply([scout, atlas]);
  flushSync();
  await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(1));
  expect(one<HTMLDialogElement>('dialog').open).toBe(true);
  expect(text('dialog header h2')).toBe('External AI setup · Scout');
  const firstPost = JSON.parse((request.mock.calls[0][0] as { env: p.Envelope }).env.p) as Record<
    string,
    unknown
  >;
  expect(firstPost).toMatchObject({
    t: 'post',
    g: member.g,
    text: checkText,
    mentions: ['ext-scout'],
  });

  // Subsequent state updates on the same row do not post a second check.
  group.apply([{ ...scout, seq: member.seq + 3, state: 'waiting' }]);
  flushSync();
  await new Promise((r) => setTimeout(r));
  expect(request).toHaveBeenCalledTimes(1);

  // Closing the first dialog mounts a fresh SetupDialog for Atlas and posts Atlas's setup check.
  one('dialog header button').click();
  flushSync();
  await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
  expect(one<HTMLDialogElement>('dialog').open).toBe(true);
  expect(text('dialog header h2')).toBe('External AI setup · Atlas');
  const secondPost = JSON.parse((request.mock.calls[1][0] as { env: p.Envelope }).env.p) as Record<
    string,
    unknown
  >;
  expect(secondPost).toMatchObject({
    t: 'post',
    g: member.g,
    text: checkText,
    mentions: ['ext-atlas'],
  });

  // Closing the last dialog leaves no setup dialog open.
  one('dialog header button').click();
  await vi.waitFor(() => expect(all('dialog')).toEqual([]));
});

it('ignores a queued name with no row, a managed row of the same name, or another owner row', async () => {
  queueSetup(member.g, ['Ghost']);
  show(PendingSetup, { group });
  expect(all('dialog')).toEqual([]);

  // Managed row of the same name is ignored.
  group.apply([
    {
      ...member,
      id: 'managed-ghost',
      cli: 'codex',
      name: 'Ghost',
      seq: member.seq + 1,
    },
    // External row owned by another user is ignored.
    {
      ...member,
      id: 'other-owner-ghost',
      user: 'someone-else',
      name: 'Ghost',
      seq: member.seq + 2,
    },
  ]);
  flushSync();
  await new Promise((r) => setTimeout(r));
  expect(all('dialog')).toEqual([]);
  expect(request).not.toHaveBeenCalled();
});
