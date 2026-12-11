import { afterEach, expect, it } from 'vitest';
import { all, closePage, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import * as p from '../../lib/proto';
import ReviewBlock from './ReviewBlock.svelte';

afterEach(closePage);

function makeGroup() {
  const human = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const home = new Home({
    user: human.user,
    sign: async (payload: string) => ({ p: payload, k: 'k', s: 's' }),
  });
  const group = new Group(home, human.g);
  group.apply([human]);
  return group;
}

it('renders legacy review items with optional file and line references', () => {
  const group = makeGroup();
  const base = p.decode(p.MsgRow, goldens['row-msg-text']);
  const msg = {
    ...base,
    kind: 'review' as const,
    state: null,
    body: {
      items: [
        { text: 'Check error handling', file: 'src/app.ts', line: 42 },
        { text: 'Add a test', file: 'src/app.test.ts' },
        { text: 'Looks good otherwise' },
        { text: '' },
        null,
      ],
    },
  };
  show(ReviewBlock, { group, msg });
  expect(all('.review .bul li')).toHaveLength(3);
  expect(texts('.review .loc')).toEqual(['src/app.ts:42', 'src/app.test.ts']);
  expect(texts('.review .bul li')[2]).toBe('Looks good otherwise');
});

it('renders nothing when legacy review body has no valid items', () => {
  const group = makeGroup();
  const base = p.decode(p.MsgRow, goldens['row-msg-text']);
  const msg = { ...base, kind: 'review' as const, state: null, body: {} };
  show(ReviewBlock, { group, msg });
  expect(all('.review')).toHaveLength(0);
});
