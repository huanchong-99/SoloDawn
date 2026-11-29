import { find, label } from '../../lib/board';
import type { Group } from '../../lib/groups.svelte';
import type * as p from '../../lib/proto';
import { taskTag } from '../../lib/system';

type BriefBody = Extract<p.MsgRow, { kind: 'brief' }>['body'];
type BriefAgreement = NonNullable<BriefBody['agreements']>[number];
type BriefTask = BriefBody['tasks'][number];

export interface AgreementView {
  tag?: string;
  text?: string;
  missing: boolean;
  to: string[];
}

function resolveBoardEntry(group: Group, ref: string | undefined): p.BoardRow | undefined {
  if (!ref) return undefined;
  const row = find(group, ref);
  return row && row.r === 'board' ? row : undefined;
}

function entryAgreement(group: Group, ag: BriefAgreement): AgreementView {
  const to = ag.to ?? [];
  const entry = resolveBoardEntry(group, ag.entry);
  if (!entry) return { missing: true, to };
  return {
    tag: label(entry),
    text: entry.text,
    missing: false,
    to: ag.to ?? entry.to,
  };
}

/** Resolves one brief agreement item via cached board entries without exposing raw IDs. */
export function agreementItem(group: Group, ag: BriefAgreement): AgreementView {
  if (ag.text !== undefined) {
    return { text: ag.text, missing: false, to: ag.to ?? [] };
  }
  return entryAgreement(group, ag);
}

/** Formats in-brief `#n` and cross-task `T-n` dependencies for one split task item. */
export function taskDeps(group: Group, req: string | undefined, item: BriefTask): string[] {
  const local = item.depends.map((d) => `#${d + 1}`);
  if (!req || !item.after || item.after.length === 0) return local;
  return [...local, ...item.after.map((id) => taskTag(group, id))];
}
