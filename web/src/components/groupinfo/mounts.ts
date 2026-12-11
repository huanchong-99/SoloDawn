import type { Mounts } from '../../lib/mounts.svelte';
import DeleteGroup from './DeleteGroup.svelte';
import GroupInfoPanel from './GroupInfoPanel.svelte';
import GroupDetails from './GroupDetails.svelte';

export default {
  'chat.side': [
    { order: 19, component: GroupDetails },
    { order: 20, component: GroupInfoPanel },
    { order: 40, component: DeleteGroup },
  ],
} satisfies Mounts;
