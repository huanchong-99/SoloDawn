import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { chromium, type Browser, type Page } from 'playwright';
import { flushSync, tick } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import { createServer, type ViteDevServer } from 'vite';
import { afterAll, beforeAll, expect, vi } from 'vitest';
import { Home, homes } from '../src/lib/groups.svelte';
import { goldens } from '../src/lib/mock';
import type { Path, Source } from '../src/lib/net.svelte';
import type { Refusal } from '../src/lib/members';
import { nodes } from '../src/lib/nodes.svelte';
import * as p from '../src/lib/proto';
import { example, owner, TestHome, user } from './home';
import { all, choose, closePage, fill, go, one, read, openPage, texts } from './page';

const feature = await loadFeature('../features/web_member.feature');

// The one scenario that needs layout runs the client in Chromium from a development server, with
// the three AIs of the demo. The page is opened before the scenarios, where a busy machine has
// more than the 5 s of a step for it.
let server: ViteDevServer;
let browser: Browser;
let page: Page;

beforeAll(async () => {
  server = await createServer({
    mode: 'development',
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'silent',
  });
  await server.listen();
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
  page = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale: 'en-US' });
  await page.addInitScript(() => localStorage.setItem('sd-guide-state', 'done'));
  await page.goto(`${server.resolvedUrls!.local[0]}?nomock#/groups`);
  // The page loads the demo itself: as a string, since Vitest rewrites an import() in a function
  // of this file.
  await page.evaluate(
    `import('/features/demo.ts').then(({ demo }) => demo())
       .then(({ ids }) => (location.hash = '#/groups/' + ids.rebuild))`,
  );
  await page.locator('#chat-side .member').nth(2).waitFor();
}, 60_000);

afterAll(async () => {
  await browser?.close();
  await server?.close();
}, 60_000);

const paths = new SvelteMap<Home, Path | undefined>();

vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => ({
      net: {
        source,
        homes,
        path: (home: Home) => (home.ctl ? paths.get(home) : undefined),
      },
      stop: () => {},
    }),
  };
});

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const workstationId = 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q';
const laptopId = 'bGFwdG9wLWRldmljZS1pZA';
const sign = async (payload: string) => ({ p: payload, k: 'this-browser', s: 'signature' });

interface HostNode {
  home: TestHome;
  store: Home;
  device: string;
  agents: p.HostInfo['agents'];
  /** The groups whose home the node knows, when not those of `host-info-answer`. */
  homes?: p.HostInfo['homes'];
  joins: p.HostJoin[];
  refuseJoin?: Refusal;
  connect(): Promise<void>;
  drop(): void;
}

