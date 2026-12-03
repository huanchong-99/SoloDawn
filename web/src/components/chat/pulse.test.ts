import { flushSync } from 'svelte';
import { afterEach, expect, it } from 'vitest';
import { closePage, one, openPage } from '../../../features/page';
import { example, owner, user } from '../../../features/home';
import { Group, Home, homes } from '../../lib/groups.svelte';
import { href } from '../../lib/route.svelte';

const g = 'group-id';
const card = (id: string, seq: number) =>
  example('row-msg-approval-pending', { g, id, seq, pos: seq });

function chat() {
  const home = new Home({ user, sign: async (p) => ({ p, k: 'k', s: 's' }) });
  const group = new Group(home, g);
  home.groups = [group];
  homes.push(home);
  group.apply([example('row-group', { g, id: g }), example('row-member-human', { g, id: owner })]);
  openPage(href('chat', { g }));
  return group;
}

/** As a read does: its rows arrive before the group is live, then the cursor is the read's seq. */
function read(group: Group, rows: ReturnType<typeof card>[], seq: number) {
  group.apply(rows, false);
  group.cursor = seq;
  group.live = true;
  flushSync();
}

const pulse = () => one('.chat .top').getAttribute('data-pulse');

afterEach(async () => {
  await closePage();
  homes.length = 0;
});

it('does not pulse for the cards that already waited when the chat opens on an empty group', () => {
  const group = chat();
  expect(pulse()).toBeNull();
  read(group, [card('first', 40), card('second', 50)], 60);
  expect(one('nav.needbar b').textContent?.trim()).toBe('Waiting on you · 2');
  expect(pulse()).toBeNull();
});

it('pulses once for a card that comes to wait after the read, and not for an older page', () => {
  const group = chat();
  read(group, [card('first', 40)], 60);
  group.apply([card('older', 12)], false);
  flushSync();
  expect(pulse()).toBeNull();
  group.apply([card('new', 61)], true);
  flushSync();
  expect(pulse()).not.toBeNull();
  const first = pulse();
  group.apply([card('newer', 62)], true);
  flushSync();
  expect(pulse()).not.toBe(first);
});
