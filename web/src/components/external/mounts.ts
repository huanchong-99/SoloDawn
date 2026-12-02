import type { Mounts } from '../../lib/mounts.svelte';
import AddExternal from './AddExternal.svelte';
import AfterJoin from './AfterJoin.svelte';
import MemberExternal from './MemberExternal.svelte';
import PendingSetup from './PendingSetup.svelte';

export default {
  'chat.top': [{ order: 5, component: PendingSetup }],
  'member.ai': [{ order: 5, component: MemberExternal }],
  'member.add': [{ order: 5, component: AddExternal }],
  'member.joined': [{ order: 10, component: AfterJoin }],
  'group.create.ai': [{ order: 5, component: AddExternal }],
} satisfies Mounts;
