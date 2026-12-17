// What the browser offers for an AI by its driver's declaration (planning/contracts/step-3/drivers.md
// section 6).
import type { Home } from '../../lib/groups.svelte';
import { nodes } from '../../lib/nodes.svelte';
import { accounts } from '../../lib/onboard.svelte';
import type { Driver, HostInfo } from '../../lib/proto';

/** The account types `driver` allows, in the client's order. */
export const offeredAccounts = (driver: Driver) =>
  accounts.filter((acct) => driver.accounts.includes(acct));

type Agent = HostInfo['agents'][number];

/** Whether the owner has an account type to choose: a node declares the only type of a CLI itself,
 *  and an older node leaves that to the owner too. */
export const asksAccount = ({ account, driver }: Pick<Agent, 'account' | 'driver'>) =>
  account === null || offeredAccounts(driver).length > 1;

/** False when `host` is connected and its last `host.info` declares no takeover for `agent`. */
export const offersTerminal = (host: Home | undefined, agent: string) =>
  agent !== 'external' &&
  (!host?.ctl ||
    (nodes.infos.get(host)?.agents.find((each) => each.agent === agent)?.driver.takeover ??
      'none') !== 'none');
