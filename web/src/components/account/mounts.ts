// What the area `account` mounts: the account menu in the top bar, the hold on every page until
// this browser is logged in, a login waiting for this device's answer, and the invitations
// received, over the group list. On a server without accounts none of them draws anything.
import type { Mounts } from '../../lib/mounts.svelte';
import AccountMenu from './AccountMenu.svelte';
import Gate from './Gate.svelte';
import LoginRequest from './LoginRequest.svelte';
import Received from './Received.svelte';

export default {
  // After Indicator (10) and StopButton (20) so dynamic connection controls mount to the left
  // of the avatar in the right-aligned top bar and never shift it under the pointer.
  bar: [{ order: 30, component: AccountMenu }],
  banner: [{ order: 5, component: Received }],
  layer: [
    { order: 0, component: Gate },
    { order: 5, component: LoginRequest },
  ],
} satisfies Mounts;
