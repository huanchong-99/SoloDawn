// The ways to invite: the code and the link together on a server without accounts; on a server
// with accounts, tabs, by account first.
import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { all, closePage, one, show, texts } from '../../../features/page';
import { accounts, type AccountServer } from '../../lib/account';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import InvitationDialog from './InvitationDialog.svelte';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

function group() {
  const person = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const home = new Home({
    user: person.user,
    sign: async (payload) => ({ p: payload, k: 'key', s: 'signature' }),
  });
  const made = new Group(home, person.g);
  made.apply([p.decode(p.GroupRow, goldens['row-group']), person]);
  home.groups = [made];
  home.ctl = { request: vi.fn().mockResolvedValue({ re: 1, ok: true }) as p.Ctl['request'] };
  return made;
}

const titles = () => texts('dialog section.tool > h3, dialog section.tool[aria-label]');

it('shows the code and the link together, with no account tab, on a server without accounts', () => {
  show(InvitationDialog, { group: group(), open: true });
  expect(document.querySelector('dialog .seg input[value=account]')).toBeNull();
  expect(document.querySelector('dialog .account-invite')).toBeNull();
  expect(texts('dialog section.tool > h3')).toEqual(['Invitation code', 'One-time link']);
});

it('opens on inviting by account, with tabs for the link and the code', () => {
  accounts.provide({} as AccountServer, { phase: 'in' });
  show(InvitationDialog, { group: group(), open: true });
  const tabs = all<HTMLInputElement>('dialog fieldset.seg input[name$=-way]');
  expect(tabs.map((each) => [each.value, each.checked])).toEqual([
    ['account', true],
    ['link', false],
    ['code', false],
  ]);
  expect(texts('dialog fieldset.seg:first-of-type label')).toEqual([
    'By account',
    'One-time link',
    'Invitation code',
  ]);
  expect(one('dialog .account-invite label').textContent).toContain(
    'Google email or GitHub username',
  );
  tabs[2].click();
  flushSync();
  expect(titles()).toEqual(['Invitation code']);
  tabs[1].click();
  flushSync();
  expect(titles()).toEqual(['One-time link']);
});

it('lists the people of the other groups under the account tab only, beside the search', () => {
  accounts.provide({} as AccountServer, { phase: 'in' });
  const made = group();
  const person = p.decode(p.HumanMemberRow, goldens['row-member-human']);
  const row = p.decode(p.GroupRow, goldens['row-group']);
  const other = new Group(made.home, 'g-other');
  other.apply([row, { ...person, g: 'g-other', id: 'm-kai', user: 'u-kai', name: 'Kai' }]);
  made.home.groups = [made, other];
  show(InvitationDialog, { group: made, open: true });
  expect(texts('dialog section.part .pick-row b')).toEqual(['Kai']);
  const tabs = all<HTMLInputElement>('dialog fieldset.seg input[name$=-way]');
  tabs[1].click();
  flushSync();
  expect(document.querySelector('dialog section.part')).toBeNull();
});
