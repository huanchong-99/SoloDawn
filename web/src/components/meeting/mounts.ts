import type { Mounts } from '../../lib/mounts.svelte';
import MeetingCard from './MeetingCard.svelte';

export default {
  cards: { meeting: MeetingCard },
} satisfies Mounts;
