// What the area `account` mounts: the account menu in the top bar, the hold on every page until
// this browser is logged in, a login waiting for this device's answer, and the invitations
// received, over the group list. On a server without accounts none of them draws anything.
import type { Mounts } from '../../lib/mounts.svelte';
import AccountMenu from './AccountMenu.svelte';
import Gate from './Gate.svelte';
import LoginRequest from './LoginRequest.svelte';
import Received from './Received.svelte';

export default {
  bar: [{ order: 5, component: AccountMenu }],
  banner: [{ order: 5, component: Received }],
  layer: [
    { order: 0, component: Gate },
    { order: 5, component: LoginRequest },
  ],
} satisfies Mounts;
