import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import BriefCard from './BriefCard.svelte';

type BriefMsg = Extract<p.MsgRow, { kind: 'brief' }>;

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const reqId = 'w_e99TfEZyQ5LEQo5H4EwQ';
const atlasId = '1PC8WineBrUQ-apCjx7tug';
const birchId = 'LXCZmuGAXkvO-bSrOkuCfw';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const entryId = '0dCNuUaePpCdy5onb6L8QQ';

const row = <T extends p.Row>(name: string, changes: Record<string, unknown> = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

describe('BriefCard requirement extensions', () => {
  it('renders REQ tag, Agreements with entry resolution/fallback, after T-12, and Acceptance badge', () => {
    const human = row<p.HumanMemberRow>('row-member-human');
    const home = new Home({ user: human.user, sign: async () => ({ p: '', k: '', s: '' }) });
    const group = new Group(home, g);
    group.apply([
      human,
      row('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
      row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude' }),
      row('row-req', { id: reqId, num: 3 }),
      row('row-task', { id: taskId, num: 12 }),
      row('row-board-agreement', {
        id: entryId,
        pos: 825,
        req: reqId,
        text: 'Existing agreement text.',
        to: [birchId],
      }),
    ]);

    const msg = row<BriefMsg>('row-msg-brief-req');
    show(BriefCard, { group, msg });

    expect(texts('.card-head .mono')).toEqual(['REQ-3']);
    const split = texts('.split li');
    expect(split[0]).toContain('(after T-12)');
    expect(split[2]).toContain('Acceptance');
    expect(texts('.agreements li')).toEqual([
      'Path events use fields path, rtt_ms, since, limited. Atlas',
      'E-825 Existing agreement text. Birch',
    ]);
    expect(all('.agreements .av')).toHaveLength(2);

    // Fallback when referenced board entry is not cached in group.rows: never leak raw IDs
    group.rows.delete(`board ${entryId}`);
    const fallback = row<BriefMsg>('row-msg-brief-req', { id: 'brief-fallback' });
    show(BriefCard, { group, msg: fallback });
    const missingItem = all('.agreements')[1].querySelectorAll('li')[1];
    expect(read(missingItem)).toBe('An entry of the board');
    expect(missingItem.textContent).not.toContain(entryId.slice(0, 7));
    expect(missingItem.querySelector('.grow')?.classList.contains('muted')).toBe(true);
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(missingItem)).toBe('黑板上的一条');
    prefs.lang = 'en';
    flushSync();

    // Plain brief without req renders none of the three additions
    const plain = row<BriefMsg>('row-msg-brief-pending', { id: 'brief-plain' });
    show(BriefCard, { group, msg: plain });
    const plainCard = all('.card')[2];
    expect(plainCard.querySelectorAll('.card-head .mono')).toHaveLength(0);
    expect(plainCard.querySelectorAll('.agreements')).toHaveLength(0);
    expect([...plainCard.querySelectorAll('.split .badge')].map((b) => read(b))).not.toContain(
      'Acceptance',
    );
    expect(plainCard.querySelector('.split')?.textContent).not.toContain('after T-');
    expect(one('.card')).toBeTruthy();
  });
});
