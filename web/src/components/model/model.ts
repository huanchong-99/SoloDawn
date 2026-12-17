import type { Home } from '../../lib/groups.svelte';
import type { Draft } from '../../lib/members';
import { nodes } from '../../lib/nodes.svelte';
import type { AIMemberRow, HostInfoPush } from '../../lib/proto';

export type Listed = HostInfoPush['agents'][number]['models'][number];

/** The models `host` lists for `cli`, or `undefined` while its `host.info` is not known. */
export function listedModels(host: Home | undefined, cli: string): Listed[] | undefined {
  return host && nodes.infos.get(host)?.agents.find((agent) => agent.agent === cli)?.models;
}

/** The models `ai` may take: what its CLI lists in `host.info`, known for this person's own
 *  computers, else the `offers` of its member row, as for a colleague's AI (contracts/rows.md
 *  section 2); `undefined` when neither is known. */
export function offeredModels(host: Home | undefined, ai: AIMemberRow): Listed[] | undefined {
  const listed = listedModels(host, ai.cli);
  return listed?.length ? listed : ai.offers?.map((offer) => ({ ...offer, tier: '' }));
}

/** The name under which `ai` offers `model`, as `offeredModels` knows it; `undefined` when its
 *  offers are not known or do not hold that model. */
export function offeredName(
  host: Home | undefined,
  ai: AIMemberRow,
  model: string,
): string | undefined {
  return offeredModels(host, ai)?.find((each) => each.model === model)?.name;
}

/** The model and level of `draft` that differ from `ai`. */
export function modelChanges(
  ai: AIMemberRow,
  draft: Draft,
): Partial<Pick<Draft, 'model' | 'effort'>> {
  return {
    ...(ai.model !== draft.model ? { model: draft.model } : {}),
    ...(ai.effort !== draft.effort ? { effort: draft.effort } : {}),
  };
}
