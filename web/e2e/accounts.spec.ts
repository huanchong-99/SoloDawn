// End-to-end tests for rc.16 account flows driving the real rendezvous binary, real node
// binaries, real browsers, and a local fake OAuth provider.
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import type { Browser, BrowserContext, Page } from 'playwright';
import { afterAll, beforeAll, expect, inject } from 'vitest';
import {
  createGroup,
  firstSignInAndBind,
  pairOnOnboarding,
  signInWith,
  startAccountNet,
  type AccountNet,
} from './accounts-fixture';
import { launch, type BrowserName } from './config';
import {
  finishOnboarding,
  openDirectContext,
  poll,
  startDirectSurface,
  type DirectSurface,
} from './direct';

const engine: BrowserName = inject('browser');
const feature = await loadFeature('../features/web_accounts.feature');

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

  async function boot(nodes: number, oauth = true) {
    const acctNet = await startAccountNet({ nodes, oauth });
    nets.push(acctNet);
    const surface = await startDirectSurface(acctNet.net.rendezvous, engine);
    surfaces.push(surface);
    return { acctNet, surface };
  }

  async function openPage(
    surface: DirectSurface,
  ): Promise<{ context: BrowserContext; page: Page }> {
    const context = await openDirectContext(browser, contexts, surface);
    const page = await context.newPage();
    return { context, page };
  }

  /** Signs in a second browser, waits for its waiting code + fingerprint, and verifies the first
   *  browser's confirmation dialog shows the matching fingerprint and 3 choices. */
  async function startSecondBrowserLogin(
    firstPage: Page,
    secondPage: Page,
    baseUrl: string,
  ): Promise<{ code: string; choices: string[] }> {
    await signInWith(secondPage, baseUrl, 'google');
    await secondPage.locator('.account-waiting').waitFor({ state: 'visible', timeout: 15_000 });
    let code = '';
    await poll(async () => {
      const rawCode = (await secondPage.locator('.account-code').textContent()) ?? '';
      code = /\b(\d{2})\b/.exec(rawCode)?.[1] ?? '';
      return code;
    }).toMatch(/^\d{2}$/);
    let fp = '';
    await poll(async () => {
      fp = (await secondPage.locator('.account-waiting .print code').textContent())?.trim() ?? '';
      return fp.length;
    }).toBeGreaterThan(0);

    const dialog = firstPage.locator('dialog.ask[open]');
    await dialog.waitFor({ state: 'visible', timeout: 15_000 });
    await poll(async () =>
      (await dialog.locator('.account-request code').textContent())?.trim(),
    ).toBe(fp);
    const choices = await dialog.locator('button.number').allTextContents();
    expect(choices).toHaveLength(3);
    expect(choices).toContain(code);
    return { code, choices };
  }

  /** Confirms a second browser from the first browser and enters the app. */
  async function confirmSecondBrowser(firstPage: Page, secondPage: Page, baseUrl: string) {
    const { code } = await startSecondBrowserLogin(firstPage, secondPage, baseUrl);
    const dialog = firstPage.locator('dialog.ask[open]');
    await dialog.locator('button.number', { hasText: code }).click();
    await dialog.getByRole('button', { name: 'Close' }).click();
    await secondPage.locator('.account-confirmed').waitFor({ state: 'visible', timeout: 15_000 });
    await secondPage.getByRole('link', { name: 'Go to groups' }).click();
    await secondPage.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
  }

  async function openSettings(page: Page) {
    await page.locator('.account-menu').click();
    await page.locator('.pop-menu a[href="#/settings"]').click();
    await page.locator('section.devices').waitFor({ state: 'visible', timeout: 15_000 });
  }

  Scenario(
    "First sign-in with Google binds the account to the browser's person",
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let page: Page;

      Given('an accounts-enabled rendezvous with one node', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page } = await openPage(surface));
      });

      When(
        'a fresh browser signs in with Google, pairs with the node, and binds the account',
        async () => {
          await firstSignInAndBind(
            page,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
          );
        },
      );

      Then('the browser enters the app as the Google account', async () => {
        await poll(() => page.locator('.account-menu').getAttribute('aria-label')).toMatch(
          /User Alpha/,
        );
      });
    },
  );

  Scenario(
    "First sign-in with GitHub binds the account to the browser's person",
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let page: Page;

      Given('an accounts-enabled rendezvous with one node', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page } = await openPage(surface));
      });

      When(
        'a fresh browser signs in with GitHub, pairs with the node, and binds the account',
        async () => {
          await firstSignInAndBind(
            page,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'github',
          );
        },
      );

      Then('the browser enters the app as the GitHub account', async () => {
        await poll(() => page.locator('.account-menu').getAttribute('aria-label')).toMatch(
          /User Alpha/,
        );
      });
    },
  );

  Scenario(
    'Adding a second browser confirms the matching number and shares groups',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given(
        'an accounts-enabled rendezvous with one node and a signed-in browser with a group',
        async () => {
          ({ acctNet, surface } = await boot(1));
          ({ page: pageA } = await openPage(surface));
          await firstSignInAndBind(
            pageA,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
          );
          await createGroup(pageA, acctNet.net.nodes[0], 'proj-alpha', 'Alpha Team');
        },
      );

      When(
        'a second browser signs in with the same account and the first browser picks the matching number',
        async () => {
          ({ page: pageB } = await openPage(surface));
          await confirmSecondBrowser(pageA, pageB, surface.url);
        },
      );

      Then('the second browser is confirmed and both browsers show the same group', async () => {
        await poll(() => pageA.getByText('Alpha Team', { exact: true }).first().isVisible()).toBe(
          true,
        );
        await poll(() => pageB.getByText('Alpha Team', { exact: true }).first().isVisible()).toBe(
          true,
        );
      });
    },
  );

  Scenario(
    'Picking a wrong number refuses the new browser without adding it',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given('an accounts-enabled rendezvous with one node and a signed-in browser', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page: pageA } = await openPage(surface));
        await firstSignInAndBind(
          pageA,
          surface.url,
          surface.signal,
          acctNet.net.nodes[0],
          'google',
        );
      });

      When('a second browser signs in and the first browser picks a wrong number', async () => {
        ({ page: pageB } = await openPage(surface));
        const { code, choices } = await startSecondBrowserLogin(pageA, pageB, surface.url);
        const wrong = choices.find((c) => c !== code)!;
        const dialog = pageA.locator('dialog.ask[open]');
        await dialog.locator('button.number', { hasText: wrong }).click();
        await dialog.getByRole('button', { name: 'Close' }).click();
      });

      Then('the second browser is told the login was refused and is not added', async () => {
        await pageB
          .getByRole('heading', { name: 'This login was refused' })
          .waitFor({ timeout: 15_000 });
        await openSettings(pageA);
        // Only the workstation node + browser A should be in My devices (2 total).
        await poll(() => pageA.locator('section.devices .set-row').count()).toBe(2);
      });
    },
  );

  Scenario('Picking Not me refuses the new browser without adding it', ({ Given, When, Then }) => {
    let acctNet: AccountNet;
    let surface: DirectSurface;
    let pageA: Page;
    let pageB: Page;

    Given('an accounts-enabled rendezvous with one node and a signed-in browser', async () => {
      ({ acctNet, surface } = await boot(1));
      ({ page: pageA } = await openPage(surface));
      await firstSignInAndBind(pageA, surface.url, surface.signal, acctNet.net.nodes[0], 'google');
    });

    When('a second browser signs in and the first browser chooses Not me', async () => {
      ({ page: pageB } = await openPage(surface));
      await startSecondBrowserLogin(pageA, pageB, surface.url);
      const dialog = pageA.locator('dialog.ask[open]');
      await dialog.locator('button.not-me').click();
      await dialog.getByRole('button', { name: 'Close' }).click();
    });

    Then('the second browser is told the login was refused and is not added', async () => {
      await pageB
        .getByRole('heading', { name: 'This login was refused' })
        .waitFor({ timeout: 15_000 });
      await openSettings(pageA);
      await poll(() => pageA.locator('section.devices .set-row').count()).toBe(2);
    });
  });

  Scenario(
    'Removing a device stops that browser and the last device cannot be removed',
    ({ Given, When, Then, And }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given('an accounts-enabled rendezvous with one node and two signed-in browsers', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page: pageA } = await openPage(surface));
        await firstSignInAndBind(
          pageA,
          surface.url,
          surface.signal,
          acctNet.net.nodes[0],
          'google',
        );
        ({ page: pageB } = await openPage(surface));
        await confirmSecondBrowser(pageA, pageB, surface.url);
      });

      When('the first browser removes the second browser in My devices', async () => {
        await openSettings(pageA);
        await poll(() => pageA.locator('section.devices .set-row').count()).toBe(3);
        // Find the browser row that is NOT "This device" and NOT "Computer".
        const otherBrowserRow = pageA
          .locator('section.devices .set-row')
          .filter({ hasText: 'Browser' })
          .filter({ hasNotText: 'This device' });
        await otherBrowserRow.locator('button.remove').click();
        const removeDlg = pageA.locator('dialog.remove-dlg[open]');
        await removeDlg.waitFor({ state: 'visible', timeout: 15_000 });
        await removeDlg.getByRole('button', { name: 'Remove', exact: true }).click();
        await poll(() => pageA.locator('section.devices .set-row').count()).toBe(2);
      });

      Then('the removed browser is forgotten and reloads', async () => {
        // Browser B receives the revocation devlog, forgets its key/owner, and reloads to waiting/login.
        await poll(() =>
          pageB.locator('.account-waiting, .account-login').first().isVisible(),
        ).toBe(true);
      });

      And('once only one device remains its remove button is disabled', async () => {
        const nodeRow = pageA.locator('section.devices .set-row').filter({ hasText: 'Computer' });
        await nodeRow.locator('button.remove').click();
        const removeDlg = pageA.locator('dialog.remove-dlg[open]');
        await removeDlg.waitFor({ state: 'visible', timeout: 15_000 });
        await removeDlg.getByRole('button', { name: 'Remove', exact: true }).click();
        await poll(() => pageA.locator('section.devices .set-row').count()).toBe(1);
        const lastBtn = pageA.locator('section.devices button.remove');
        await poll(() => lastBtn.isDisabled()).toBe(true);
        await poll(() => pageA.locator('section.devices .hint.last').textContent()).toContain(
          'The last device cannot be removed',
        );
      });
    },
  );

  Scenario('Signing out of the account only keeps the browser paired', ({ Given, When, Then }) => {
    let acctNet: AccountNet;
    let surface: DirectSurface;
    let pageA: Page;

    Given(
      'an accounts-enabled rendezvous with one node and a signed-in browser with a group',
      async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page: pageA } = await openPage(surface));
        await firstSignInAndBind(
          pageA,
          surface.url,
          surface.signal,
          acctNet.net.nodes[0],
          'google',
        );
        await createGroup(pageA, acctNet.net.nodes[0], 'proj-keep', 'Keep Team');
      },
    );

    When('the browser logs out of the account only', async () => {
      await pageA.locator('.account-menu').click();
      await pageA.getByRole('button', { name: 'Log out' }).click();
      const dlg = pageA.locator('dialog[open]');
      await dlg.waitFor({ state: 'visible', timeout: 15_000 });
      await dlg.getByRole('button', { name: /Log out of the account only/ }).click();
    });

    Then(
      'it returns to the login screen and signing back in enters straight into the group',
      async () => {
        await pageA
          .getByRole('heading', { name: 'Log in to SoloDawn' })
          .waitFor({ timeout: 15_000 });
        await signInWith(pageA, surface.url, 'google');
        await poll(() => pageA.locator('.account-menu').count()).toBe(1);
        // Real OAuth callback lands on #/onboarding; use the page's own link into groups.
        const goGroups = pageA.locator('header.top a[href="#/groups"].btn');
        await goGroups.waitFor({ state: 'visible', timeout: 15_000 });
        await goGroups.click();
        await pageA.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageA.getByText('Keep Team', { exact: true }).first().isVisible()).toBe(
          true,
        );
      },
    );
  });

  Scenario(
    'Logging out and removing this device revokes the browser key',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given('an accounts-enabled rendezvous with one node and two signed-in browsers', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page: pageA } = await openPage(surface));
        await firstSignInAndBind(
          pageA,
          surface.url,
          surface.signal,
          acctNet.net.nodes[0],
          'google',
        );
        ({ page: pageB } = await openPage(surface));
        await confirmSecondBrowser(pageA, pageB, surface.url);
      });

      When('the second browser chooses log out and remove this device', async () => {
        await pageB.locator('.account-menu').click();
        await pageB.getByRole('button', { name: 'Log out' }).click();
        const dlg = pageB.locator('dialog[open]');
        await dlg.waitFor({ state: 'visible', timeout: 15_000 });
        await dlg.getByRole('button', { name: /Log out and remove this device/ }).click();
      });

      Then(
        'the second browser is forgotten and signing back in requires confirmation again',
        async () => {
          await pageB
            .getByRole('heading', { name: 'Log in to SoloDawn' })
            .waitFor({ timeout: 15_000 });
          await openSettings(pageA);
          await poll(() => pageA.locator('section.devices .set-row').count()).toBe(2);
          await signInWith(pageB, surface.url, 'google');
          await pageB.locator('.account-waiting').waitFor({ state: 'visible', timeout: 15_000 });
        },
      );
    },
  );

  Scenario(
    'Recovery by starting over cuts off old devices and connects a new computer',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given(
        'an accounts-enabled rendezvous with two nodes and a bound browser on the first node',
        async () => {
          ({ acctNet, surface } = await boot(2));
          ({ page: pageA } = await openPage(surface));
          await firstSignInAndBind(
            pageA,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
            'old-box',
          );
        },
      );

      When('a second browser signs in and chooses Start over in recovery', async () => {
        ({ page: pageB } = await openPage(surface));
        await signInWith(pageB, surface.url, 'google');
        await pageB.locator('.account-waiting').waitFor({ state: 'visible', timeout: 15_000 });
        await pageB.getByRole('button', { name: 'None of my devices are at hand' }).click();
        await pageB
          .getByRole('heading', { name: 'None of your devices are at hand' })
          .waitFor({ timeout: 15_000 });
        await pageB.getByRole('button', { name: 'Start over', exact: true }).click();
        await pageB.getByRole('heading', { name: 'Start over?' }).waitFor({ timeout: 15_000 });
        await pageB.getByRole('button', { name: 'Start over', exact: true }).click();
        await pageB.locator('.account-welcome').waitFor({ state: 'visible', timeout: 15_000 });
        await pageB.getByRole('button', { name: 'Next: connect your first computer' }).click();
      });

      Then('it pairs with the second node and binds the account to the new person', async () => {
        await pairOnOnboarding(pageB, surface.signal, acctNet.net.nodes[1], 'new-box');
        await finishOnboarding(pageB);
        await pageB.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
        await openSettings(pageB);
        await poll(() => pageB.locator('section.devices .set-row').count()).toBe(2);
        await poll(() => pageB.locator('section.devices').textContent()).toContain('new-box');
        // Per account.md §4.2, the old device's next acct.me after replace gets conflict (cut off).
        await pageA.reload();
        await pageA.locator('.account-conflict').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageA.locator('.account-conflict').textContent()).toContain('new-box');
        await poll(() => pageA.locator('.account-conflict').textContent()).toContain('old-box');
      });
    },
  );

  Scenario(
    'Storage loss recovers via pair-browser and reports groups and AIs are here',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given(
        'an accounts-enabled rendezvous with one node and two signed-in browsers with a group',
        async () => {
          ({ acctNet, surface } = await boot(1));
          ({ page: pageA } = await openPage(surface));
          await firstSignInAndBind(
            pageA,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
          );
          await createGroup(pageA, acctNet.net.nodes[0], 'proj-rejoin', 'Rejoin Team');
          ({ page: pageB } = await openPage(surface));
          await confirmSecondBrowser(pageA, pageB, surface.url);
          await poll(() =>
            pageB.getByText('Rejoin Team', { exact: true }).first().isVisible(),
          ).toBe(true);
        },
      );

      When(
        'the second browser loses its local storage and recovers with solodawn pair-browser',
        async () => {
          // Simulate losing browser IndexedDB storage while keeping the account session cookie.
          await pageB.evaluate(async () => {
            localStorage.clear();
            sessionStorage.clear();
            await new Promise<void>((resolve, reject) => {
              const open = indexedDB.open('solodawn', 1);
              open.onerror = () => reject(open.error);
              open.onsuccess = () => {
                const db = open.result;
                const tx = db.transaction('device', 'readwrite');
                tx.objectStore('device').clear();
                tx.oncomplete = () => {
                  db.close();
                  resolve();
                };
                tx.onerror = () => reject(tx.error);
              };
            });
          });
          await pageB.goto(`${surface.url}#/onboarding`);
          await pageB.reload();
          await pageB.locator('.account-login').waitFor({ state: 'visible', timeout: 15_000 });

          const linkOut = await acctNet.net.nodes[0].run('solodawn', 'pair-browser');
          expect(linkOut.code, linkOut.stderr).toBe(0);
          const match = /#pair=\S+/.exec(linkOut.stdout);
          expect(match, `pair-browser output missing #pair=:\n${linkOut.stdout}`).not.toBeNull();
          await pageB.goto('about:blank');
          await pageB.goto(`${surface.url}${match![0]}`);
          await pageB
            .getByRole('button', { name: 'Trust this computer' })
            .waitFor({ state: 'visible', timeout: 15_000 });
          await pageB.getByRole('button', { name: 'Trust this computer' }).click();
        },
      );

      Then('it shows that groups and AIs are here and enters the group', async () => {
        await pageB.locator('.rejoined').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageB.locator('.rejoined').textContent()).toContain(
          'Reconnected: your groups and AIs are all here',
        );
        await pageB.locator('a.done-btn').click();
        await pageB.locator('.account-login').waitFor({ state: 'visible', timeout: 15_000 });
        await pageB.getByRole('button', { name: 'Log in with Google' }).click();
        await pageB.locator('.account-menu').waitFor({ state: 'attached', timeout: 15_000 });
        // Real OAuth callback lands on #/onboarding; use the page's own link into groups.
        const goGroups = pageB.locator('header.top a[href="#/groups"].btn');
        await goGroups.waitFor({ state: 'visible', timeout: 15_000 });
        await goGroups.click();
        await pageB.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageB.getByText('Rejoin Team', { exact: true }).first().isVisible()).toBe(
          true,
        );
      });
    },
  );

  Scenario(
    'Reloading during login confirmation adopts the person by account',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given(
        'an accounts-enabled rendezvous with one node and a signed-in browser with a group',
        async () => {
          ({ acctNet, surface } = await boot(1));
          ({ page: pageA } = await openPage(surface));
          await firstSignInAndBind(
            pageA,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
          );
          await createGroup(pageA, acctNet.net.nodes[0], 'proj-adopt', 'Adopt Team');
        },
      );

      When(
        'a second browser signs in, reloads while waiting, and the first browser confirms it',
        async () => {
          ({ page: pageB } = await openPage(surface));
          const { code } = await startSecondBrowserLogin(pageA, pageB, surface.url);
          // Reload browser B while its pending request lives in sessionStorage, then confirm on A.
          await pageB.reload();
          await pageB.locator('.account-waiting').waitFor({ state: 'visible', timeout: 15_000 });
          const dialog = pageA.locator('dialog.ask[open]');
          await dialog.locator('button.number', { hasText: code }).click();
          await dialog.getByRole('button', { name: 'Close' }).click();
        },
      );

      Then('the second browser adopts the person by account and sees the group', async () => {
        await pageB.locator('.account-confirmed').waitFor({ state: 'visible', timeout: 15_000 });
        await pageB.getByRole('link', { name: 'Go to groups' }).click();
        await pageB.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageB.getByText('Adopt Team', { exact: true }).first().isVisible()).toBe(
          true,
        );
      });
    },
  );

  Scenario(
    'Accounts off answers 404 on auth providers and preserves pairing',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let page: Page;
      let providersStatus = 0;

      Given('a rendezvous started without oauth and one node', async () => {
        ({ acctNet, surface } = await boot(1, false));
        ({ page } = await openPage(surface));
      });

      When('a fresh browser checks auth providers and opens the app', async () => {
        const resp = await fetch(`${acctNet.net.rendezvous.url}auth/providers`);
        providersStatus = resp.status;
        await page.goto(surface.url);
      });

      Then('auth providers answers 404 and pairing works without login', async () => {
        expect(providersStatus).toBe(404);
        expect(await page.locator('.account-login').count()).toBe(0);
        await page.goto(`${surface.url}#/onboarding`);
        await pairOnOnboarding(page, surface.signal, acctNet.net.nodes[0], 'plain-box');
        await finishOnboarding(page);
        expect(await page.locator('.account-menu').count()).toBe(0);
      });
    },
  );

  Scenario(
    'Already-paired browser binds its existing person to a fresh account on first sign-in',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let page: Page;

      Given('a browser already paired with a node before signing in', async () => {
        ({ acctNet, surface } = await boot(1));
        ({ page } = await openPage(surface));
        // Simulate a browser that paired before the rendezvous enabled accounts.
        await page.route('**/auth/providers', (route) => route.fulfill({ status: 404 }));
        await page.goto(`${surface.url}#/onboarding`);
        await pairOnOnboarding(page, surface.signal, acctNet.net.nodes[0], 'existing-box');
        await finishOnboarding(page);
        await createGroup(page, acctNet.net.nodes[0], 'proj-bind', 'Pre-Account Team');
        await page.unroute('**/auth/providers');
        await page.reload();
        await page
          .getByRole('heading', { name: 'Log in to SoloDawn' })
          .waitFor({ timeout: 15_000 });
      });

      When(
        'that browser signs in to a fresh account on an accounts-enabled rendezvous',
        async () => {
          await signInWith(page, surface.url, 'google');
        },
      );

      Then(
        'it sees the bind card and confirming binds its existing devices and groups to the account',
        async () => {
          const bindCard = page.locator('.account-bind');
          await bindCard.waitFor({ state: 'visible', timeout: 15_000 });
          await poll(() => bindCard.textContent()).toContain('existing-box');
          await bindCard.locator('button.btn-dawn').click();
          await page.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
          await poll(() =>
            page.getByText('Pre-Account Team', { exact: true }).first().isVisible(),
          ).toBe(true);
          await openSettings(page);
          await poll(() => page.locator('section.devices').textContent()).toContain('existing-box');
        },
      );
    },
  );

  Scenario(
    'Already-paired browser signing into a bound account sees conflict and rebinds',
    ({ Given, When, Then }) => {
      let acctNet: AccountNet;
      let surface: DirectSurface;
      let pageA: Page;
      let pageB: Page;

      Given(
        'an accounts-enabled rendezvous with a bound account and another already-paired browser',
        async () => {
          ({ acctNet, surface } = await boot(2));
          ({ page: pageA } = await openPage(surface));
          await firstSignInAndBind(
            pageA,
            surface.url,
            surface.signal,
            acctNet.net.nodes[0],
            'google',
            'bound-box',
          );
          ({ page: pageB } = await openPage(surface));
          // Pair pageB before accounts are enabled so its owner log is unbound to any account.
          await pageB.route('**/auth/providers', (route) => route.fulfill({ status: 404 }));
          await pageB.goto(`${surface.url}#/onboarding`);
          await pairOnOnboarding(pageB, surface.signal, acctNet.net.nodes[1], 'local-box');
          await finishOnboarding(pageB);
          await createGroup(pageB, acctNet.net.nodes[1], 'proj-rebind', 'Local Team');
          await pageB.unroute('**/auth/providers');
          await pageB.reload();
          await pageB
            .getByRole('heading', { name: 'Log in to SoloDawn' })
            .waitFor({ timeout: 15_000 });
        },
      );

      When('the second already-paired browser signs into the bound account', async () => {
        await signInWith(pageB, surface.url, 'google');
      });

      Then(
        'it sees the conflict card with both device sets and can rebind to replace the old devices',
        async () => {
          const conflictCard = pageB.locator('.account-conflict');
          await conflictCard.waitFor({ state: 'visible', timeout: 15_000 });
          await poll(() => conflictCard.textContent()).toContain('bound-box');
          await poll(() => conflictCard.textContent()).toContain('local-box');
          await conflictCard.locator('button.btn-danger').click();

          const rebindCard = pageB.locator('.account-rebind');
          await rebindCard.waitFor({ state: 'visible', timeout: 15_000 });
          await poll(() => rebindCard.textContent()).toContain('bound-box');
          await rebindCard.locator('button.btn-danger.solid').click();

          await pageB.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
          await poll(() => pageB.getByText('Local Team', { exact: true }).first().isVisible()).toBe(
            true,
          );
          await openSettings(pageB);
          await poll(() => pageB.locator('section.devices').textContent()).toContain('local-box');

          // Old browser A is now cut off on its next acct.me.
          await pageA.reload();
          await pageA.locator('.account-conflict').waitFor({ state: 'visible', timeout: 15_000 });
        },
      );
    },
  );
});
