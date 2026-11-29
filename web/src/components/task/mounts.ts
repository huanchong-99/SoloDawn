// What the area `task` mounts: the one-line task message in a chat's main line.
import type { Mounts } from '../../lib/mounts.svelte';
import TaskCard from './TaskCard.svelte';

export default {
  cards: { task: TaskCard },
} satisfies Mounts;