function makeNode(
  name: string,
  device: string,
  agents: p.HostInfo['agents'],
  groupHome?: TestHome,
): HostNode {
  const home = new TestHome(name);
  const store = new Home({ user, sign });
  const joins: p.HostJoin[] = [];
  let drop = () => {};
  const node: HostNode = {
    home,
    store,
    device,
    agents,
    joins,
    async connect() {
      const link = store.connect();
      const connection = home.connect((frame) => link.push(frame));
      drop = () => {
        connection.close();
        link.offline();
      };
      let seq = 100;
      function writeJoinedAI(join: p.HostJoin) {
        const target = groupHome ?? home;
        const memberId = `ai-${name}-${joins.length}`;
        target.write(
          join.g,
          example('row-member-ai', {
            id: memberId,
            g: join.g,
            name: join.name,
            cli: join.agent,
            host: node.device,
            host_name: name,
            secretary: join.secretary,
            state: 'waiting',
            task: undefined,
            path: target === home ? 'local' : 'direct',
          }),
        );
        if (join.secretary) {
          target.write(
            join.g,
            example('row-group', {
              id: join.g,
              name: target.groups.get(join.g)!.name,
              secretary: memberId,
            }),
          );
        }
      }
      async function handleJoinCmd(env: p.Envelope) {
        await new Promise((later) => setTimeout(later));
        expect(env.k).toBe('this-browser');
        const join = p.decode(p.HostJoin, env.p);
        joins.push(join);
        if (node.refuseJoin) {
          return { re: (seq += 1), err: node.refuseJoin };
        }
        writeJoinedAI(join);
        return { re: (seq += 1), ok: true as const };
      }
      async function hostInfo() {
        await new Promise((later) => setTimeout(later));
        const { permissions: _permissions, ...base } = p.decode(
          p.HostInfo,
          goldens['host-info-answer'],
        );
        const { device, agents, homes = base.homes } = node;
        return { ...base, re: (seq += 1), device, name, agents, homes };
      }
      const ctl: p.Ctl = {
        request: (async (req: { t: string; env?: p.Envelope }) => {
          if (req.t === 'host.info') return hostInfo();
          if (req.t === 'host.workspaces')
            return p.decodeAnswer('host.workspaces', goldens['host-workspaces-answer']);
          if (
            req.t === 'cmd' &&
            req.env &&
            (JSON.parse(req.env.p) as { t?: string }).t === 'host.join'
          ) {
            return handleJoinCmd(req.env);
          }
          return connection.ctl.request(req as Parameters<p.Ctl['request']>[0]);
        }) as p.Ctl['request'],
      };
      const welcome = (await ctl.request({
        t: 'hello',
        v: 1,
        kind: 'browser',
        name: 'test',
        addrs: [],
      })) as p.Welcome;
      link.online(ctl, { ...welcome, device: node.device });
    },
    drop: () => drop(),
  };
  return node;
}

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let workstation: HostNode;
  let laptop: HostNode;

  async function syncNode(node: HostNode) {
    const expected = node.home.synced + node.home.groups.size;
    await node.connect();
    await vi.waitFor(() => expect(node.home.synced).toBe(expected));
    await new Promise((applied) => setTimeout(applied));
    flushSync();
  }

  async function addLaptop() {
    laptop = makeNode(
      'laptop',
      laptopId,
      [
        {
          agent: 'codex',
          cli_version: '0.164.0',
          account: 'personal',
          login_ok: true,
          driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'new' },
          models: [],
          caps: {},
          groups: [],
        },
        {
          agent: 'claude',
          cli_version: '2.1.311',
          account: 'api_key',
          login_ok: false,
          driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'new' },
          models: [],
          caps: {},
          groups: [],
        },
      ],
      workstation.home,
    );
    homes.push(laptop.store);
    await syncNode(laptop);
  }

  /** Waits for the folder picker to load, confirms "No folder chosen" + "Choose", opens the
   *  picker dialog, confirms the pre-highlighted folder, and waits for "Change". */
  async function confirmFolder(scope: Element = one('dialog')) {
    const btn = () => scope.querySelector<HTMLButtonElement>('.path-row .change')!;
    const picker = () => scope.querySelector<HTMLDialogElement>(':scope dialog[open]');
    const useBtn = () => picker()?.querySelector<HTMLButtonElement>('footer .btn-primary') ?? null;
    await vi.waitFor(() => {
      flushSync();
      expect(read(scope.querySelector('.path-row code')!)).toBe('No folder chosen');
      expect(read(btn())).toBe('Choose');
    });
    btn().click();
    flushSync();
    await vi.waitFor(() => {
      flushSync();
      expect(useBtn()?.disabled).toBe(false);
    });
    useBtn()!.click();
    flushSync();
    await vi.waitFor(() => {
      flushSync();
      expect(picker()).toBeNull();
      expect(scope.querySelector('.path-row code')!.textContent).toContain('/home/dev/');
      expect(read(btn())).toBe('Change');
    });
  }

  /** Opens "Add AI" and chooses Codex on the laptop, confirming its pre-highlighted folder. */
  async function chooseLaptopCodex() {
    one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
    flushSync();
    await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(4));
    flushSync();
    all<HTMLInputElement>('dialog .choice input')[2].click();
    flushSync();
    await confirmFolder();
  }
  const submitDialog = () =>
    one('dialog form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));

  async function submitLaptopRefusal(code: string, msg = 'refused') {
    laptop.refuseJoin = { code, msg };
    await chooseLaptopCodex();
    submitDialog();
    await vi.waitFor(() => expect(laptop.joins).toHaveLength(1));
    flushSync();
  }

  AfterEachScenario(async () => {
    await closePage();
    paths.clear();
    nodes.infos.clear();
  });

  Background(({ Given }) => {
    Given(
      'a group "Website" homed on "workstation", open in a browser of its owner in English',
      async () => {
        workstation = makeNode('workstation', workstationId, [
          {
            agent: 'claude',
            cli_version: '2.1.311',
            account: 'personal',
            login_ok: true,
            driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'new' },
            models: [],
            caps: {},
            groups: [
              {
                g: website,
                member: '1PC8WineBrUQ-apCjx7tug',
                workspace: '/home/dev/website',
                level: 2,
                state: 'working',
                queued: 0,
                watchers: [],
              },
            ],
          },
          {
            agent: 'codex',
            cli_version: '0.164.0',
            account: null,
            login_ok: false,
            driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'new' },
            models: [],
            caps: {},
            groups: [],
          },
        ]);
        workstation.home.add(website, 'Website');
        workstation.home.write(
          website,
          example('row-member-ai', {
            id: 'claude-ws',
            g: website,
            name: 'Claude Code',
            cli: 'claude',
            host: workstationId,
            host_name: 'workstation',
            state: 'working',
            task: undefined,
            path: 'local',
          }),
        );
        homes.push(workstation.store);
        await syncNode(workstation);
        paths.set(workstation.store, { kind: 'direct', rtt: 8, since: Date.now() });
        openPage(`#/groups/${website}`, 1440);
        expect(texts('.chat-head h2')).toEqual(['Website']);
      },
    );
  });

  Scenario(
    'AI member cards show secretary, working, waiting, sleeping, limited and offline states',
    ({ Given, When, Then, And }) => {
      Given(
        "the group has a secretary, a working AI on T-12, a waiting AI on T-13, Mina's AI on T-11, and a dormant AI",
        () => {
          const h = workstation.home;
          h.write(
            website,
            example('row-member-human', {
              id: 'mina',
              g: website,
              user: 'mina-user',
              name: 'Mina',
              role: 'member',
              online: true,
            }),
          );
          h.write(
            website,
            example('row-task', { id: 't12', g: website, num: 12, title: 'Fix review remarks' }),
          );
          h.write(
            website,
            example('row-task-waiting', {
              id: 't13',
              g: website,
              num: 13,
              title: 'Install deps',
              wait: { kind: 'approval', who: [user], since: Date.now() },
            }),
          );
          h.write(
            website,
            example('row-task-waiting', {
              id: 't11',
              g: website,
              num: 11,
              title: 'Update docs',
              wait: { kind: 'approval', who: ['mina-user'], since: Date.now() },
            }),
          );
          h.write(
            website,
            example('row-msg-brief-pending', {
              id: 'brief-wait',
              by: 'sec-ai',
              body: {
                ...(example('row-msg-brief-pending').body as object),
                requester: owner,
              },
            }),
          );
          h.write(
            website,
            example('row-msg-decision-pending', {
              id: 'dec-wait',
              by: 'sec-ai',
              thread: null,
              body: { question: 'Which port?', options: [], to: [user] },
            }),
          );
          const resetAt = new Date().setHours(15, 0, 0, 0);
          h.write(
            website,
            example('row-member-ai', {
              id: 'sec-ai',
              g: website,
              name: 'Secretary',
              cli: 'claude',
              secretary: true,
              state: 'waiting',
              task: undefined,
              host: workstationId,
              host_name: 'workstation',
              path: 'local',
              account: 'personal',
              usage: { window_pct: 18 },
            }),
          );
          h.write(
            website,
            example('row-member-ai', {
              id: 'claude-ws',
              g: website,
              name: 'Claude Code',
              cli: 'claude',
              secretary: false,
              state: 'working',
              task: 't12',
              host: laptopId,
              host_name: 'laptop',
              path: 'direct',
              account: 'team',
              usage: { window_pct: 62, window_resets: resetAt },
            }),
          );
          h.write(
            website,
            example('row-member-ai', {
              id: 'codex-win',
              g: website,
              name: 'Codex',
              cli: 'codex',
              secretary: false,
              state: 'waiting',
              task: 't13',
              host: 'win-id',
              host_name: 'windows',
              path: 'relay',
              account: 'personal',
              usage: {},
            }),
          );
          h.write(
            website,
            example('row-member-ai', {
              id: 'mina-ai',
              g: website,
              user: 'mina-user',
              name: 'Mina Claude',
              cli: 'claude',
              secretary: false,
              state: 'waiting',
              task: 't11',
              host: 'mina-id',
              host_name: 'laptop',
              path: 'direct',
              account: 'team',
              usage: { window_pct: 100 },
            }),
          );
          h.write(
            website,
            example('row-member-ai', {
              id: 'dormant-ai',
              g: website,
              name: 'Night Codex',
              cli: 'codex',
              secretary: false,
              state: 'dormant',
              task: undefined,
              host: 'linux-id',
              host_name: 'old-box',
              path: 'direct',
              account: 'api_key',
              usage: { turns_today: 3 },
            }),
          );
          flushSync();
        },
      );
      Then(
        'the AI section header reads "AI · 5" and places the secretary first with the secretary mark',
        () => {
          expect(texts('.members h2')[0]).toBe('AI · 5');
          expect(texts('.member h3')).toEqual([
            'Secretary',
            'Claude Code',
            'Codex',
            'Mina Claude · Mina',
            'Night Codex',
          ]);
          expect(all('.member .av-wrap').map((el) => el.classList.contains('sec'))).toEqual([
            true,
            false,
            false,
            false,
            false,
          ]);
        },
      );
      And(
        'the cards show "Waiting · 2 items waiting on you", "Working · T-12 Fix review remarks", "Waiting · T-13 waiting for your approval", "Waiting · T-11 waiting for Mina\'s approval" and "Sleeping · wakes when @mentioned"',
        () => {
          expect(texts('.member p.st')).toEqual([
            'Waiting · 2 items waiting on you',
            'Working · T-12 Fix review remarks',
            'Waiting · T-13 waiting for your approval',
            "Waiting · T-11 waiting for Mina's approval",
            'Sleeping · wakes when @mentioned',
          ]);
          expect(all('.member p.st').map((el) => el.dataset.st)).toEqual([
            'needyou',
            'working',
            'needyou',
            'waiting',
            'sleeping',
          ]);
        },
      );
      And(
        'the computers read "workstation · group home", "laptop · direct" and "windows · relayed, limited"',
        () => {
          const computers = all('.member .kv').map((dl) =>
            dl.querySelectorAll('dd')[0].textContent!.replace(/\s+/g, ' ').trim(),
          );
          expect(computers).toEqual([
            'workstation · group home',
            'laptop · direct',
            'windows · relayed, limited',
            'laptop · direct',
            'old-box · direct',
          ]);
        },
      );
      And(
        'the accounts read "Personal subscription · takes orders from owner", "Team plan · takes orders from owner" and "API key"',
        () => {
          const accounts = all('.member .kv').map((dl) =>
            dl.querySelectorAll('dd')[2].textContent!.replace(/\s+/g, ' ').trim(),
          );
          expect(accounts).toEqual([
            'Personal subscription · takes orders from owner',
            'Team plan · takes orders from owner',
            'Personal subscription · takes orders from owner',
            'Team plan · takes orders from owner',
            'API key',
          ]);
        },
      );
      And(
        'owned AI cards link to "Open terminal" when direct and disable "Open terminal" when relayed or offline, while Mina\'s AI shows none',
        async () => {
          const winBox = makeNode(
            'windows',
            'win-id',
            [
              {
                agent: 'codex',
                cli_version: '0.164.0',
                account: 'team',
                login_ok: true,
                driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'resume' },
                models: [],
                caps: {},
                groups: [],
              },
            ],
            workstation.home,
          );
          homes.push(winBox.store);
          await syncNode(winBox);
          paths.set(winBox.store, { kind: 'relay', rtt: 120, since: Date.now() });
          flushSync();

          const cards = all('.member');
          expect(cards[0].querySelector('.card-foot a')!.getAttribute('href')).toBe(
            `#/terminal/${website}/sec-ai`,
          );
          expect(cards[1].querySelector<HTMLButtonElement>('.card-foot button')!.disabled).toBe(
            true,
          );
          expect(cards[1].querySelector('.card-foot .hint')!.textContent).toBe('Computer offline');
          expect(cards[2].querySelector<HTMLButtonElement>('.card-foot button')!.disabled).toBe(
            true,
          );
          expect(cards[2].querySelector('.card-foot .hint')!.textContent).toBe('Direct link only');
          expect(read(cards[3].querySelector('.card-foot')!)).toBe('Remove AI');
          expect(cards[4].querySelector<HTMLButtonElement>('.card-foot button')!.disabled).toBe(
            true,
          );
        },
      );
      And('the cards show a window usage bar where reported', () => {
        expect(all('.member').map((card) => Boolean(card.querySelector('.meter')))).toEqual([
          true,
          true,
          false,
          true,
          false,
        ]);
        expect(texts('.member .meter span')).toEqual(['Quota used', 'Quota used', 'Quota used']);
        expect(texts('.member .meter b')).toEqual(['18%', '62%', '100%']);
        expect(all('.member .meter').map((m) => m.getAttribute('style'))).toEqual([
          '--v: 18%;',
          '--v: 62%;',
          '--v: 100%;',
        ]);
        expect(all('.member .meter').map((m) => m.dataset.tone)).toEqual([
          undefined,
          undefined,
          'danger',
        ]);
        expect(texts('.member .meter small')).toEqual(['Resets 15:00']);
      });
      When('the dormant AI wakes to work and two other AIs go offline and hit a limit', () => {
        const h = workstation.home;
        h.write(
          website,
          example('row-member-ai', {
            id: 'claude-ws',
            g: website,
            name: 'Claude Code',
            cli: 'claude',
            state: 'limited',
            task: undefined,
          }),
        );
        h.write(
          website,
          example('row-member-ai', {
            id: 'codex-win',
            g: website,
            name: 'Codex',
            cli: 'codex',
            state: 'offline',
            task: undefined,
            host_name: 'windows',
            path: 'relay',
          }),
        );
        h.write(
          website,
          example('row-member-ai', {
            id: 'dormant-ai',
            g: website,
            name: 'Night Codex',
            cli: 'codex',
            state: 'working',
            task: undefined,
          }),
        );
        flushSync();
      });
      Then(
        'those cards update to "Working", "Offline" on a computer that is still reached, reading "windows · relayed, limited", and "Limited"',
        () => {
          expect(texts('.member p.st')).toEqual([
            'Waiting · 2 items waiting on you',
            'Limited',
            'Offline',
            "Waiting · T-11 waiting for Mina's approval",
            'Working',
          ]);
          expect(all('.member p.st').map((el) => el.dataset.st)).toEqual([
            'needyou',
            'limited',
            'offline',
            'waiting',
            'working',
          ]);
          const codexComputer = all('.member .kv')[2]
            .querySelectorAll('dd')[0]
            .textContent!.replace(/\s+/g, ' ')
            .trim();
          expect(codexComputer).toBe('windows · relayed, limited');
        },
      );
    },
  );

  const card = (name: string) =>
    all('.member').find((each) => read(each.querySelector('h3')!) === name)!;
  const toggle = (name: string) => card(name).querySelector<HTMLButtonElement>('.toggle')!;
  const inside = (name: string) => card(name).querySelector<HTMLElement>('.inside')!;
  const sum = (name: string) => read(card(name).querySelector('.sum')!);
  const ai = (id: string, name: string, cli: string, changes: object) =>
    workstation.home.write(
      website,
      example('row-member-ai', {
        id,
        g: website,
        name,
        cli,
        host: workstationId,
        host_name: 'workstation',
        task: undefined,
        path: 'local',
        ...changes,
      }),
    );

  Scenario('An AI card is its summary until its owner opens it', ({ Given, When, Then, And }) => {
    Given(
      'the group has "Claude Code" on the model "Opus" with 18 percent of its quota used, "Night Codex" on "gpt-5.4" with 3 turns today, and "Codex" on the default model of its CLI',
      async () => {
        await vi.waitFor(() => expect(nodes.infos.get(workstation.store)).toBeDefined());
        const info = nodes.infos.get(workstation.store)!;
        const opus = { model: 'opus', name: 'Opus', efforts: [], tier: 'strong' };
        nodes.infos.set(workstation.store, {
          ...info,
          agents: info.agents.map((agent) =>
            agent.agent === 'claude' ? { ...agent, models: [opus] } : agent,
          ),
        });
        ai('claude-ws', 'Claude Code', 'claude', { model: 'opus', usage: { window_pct: 18 } });
        ai('night', 'Night Codex', 'codex', {
          model: 'gpt-5.4',
          usage: { turns_today: 3 },
          last_seen: Date.now(),
        });
        ai('codex-ws', 'Codex', 'codex', { model: '', usage: {} });
        flushSync();
      },
    );
    Then(
      'each card has a button named for its details that is not expanded and controls details that are hidden',
      () => {
        for (const name of ['Claude Code', 'Night Codex', 'Codex']) {
          const button = toggle(name);
          expect(button.type).toBe('button');
          expect(button.getAttribute('aria-label')).toBe(`Details of ${name}`);
          expect(button.getAttribute('aria-expanded')).toBe('false');
          expect(button.getAttribute('aria-controls')).toBe(inside(name).id);
          expect(inside(name).hidden).toBe(true);
          expect(inside(name).querySelector('.kv')).not.toBeNull();
        }
      },
    );
    And(
      'the summaries read "Opus" with "Quota used 18%", "Codex · gpt-5.4" with "Turns today: 3" (the whole "All Codex turns today 3" as its title), and "CLI default model"',
      () => {
        // The CLI is left out where the AI's name says it; the CLI's default model is named so.
        // Turns are counted for the CLI on its computer: the title names the CLI, the details too.
        expect(sum('Claude Code')).toBe('Opus Quota used 18%');
        expect(sum('Night Codex')).toBe('Codex · gpt-5.4 Turns today: 3');
        expect(sum('Codex')).toBe('CLI default model');
        expect(card('Night Codex').querySelector('.sum .use')!.getAttribute('title')).toBe(
          'All Codex turns today 3',
        );
        expect(all('.member .sum').map((each) => each.closest('[hidden]'))).toEqual([
          null,
          null,
          null,
        ]);
        expect(all('.member .use i').map((track) => track.getAttribute('style'))).toEqual([
          '--v: 0.18;',
        ]);
      },
    );
    When('the owner presses "Details of Claude Code"', async () => {
      toggle('Claude Code').click();
      await tick();
    });
    Then(
      'the details of "Claude Code" are shown, its button is expanded and its summary leaves the quota to the details, and "Night Codex" stays closed',
      () => {
        expect(inside('Claude Code').hidden).toBe(false);
        expect(toggle('Claude Code').getAttribute('aria-expanded')).toBe('true');
        expect(sum('Claude Code')).toBe('Opus');
        expect(read(inside('Claude Code').querySelector('[role=meter]')!)).toBe('Quota used18%');
        expect(inside('Night Codex').hidden).toBe(true);
        expect(toggle('Night Codex').getAttribute('aria-expanded')).toBe('false');
        expect(sum('Night Codex')).toBe('Codex · gpt-5.4 Turns today: 3');
      },
    );
    When('the owner presses "Details of Claude Code" again', async () => {
      toggle('Claude Code').click();
      await tick();
    });
    Then(
      'the details of "Claude Code" are hidden, its button is not expanded and its summary shows the quota again',
      () => {
        expect(inside('Claude Code').hidden).toBe(true);
        expect(toggle('Claude Code').getAttribute('aria-expanded')).toBe('false');
        expect(sum('Claude Code')).toBe('Opus Quota used 18%');
      },
    );
  });

  Scenario(
    'The card of an AI that its owner drives is open, for the hand-back',
    ({ Given, When, Then, And }) => {
      Given('the owner drives "Claude Code", and Mina drives "Mina Claude"', () => {
        workstation.home.write(
          website,
          example('row-member-human', { id: 'mina', g: website, user: 'mina-user', name: 'Mina' }),
        );
        ai('claude-ws', 'Claude Code', 'claude', { state: 'takeover' });
        ai('mina-ai', 'Mina Claude', 'claude', { user: 'mina-user', state: 'takeover' });
        flushSync();
      });
      Then(
        'the card of "Claude Code" is open without a press, with "Hand back" and "Messages to it are queued until you hand back"',
        () => {
          expect(inside('Claude Code').hidden).toBe(false);
          expect(toggle('Claude Code').getAttribute('aria-expanded')).toBe('true');
          const foot = inside('Claude Code').querySelector('.card-foot')!;
          expect(read(foot.querySelector('button')!)).toBe('Hand back');
          expect(read(foot.querySelector('.hint')!)).toBe(
            'Messages to it are queued until you hand back',
          );
        },
      );
      And('the card of "Mina Claude", which is not the owner\'s, is closed', () => {
        expect(inside('Mina Claude · Mina').hidden).toBe(true);
        expect(toggle('Mina Claude · Mina').getAttribute('aria-expanded')).toBe('false');
      });
      When('the owner presses "Details of Claude Code"', async () => {
        toggle('Claude Code').click();
        await tick();
      });
      Then('the card of "Claude Code" is closed, and stays closed while the owner drives', () => {
        expect(inside('Claude Code').hidden).toBe(true);
        expect(toggle('Claude Code').getAttribute('aria-expanded')).toBe('false');
        ai('claude-ws', 'Claude Code', 'claude', { state: 'takeover', since: Date.now() });
        flushSync();
        expect(inside('Claude Code').hidden).toBe(true);
      });
    },
  );

  Scenario('A closed card says what needs its owner', ({ Given, Then, And }) => {
    Given(
      '"Codex" of "workstation" is limited with its sign-in expired, and "Claude Code" is limited with all of its quota used',
      async () => {
        await vi.waitFor(() => expect(nodes.infos.get(workstation.store)).toBeDefined());
        ai('claude-ws', 'Claude Code', 'claude', { state: 'limited', usage: { window_pct: 100 } });
        ai('codex-ws', 'Codex', 'codex', { state: 'limited', usage: {} });
        flushSync();
      },
    );
    Then('both cards are closed', () => {
      expect(all('.member .inside').map((each) => each.hidden)).toEqual([true, true]);
    });
    And(
      'the card of "Codex" reads "Limited · no working sign-in or API key" and shows "Codex has no working sign-in or API key." with the button "Done — check"',
      () => {
        const note = card('Codex').querySelector('.note[data-tone="danger"]')!;
        expect(read(card('Codex').querySelector('p.st')!)).toBe(
          'Limited · no working sign-in or API key',
        );
        expect(read(note)).toContain('Codex has no working sign-in or API key.');
        expect(read(note.querySelector('button')!)).toBe('Done — check');
        expect(note.closest('[hidden]')).toBeNull();
      },
    );
    And(
      'the card of "Claude Code" reads "Limited" and its summary shows "100%" in the danger tone',
      () => {
        const use = card('Claude Code').querySelector<HTMLElement>('.sum .use')!;
        expect(read(card('Claude Code').querySelector('p.st')!)).toBe('Limited');
        expect(read(use)).toBe('Quota used 100%');
        expect(use.dataset.tone).toBe('danger');
        expect(card('Claude Code').querySelector('.note')).toBeNull();
      },
    );
  });

  Scenario("The head of the AI section leads to the group's details", ({ When, Then }) => {
    const scrolled: unknown[] = [];
    const landed: unknown[][] = [];
    Then('the head of the AI section offers "Group details" and then "Add AI"', () => {
      expect(texts('.members .head button')).toEqual(['Group details', 'Add AI']);
    });
    When(
      'the group\'s details lie 448 px under the top of the side panel and the owner presses "Group details"',
      () => {
        // The test DOM lays nothing out and reads no stylesheet: the places and the two tokens
        // are given to it.
        const at = (top: number) => () => ({ top }) as DOMRect;
        one('.members').style.setProperty('--dur-4', '500ms');
        one('.members').style.setProperty('--ease-in', 'cubic-bezier(0.4, 0, 1, 1)');
        one('#chat-side').getBoundingClientRect = at(52);
        one('.group-details').getBoundingClientRect = at(500);
        one('#chat-side').scrollBy = (how?: unknown) => void scrolled.push(how);
        one('.group-details').animate = (...how) => landed.push(how) as never;
        one<HTMLButtonElement>('.members .jump').click();
      },
    );
    Then(
      "the side panel scrolls down by 448 px, smoothly, focus is on the group's details and a tint fades away over them",
      () => {
        expect(scrolled).toEqual([{ top: 448, behavior: 'smooth' }]);
        expect(one('.group-details').tabIndex).toBe(-1);
        expect(document.activeElement).toBe(one('.group-details'));
        expect(landed).toEqual([
          [
            { opacity: [1, 0] },
            { duration: 500, easing: 'cubic-bezier(0.4, 0, 1, 1)', pseudoElement: '::before' },
          ],
        ]);
      },
    );
  });

  Scenario(
    'In a browser a card opens in place, from the keyboard too, and nothing moves under reduced motion',
    ({ Given, When, Then, And }) => {
      type Moved = { how: string; part: number; from: number; ms?: number };
      type Recorded = { moved: Moved[]; scrolls: string[]; tops: number[] };
      const recorded = () =>
        page.evaluate(() => {
          const { moved, scrolls, tops } = window as unknown as Recorded;
          return { moved, scrolls, tops };
        });
      /** The label of the button that has focus, whether it is expanded, and whether focus is
       *  inside the details of the first card. */
      const focus = () =>
        page.evaluate(() => {
          const at = document.activeElement!;
          const first = document.querySelector('#chat-side .member .inside')!;
          return [
            at.getAttribute('aria-label'),
            at.getAttribute('aria-expanded'),
            first.contains(at),
          ];
        });
      /** What is animated has come to rest; the dot of an AI at work goes on. */
      const rest = () =>
        page.evaluate(() =>
          Promise.all(
            document
              .getAnimations()
              .filter((each) => each.effect?.getComputedTiming().endTime !== Infinity)
              .map((each) => each.finished.catch(() => undefined)),
          ),
        );

      Given('the client runs in Chromium at 1440 by 900 px with a group of three AIs', async () => {
        expect(await page.locator('#chat-side .member').count()).toBe(3);
        // What script animates and scrolls, and the CSS animations that start in the panel,
        // are written down as they happen: a slide is over in a third of a second.
        await page.evaluate(() => {
          const record = window as unknown as Recorded;
          const parts = () => [
            ...document.querySelectorAll('#chat-side .members > *, #chat-side > *'),
          ];
          record.moved = [];
          record.scrolls = [];
          record.tops = [];
          const { animate } = Element.prototype;
          const scrollBy = Element.prototype.scrollBy as (options: ScrollToOptions) => void;
          Element.prototype.animate = function (keyframes, options) {
            const animation = animate.call(this, keyframes, options);
            record.moved.push({
              how: Object.keys(keyframes!).join(),
              part: parts().indexOf(this),
              from: this.getBoundingClientRect().top,
              ms: (options as KeyframeAnimationOptions).duration as number,
            });
            return animation;
          };
          Element.prototype.scrollBy = function (this: Element, options: ScrollToOptions) {
            record.scrolls.push(options.behavior!);
            scrollBy.call(this, options);
          } as Element['scrollBy'];
          const side = document.querySelector('#chat-side')!;
          side.addEventListener('animationstart', (event) => {
            if (!(event.target as Element).closest('.inside')) return;
            record.moved.push({ how: (event as AnimationEvent).animationName, part: -1, from: 0 });
          });
          side.addEventListener(
            'keydown',
            () => (record.tops = parts().map((part) => part.getBoundingClientRect().top)),
            true,
          );
        });
      });
      Then(
        "the three cards are closed and the heading of the group's details is in view without scrolling",
        async () => {
          const seen = await page.evaluate(() => ({
            expanded: [...document.querySelectorAll('#chat-side .toggle')].map((each) =>
              each.getAttribute('aria-expanded'),
            ),
            heading: document.querySelector('.group-details h2')!.getBoundingClientRect().bottom,
            scrolled: document.querySelector('#chat-side')!.scrollTop,
            height: innerHeight,
          }));
          expect(seen.expanded).toEqual(['false', 'false', 'false']);
          expect(seen.scrolled).toBe(0);
          expect(seen.heading).toBeLessThan(seen.height);
        },
      );
      When(
        'the owner tabs from "Add AI" to the way to the first AI\'s work and the card\'s button and presses Enter',
        async () => {
          await page.locator('[data-guide="add-ai"]').focus();
          await page.keyboard.press('Tab');
          expect((await focus())[0]).toBe('Watch 秘书 live');
          await page.keyboard.press('Tab');
          expect(await focus()).toEqual(['Details of 秘书', 'false', false]);
          await page.keyboard.press('Enter');
        },
      );
      Then(
        'the first card is open, and each part under it starts where it was and slides to its place by transform alone',
        async () => {
          await expect.poll(focus).toEqual(['Details of 秘书', 'true', false]);
          const { moved, tops } = await recorded();
          const slides = moved.filter((each) => each.part >= 0);
          // The two cards under it and the head of the people, their list, and the sections
          // after the panel: at least the group's details.
          expect(slides.length).toBeGreaterThanOrEqual(5);
          for (const slide of slides) {
            expect(slide.how).toBe('transform');
            expect(slide.ms).toBe(320);
            expect(slide.from).toBeCloseTo(tops[slide.part], 0);
          }
          // Its own three parts come in with the one keyframe animation of the card, the last
          // of them after a wait.
          const parts = async () =>
            (await recorded()).moved.filter((each) => each.part < 0).map((each) => each.how);
          await expect.poll(parts).toHaveLength(3);
          for (const name of await parts()) expect(name).toMatch(/unfold$/);
        },
      );
      And('the next Tab stop is inside the open card', async () => {
        await page.keyboard.press('Tab');
        expect((await focus())[2]).toBe(true);
      });
      When("the owner goes back to the first card's button and presses Space", async () => {
        await rest();
        await page.keyboard.press('Shift+Tab');
        expect(await focus()).toEqual(['Details of 秘书', 'true', false]);
        await page.evaluate(() => ((window as unknown as Recorded).moved = []));
        await page.keyboard.press('Space');
      });
      Then(
        "the first card is closed, the parts under it slide up as what leaves does, and after the way to its work the next Tab stop is the second card's button",
        async () => {
          await expect.poll(focus).toEqual(['Details of 秘书', 'false', false]);
          const { moved } = await recorded();
          expect(moved.length).toBeGreaterThanOrEqual(5);
          for (const slide of moved) expect([slide.how, slide.ms]).toEqual(['transform', 140]);
          await page.keyboard.press('Tab');
          await page.keyboard.press('Tab');
          expect(await focus()).toEqual(['Details of Claude Code', 'false', false]);
        },
      );
      When(
        'the system asks for reduced motion and the owner presses the first card\'s button and "Group details"',
        async () => {
          await rest();
          await page.emulateMedia({ reducedMotion: 'reduce' });
          await page.evaluate(() => ((window as unknown as Recorded).moved = []));
          await page.locator('#chat-side .toggle').first().click();
          await page.locator('#chat-side .jump').click();
        },
      );
      Then(
        "the first card is open, nothing was animated, the side panel scrolled at once and focus is on the group's details",
        async () => {
          const open = page.locator('#chat-side .toggle').first();
          expect(await open.getAttribute('aria-expanded')).toBe('true');
          const { moved, scrolls } = await recorded();
          expect(moved).toEqual([]);
          expect(scrolls).toEqual(['instant']);
          expect(await page.evaluate(() => document.activeElement!.className)).toContain(
            'group-details',
          );
        },
      );
      And("the next Tab stop is inside the group's details", async () => {
        await page.keyboard.press('Tab');
        expect(
          await page.evaluate(() => {
            const details = document.querySelector('.group-details')!;
            return details !== document.activeElement && details.contains(document.activeElement);
          }),
        ).toBe(true);
      });
      And(
        'at 1920, 1440, 820 and 375 px no part of the side panel reaches past its edges',
        async () => {
          for (const width of [1920, 1440, 820, 375]) {
            await page.setViewportSize({ width, height: 900 });
            if (width === 820) await page.locator('.side-open').click();
            await rest();
            const past = await page.evaluate(() => {
              const side = document.querySelector('#chat-side')!;
              const box = side.getBoundingClientRect();
              const wide = [...side.querySelectorAll('*')].filter((each) => {
                const { left, right, width, height } = each.getBoundingClientRect();
                return width * height && (left < box.left - 0.5 || right > box.right + 0.5);
              });
              return {
                wide: wide.map((each) => `${each.tagName}.${each.className}`),
                scrolls: side.scrollWidth > side.clientWidth,
                shown: box.width > 0 && box.right <= innerWidth,
              };
            });
            expect(past, `${width} px`).toEqual({ wide: [], scrolls: false, shown: true });
          }
        },
      );
    },
  );

  Scenario(
    'The people list shows names and roles, and nothing about being online',
    ({ Given, Then, And }) => {
      Given('the group also has "Mina" as an admin and "Sam" as a member', () => {
        workstation.home.write(
          website,
          example('row-member-human', {
            id: 'mina',
            g: website,
            user: 'mina-user',
            name: 'Mina',
            role: 'admin',
          }),
        );
        workstation.home.write(
          website,
          example('row-member-human', {
            id: 'sam',
            g: website,
            user: 'sam-user',
            name: 'Sam',
            role: 'member',
          }),
        );
        flushSync();
      });
      Then('the people section reads "People · 3"', () => {
        expect(texts('.members h2')[1]).toBe('People · 3');
      });
      And(
        'the people list shows "Alex · You · Owner", "Mina · Admin" and "Sam" with no state',
        () => {
          expect(texts('.people .person > .grow')).toEqual([
            'Alex · You · Owner',
            'Mina · Admin',
            'Sam',
          ]);
          expect(all('.people .st')).toEqual([]);
        },
      );
    },
  );

  Scenario(
    'Below 1024 px the member panel opens and closes from the chat header',
    ({ Given, When, Then }) => {
      Given('the chat is reopened on a screen 820 px wide', async () => {
        await closePage();
        workstation = makeNode('workstation', workstationId, [
          {
            agent: 'codex',
            cli_version: '0.164.0',
            account: 'personal',
            login_ok: true,
            driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'new' },
            models: [],
            caps: {},
            groups: [],
          },
        ]);
        workstation.home.add(website, 'Website');
        homes.push(workstation.store);
        await syncNode(workstation);
        openPage(`#/groups/${website}`, 820);
      });
      When('the owner opens "People and details"', async () => {
        one<HTMLButtonElement>('.side-open').click();
        await tick();
        flushSync();
      });
      Then('the side panel is open with the member list and the chat behind it is inert', () => {
        expect(one('#chat-side').classList.contains('open')).toBe(true);
        expect(one('.talk').hasAttribute('inert')).toBe(true);
        expect(texts('#chat-side .people .person > .grow')).toEqual(['Alex · You · Owner']);
      });
      When('the owner opens "Add AI" and presses Escape in the dialog', async () => {
        one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
        flushSync();
        const dlg = one<HTMLDialogElement>('.members ~ dialog, #chat-side dialog');
        expect(dlg.open).toBe(true);
        const input = dlg.querySelector('input[type=text], input:not([type])')!;
        input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
        dlg.close();
        await tick();
        flushSync();
      });
      Then('the dialog closes and the side panel stays open', () => {
        expect(all('#chat-side dialog')).toEqual([]);
        expect(one('#chat-side').classList.contains('open')).toBe(true);
      });
      When('the owner presses "Close the panel"', async () => {
        one<HTMLButtonElement>('.side-close').click();
        await tick();
        flushSync();
      });
      Then('the side panel closes and focus returns to "People and details"', () => {
        expect(one('#chat-side').classList.contains('open')).toBe(false);
        expect(document.activeElement).toBe(one('.side-open'));
      });
    },
  );

  Scenario(
    'Adding an AI reads connected computers, suggests a free name and sends host.join',
    ({ Given, When, Then, And }) => {
      Given(
        'the group has no secretary yet and a second computer "laptop" is connected',
        async () => {
          const groupWithoutSec = { ...example('row-group', { id: website, name: 'Website' }) };
          delete (groupWithoutSec as { secretary?: string }).secretary;
          workstation.home.write(website, groupWithoutSec);
          await addLaptop();
        },
      );
      When('the owner opens "Add AI"', async () => {
        nodes.infos.clear();
        one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
        flushSync();
        expect(one('#chat-side dialog .hint').getAttribute('role')).toBe('status');
        expect(texts('#chat-side dialog .hint')).toEqual(['Reading your computers…']);
        await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(4));
        flushSync();
      });
      Then(
        '"Claude Code · workstation" says "In this group · adds another member" and is selectable again and "Codex · workstation" is disabled as "Choose an account type on the Computers page first"',
        () => {
          const labels = texts('dialog .choice b');
          const subs = texts('dialog .choice .sub');
          const radios = all<HTMLInputElement>('dialog .choice input');
          expect(labels).toEqual([
            'Claude Code · workstation',
            'Codex · workstation',
            'Codex · laptop',
            'Claude Code · laptop',
          ]);
          expect(subs[0]).toBe('In this group · adds another member');
          expect(subs[1]).toBe('Choose an account type on the Computers page first');
          expect(radios.map((r) => r.disabled)).toEqual([false, true, false, false]);
        },
      );
      And(
        '"Claude Code · workstation" is initially chosen with name "Claude Code 2" and the owner chooses "Codex · laptop"',
        async () => {
          const radios = all<HTMLInputElement>('dialog .choice input');
          const nameInput = one<HTMLInputElement>('dialog input[required]');
          expect(radios.map((r) => r.checked)).toEqual([true, false, false, false]);
          expect(nameInput.value).toBe('Claude Code 2');
          radios[2].click();
          flushSync();
          expect(texts('dialog .choice .sub')[3]).toBe('API key · Not signed in');
          expect(nameInput.value).toBe('Codex');
          radios[3].click();
          flushSync();
          expect(nameInput.value).toBe('Claude Code 2');
          radios[2].click();
          flushSync();
          expect(nameInput.value).toBe('Codex');

          // Reopening shows cached candidates immediately while refreshing host.info in the background.
          one<HTMLButtonElement>('dialog .btn-ghost').click();
          await tick();
          flushSync();
          laptop.agents = [laptop.agents[0], { ...laptop.agents[1], login_ok: true }];
          one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
          flushSync();
          expect(all('dialog .choice')).toHaveLength(4);
          expect(texts('dialog .choice .sub')[3]).toBe('API key · Not signed in');
          await vi.waitFor(() => {
            flushSync();
            expect(texts('dialog .choice .sub')[3]).toBe('API key');
          });
          expect(one<HTMLInputElement>('dialog input[required]').value).toBe('Claude Code 2');
          all<HTMLInputElement>('dialog .choice input')[2].click();
          flushSync();
          expect(one<HTMLInputElement>('dialog input[required]').value).toBe('Codex');
          await confirmFolder();
        },
      );
      When(
        'the owner sets the work share to "Less", toggles "Make this AI the group\'s secretary" on and off, then checks it and names the AI "Lead Secretary"',
        () => {
          // Turn off following defaults so the custom work-share control is shown.
          one<HTMLButtonElement>('dialog [role="switch"]').click();
          flushSync();
          const secCheck = one<HTMLInputElement>('dialog .check input');
          const nameInput = one<HTMLInputElement>('dialog input[required]');
          shareSeen.length = 0;
          one<HTMLInputElement>('dialog .tiers input[value="light"]').click();
          flushSync();
          shareSeen.push(dialogShare());
          secCheck.click();
          flushSync();
          shareSeen.push(dialogShare());
          expect(nameInput.value).toBe('Secretary');
          secCheck.click();
          flushSync();
          shareSeen.push(dialogShare());
          expect(nameInput.value).toBe('Codex');
          secCheck.click();
          flushSync();
          shareSeen.push(dialogShare());
          expect(nameInput.value).toBe('Secretary');
          fill(nameInput, '  Lead Secretary  ');
          flushSync();
        },
      );
      Then(
        'the work share is offered only while the AI is not the secretary, and keeps "Less"',
        () => expect(shareSeen).toEqual([['light'], [], ['light'], []]),
      );
      When('the owner submits the add-AI dialog', async () => {
        one('dialog form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
        await vi.waitFor(() => expect(laptop.joins).toHaveLength(1));
        await new Promise((later) => setTimeout(later, 5));
        flushSync();
      });
      Then(
        '"laptop" receives a signed "host.join" for "codex" named "Lead Secretary" with secretary true and the work share kept',
        () => {
          expect(laptop.joins[0]).toEqual({
            t: 'host.join',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
            ts: expect.any(Number),
            to: laptopId,
            g: website,
            home: workstationId,
            agent: 'codex',
            name: 'Lead Secretary',
            secretary: true,
            workspace: '/home/dev/website',
            model: '',
            effort: '',
            tier: 'light',
            skills: '',
          });
          expect(workstation.joins).toEqual([]);
        },
      );
      And('the dialog closes and the new AI card "Lead Secretary" appears in the panel', () => {
        expect(all('#chat-side dialog')).toEqual([]);
        expect(texts('.member h3')).toEqual(['Lead Secretary', 'Claude Code']);
        expect(texts('.members h2')[0]).toBe('AI · 2');
      });
    },
  );

  const docs = 'ZG9jcy1ncm91cC0wMDAwMQ';
  /** An entry of `host.info` for an AI of group `g` in `workspace`. */
  const working = (g: string, member: string, workspace: string) => ({
    g,
    member,
    workspace,
    level: 2,
    state: 'waiting' as const,
    queued: 0,
    watchers: [],
  });
  const folderRows = () =>
    all('dialog dialog .pick-row').map((row) => ({
      path: read(row.querySelector('code')!),
      said: read(row.querySelector('small')!),
      disabled: row.querySelector('input')!.disabled,
      chosen: row.querySelector('input')!.checked,
    }));

  const aiRows = () => all('dialog div.ai');
  const shareSeen: string[][] = [];
  /** The checked work share of the add-AI dialog, none while it offers no chooser. */
  const dialogShare = () =>
    all<HTMLInputElement>('dialog .tiers input:checked').map((input) => input.value);
  const codexAI = () => aiRow('Codex', 'laptop').closest('.ai')!;
  /** The checked work share of each ticked AI, none for one that offers no chooser. */
  const shares = () =>
    all('dialog div.ai.on').map((row) =>
      [...row.querySelectorAll<HTMLInputElement>('.tiers input:checked')].map((i) => i.value),
    );
  const aiRow = (name: string, computer: string) =>
    aiRows().find(
      (row) =>
        read(row.querySelector('b')!) === name &&
        read(row.querySelector('small')!).startsWith(computer),
    )!;
  const peopleRows = () => all('dialog .part:first-of-type .pick-row');
  /** Another person of the group "Website", whom the create dialog offers. */
  async function addPerson(id: string, name: string) {
    workstation.home.write(
      website,
      example('row-member-human', { id, g: website, user: `${id}-user`, name }),
    );
    await new Promise((applied) => setTimeout(applied));
    flushSync();
  }
  async function openNewGroup(rows = 2) {
    go('#/groups');
    one<HTMLButtonElement>('.head .btn').click();
    flushSync();
    await vi.waitFor(() => expect(aiRows()).toHaveLength(rows));
  }
  /** Ticks "Claude Code" on the workstation and confirms its pre-highlighted folder. */
  async function tickWorkstationClaude() {
    const row = aiRow('Claude Code', 'workstation');
    row.querySelector('input')!.click();
    flushSync();
    await confirmFolder(row);
  }
  /** Names the group and the owner, and submits the dialog. */
  function createAs(group: string, member: string) {
    const [name, who] = all<HTMLInputElement>('dialog .two input');
    fill(name, group);
    fill(who, member);
    submitDialog();
  }
  const sentCommands = () =>
    workstation.home.asked
      .filter((req) => req.t === 'cmd')
      .map((req) => JSON.parse((req.env as p.Envelope).p));

  Scenario(
    'The folder list says which AI of the group has a folder, and a folder of another group cannot be chosen',
    ({ Given, When, Then }) => {
      function expectSharedWebsiteFolder() {
        const btn = one<HTMLButtonElement>('dialog .path-row .change');
        expect(read(one('dialog .path-row code'))).toBe('/home/dev/website');
        expect(read(btn)).toBe('Change');
        expect(btn.getAttribute('aria-label')).toBe('Change the folder of Claude Code 2');
        expect(one<HTMLButtonElement>('dialog footer .btn-primary').disabled).toBe(false);
        expect(texts('dialog .folder .hint')).toEqual([
          'Shared with Claude Code: the folder takes one task at a time.',
        ]);
      }

      Given(
        'on "workstation" Claude Code of this group works in "/home/dev/website" and an AI of the group "Docs" in "/home/dev/notes"',
        () => {
          workstation.agents[0].groups = [
            working(website, 'claude-ws', '/home/dev/website'),
            working(docs, 'docs-ai', '/home/dev/notes'),
          ];
          workstation.homes = [
            { g: website, home: workstationId, name: 'Website' },
            { g: docs, home: workstationId, name: 'Docs' },
          ];
        },
      );
      When('the owner opens "Add AI" with "Claude Code · workstation" chosen', async () => {
        one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
        flushSync();
        await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(2));
        await vi.waitFor(() => {
          flushSync();
          expect(read(one('dialog .path-row code'))).toBe('/home/dev/website');
        });
      });
      Then(
        'the folder shows "/home/dev/website" with "Change", "Add AI" is enabled, and the dialog says the folder is shared with Claude Code and takes one task at a time',
        expectSharedWebsiteFolder,
      );
      When('the owner opens its folder list', async () => {
        one<HTMLButtonElement>('dialog .path-row .change').click();
        await vi.waitFor(() => {
          expect(one<HTMLDialogElement>('dialog dialog').open).toBe(true);
          expect(all('dialog dialog .pick-row')).toHaveLength(2);
        });
        flushSync();
      });
      Then(
        '"/home/dev/website" is pre-highlighted and says "Claude Code works here too", and "/home/dev/notes" cannot be chosen and says "Taken by the group Docs"',
        () => {
          expect(folderRows()).toEqual([
            {
              path: '/home/dev/website',
              said: expect.stringMatching(/^Last used .+ · Claude Code works here too$/),
              disabled: false,
              chosen: true,
            },
            {
              path: '/home/dev/notes',
              said: 'Taken by the group Docs',
              disabled: true,
              chosen: false,
            },
          ]);
        },
      );
      When('the owner closes the list without confirming', () => {
        one<HTMLButtonElement>('dialog dialog footer .btn-ghost').click();
        flushSync();
      });
      Then('the folder still shows "/home/dev/website" with "Change"', () => {
        expect(all('dialog dialog')).toEqual([]);
        expect(read(one('dialog .path-row code'))).toBe('/home/dev/website');
        expect(read(one('dialog .path-row .change'))).toBe('Change');
        expect(one<HTMLButtonElement>('dialog footer .btn-primary').disabled).toBe(false);
      });
      When(
        'the owner reopens its folder list, types "/home/dev/notes" as another folder and takes it',
        async () => {
          one<HTMLButtonElement>('dialog .path-row .change').click();
          await vi.waitFor(() => {
            expect(one<HTMLDialogElement>('dialog dialog').open).toBe(true);
            expect(all('dialog dialog .pick-row')).toHaveLength(2);
          });
          flushSync();
          fill(one<HTMLInputElement>('dialog dialog input.mono'), '/home/dev/notes');
          one<HTMLButtonElement>('dialog dialog footer .btn-primary').click();
          flushSync();
        },
      );
      Then(
        'the list says "This folder belongs to the group Docs. Choose another one." and the folder stays "/home/dev/website"',
        () => {
          expect(texts('dialog dialog [role=alert]')).toEqual([
            'This folder belongs to the group Docs. Choose another one.',
          ]);
          expect(one<HTMLDialogElement>('dialog dialog').open).toBe(true);
          expect(read(one('dialog .path-row code'))).toBe('/home/dev/website');
        },
      );
      When('the owner clears the typed folder and presses "Use this folder"', () => {
        fill(one<HTMLInputElement>('dialog dialog input.mono'), '');
        flushSync();
        one<HTMLButtonElement>('dialog dialog footer .btn-primary').click();
        flushSync();
      });
      Then('the folder list closes and the folder stays "/home/dev/website" with "Change"', () => {
        expect(all('dialog dialog')).toEqual([]);
        expectSharedWebsiteFolder();
      });
    },
  );

  Scenario(
    'A group is created with a person and two AIs, each in its folder, the first AI the secretary',
    ({ Given, When, Then, And }) => {
      let studio: string;
      Given(
        '"Mina" is in the group "Website" on "workstation", and a second computer "laptop" is connected',
        async () => {
          workstation.home.write(
            website,
            example('row-member-human', {
              id: 'mina',
              g: website,
              user: 'mina-user',
              name: 'Mina',
            }),
          );
          await addLaptop();
          laptop.agents[0].models = [
            { model: 'gpt-5.4', name: 'GPT-5.4', efforts: ['low', 'high'], tier: 'strong' },
          ];
        },
      );
      When('the owner opens "New group" from the group list', async () => {
        go('#/groups');
        one<HTMLButtonElement>('.head .btn').click();
        flushSync();
        await vi.waitFor(() => expect(aiRows()).toHaveLength(4));
      });
      Then(
        'the dialog offers "Mina" and the four AIs, with "Codex · workstation" and "Claude Code · laptop" disabled and their computers before their reasons',
        () => {
          expect(texts('dialog .part:first-of-type .pick-row b')).toEqual(['Mina']);
          expect(
            aiRows().map((row) => [
              read(row.querySelector('b')!),
              read(row.querySelector('small')!),
              row.querySelector('input')!.disabled,
            ]),
          ).toEqual([
            ['Claude Code', 'workstation', false],
            ['Codex', 'workstation · Choose an account type on the Computers page first', true],
            ['Codex', 'laptop', false],
            [
              'Claude Code',
              'laptop · It cannot run now: sign in on its computer, or give it a valid API key there',
              true,
            ],
          ]);
          expect(all('dialog div.ai small .bad')).toEqual([]);
        },
      );
      When('the owner ticks "Mina", "Claude Code · workstation" and "Codex · laptop"', async () => {
        one<HTMLInputElement>('dialog .part:first-of-type input[type=checkbox]').click();
        aiRow('Claude Code', 'workstation').querySelector('input')!.click();
        flushSync();
        aiRow('Codex', 'laptop').querySelector('input')!.click();
        flushSync();
        await vi.waitFor(() =>
          expect(texts('dialog .ai-fields .path-row code')).toEqual([
            'No folder chosen',
            'No folder chosen',
          ]),
        );
        // Turn off following defaults for both AIs so their model and work-share controls are shown.
        for (const sw of all<HTMLButtonElement>('dialog [role="switch"]')) sw.click();
        flushSync();
      });
      Then(
        'each AI shows "No folder chosen" with "Choose", "Create group" is disabled, "Claude Code" is the secretary, "Codex" is not, and each secretary choice is named for its AI',
        () => {
          expect(texts('dialog .ai-fields .path-row code')).toEqual([
            'No folder chosen',
            'No folder chosen',
          ]);
          expect(texts('dialog .ai-fields .path-row .change')).toEqual(['Choose', 'Choose']);
          expect(one<HTMLButtonElement>('dialog footer .btn-primary').disabled).toBe(true);
          const radios = all<HTMLInputElement>('dialog .ai-fields .check input[type=radio]');
          expect(radios.map((radio) => radio.checked)).toEqual([true, false]);
          expect(new Set(radios.map((radio) => radio.name)).size).toBe(1);
          expect(texts('dialog .ai-fields .check')).toEqual([
            'Make Claude Code the secretary',
            'Make Codex the secretary',
          ]);
          expect(
            all<HTMLInputElement>('dialog .ai-fields input[required]').map((input) => input.value),
          ).toEqual(['Claude Code', 'Codex']);
        },
      );
      When('the owner confirms the pre-highlighted folder for each AI', async () => {
        await confirmFolder(aiRow('Claude Code', 'workstation'));
        await confirmFolder(aiRow('Codex', 'laptop'));
      });
      Then(
        'each AI has the newest folder that no other group has, with "Change", and "Create group" is enabled',
        () => {
          expect(texts('dialog .ai-fields .path-row code')).toEqual([
            '/home/dev/notes',
            '/home/dev/website',
          ]);
          expect(texts('dialog .ai-fields .path-row .change')).toEqual(['Change', 'Change']);
          expect(one<HTMLButtonElement>('dialog footer .btn-primary').disabled).toBe(false);
        },
      );
      And('only "Codex", not the secretary, offers a work share, at "Normal"', () =>
        expect(shares()).toEqual([[], ['standard']]),
      );
      When('the owner chooses "GPT-5.4" with the level "high" for "Codex"', () => {
        const [model, level] = codexAI().querySelectorAll('select');
        expect(level.disabled).toBe(true);
        choose(model, 'GPT-5.4');
        flushSync();
        expect([...level.options].map((option) => option.value)).toEqual(['', 'low', 'high']);
        choose(level, 'high');
        flushSync();
      });
      Then('the work share of "Codex" becomes the model\'s suggestion "More"', () =>
        expect(shares()).toEqual([[], ['strong']]),
      );
      When('the owner makes "Codex" the secretary', () => {
        all<HTMLInputElement>('dialog .ai-fields .check input[type=radio]')[1].click();
        flushSync();
      });
      Then(
        '"Codex" offers no work share and "Claude Code" offers its own again, at "Normal"',
        () => {
          expect(shares()).toEqual([['standard'], []]);
          expect(texts('dialog .ai-fields legend')).toEqual(['Work share']);
        },
      );
      When('the owner names the group "Studio" and themself "Alex", and creates it', async () => {
        const [name, member] = all<HTMLInputElement>('dialog .two input');
        fill(name, 'Studio');
        fill(member, 'Alex');
        one('dialog form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
        await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
        studio = location.hash.split('/')[2];
      });
      Then(
        'the home makes "Studio", adds Mina, and each computer receives a signed "host.join" with the AI\'s folder, model, level and work share, "Codex" as the secretary',
        () => {
          const sent = workstation.home.asked
            .filter((req) => req.t === 'cmd')
            .map((req) => JSON.parse((req.env as p.Envelope).p));
          expect(sent).toMatchObject([
            { t: 'group', op: 'create', g: studio, name: 'Studio', member_name: 'Alex' },
            { t: 'member', op: 'add_person', g: studio, user: 'mina-user', name: 'Mina' },
          ]);
          const joined = (join: p.HostJoin) => [
            join.to,
            join.g,
            join.agent,
            join.name,
            join.workspace,
            join.secretary,
            join.model,
            join.effort,
            join.tier,
          ];
          expect(workstation.joins.map(joined)).toEqual([
            [
              workstationId,
              studio,
              'claude',
              'Claude Code',
              '/home/dev/notes',
              false,
              '',
              '',
              'standard',
            ],
          ]);
          expect(laptop.joins.map(joined)).toEqual([
            [
              laptopId,
              studio,
              'codex',
              'Codex',
              '/home/dev/website',
              true,
              'gpt-5.4',
              'high',
              'strong',
            ],
          ]);
        },
      );
      And('the chat of "Studio" opens with Mina and the two AIs', async () => {
        await vi.waitFor(() => {
          go(location.hash);
          expect(texts('.chat-head h2')).toEqual(['Studio']);
          expect(texts('.member h3')).toEqual(['Codex', 'Claude Code']);
        });
        expect(all('dialog[open]')).toEqual([]);
        expect(texts('.people .person-name')).toEqual(['Alex · You · Owner', 'Mina']);
      });
    },
  );

  Scenario(
    "A folder that is another group's, refused by the AI's computer, is reported with that group",
    ({ Given, When, Then }) => {
      Given('a second computer "laptop" is connected', addLaptop);
      When(
        '"laptop" refuses "host.join" with "conflict" naming the group "Docs" and the owner submits "Codex · laptop"',
        () => submitLaptopRefusal('conflict', 'the folder is the workspace of the group "Docs"'),
      );
      Then(
        'the dialog stays open and says the folder is the workspace of another group, in the words of the computer that name "Docs"',
        () => {
          expect(one<HTMLDialogElement>('#chat-side dialog').open).toBe(true);
          expect(texts('dialog [role=alert]')).toEqual([
            'This folder is already the workspace of another group. The computer said: the folder is the workspace of the group "Docs"',
          ]);
        },
      );
    },
  );

  Scenario(
    'A name that a member of the group has is refused by the dialog, and nothing is sent',
    ({ Given, When, Then }) => {
      const nameField = () => one<HTMLInputElement>('dialog input[required]');
      Given('a second computer "laptop" is connected', addLaptop);
      When(
        'the owner opens "Add AI", chooses "Codex · laptop", names the AI "Claude Code" and submits',
        async () => {
          await chooseLaptopCodex();
          fill(nameField(), 'Claude Code');
          flushSync();
          submitDialog();
          await new Promise((later) => setTimeout(later, 5));
          flushSync();
        },
      );
      Then(
        'the dialog stays open and says "That name is already used in this group." and "laptop" receives no "host.join"',
        () => {
          expect(one<HTMLDialogElement>('#chat-side dialog').open).toBe(true);
          expect(texts('dialog [role=alert]')).toEqual([
            'That name is already used in this group.',
          ]);
          expect(laptop.joins).toEqual([]);
          expect(workstation.joins).toEqual([]);
        },
      );
      When('the owner names the AI "Helper" and submits', () => {
        fill(nameField(), 'Helper');
        flushSync();
        submitDialog();
      });
      Then(
        '"laptop" receives a signed "host.join" for "codex" named "Helper" and the dialog closes',
        async () => {
          await vi.waitFor(() => expect(laptop.joins).toHaveLength(1));
          expect(laptop.joins[0]).toMatchObject({ agent: 'codex', name: 'Helper', g: website });
          await vi.waitFor(() => expect(one('#chat-side dialog[open]')).toBeNull());
        },
      );
    },
  );

  Scenario(
    'Two members of a new group cannot have one name, and nothing is sent',
    ({ Given, When, Then }) => {
      Given('the owner is on the group list', () => go('#/groups'));
      When(
        'the owner opens "New group", ticks "Claude Code · workstation", names the group "Studio" and themself "Claude Code", and creates it',
        async () => {
          await openNewGroup();
          await tickWorkstationClaude();
          createAs('Studio', 'Claude Code');
          flushSync();
        },
      );
      Then(
        'the dialog stays open and says "Two members cannot have one name: change one of the names." and the home receives no command',
        () => {
          expect(one<HTMLDialogElement>('dialog').open).toBe(true);
          expect(texts('dialog [role=alert]')).toEqual([
            'Two members cannot have one name: change one of the names.',
          ]);
          expect(sentCommands()).toEqual([]);
          expect(workstation.joins).toEqual([]);
        },
      );
      When('the owner names themself "Alex" and creates it', async () => {
        createAs('Studio', 'Alex');
        await vi.waitFor(() => expect(location.hash).toMatch(/^#\/groups\/.{22}$/));
      });
      Then('the home makes "Studio" and the chat of "Studio" opens', async () => {
        const studio = location.hash.split('/')[2];
        expect(sentCommands()).toMatchObject([
          { t: 'group', op: 'create', g: studio, name: 'Studio', member_name: 'Alex' },
        ]);
        await vi.waitFor(() => {
          go(location.hash);
          expect(texts('.chat-head h2')).toEqual(['Studio']);
        });
        expect(all('dialog[open]')).toEqual([]);
      });
    },
  );

  Scenario(
    'A group whose second person is refused says where it stopped, and opens all the same',
    ({ Given, When, Then, And }) => {
      let studio: string;
      const said = (row: Element) => {
        const small = row.querySelector('small')!;
        return [read(small), small.classList.contains('bad')];
      };
      Given(
        '"Mina" and "Sam" are in the group "Website" on "workstation", and the home no longer has a log of "Sam"',
        async () => {
          await addPerson('mina', 'Mina');
          await addPerson('sam', 'Sam');
          workstation.home.forgotten.add('sam-user');
        },
      );
      When(
        'the owner opens "New group", ticks "Mina", "Sam" and "Claude Code · workstation", names the group "Studio" and themself "Alex", and creates it',
        async () => {
          await openNewGroup();
          await vi.waitFor(() => expect(peopleRows()).toHaveLength(2));
          for (const row of peopleRows()) row.querySelector('input')!.click();
          flushSync();
          await tickWorkstationClaude();
          createAs('Studio', 'Alex');
          await vi.waitFor(() => expect(all('dialog [role=status]')).toHaveLength(1));
          studio = sentCommands()[0].g;
        },
      );
      Then(
        'the dialog stays open and says "Mina" was "Added", "Sam" was refused with "Not in any of your groups on this computer any more: invite them by code or link." and "Claude Code" is "Not sent: an earlier step was refused"',
        () => {
          expect(one<HTMLDialogElement>('dialog').open).toBe(true);
          const [mina, sam] = peopleRows();
          expect(read(mina.querySelector('b')!)).toBe('Mina');
          expect(said(mina)).toEqual(['Added', false]);
          expect(said(sam)).toEqual([
            'Not in any of your groups on this computer any more: invite them by code or link.',
            true,
          ]);
          const ai = aiRow('Claude Code', 'workstation');
          expect(read(ai.querySelector('small')!)).toBe(
            'workstation · Not sent: an earlier step was refused',
          );
          expect(ai.querySelector('small .bad')).not.toBeNull();
        },
      );
      And(
        'the dialog says "The group exists, but not everyone could be added. Add them again from its member panel." and its button reads "Open the group" with no "Cancel"',
        () => {
          expect(texts('dialog [role=status]')).toEqual([
            'The group exists, but not everyone could be added. Add them again from its member panel.',
          ]);
          expect(texts('dialog footer .btn')).toEqual(['Open the group']);
          expect(one<HTMLButtonElement>('dialog footer .btn').disabled).toBe(false);
        },
      );
      And(
        'the home made "Studio" and added Mina and tried Sam, and "workstation" received no "host.join"',
        () => {
          expect(sentCommands()).toMatchObject([
            { t: 'group', op: 'create', g: studio, name: 'Studio' },
            { t: 'member', op: 'add_person', g: studio, user: 'mina-user' },
            { t: 'member', op: 'add_person', g: studio, user: 'sam-user' },
          ]);
          expect(workstation.joins).toEqual([]);
        },
      );
      When('the owner presses "Open the group"', () => {
        submitDialog();
      });
      Then('the chat of "Studio" opens with Mina and without Sam', async () => {
        await vi.waitFor(() => {
          go(location.hash);
          expect(location.hash).toBe(`#/groups/${studio}`);
          expect(texts('.chat-head h2')).toEqual(['Studio']);
        });
        expect(all('dialog[open]')).toEqual([]);
        expect(texts('.people .person-name')).toEqual(['Alex · You · Owner', 'Mina']);
      });
    },
  );

  Scenario(
    'A group whose second AI is refused for its folder says so beside it, and the earlier ones stay added',
    ({ Given, When, Then, And }) => {
      Given(
        '"Mina" is in the group "Website" on "workstation", and "laptop" is connected and refuses "host.join" with "not_found"',
        async () => {
          await addPerson('mina', 'Mina');
          await addLaptop();
          laptop.refuseJoin = { code: 'not_found', msg: 'no such folder' };
        },
      );
      When(
        'the owner opens "New group", ticks "Mina", "Claude Code · workstation" and "Codex · laptop", names the group "Studio" and themself "Alex", and creates it',
        async () => {
          await openNewGroup(4);
          one<HTMLInputElement>('dialog .part:first-of-type input[type=checkbox]').click();
          await tickWorkstationClaude();
          const codexRow = aiRow('Codex', 'laptop');
          codexRow.querySelector('input')!.click();
          flushSync();
          await confirmFolder(codexRow);
          expect(texts('dialog .ai-fields .path-row code')).toEqual([
            '/home/dev/notes',
            '/home/dev/website',
          ]);
          createAs('Studio', 'Alex');
          // Beside the AIs on two computers, the dialog says what an empty shared repository means.
          await vi.waitFor(() => expect(all('dialog [role=status]')).toHaveLength(2));
        },
      );
      Then(
        'Mina and "Claude Code" are "Added" and "Codex" says "There is no such folder on that computer."',
        () => {
          const small = (row: Element) => row.querySelector('small')!;
          expect([
            read(small(peopleRows()[0])),
            small(peopleRows()[0]).classList.contains('bad'),
          ]).toEqual(['Added', false]);
          const claude = aiRow('Claude Code', 'workstation');
          expect(read(small(claude))).toBe('workstation · Added');
          expect(small(claude).querySelector('.bad')).toBeNull();
          const codex = aiRow('Codex', 'laptop');
          expect(read(small(codex))).toBe('laptop · There is no such folder on that computer.');
          expect(small(codex).querySelector('.bad')).not.toBeNull();
        },
      );
      And('both computers received "host.join" and the button reads "Open the group"', () => {
        expect(workstation.joins).toHaveLength(1);
        expect(laptop.joins).toHaveLength(1);
        expect(texts('dialog footer .btn')).toEqual(['Open the group']);
      });
    },
  );

  Scenario(
    "An unreachable group home from the AI's computer is reported clearly",
    ({ Given, When, Then }) => {
      Given('a second computer "laptop" is connected', addLaptop);
      When(
        '"laptop" refuses "host.join" with "home_unreachable" and the owner submits "Codex · laptop"',
        () => submitLaptopRefusal('home_unreachable'),
      );
      Then(
        'the dialog stays open and says "The AI\'s computer cannot reach this group\'s home right now. Try again when both are online."',
        () => {
          expect(one<HTMLDialogElement>('#chat-side dialog').open).toBe(true);
          expect(texts('dialog [role=alert]')).toEqual([
            "The AI's computer cannot reach this group's home right now. Try again when both are online.",
          ]);
        },
      );
    },
  );

  Scenario('A lost AI computer and disabled Add AI states explain why', ({ Given, When, Then }) => {
    Given('a second computer "laptop" is connected', addLaptop);
    When('the owner opens "Add AI" and "laptop" disconnects before the owner submits', async () => {
      one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
      flushSync();
      await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(4));
      all<HTMLInputElement>('dialog .choice input')[2].click();
      flushSync();
      await confirmFolder();
      laptop.drop();
      flushSync();
      one('dialog form').dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await new Promise((later) => setTimeout(later, 5));
      flushSync();
    });
    Then(
      'no command is sent to "workstation" and the dialog says "Not sent: the AI\'s computer cannot be reached."',
      () => {
        expect(workstation.joins).toEqual([]);
        expect(laptop.joins).toEqual([]);
        expect(texts('dialog [role=alert]')).toEqual([
          "Not sent: the AI's computer cannot be reached.",
        ]);
      },
    );
    When('the owner closes the dialog and becomes a non-admin member', async () => {
      one<HTMLButtonElement>('dialog .btn-ghost').click();
      workstation.home.write(
        website,
        example('row-member-human', {
          id: owner,
          g: website,
          user,
          name: 'Alex',
          role: 'member',
          online: true,
        }),
      );
      flushSync();
      await syncNode(laptop);
    });
    Then('the member adds an AI from their connected computer', async () => {
      const add = one<HTMLButtonElement>('.members [data-guide="add-ai"]');
      expect(add.disabled).toBe(false);
      expect(texts('.members .add-why')).toEqual([]);
      add.click();
      await vi.waitFor(() =>
        expect(one<HTMLInputElement>('dialog[open] input[name=candidate]:checked').disabled).toBe(
          false,
        ),
      );
      all<HTMLInputElement>('dialog .choice input')[2].click();
      flushSync();
      await confirmFolder();
      one('dialog[open] form').dispatchEvent(
        new Event('submit', { bubbles: true, cancelable: true }),
      );
      await vi.waitFor(() =>
        expect(laptop.joins).toMatchObject([
          {
            t: 'host.join',
            g: website,
            home: workstationId,
            agent: 'codex',
            name: 'Codex',
            secretary: false,
          },
        ]),
      );
      await vi.waitFor(() => expect(one('#chat-side dialog[open]')).toBeNull());
    });
    When('the group home disconnects', () => {
      workstation.drop();
      flushSync();
    });
    Then('the "Add AI" button is disabled with reason "Cannot reach the group home."', () => {
      expect(one<HTMLButtonElement>('.members [data-guide="add-ai"]').disabled).toBe(true);
      expect(texts('.members .add-why')).toEqual(['Cannot reach the group home.']);
    });
  });

  function setWorkstationClaudeDefaults() {
    workstation.agents[0].models = [
      { model: 'opus', name: 'Opus', efforts: ['low', 'high'], tier: 'strong' },
      { model: 'haiku', name: 'Haiku', efforts: [], tier: 'light' },
    ];
    workstation.agents[0].defaults = {
      model: 'opus',
      effort: 'high',
      tier: 'strong',
      skills: 'Go backend',
    };
  }

  async function pickWorkstationClaude() {
    one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
    flushSync();
    await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(2));
    flushSync();
    const claudeChoice = all<HTMLInputElement>('dialog .choice input')[0];
    if (!claudeChoice.checked) {
      claudeChoice.click();
      flushSync();
    }
  }

  async function openAndPickWorkstationClaude() {
    await pickWorkstationClaude();
    await confirmFolder();
  }

  Scenario("A new AI follows the computer's defaults", ({ Given, When, Then, And }) => {
    Given(
      'on "workstation" Claude Code has defaults "Opus", "high", More and "Go backend" and is not in the group yet',
      async () => {
        setWorkstationClaudeDefaults();
        workstation.agents[0].groups = [];
        workstation.home.remove(website, 'member', 'claude-ws');
        await new Promise((later) => setTimeout(later));
        flushSync();
      },
    );
    When(
      'the owner opens "Add AI", sees "No folder chosen" on "Claude Code · workstation", and confirms its folder',
      () => openAndPickWorkstationClaude(),
    );
    Then(
      'the switch "Use this computer\'s defaults" is on, with "Model: Opus · Thinking: high · Work share More · Go backend" under it',
      () => {
        const sw = one<HTMLButtonElement>('dialog [role="switch"]');
        expect(read(one('dialog .sw-lbl'))).toBe("Use this computer's defaults");
        expect(sw.getAttribute('aria-checked')).toBe('true');
        expect(read(one('dialog .sw-row .sum'))).toBe(
          'Model: Opus · Thinking: high · Work share More · Go backend',
        );
        expect(all('dialog .sw-row .tip')).toEqual([]);
      },
    );
    And('no model, level or work share field is shown', () => {
      expect(all('dialog select, dialog .tiers, dialog .custom-fields')).toEqual([]);
      const sw = one<HTMLButtonElement>('dialog [role="switch"]');
      const submit = one<HTMLButtonElement>('dialog .btn-primary');
      expect(submit.disabled).toBe(false);

      // Switching off reveals custom fields; over-long skills disable Submit only while not following.
      sw.click();
      flushSync();
      expect(sw.getAttribute('aria-checked')).toBe('false');
      expect(submit.disabled).toBe(false);
      const skillsInput = one<HTMLInputElement>(
        'dialog input[placeholder="What this AI is good at, in one line"]',
      );
      expect(skillsInput.value).toBe('Go backend');
      fill(skillsInput, '😀'.repeat(201));
      flushSync();
      expect(submit.disabled).toBe(true);

      // Switching back on hides the over-long draft and enables Submit again.
      sw.click();
      flushSync();
      expect(sw.getAttribute('aria-checked')).toBe('true');
      expect(all('dialog .custom-fields')).toEqual([]);
      expect(submit.disabled).toBe(false);

      // Switching off again refills skills from defaults; switching back on leaves follow enabled for submit.
      sw.click();
      flushSync();
      expect(
        one<HTMLInputElement>('dialog input[placeholder="What this AI is good at, in one line"]')
          .value,
      ).toBe('Go backend');
      expect(submit.disabled).toBe(false);
      sw.click();
      flushSync();
      expect(sw.getAttribute('aria-checked')).toBe('true');
    });
    When('the owner submits the add-AI dialog', async () => {
      submitDialog();
      await vi.waitFor(() => expect(workstation.joins).toHaveLength(1));
      await vi.waitFor(() => expect(all('dialog[open]')).toEqual([]));
    });
    Then(
      '"workstation" receives a signed "host.join" with follow and no model, effort, tier or skills',
      async () => {
        const join = workstation.joins[0];
        expect(join.follow).toBe(true);
        expect('model' in join || 'effort' in join || 'tier' in join || 'skills' in join).toBe(
          false,
        );

        // Picking an external candidate after a managed one hides the switch, turns follow off, and sends no follow.
        await addLaptop();
        laptop.agents.push({
          agent: 'external',
          cli_version: '',
          account: null,
          login_ok: true,
          driver: { accounts: ['personal', 'team', 'api_key'], takeover: 'none' },
          models: [],
          caps: {},
          groups: [],
        });
        one<HTMLButtonElement>('.members [data-guide="add-ai"]').click();
        flushSync();
        await vi.waitFor(() => expect(all('dialog .choice')).toHaveLength(5));
        flushSync();

        const choices = all<HTMLInputElement>('dialog .choice input');
        choices[2].click();
        flushSync();
        expect(all('dialog [role="switch"]')).toHaveLength(1);
        expect(one('dialog [role="switch"]').getAttribute('aria-checked')).toBe('true');
        expect(all('dialog .custom-fields')).toEqual([]);

        choices[4].click();
        flushSync();
        await confirmFolder();
        expect(all('dialog [role="switch"]')).toHaveLength(0);
        expect(all('dialog .custom-fields')).toHaveLength(1);
        choose(one<HTMLSelectElement>('dialog .custom-fields select'), 'API key');
        flushSync();
        submitDialog();
        await vi.waitFor(() => expect(laptop.joins).toHaveLength(1));
        expect(laptop.joins[0]).toMatchObject({ agent: 'external', account: 'api_key' });
        expect('follow' in laptop.joins[0]).toBe(false);
      },
    );
  });

  Scenario(
    'A second Claude Code in the group starts with its own setting',
    ({ Given, When, Then, And }) => {
      Given(
        'on "workstation" Claude Code has defaults "Opus", "high", More and "Go backend" and the group already has a Claude Code member from "workstation"',
        () => setWorkstationClaudeDefaults(),
      );
      When('the owner opens "Add AI" and chooses "Claude Code · workstation"', async () => {
        await pickWorkstationClaude();
        await vi.waitFor(() => {
          flushSync();
          expect(read(one('dialog .path-row code'))).toBe('/home/dev/website');
          expect(read(one('dialog .path-row .change'))).toBe('Change');
          expect(one('dialog .path-row .change').getAttribute('aria-label')).toBe(
            'Change the folder of Claude Code 2',
          );
        });
      });
      Then('the switch is off, with the note that a second one usually runs another model', () => {
        const sw = one<HTMLButtonElement>('dialog [role="switch"]');
        expect(sw.getAttribute('aria-checked')).toBe('false');
        expect(read(one('dialog .sw-row .tip'))).toBe(
          'The group already has a Claude Code; a second one usually runs another model.',
        );
      });
      And('the model field shows "Opus" and the work share More', () => {
        const [model, effort] = all<HTMLSelectElement>('dialog select');
        expect(model.value).toBe('opus');
        expect(model.selectedOptions[0].textContent).toBe('Opus');
        expect(effort.value).toBe('high');
        expect(dialogShare()).toEqual(['strong']);
        expect(one<HTMLInputElement>('dialog .custom-fields input.input').value).toBe('Go backend');
      });
      When('the owner chooses model "Haiku" and submits the add-AI dialog', async () => {
        choose(all<HTMLSelectElement>('dialog select')[0], 'Haiku');
        submitDialog();
        await vi.waitFor(() => expect(workstation.joins).toHaveLength(1));
        await vi.waitFor(() => expect(all('dialog[open]')).toEqual([]));
      });
      Then('"workstation" receives a signed "host.join" with model "haiku" and no follow', () => {
        const join = workstation.joins[0];
        expect(join).toMatchObject({
          model: 'haiku',
          effort: '',
          tier: 'light',
          skills: 'Go backend',
        });
        expect('follow' in join).toBe(false);
      });
    },
  );
});
