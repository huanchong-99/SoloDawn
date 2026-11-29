import { afterEach, expect, it, vi } from 'vitest';
import { example, ownedNode } from '../../../features/home';
import { all, closePage, openPage, texts } from '../../../features/page';
import { find, homes } from '../../lib/groups.svelte';
import { nodes } from '../../lib/nodes.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

/** The board of a group with an AI, homed on a computer of the person, at a width. */
async function openBoard(width: number) {
  const node = ownedNode('workstation', 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q');
  node.home.add(g, 'Website');
  node.home.write(g, example('row-member-ai', { g, state: 'working', task: undefined }));
  homes.push(node.store);
  await node.connect();
  await vi.waitFor(() => expect(find(g)?.info).toBeDefined());
  openPage(`#/groups/${g}/board`, width);
}

afterEach(async () => {
  await closePage();
  nodes.infos.clear();
});

it("offers to pause the group from the top bar on the group's board", async () => {
  await openBoard(1440);
  expect(all('.bar .estop')).toHaveLength(1);
  expect(all('.chat-head .estop')).toEqual([]);
  expect(texts('.bar .panel h3')).toEqual(['Pause this group', 'Take all my AIs offline']);
});

it("is in the group's head, and not in the top bar, on the board on a phone", async () => {
  await openBoard(390);
  expect(all('.bar .estop')).toEqual([]);
  expect(all('.chat-head .estop')).toHaveLength(1);
  expect(texts('.chat-head .panel h3')).toEqual(['Pause this group', 'Take all my AIs offline']);
});
