// End-to-end test for the rendezvous `--relay-terminal` switch over a forced TURN relay path.
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { mkdir, rm, writeFile } from 'node:fs/promises';
import { delimiter, join } from 'node:path';
import type { Browser, BrowserContext, Page } from 'playwright';
import { afterAll, beforeAll, expect, inject } from 'vitest';
import {
  createGroup,
  firstSignInAndBind,
  startAccountNet,
  startTurnRelay,
  type AccountNet,
  type TurnRelay,
} from './accounts-fixture';
import { launch, type BrowserName } from './config';
import {
  chooseFolder,
  makeFolder,
  openDirectContext,
  pickLanIPv4,
  poll,
  startSignallingProxy,
  type SignallingProxy,
} from './direct';

const engine: BrowserName = inject('browser');
const feature = await loadFeature('../features/web_accounts_relay.feature');

// Interactive fake Claude Code CLI so `takeover.start` opens a real PTY session.
const interactiveClaudeCli = `#!/bin/sh
case " $* " in
  " --version ") echo "2.1.311 (Claude Code)"; exit;;
  *" -p "*) exit 1;;
esac
echo terminal ready
while read -r line; do echo "got $line"; done
`;

describeFeature(feature, ({ Scenario, AfterEachScenario }) => {
  let browser: Browser;
  const contexts: BrowserContext[] = [];
  const proxies: SignallingProxy[] = [];
  const turns: TurnRelay[] = [];
  const nets: AccountNet[] = [];
  let cliBinDir = '';

  beforeAll(async () => {
    browser = await launch(engine);
    cliBinDir = join(inject('e2e').root, `relay-cli-${process.pid}`);
    await mkdir(cliBinDir, { recursive: true });
    await writeFile(join(cliBinDir, 'claude'), interactiveClaudeCli, { mode: 0o700 });
  });

  AfterEachScenario(async () => {
    await Promise.allSettled(contexts.splice(0).map((c) => c.close()));
    await Promise.allSettled(proxies.splice(0).map((p) => p.close()));
    await Promise.allSettled(turns.splice(0).map((t) => t.stop()));
    await Promise.allSettled(nets.splice(0).map((n) => n.stop()));
  });

  afterAll(async () => {
    await browser?.close();
    if (cliBinDir) await rm(cliBinDir, { recursive: true, force: true }).catch(() => {});
  });

  /** Boots a rendezvous with or without `--relay-terminal` behind a forced TURN relay proxy
   *  (`dropDirect`), pairs, binds, creates a group with an AI, and opens its member card. */
  async function openAiCardOverRelay(relayTerminal: boolean): Promise<Page> {
    const PATH = [cliBinDir, inject('e2e').bin, process.env.PATH].join(delimiter);
    const acctNet = await startAccountNet({ nodes: 1, relayTerminal, env: () => ({ PATH }) });
    nets.push(acctNet);

    const turnHost = engine === 'firefox' ? pickLanIPv4() : '127.0.0.1';
    const turn = await startTurnRelay(turnHost);
    turns.push(turn);

    const relayProxy = await startSignallingProxy({
      targetHttp: acctNet.net.rendezvous.url,
      targetWs: acctNet.net.rendezvous.signal,
      ice: [turn.ice],
      dropDirect: true,
    });
    proxies.push(relayProxy);

    const ctx = await openDirectContext(browser, contexts, relayProxy);
    const page = await ctx.newPage();
    await firstSignInAndBind(
      page,
      relayProxy.url,
      relayProxy.signal,
      acctNet.net.nodes[0],
      'google',
    );
    await createGroup(page, acctNet.net.nodes[0], 'proj-relay', 'Relay Team');
    await page.locator('.members button', { hasText: 'Add AI' }).click();
    const add = page.locator('dialog.dlg[open]');
    await add.locator('.choice', { hasText: 'Claude Code' }).locator('input').check();
    await chooseFolder(add, await makeFolder(acctNet.net.nodes[0].home, 'proj-relay-ai'));
    await add.locator('button.btn-primary', { hasText: 'Add AI' }).click();
    await page.locator('.member .toggle').click();

    await poll(async () => {
      const card = page.locator('.member').first();
      const hasLink = (await card.getByRole('link', { name: 'Open terminal' }).count()) > 0;
      const hasBtn = (await card.getByRole('button', { name: 'Open terminal' }).count()) > 0;
      return hasLink || hasBtn;
    }).toBe(true);
    return page;
  }

  Scenario(
    'Relay terminal is refused without the flag and allowed with --relay-terminal',
    ({ Given, When, Then }) => {
      let pageWithout: Page;
      let pageWith: Page;

      Given('a node with a fake AI member over a forced TURN relay path', () => {
        // Each When step boots its own rendezvous with the requested flag.
      });

      When('the rendezvous runs without --relay-terminal', async () => {
        pageWithout = await openAiCardOverRelay(false);
      });

      Then('opening the AI terminal over relay is refused', async () => {
        const card = pageWithout.locator('.member').first();
        // Wait for RelayHint first: it only renders once the peer path is known to be a relay
        // (unlike a disabled button alone, which also shows while offline or path is unknown).
        await card.locator('.relay-hint').waitFor({ state: 'visible', timeout: 15_000 });
        const disabledBtn = card.getByRole('button', { name: 'Open terminal' });
        await disabledBtn.waitFor({ state: 'visible', timeout: 15_000 });
        expect(await disabledBtn.isDisabled()).toBe(true);
        expect(await card.getByRole('link', { name: 'Open terminal' }).count()).toBe(0);
      });

      When('the rendezvous runs with --relay-terminal', async () => {
        pageWith = await openAiCardOverRelay(true);
      });

      Then('opening the AI terminal over relay is allowed', async () => {
        const card = pageWith.locator('.member').first();
        const link = card.getByRole('link', { name: 'Open terminal' });
        await link.waitFor({ state: 'visible', timeout: 15_000 });
        await link.click();
        await poll(() => pageWith.url().includes('terminal')).toBe(true);
        // Confirm the terminal page reports a relay connection and that takeover.start succeeded.
        await pageWith
          .locator('aside.info .st[data-st="limited"]')
          .waitFor({ state: 'visible', timeout: 15_000 });
        await pageWith.locator('.takeover.driving').waitFor({ state: 'visible', timeout: 15_000 });
        await poll(() => pageWith.locator('.xterm-rows').innerText()).toContain('terminal ready');
      });
    },
  );
});
