// End-to-end tests for rc.16 account invitations (lookup by GitHub login, receive, accept,
// withdraw -> unavailable, ignore persistence across reload) and member row avatars
// and account marks.
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import type { Browser, BrowserContext, Page } from 'playwright';
import { afterAll, beforeAll, expect, inject } from 'vitest';
import {
  createGroup,
  firstSignInAndBind,
  startAccountNet,
  type AccountNet,
} from './accounts-fixture';
import { launch, type BrowserName } from './config';
import { openDirectContext, poll, startDirectSurface, type DirectSurface } from './direct';

const engine: BrowserName = inject('browser');
const feature = await loadFeature('../features/e2e_accounts_invite.feature');

describeFeature(feature, ({ Scenario, AfterEachScenario }) => {
  let browser: Browser;
  const contexts: BrowserContext[] = [];
  const surfaces: DirectSurface[] = [];
  const nets: AccountNet[] = [];

  beforeAll(async () => {
    browser = await launch(engine);
  });

  AfterEachScenario(async () => {
    await Promise.allSettled(contexts.splice(0).map((c) => c.close()));
    await Promise.allSettled(surfaces.splice(0).map((s) => s.close()));
    await Promise.allSettled(nets.splice(0).map((n) => n.stop()));
  });

  afterAll(async () => {
    await browser?.close();
  });

  async function bootTwoPeople(groupName: string) {
    const acctNet = await startAccountNet({ nodes: 2 });
    nets.push(acctNet);
    acctNet.oauth!.setGitHub({
      id: 2002,
      login: 'beta-gh',
      name: 'User Beta',
    });
    const surface = await startDirectSurface(acctNet.net.rendezvous, engine);
    surfaces.push(surface);

    const ctxA = await openDirectContext(browser, contexts, surface);
    const admin = await ctxA.newPage();
    await firstSignInAndBind(
      admin,
      surface.url,
      surface.signal,
      acctNet.net.nodes[0],
      'google',
      'alpha-box',
    );
    await createGroup(admin, acctNet.net.nodes[0], 'proj-inv', groupName);

    const ctxB = await openDirectContext(browser, contexts, surface);
    const invitee = await ctxB.newPage();
    await firstSignInAndBind(
      invitee,
      surface.url,
      surface.signal,
      acctNet.net.nodes[1],
      'github',
      'beta-box',
    );
    return { acctNet, surface, admin, invitee };
  }

  /** Opens the Invite dialog on the admin's open group, looks up `@beta-gh`, and sends the invite. */
  async function lookupAndSendInvite(admin: Page) {
    await admin.getByRole('button', { name: 'Invite', exact: true }).click();
    const dlg = admin.locator('dialog.dlg[open]');
    await dlg.waitFor({ state: 'visible', timeout: 15_000 });
    const search = dlg.locator('.account-invite input.input');
    await search.fill('@beta-gh');
    await dlg.locator('.account-invite .search button', { hasText: 'Find' }).click();
    const found = dlg.locator('.account-invite .pick-row.found');
    await found.waitFor({ state: 'visible', timeout: 15_000 });
    await poll(() => found.textContent()).toContain('User Beta');
    await poll(() => found.locator('.av img').count()).toBe(1);
    await found.getByRole('button', { name: 'Send invitation' }).click();
    await dlg
      .locator('.account-invite .pick-row.sent')
      .waitFor({ state: 'visible', timeout: 15_000 });
    return dlg;
  }

  Scenario(
    'Admin invites a person by GitHub login, invitee accepts, and member rows show avatar and account mark',
    ({ Given, When, Then }) => {
      let admin: Page;
      let invitee: Page;

      Given('an accounts-enabled rendezvous with two nodes and two signed-in people', async () => {
        ({ admin, invitee } = await bootTwoPeople('Invite Team'));
      });

      When(
        'the admin looks up the second person by GitHub login and sends an invitation',
        async () => {
          const dlg = await lookupAndSendInvite(admin);
          await dlg.locator('footer button').click();
        },
      );

      Then('the invited browser shows the received invitation', async () => {
        const card = invitee.locator('.account-received');
        await card.waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => card.textContent()).toContain('Alpha invited you to “Invite Team”');
      });

      When('the invited person accepts the invitation', async () => {
        const card = invitee.locator('.account-received');
        await card.getByRole('button', { name: 'Accept' }).click();
        await card.getByRole('button', { name: 'Join' }).click();
      });

      Then(
        'the invited person joins the group and member rows show their avatar and account mark',
        async () => {
          await poll(() => invitee.locator('.chat-head h2').textContent()).toBe('Invite Team');
          // Verify both the admin's and invitee's member rows render the avatar <img> and account tag.
          for (const page of [admin, invitee]) {
            const members = page.locator('#chat-side .members');
            await poll(() => members.locator('.account-tag').count()).toBeGreaterThanOrEqual(2);
            await poll(async () => {
              const tags = await members.locator('.account-tag').allTextContents();
              return (
                tags.some((t) => t.includes('@beta-gh')) && tags.some((t) => t.includes('Google'))
              );
            }).toBe(true);
            await poll(async () => {
              const imgs = await members.locator('.av img').evaluateAll((els) =>
                els.map((el) => {
                  const img = el as HTMLImageElement;
                  return img.complete && img.naturalWidth > 0 && img.src.length > 0;
                }),
              );
              return imgs.filter(Boolean).length;
            }).toBeGreaterThanOrEqual(2);
          }
        },
      );
    },
  );

  Scenario(
    'Withdrawing an invitation ends the invitee accept wait with the unavailable state',
    ({ Given, When, Then }) => {
      let admin: Page;
      let invitee: Page;

      Given(
        'an accounts-enabled rendezvous with two nodes and an invitation sent by account',
        async () => {
          ({ admin, invitee } = await bootTwoPeople('Withdraw Team'));
          await lookupAndSendInvite(admin);
          await invitee.locator('.account-received').waitFor({ state: 'visible', timeout: 15_000 });
        },
      );

      When('the admin withdraws the invitation and the invitee attempts to join', async () => {
        const dlg = admin.locator('dialog.dlg[open]');
        await dlg
          .locator('.account-invite .pick-row.sent')
          .getByRole('button', { name: /Withdraw/ })
          .click();
        await poll(() => dlg.locator('.account-invite .pick-row.sent').count()).toBe(0);

        const card = invitee.locator('.account-received');
        await card.getByRole('button', { name: 'Accept' }).click();
        await card.getByRole('button', { name: 'Join' }).click();
      });

      Then('the wait ends by itself with the unavailable message', async () => {
        // The page gives up after 30 s; account-server.test.ts checks that time on a fake clock.
        // Measured from here it includes the runner's own delays, so this wait leaves room.
        const failed = invitee.locator('.account-received .failed');
        await failed.waitFor({ state: 'visible', timeout: 50_000 });
        await poll(() => failed.textContent()).toContain(
          "The group owner's computer did not answer. It may be offline, or the invitation may have been withdrawn.",
        );
      });
    },
  );

  Scenario(
    'Ignoring a received invitation keeps it ignored after a reload',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let admin: Page;
      let invitee: Page;

      Given(
        'an accounts-enabled rendezvous with two nodes and an invitation sent by account',
        async () => {
          ({ acctNet, admin, invitee } = await bootTwoPeople('Ignore Team'));
          const dlg = await lookupAndSendInvite(admin);
          await dlg.locator('footer button').click();
          await invitee.locator('.account-received').waitFor({ state: 'visible', timeout: 15_000 });
        },
      );

      When('the invitee ignores the invitation and reloads the page', async () => {
        const card = invitee.locator('.account-received');
        await card.getByRole('button', { name: 'Ignore' }).click();
        await poll(() => invitee.locator('.account-received').count()).toBe(0);
        await invitee.reload();
        await invitee.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
      });

      Then('the invitation stays hidden after reload', async () => {
        // Positive sync point: send a second invitation to a different group after the reload
        // and wait for it to arrive, proving the invited-delivery channel is live before asserting
        // the ignored invitation did not reappear.
        await createGroup(admin, acctNet.net.nodes[0], 'proj-inv-2', 'Fresh Team');
        const dlg = await lookupAndSendInvite(admin);
        await dlg.locator('footer button').click();
        await poll(async () => {
          const texts = await invitee.locator('.account-received').allTextContents();
          return texts.some((t) => t.includes('Fresh Team'));
        }).toBe(true);
        const cards = await invitee.locator('.account-received').allTextContents();
        expect(cards.length).toBe(1);
        expect(cards.some((t) => t.includes('Ignore Team'))).toBe(false);
      });
    },
  );
});
