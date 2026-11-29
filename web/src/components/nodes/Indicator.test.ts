import { flushSync } from 'svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { ownedNode } from '../../../features/home';
import { all, closePage, openPage, texts } from '../../../features/page';
import { find, homes } from '../../lib/groups.svelte';
import { nodes } from '../../lib/nodes.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

/** The board of a group whose home this browser can no longer reach, at a width. */
async function openBoard(width: number) {
  const node = ownedNode('workstation', 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q');
  node.home.add(g, 'Website');
  homes.push(node.store);
  await node.connect();
  await vi.waitFor(() => expect(find(g)?.info).toBeDefined());
  node.drop();
  openPage(`#/groups/${g}/board`, width);
  flushSync();
}

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
});

it("tells of the group's home in the top bar on the group's board", async () => {
  await openBoard(1440);
  expect(texts('.bar .conn')).toEqual(['Cannot reach group home']);
  expect(all('.chat-head .conn')).toEqual([]);
});

it("is in the group's head, and not in the top bar, on the board on a phone", async () => {
  await openBoard(390);
  expect(all('.bar .conn')).toEqual([]);
  expect(texts('.chat-head .conn')).toEqual(['Cannot reach group home']);
});
