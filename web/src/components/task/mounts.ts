// What the area `task` mounts: the strip of the tasks in flight above a chat's main line, under
// the waiting bar (order 20), which says what is most urgent; and the card of a task message.
import type { Mounts } from '../../lib/mounts.svelte';
import TaskCard from './TaskCard.svelte';
import TaskStrip from './TaskStrip.svelte';

export default {
  'chat.top': [{ order: 30, component: TaskStrip }],
  cards: { task: TaskCard },
} satisfies Mounts;
