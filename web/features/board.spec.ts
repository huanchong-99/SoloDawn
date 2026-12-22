import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import type { Page } from 'playwright';
import { flushSync, tick } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { find, homes } from '../src/lib/groups.svelte';
import { prefs } from '../src/lib/prefs.svelte';
import * as p from '../src/lib/proto';
import { devChromium } from './chromium';
import { ActHome, browser, example, owner, user } from './home';
import { all, closePage, fill, one, openPage, read, text, texts } from './page';

const feature = await loadFeature('../features/web_board.feature');

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const alexId = owner;
const alexUser = user;
const bobId = 'b0bMbr000000000000000A';
const bobUser = 'b0bUsr000000000000000000000000000000000000A';
const secretaryId = 'qBSFMsr2hHYKOMblEA_kdA';
const atlasId = '1PC8WineBrUQ-apCjx7tug';
const birchId = 'LXCZmuGAXkvO-bSrOkuCfw';
const cedarId = 'cedarAi00000000000000A';
const req3Id = 'w_e99TfEZyQ5LEQo5H4EwQ';
const brief3Id = 'KaiCW9JC8UOG7lKNduDo8Q';
const t11Id = 'L9B9YjOaMg_DDo33YLJPkA';
const t12Id = 'DrtCn6htSBwmMPrFPbHJHA';
const t13Id = 'BxRPD0u8yUrBYzzwrbRsyQ';
const t14Id = 't14TaskId000000000000A';
const apBobMsgId = 'apBobMsg0000000000000A';
const e812Id = '4YuzcPL24dPeYI3-P46eQA';
const e820Id = 'UfFX5VbvC-5-Wqm1YmWbFg';
const e822Id = '0fqjURCUikT1x7nPNaQYFQ';
const e825Id = '0dCNuUaePpCdy5onb6L8QQ';
const e830Id = 'Qqma4ORmx2x8hsnZpGmJiA';
const req4Id = 'kPU732GUjZ710T7aQ6PQ_g';
const meet4Id = 'D9kkNiEX0DZi8OhuWAqwHA';
const dec12Id = 'hq411Ypqo7V0LflO-dcWIg';
const req1Id = 'req1Arch0000000000000A';
const e510Id = 'e510Arch0000000000000A';

const v1Text = 'Path events carry path and rtt_ms.';
const v2Text = 'Path events carry fields path, rtt_ms, since.';
const v3Text = 'Path events use fields path, rtt_ms, since.';

type Fields = Record<string, unknown>;
type RequestFn = (req: Fields) => Promise<unknown>;

interface PhoneLayout {
  overviewCount: number;
  headPosition: string;
  beforeTop: number;
  afterTop: number;
  scrollWidth: number;
  formScrollWidth: number;
}

interface ContrastEntry {
  label: string;
  count: number;
  minRatio: number;
}

interface ContrastReport {
  bgLum: number;
  text: ContrastEntry[];
  ui: ContrastEntry[];
}

interface HistoryDecorations {
  insDecoration: string;
  delDecoration: string;
}

type DevServer = ReturnType<typeof devChromium>;

interface BoardPageOpts {
  width: number;
  height: number;
  colorScheme: 'light' | 'dark';
  overCap: boolean;
}

/** Extends ActHome so tests can hold board puts and rev fetches until steps inspect pending UI. */
class BoardHome extends ActHome {
  holdBoardPut = false;
  holdRevFetch = false;
  #putAnswer: ((answer: object) => void) | undefined;
  #revRelease: (() => void) | undefined;

  constructor() {
    super();
    this.reply = () => ({ ok: true });
  }

  get revHeld() {
    return this.#revRelease !== undefined;
  }

  releasePut(answer: object) {
    this.#putAnswer?.(answer);
    this.#putAnswer = undefined;
    this.holdBoardPut = false;
  }

  releaseRev() {
    this.#revRelease?.();
    this.#revRelease = undefined;
    this.holdRevFetch = false;
  }

  override connect(push: (frame: p.Push) => void) {
    const conn = super.connect(push);
    const base = conn.ctl.request as RequestFn;
    const ctl = {
      request: (req: Fields) => this.#intercept(base, req),
    } as p.Ctl;
    return { ctl, close: conn.close };
  }

  #isHeldBoardPut(req: Fields): boolean {
    if (!this.holdBoardPut || req.t !== 'cmd') return false;
    const payload = JSON.parse((req.env as p.Envelope).p) as Fields;
    return payload.t === 'board' && payload.op === 'put';
  }

  #isHeldRevFetch(req: Fields): boolean {
    return this.holdRevFetch && req.t === 'fetch' && req.kind === 'rev';
  }

  async #holdPut(req: Fields) {
    await new Promise((later) => setTimeout(later));
    this.asked.push(req);
    const re = this.asked.length;
    const outcome = await new Promise<object>((resolve) => {
      this.#putAnswer = resolve;
    });
    return { re, ...outcome };
  }

  async #intercept(base: RequestFn, req: Fields) {
    if (this.#isHeldBoardPut(req)) return this.#holdPut(req);
    if (this.#isHeldRevFetch(req)) {
      await new Promise<void>((resolve) => {
        this.#revRelease = resolve;
      });
    }
    return base(req);
  }
}

let savedShow: PropertyDescriptor | undefined;
let savedHide: PropertyDescriptor | undefined;
let popoverStubbed = false;
let savedClipboard: PropertyDescriptor | undefined;
let clipboardStubbed = false;

function restoreProp(target: object, key: string, desc: PropertyDescriptor | undefined) {
  if (desc) Object.defineProperty(target, key, desc);
  else Reflect.deleteProperty(target, key);
}

function installPopoverStub() {
  if (popoverStubbed) return;
  savedShow = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'showPopover');
  savedHide = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'hidePopover');
  popoverStubbed = true;
  Object.defineProperty(HTMLElement.prototype, 'showPopover', {
    configurable: true,
    writable: true,
    value(this: HTMLElement) {
      this.dispatchEvent(Object.assign(new Event('beforetoggle'), { newState: 'open' }));
      this.dataset.open = '';
    },
  });
  Object.defineProperty(HTMLElement.prototype, 'hidePopover', {
    configurable: true,
    writable: true,
    value(this: HTMLElement) {
      this.dispatchEvent(Object.assign(new Event('beforetoggle'), { newState: 'closed' }));
      delete this.dataset.open;
    },
  });
}

function restorePopoverStub() {
  if (!popoverStubbed) return;
  popoverStubbed = false;
  restoreProp(HTMLElement.prototype, 'showPopover', savedShow);
  restoreProp(HTMLElement.prototype, 'hidePopover', savedHide);
  savedShow = undefined;
  savedHide = undefined;
}

function stubClipboard(writeText: (text: string) => Promise<void>) {
  if (!clipboardStubbed) {
    savedClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
    clipboardStubbed = true;
  }
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText },
  });
}

function restoreClipboard() {
  if (!clipboardStubbed) return;
  clipboardStubbed = false;
  restoreProp(navigator, 'clipboard', savedClipboard);
  savedClipboard = undefined;
}

const buttonNamed = (root: ParentNode, label: string) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((btn) => read(btn) === label);

function openPopover(trigger: HTMLButtonElement) {
  trigger.click();
  const target = trigger.getAttribute('popovertarget');
  if (target) document.getElementById(target)?.showPopover();
  flushSync();
}

function visibleText(el: Element) {
  const copy = el.cloneNode(true) as Element;
  for (const hidden of copy.querySelectorAll('.sr')) hidden.remove();
  return read(copy);
}

function cmdEnvelopes(home: BoardHome, type: string, op?: string): p.Envelope[] {
  return home.asked
    .filter((req) => req.t === 'cmd')
    .map((req) => req.env as p.Envelope)
    .filter((env) => {
      const payload = JSON.parse(env.p) as Fields;
      return payload.t === type && (op === undefined || payload.op === op);
    });
}

function expectSigned(env: p.Envelope) {
  expect(env.k.length).toBeGreaterThan(0);
  expect(env.s.length).toBeGreaterThan(0);
}

function fetchesOf(home: BoardHome, kind: string): Fields[] {
  return home.asked.filter((req) => req.t === 'fetch' && req.kind === kind);
}

function groupHeaders(reqId: string) {
  return all(`#req-${reqId} .part .head`).map(
    (head) => `${read(head.querySelector('.sec-title')!)} ${read(head.querySelector('.n')!)}`,
  );
}

function overviewRow(tag: string) {
  return all<HTMLButtonElement>('.overview button.req').find(
    (btn) => read(btn.querySelector('.num')!) === tag,
  )!;
}

const rowCells = (row: Element) => [...row.querySelectorAll('th, td')].map(read);

function aiRow(id: string, name: string, cli: string, changes: Fields = {}) {
  return example('row-member-ai', {
    id,
    name,
    cli,
    secretary: false,
    state: 'waiting',
    task: undefined,
    ...changes,
  });
}

function seedMembers(home: BoardHome) {
  home.add(website, 'Website', { secretary: secretaryId });
  home.write(
    website,
    example('row-member-human', { id: bobId, user: bobUser, name: 'Bob', role: 'member' }),
  );
  home.write(website, aiRow(secretaryId, 'Secretary', 'claude', { secretary: true }));
  home.write(website, aiRow(atlasId, 'Atlas', 'codex', { state: 'working', task: t12Id }));
  home.write(website, aiRow(birchId, 'Birch', 'claude'));
  home.write(website, aiRow(cedarId, 'Cedar', 'codex', { task: t14Id }));
}

function brief3Row() {
  const base = example('row-msg-brief-confirmed');
  const baseBody = base.body as Fields;
  const baseState = base.state as Fields;
  return example('row-msg-brief-confirmed', {
    id: brief3Id,
    by: secretaryId,
    body: {
      ...baseBody,
      req: req3Id,
      title: 'Show the connection path',
      requester: alexId,
      agreements: [
        { text: v3Text, to: [atlasId, birchId], entry: e825Id },
        { text: 'Relay banner sits under the top bar.' },
        { text: 'Path updates debounce at 250 ms.' },
        { text: 'Switch log keeps the last 20 changes.' },
      ],
      criteria: [
        'Show direct or relayed state.',
        'Show RTT in milliseconds.',
        'Update within 1 second.',
        'Warn when relayed.',
        'Record path changes.',
        'Work in light and dark themes.',
      ],
      tasks: [
        {
          title: 'Define path protocol',
          assignee: atlasId,
          depends: [],
        },
        {
          title: 'Show connection path',
          assignee: atlasId,
          depends: [0],
        },
        {
          title: 'Add path badge',
          assignee: birchId,
          depends: [1],
        },
        {
          title: 'Check relay alert',
          assignee: cedarId,
          depends: [],
        },
      ],
    },
    state: { ...baseState, by: alexId },
  });
}

function req3Row(changes: Fields = {}) {
  return example('row-req', {
    id: req3Id,
    pos: 870,
    num: 3,
    title: 'Show the connection path',
    stage: 'working',
    requester: alexId,
    cards: [brief3Id],
    meeting: null,
    cap: 200,
    over: false,
    cost: [
      { ai: atlasId, meet: 0, work: 20 },
      { ai: birchId, meet: 0, work: 17 },
    ],
    archived: null,
    ...changes,
  });
}

function task11Row() {
  return example('row-task', {
    id: t11Id,
    num: 11,
    title: 'Define path protocol',
    state: 'done',
    depends: [],
    wait: null,
    branch: 't11-proto',
    commit: '9f2c1ab',
    assignee: atlasId,
    req: req3Id,
    brief: brief3Id,
  });
}

function task12Row(changes: Fields = {}) {
  return example('row-task', {
    id: t12Id,
    num: 12,
    title: 'Show connection path',
    state: 'active',
    depends: [],
    wait: null,
    assignee: atlasId,
    req: req3Id,
    brief: brief3Id,
    ...changes,
  });
}

function task13Row(changes: Fields = {}) {
  return example('row-task', {
    id: t13Id,
    num: 13,
    title: 'Add path badge',
    state: 'queued',
    depends: [t12Id],
    wait: { kind: 'depends', since: 1763700050000 },
    report: undefined,
    assignee: birchId,
    req: req3Id,
    brief: brief3Id,
    ...changes,
  });
}

function task14Row() {
  return example('row-task', {
    id: t14Id,
    num: 14,
    title: 'Check relay alert',
    state: 'active',
    depends: [],
    wait: { kind: 'approval', msg: apBobMsgId, who: [bobUser], since: 1763700150000 },
    report: undefined,
    assignee: cedarId,
    req: req3Id,
    brief: brief3Id,
  });
}

function seedEntries(home: BoardHome) {
  home.write(
    website,
    example('row-board-claim', {
      id: e812Id,
      pos: 812,
      req: req3Id,
      kind: 'claim',
      status: 'open',
      by: atlasId,
      ed: atlasId,
      task: t12Id,
      what: 'internal/conn/switch.go',
      refs: [],
      to: [],
      ok: null,
    }),
  );
  home.write(
    website,
    example('row-board-blocked', {
      id: e820Id,
      pos: 820,
      req: req3Id,
      kind: 'blocked',
      status: 'open',
      by: birchId,
      ed: birchId,
      refs: [e812Id],
      to: [],
      ok: null,
      task: t13Id,
      why: undefined,
    }),
  );
  home.write(
    website,
    example('row-board-question', {
      id: e822Id,
      pos: 822,
      req: req3Id,
      kind: 'question',
      status: 'open',
      by: birchId,
      ed: birchId,
      to: [atlasId],
      refs: [],
      ok: null,
      task: t13Id,
    }),
  );
  seedE825(home);
  home.write(
    website,
    example('row-board-decision', {
      id: e830Id,
      pos: 830,
      req: req3Id,
      kind: 'decision',
      status: 'open',
      rev: 1,
      by: secretaryId,
      ed: secretaryId,
      refs: [],
      to: [],
      ok: null,
      text: 'The relay notice goes under the top bar.',
    }),
  );
}

function seedE825(home: BoardHome) {
  home.write(
    website,
    example('row-board-agreement', {
      id: e825Id,
      pos: 825,
      req: req3Id,
      kind: 'agreement',
      status: 'open',
      rev: 3,
      by: atlasId,
      ed: alexId,
      to: [atlasId, birchId],
      refs: [],
      ok: { by: alexId, at: 1763700400000 },
      text: v3Text,
    }),
  );
  const revs = [
    { n: 1, pos: 825, by: atlasId, ts: 1763700100000, text: v1Text, ok: null },
    { n: 2, pos: 826, by: birchId, ts: 1763700200000, text: v2Text, ok: null },
    {
      n: 3,
      pos: 827,
      by: alexId,
      ts: 1763700400000,
      text: v3Text,
      ok: { by: alexId, at: 1763700400000 },
    },
  ];
  for (const rev of revs) {
    home.write(
      website,
      example('row-rev', {
        id: `${e825Id}:${rev.n}`,
        pos: rev.pos,
        entry: e825Id,
        req: req3Id,
        n: rev.n,
        kind: 'agreement',
        status: 'open',
        by: rev.by,
        ts: rev.ts,
        text: rev.text,
        refs: [],
        to: [atlasId, birchId],
        ok: rev.ok,
        what: undefined,
      }),
    );
  }
}

function decision12Row() {
  return example('row-msg-decision-pending', {
    id: dec12Id,
    thread: t12Id,
    main: true,
    by: atlasId,
    body: {
      task: t12Id,
      question: 'Where should the path appear?',
      context: 'Only space for one label.',
      options: [
        { id: 'A', label: 'Header', effect: 'Always visible.' },
        { id: 'B', label: 'Footer', effect: 'Quiet.' },
      ],
      recommended: 'A',
      to: [alexUser],
    },
  });
}

function seedReq4AndDecision(home: BoardHome) {
  home.write(
    website,
    example('row-req', {
      id: req4Id,
      pos: 955,
      num: 4,
      title: 'Export as CSV',
      stage: 'offered',
      requester: alexId,
      cards: [meet4Id],
      meeting: null,
      cost: [],
      cap: 200,
      over: false,
      archived: null,
    }),
  );
  home.write(
    website,
    example('row-msg-meeting-pending', {
      id: meet4Id,
      by: secretaryId,
      body: {
        req: req4Id,
        title: 'Export as CSV',
        topic: 'Which columns, which encoding, where the button goes.',
        attendees: [atlasId, birchId],
        requester: alexId,
      },
    }),
  );
  home.write(website, decision12Row());
  flushSync();
}

function seedArchivedReq1(home: BoardHome) {
  home.write(
    website,
    example('row-req', {
      id: req1Id,
      pos: 500,
      num: 1,
      title: 'Dark icons',
      stage: 'archived',
      requester: alexId,
      cards: [],
      meeting: null,
      cost: [],
      cap: 200,
      over: false,
      archived: 1763650000000,
    }),
  );
  home.write(
    website,
    example('row-board-agreement', {
      id: e510Id,
      pos: 510,
      req: req1Id,
      kind: 'agreement',
      status: 'open',
      rev: 1,
      by: atlasId,
      ed: atlasId,
      refs: [],
      to: [],
      ok: { by: alexId, at: 1763640000000 },
      text: 'Icons follow the dark surface tokens.',
    }),
  );
  flushSync();
}

function buildBoardRows(overCap: boolean): (p.Row & Fields)[] {
  const h = new BoardHome();
  seedMembers(h);
  h.write(website, req3Row(overCap ? { cap: 30, over: true } : {}));
  h.write(website, brief3Row());
  h.write(website, task11Row());
  h.write(website, task12Row());
  h.write(website, task13Row());
  h.write(website, task14Row());
  seedEntries(h);
  return [...h.groups.get(website)!.rows.values()].sort((a, b) => a.seq - b.seq);
}

async function seedPageBoard(page: Page, overCap: boolean) {
  const rows = buildBoardRows(overCap);
  await page.evaluate(
    async ({ g, secretary, overCap: refusePut, rows: seedRows }) => {
      const load = (spec: string) => new Function('s', 'return import(s)')(spec);
      const { homes } = await load('/src/lib/groups.svelte.ts');
      const { browser, TestHome } = await load('/features/home.ts');
      const home = new TestHome();
      if (refusePut) {
        home.reply = () => ({
          err: { code: 'conflict', msg: 'Birch takes no part in this requirement: use ask' },
        });
      }
      home.add(g, 'Website', { secretary });
      for (const row of seedRows) home.write(g, row);
      const reader = browser(home);
      homes.push(reader.store);
      await reader.connect();
    },
    { g: website, secretary: secretaryId, overCap, rows },
  );
}

async function withBoardPage<T>(
  dev: DevServer,
  opts: BoardPageOpts,
  run: (page: Page) => Promise<T>,
): Promise<T> {
  const ctx = await dev.browser.newContext({
    viewport: { width: opts.width, height: opts.height },
    locale: 'en-US',
    colorScheme: opts.colorScheme,
  });
  const page = await ctx.newPage();
  try {
    await page.emulateMedia({ colorScheme: opts.colorScheme, reducedMotion: 'reduce' });
    await page.goto(`${dev.url}/${website}/board`);
    await seedPageBoard(page, opts.overCap);
    await page.locator(`#req-${req3Id} #b-${e830Id}`).waitFor();
    return await run(page);
  } finally {
    await page.close();
    await ctx.close();
  }
}

async function measurePhoneLayout(dev: DevServer): Promise<PhoneLayout> {
  return withBoardPage(
    dev,
    { width: 375, height: 812, colorScheme: 'light', overCap: false },
    async (page) => {
      const base = await page.evaluate(async (id) => {
        const board = document.querySelector<HTMLElement>('.board')!;
        const head = document.querySelector<HTMLElement>(`#req-${id} .sec-head`)!;
        const beforeTop = head.getBoundingClientRect().top;
        board.scrollTop = 200;
        await new Promise((frame) => requestAnimationFrame(frame));
        return {
          overviewCount: document.querySelectorAll('.overview').length,
          headPosition: getComputedStyle(head).position,
          beforeTop,
          afterTop: head.getBoundingClientRect().top,
          scrollWidth: document.documentElement.scrollWidth,
        };
      }, req3Id);
      await page.evaluate(
        async ({ g, req, by }) => {
          const load = (spec: string) => new Function('s', 'return import(s)')(spec);
          const { homes } = await load('/src/lib/groups.svelte.ts');
          homes[0].groups
            .find((grp: { g: string }) => grp.g === g)!
            .apply([
              {
                r: 'board',
                id: 'cjkLongEntry000000000A',
                g,
                seq: 950,
                pos: 950,
                req,
                kind: 'question',
                status: 'open',
                rev: 1,
                by,
                ed: by,
                ts: 1763640000000,
                created: 1763640000000,
                refs: [],
                to: [],
                ok: null,
                text: '当浏览器通过中继连接并且网络出现抖动时是否需要保留重连前的待发送请求队列',
              },
            ]);
        },
        { g: website, req: req3Id, by: birchId },
      );
      await page.locator(`#req-${req3Id} button.write`).click();
      await page.locator('dialog[open] form.write .seg').waitFor();
      await page.locator('dialog[open] form.write .seg label:has(input[value="blocked"])').click();
      await page.locator('dialog[open] form.write .ais .toggle').first().waitFor();
      const formScrollWidth = await page.evaluate(() => {
        const dlg = document.querySelector<HTMLElement>('dialog[open]')!;
        const seg = dlg.querySelector<HTMLElement>('form.write .seg')!;
        const ais = dlg.querySelector<HTMLElement>('form.write .ais')!;
        return Math.max(
          document.documentElement.scrollWidth,
          dlg.scrollWidth,
          seg.scrollWidth,
          ais.scrollWidth,
        );
      });
      return { ...base, formScrollWidth };
    },
  );
}

/** The state words of the tasks on the board, one of them with a long branch name, that are cut. */
async function cutTaskWords(dev: DevServer, width: number) {
  const opts = { width, height: 812, colorScheme: 'light', overCap: false } as const;
  return withBoardPage(dev, opts, async (page) => {
    const row = { ...task11Row(), seq: 970, branch: 't11-path-frames-of-the-protocol' };
    await page.evaluate(
      async ({ g, task }) => {
        const load = (spec: string) => new Function('s', 'return import(s)')(spec);
        const { homes } = await load('/src/lib/groups.svelte.ts');
        homes[0].groups.find((grp: { g: string }) => grp.g === g)!.apply([task]);
      },
      { g: website, task: row },
    );
    await page.locator(`#b-${t11Id} .pill`, { hasText: row.branch }).waitFor();
    return page
      .locator('.row-btn .pill')
      .evaluateAll((pills) =>
        pills.filter((el) => el.scrollWidth > el.clientWidth).map((el) => el.textContent),
      );
  });
}

const boardTextSelectors = [
  '.views a[aria-current="page"]',
  '.sec-head .num',
  '.sec-head h3',
  '.sec-head .stage',
  '.sec-head .wakes.over',
  '.part .head .sec-title',
  '.part .head .n',
  '.part .head .badge',
  '.task .num',
  '.task .title',
  '.task .pill',
  '.task .chip',
  '.entry .text',
  '.entry .meta',
  '.entry .meta button.link',
  '.entry .chip.ref',
  '.entry .adds .badge',
  '.entry .adds .btn-primary',
  'form.write .seg label',
  'form.write .refusal[role="alert"]',
  'form.write .toggle[aria-pressed="true"]',
];

const historySelectors = [
  'dialog[open] .revs ins',
  'dialog[open] .revs del',
  'dialog[open] .revs .head',
  'dialog[open] .revs .text',
];

function measureContrast(
  page: Page,
  selectors: string[],
  withUi: boolean,
): Promise<ContrastReport> {
  return page.evaluate(
    ({ list, includeUi }) => {
      const canvas = document.createElement('canvas');
      canvas.width = 1;
      canvas.height = 1;
      const ctx = canvas.getContext('2d')!;
      const composite = (colors: string[]) => {
        ctx.clearRect(0, 0, 1, 1);
        for (const color of colors) {
          ctx.fillStyle = color;
          ctx.fillRect(0, 0, 1, 1);
        }
        const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
        return [r, g, b];
      };
      const lin = (c: number) => {
        const v = c / 255;
        return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
      };
      const lum = ([r, g, b]: number[]) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
      const ratio = (a: number[], b: number[]) => {
        const [la, lb] = [lum(a), lum(b)];
        return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
      };
      const layers = (el: Element) => {
        const out: string[] = [];
        for (let node: Element | null = el; node; node = node.parentElement) {
          out.push(getComputedStyle(node).backgroundColor);
        }
        return out.reverse();
      };
      const textCheck = (sel: string) => {
        const els = [...document.querySelectorAll(sel)];
        const ratios = els.map((el) => {
          const bg = layers(el);
          return ratio(composite([...bg, getComputedStyle(el).color]), composite(bg));
        });
        return { label: sel, count: els.length, minRatio: Math.min(...ratios) };
      };
      const boardUi = () => {
        const boardBg = layers(document.querySelector('.board')!);
        const formBg = layers(document.querySelector('.in-place')!);
        const input = document.querySelector('form.write textarea.input')!;
        const toggle = document.querySelector('form.write .toggle[aria-pressed="true"]')!;
        const sky = getComputedStyle(document.querySelector('.entry .meta button.link')!).color;
        const borderRatio = (el: Element, bg: string[]) =>
          ratio(composite([...bg, getComputedStyle(el).borderTopColor]), composite(bg));
        return {
          bgLum: lum(composite(boardBg)),
          ui: [
            {
              label: 'textarea border on surface',
              count: 1,
              minRatio: borderRatio(input, layers(input)),
            },
            { label: 'textarea border on raised', count: 1, minRatio: borderRatio(input, formBg) },
            { label: 'toggle border on raised', count: 1, minRatio: borderRatio(toggle, formBg) },
            {
              label: 'sky on surface',
              count: 1,
              minRatio: ratio(composite([...boardBg, sky]), composite(boardBg)),
            },
            {
              label: 'sky on raised',
              count: 1,
              minRatio: ratio(composite([...formBg, sky]), composite(formBg)),
            },
          ],
        };
      };
      return {
        text: list.map(textCheck),
        ...(includeUi ? boardUi() : { bgLum: 0, ui: [] }),
      };
    },
    { list: selectors, includeUi: withUi },
  );
}

function readHistoryDecorations(page: Page): Promise<HistoryDecorations> {
  return page.evaluate(() => ({
    insDecoration: getComputedStyle(document.querySelector('dialog[open] .revs ins')!)
      .textDecorationLine,
    delDecoration: getComputedStyle(document.querySelector('dialog[open] .revs del')!)
      .textDecorationLine,
  }));
}

function assertContrastEntries(mode: string, entries: ContrastEntry[], least: number) {
  for (const entry of entries) {
    expect(entry.count, `${mode} ${entry.label} count`).toBeGreaterThan(0);
    expect(entry.minRatio, `${mode} ${entry.label}`).toBeGreaterThanOrEqual(least);
  }
}

async function openRefusedEntryForm(page: Page) {
  await page.locator(`#req-${req3Id} button.write`).click();
  await page.locator('form.write .seg label', { hasText: 'Question' }).click();
  await page.locator('form.write textarea').fill('Does it cover relays?');
  await page.locator('form.write .ais button', { hasText: 'Birch' }).click();
  await page.locator('form.write .btn-primary').click();
  await page.locator('form.write [role="alert"]').waitFor();
}

async function checkThemeContrast(page: Page, mode: 'light' | 'dark') {
  await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' });
  await page.evaluate(() => new Promise((frame) => requestAnimationFrame(frame)));
  const board = await measureContrast(page, boardTextSelectors, true);
  if (mode === 'light') expect(board.bgLum).toBeGreaterThan(0.7);
  else expect(board.bgLum).toBeLessThan(0.15);
  assertContrastEntries(mode, board.text, 4.5);
  assertContrastEntries(mode, board.ui, 3);

  await page.locator(`#b-${e825Id} .meta button.link`).click();
  await page.locator('dialog[open] .revs ins').first().waitFor();
  const history = await measureContrast(page, historySelectors, false);
  const marks = await readHistoryDecorations(page);
  expect(marks.insDecoration).toContain('underline');
  expect(marks.delDecoration).toContain('line-through');
  assertContrastEntries(mode, history.text, 4.5);
  await page.locator('dialog[open] footer button').click();
  await page.locator('dialog[open]').waitFor({ state: 'detached' });
}

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let home: BoardHome;
  let reader: ReturnType<typeof browser>;

  async function syncHome() {
    const target = home.synced + home.groups.size;
    await reader.connect();
    await vi.waitFor(() => expect(home.synced).toBe(target));
    await new Promise((applied) => setTimeout(applied));
    flushSync();
  }

  AfterEachScenario(async () => {
    restorePopoverStub();
    restoreClipboard();
    prefs.lang = 'en';
    prefs.theme = 'auto';
    localStorage.clear();
    await closePage();
  });

  Background(({ Given, And }) => {
    Given(
      'a group "Website" open in a browser of Alex, its owner, in English, at the address of its board',
      async () => {
        installPopoverStub();
        home = new BoardHome();
        seedMembers(home);
        reader = browser(home);
        homes.push(reader.store);
        await syncHome();
        openPage(`#/groups/${website}/board`);
      },
    );
    And(
      'the home holds REQ-3 "Show the connection path" at stage "working" with a confirmed brief of 4 agreements and 6 criteria, cap 200 and cost "Atlas work 20, Birch work 17"',
      () => {
        home.write(website, req3Row());
        home.write(website, brief3Row());
        flushSync();
      },
    );
    And(
      'tasks T-11 (done, branch "t11-proto", commit "9f2c1ab", "Atlas"), T-12 (active, "Atlas"), T-13 (queued, depends on T-12, "Birch") and T-14 (active, wait approval for Bob, "Cedar")',
      () => {
        home.write(website, task11Row());
        home.write(website, task12Row());
        home.write(website, task13Row());
        home.write(website, task14Row());
        flushSync();
      },
    );
    And(
      'entries E-812 (claim of "Atlas" on "internal/conn/switch.go"), E-820 (blocked, "Birch", refs E-812), E-822 (question, "Birch" to "Atlas"), E-825 (agreement approved by Alex, 3 versions) and E-830 (decision by "Secretary", no person)',
      () => {
        seedEntries(home);
        flushSync();
      },
    );
  });

  Scenario(
    "One section shows tasks and entries in the owner's groups (A12.71)",
    ({ Then, And, When }) => {
      Then(
        'the section "REQ-3 Show the connection path" is open with the pill "Working" and "37 wake-ups"',
        () => {
          const sec = one(`#req-${req3Id}`);
          expect(sec.classList.contains('open')).toBe(true);
          const heading = `${text(`#req-${req3Id} .sec-head .num`)} ${text(`#req-${req3Id} .sec-head h3`)}`;
          expect(heading).toBe('REQ-3 Show the connection path');
          expect(text(`#req-${req3Id} .sec-head .stage`)).toBe('Working');
          expect(text(`#req-${req3Id} .sec-head .wakes`)).toBe('37 wake-ups');
        },
      );
      And(
        'its groups are, in this order, "Blocked 3", "Questions 1", "Decisions 1", "Claims 2", "Agreements 1" and "Done 1"',
        () => {
          expect(groupHeaders(req3Id)).toEqual([
            'Blocked 3',
            'Questions 1',
            'Decisions 1',
            'Claims 2',
            'Agreements 1',
            'Done 1',
          ]);
        },
      );
      And(
        '"Blocked" lists "T-13 … waits for T-12", \'T-14 … waits for "Bob" (approval)\' and E-820 with the chip "E-812"',
        () => {
          expect(text(`[data-part="blocked"] #b-${t13Id} .num`)).toBe('T-13');
          expect(text(`[data-part="blocked"] #b-${t13Id} .pill`)).toBe('waits for T-12');
          expect(text(`[data-part="blocked"] #b-${t14Id} .num`)).toBe('T-14');
          expect(text(`[data-part="blocked"] #b-${t14Id} .pill`)).toBe(
            'waits for "Bob" (approval)',
          );
          expect(text(`[data-part="blocked"] #b-${e820Id} .chip.ref`)).toBe('E-812');
        },
      );
      And(
        '"Claims" lists "T-12 … working" and E-812 with the chip "internal/conn/switch.go"',
        () => {
          expect(text(`[data-part="claims"] #b-${t12Id} .num`)).toBe('T-12');
          expect(text(`[data-part="claims"] #b-${t12Id} .pill`)).toBe('working');
          expect(text(`[data-part="claims"] #b-${e812Id} .chip`)).toBe('internal/conn/switch.go');
        },
      );
      And(
        '"Done" lists "T-11 … done · branch t11-proto, commit 9f2c1ab" with the chip "t11-proto · 9f2c1ab"',
        () => {
          expect(text(`[data-part="done"] #b-${t11Id} .num`)).toBe('T-11');
          expect(text(`[data-part="done"] #b-${t11Id} .pill`)).toBe(
            'done · branch t11-proto, commit 9f2c1ab',
          );
          expect(text(`[data-part="done"] #b-${t11Id} .chip`)).toBe('t11-proto · 9f2c1ab');
        },
      );
      And('"Decisions" says "1 without a person"', () => {
        expect(text('[data-part="decisions"] .head .badge')).toBe('1 without a person');
      });
      When('the home writes T-13 active at work', () => {
        home.write(website, task13Row({ state: 'active', wait: null, depends: [] }));
        flushSync();
      });
      Then('"T-13" stands under "Claims" as "working" and "Blocked" counts 2', () => {
        expect(text(`[data-part="claims"] #b-${t13Id} .pill`)).toBe('working');
        expect(text('[data-part="blocked"] .head .n')).toBe('2');
      });
    },
  );

  Scenario('A task is opened and moved on the board (A12.72)', ({ When, Then, And }) => {
    When('Alex presses the row of T-12', () => {
      one<HTMLButtonElement>(`#b-${t12Id} .row-btn`).click();
      flushSync();
    });
    Then(
      'the task card of T-12 is shown under the row with its steps, "In progress", its menu "Actions on T-12" and its thread',
      () => {
        const tray = one(`#b-${t12Id} .tray`);
        expect(tray.querySelector('section.card')).not.toBeNull();
        expect(tray.querySelector('.steps')).not.toBeNull();
        expect(read(tray.querySelector('.card-head .badge')!)).toBe('In progress');
        expect(tray.querySelector('button[aria-label="Actions on T-12"]')).not.toBeNull();
        expect(tray.querySelector('.thread-fold')).not.toBeNull();
      },
    );
    And('the row\'s button has aria-expanded "true"', () => {
      expect(one(`#b-${t12Id} .row-btn`).getAttribute('aria-expanded')).toBe('true');
    });
    When('Alex chooses "Pause" in the menu', async () => {
      openPopover(one<HTMLButtonElement>(`#b-${t12Id} .tray button[aria-label="Actions on T-12"]`));
      buttonNamed(one(`#b-${t12Id} .tray .menu`), 'Pause')!.click();
      flushSync();
      await vi.waitFor(() => expect(cmdEnvelopes(home, 'task', 'pause')).toHaveLength(1));
    });
    Then('the home receives a signed "task" "pause" for T-12', () => {
      const [env] = cmdEnvelopes(home, 'task', 'pause');
      expectSigned(env);
      const cmd = p.decode(p.TaskCommand, env.p);
      expect(cmd).toMatchObject({ t: 'task', op: 'pause', g: website, id: t12Id });
    });
    When('the home writes T-12 paused by Alex', () => {
      home.write(
        website,
        task12Row({ state: 'paused', wait: { kind: 'manual', by: alexId, since: 1763700600000 } }),
      );
      flushSync();
    });
    Then('"T-12" stands under "Blocked" as \'paused by "Alex"\'', () => {
      expect(text(`[data-part="blocked"] #b-${t12Id} .pill`)).toBe('paused by "Alex"');
    });
  });

  Scenario('Cards are decided on the board (A12.73)', ({ Given, Then, And, When }) => {
    Given(
      'the home also holds REQ-4 "Export as CSV" at stage "offered" with a pending meeting card, and a pending decision card of T-12 for Alex',
      () => seedReq4AndDecision(home),
    );
    Then(
      'the head\'s "Board" has a dot that counts 2, and the overview row of REQ-4 says "1 needs you"',
      () => {
        const need = one('.views a[aria-current="page"] .need');
        expect(need.querySelector('i')).not.toBeNull();
        expect(read(need)).toBe('2');
        expect(read(overviewRow('REQ-4').querySelector('.badge.need')!)).toBe('1 needs you');
      },
    );
    And(
      'the overview row of REQ-3 shows the pictures of "Atlas", "Waits for Bob" and "1 needs you"',
      () => {
        const row = overviewRow('REQ-3');
        expect(row.querySelectorAll('.stack .av')).toHaveLength(1);
        expect(read(row.querySelector('.stack .sr')!)).toBe('Atlas');
        expect([...row.querySelectorAll('.badge')].map(read)).toEqual([
          'Waits for Bob',
          '1 needs you',
        ]);
      },
    );
    When('Alex opens the section of REQ-4', async () => {
      overviewRow('REQ-4').click();
      await tick();
      flushSync();
    });
    Then(
      'the plan shows the meeting card with "Start the meeting" and under it "Nothing here yet. Start the meeting, or skip it and the secretary writes the plan."',
      () => {
        const plan = one(`#req-${req4Id} .plan`);
        const slot = plan.querySelector(`#b-${meet4Id}`)!;
        const nothing = plan.querySelector('p.nothing')!;
        expect(buttonNamed(slot, 'Start the meeting')).toBeDefined();
        expect(read(nothing)).toBe(
          'Nothing here yet. Start the meeting, or skip it and the secretary writes the plan.',
        );
        const pos = slot.compareDocumentPosition(nothing);
        expect(pos & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      },
    );
    When('Alex presses "No meeting, go to the plan"', async () => {
      buttonNamed(one(`#req-${req4Id} .plan`), 'No meeting, go to the plan')!.click();
      flushSync();
      await vi.waitFor(() => expect(cmdEnvelopes(home, 'act')).toHaveLength(1));
    });
    Then('the home receives a signed "act" "skip" on that card', () => {
      const [env] = cmdEnvelopes(home, 'act');
      expectSigned(env);
      const act = p.decode(p.Act, env.p);
      expect(act).toMatchObject({ t: 'act', g: website, msg: meet4Id, action: 'skip' });
    });
    When('the home writes REQ-4 at stage "planning" with its meeting card skipped', () => {
      const held = find(website)!;
      const card = held.rows.get(`msg ${meet4Id}`) as p.MsgRow;
      home.write(
        website,
        example('row-msg-meeting-skipped', { id: meet4Id, by: card.by, body: card.body }),
      );
      home.write(website, { ...held.reqs.find((req) => req.id === req4Id)!, stage: 'planning' });
      flushSync();
    });
    Then('the track of REQ-4 reads "Meeting · not held"', () => {
      expect(text(`#req-${req4Id} .track .step[data-s="skip"] small`)).toBe('Meeting · not held');
    });
    And(
      'in the section of REQ-3 the decision card of T-12 stands under "Decisions" with its options',
      () => {
        const card = one(`#req-${req3Id} [data-part="decisions"] #b-${dec12Id} .card`);
        expect([...card.querySelectorAll('button.opt b')].map(read)).toEqual([
          'A · Header',
          'B · Footer',
        ]);
      },
    );
  });

  Scenario('A person writes, edits, approves and vetoes (A12.74)', ({ When, Then }) => {
    When(
      'Alex presses "Write on the board", chooses "Question", types "Does it cover relays?", asks "Birch" and presses "Write"',
      async () => {
        home.holdBoardPut = true;
        buttonNamed(one(`#req-${req3Id}`), 'Write on the board')!.click();
        flushSync();
        [...document.querySelectorAll<HTMLLabelElement>('form.write .seg label')]
          .find((label) => read(label) === 'Question')!
          .click();
        flushSync();
        fill(one<HTMLTextAreaElement>('form.write textarea'), 'Does it cover relays?');
        flushSync();
        buttonNamed(one('form.write .ais'), 'Birch')!.click();
        flushSync();
        buttonNamed(one('form.write'), 'Write')!.click();
        flushSync();
        await vi.waitFor(() => expect(cmdEnvelopes(home, 'board', 'put')).toHaveLength(1));
      },
    );
    Then(
      'the home receives a signed "board" "put" with kind "question", that text, to "Birch" and the id of REQ-3',
      () => {
        const [env] = cmdEnvelopes(home, 'board', 'put');
        expectSigned(env);
        const cmd = p.decode(p.BoardPut, env.p);
        expect(cmd).toMatchObject({
          t: 'board',
          op: 'put',
          g: website,
          req: req3Id,
          kind: 'question',
          text: 'Does it cover relays?',
          named: [birchId],
        });
      },
    );
    When(
      'the home answers "conflict" with the message "Birch takes no part in this requirement: use ask"',
      async () => {
        home.releasePut({
          err: { code: 'conflict', msg: 'Birch takes no part in this requirement: use ask' },
        });
        await vi.waitFor(() => {
          flushSync();
          expect(all('form.write [role="alert"]')).toHaveLength(1);
        });
      },
    );
    Then(
      "the form stays open with its text and says in the reader's words that the board does not allow it now, as an alert",
      () => {
        expect(one<HTMLTextAreaElement>('form.write textarea').value).toBe('Does it cover relays?');
        expect(text('form.write [role="alert"]')).toBe(
          'Not possible now: the board is not in a state that allows it. It may have changed meanwhile.',
        );
      },
    );
    When(
      'Alex switches to "Blocked", types "Waiting on the path claim", picks "E-812" and presses "Write"',
      async () => {
        home.holdBoardPut = false;
        [...document.querySelectorAll<HTMLLabelElement>('form.write .seg label')]
          .find((label) => read(label) === 'Blocked')!
          .click();
        flushSync();
        fill(one<HTMLTextAreaElement>('form.write textarea'), 'Waiting on the path claim');
        flushSync();
        const submit = buttonNamed(one('form.write'), 'Write')!;
        expect(submit.disabled).toBe(true);
        [...one('form.write .ais').querySelectorAll<HTMLButtonElement>('button')]
          .find((btn) => read(btn).startsWith('E-812'))!
          .click();
        flushSync();
        expect(submit.disabled).toBe(false);
        submit.click();
        flushSync();
        await vi.waitFor(() => expect(cmdEnvelopes(home, 'board', 'put')).toHaveLength(2));
      },
    );
    Then(
      'the home receives a signed "board" "put" with kind "blocked", that text, refs E-812, no named AIs and the id of REQ-3',
      () => {
        const env = cmdEnvelopes(home, 'board', 'put')[1];
        expectSigned(env);
        const cmd = p.decode(p.BoardPut, env.p);
        expect(cmd).toMatchObject({
          t: 'board',
          op: 'put',
          g: website,
          req: req3Id,
          kind: 'blocked',
          text: 'Waiting on the path claim',
          refs: [e812Id],
          named: [],
        });
        expect(cmd.what).toBeUndefined();
      },
    );
    When('Alex opens the menu of E-830', () => {
      openPopover(one<HTMLButtonElement>(`#b-${e830Id} button.more`));
    });
    Then(
      'it offers "Edit", "Close", "Veto", "Approve", "History" and "Add to project memory"',
      () => {
        expect(texts(`#b-${e830Id} .pop-menu .pop-item`)).toEqual([
          'Edit',
          'Close',
          'Veto',
          'Approve',
          'History',
          'Add to project memory',
        ]);
      },
    );
    When('Alex presses "Approve" on E-830', async () => {
      buttonNamed(one(`#b-${e830Id} .pop-menu`), 'Approve')!.click();
      flushSync();
      await vi.waitFor(() => expect(cmdEnvelopes(home, 'board', 'ok')).toHaveLength(1));
    });
    Then('the home receives a signed "board" "ok" for E-830', () => {
      const [env] = cmdEnvelopes(home, 'board', 'ok');
      expectSigned(env);
      const cmd = p.decode(p.BoardCommand, env.p);
      expect(cmd).toMatchObject({ t: 'board', op: 'ok', g: website, id: e830Id });
    });
    When('the same board is open in a browser of Bob, a member', async () => {
      await closePage();
      reader = browser(home, bobUser);
      homes.push(reader.store);
      await syncHome();
      openPage(`#/groups/${website}/board`);
    });
    Then(
      'the menu of E-830 offers "Veto", "Approve", "History" and "Add to project memory" and nothing else',
      () => {
        openPopover(one<HTMLButtonElement>(`#b-${e830Id} button.more`));
        expect(texts(`#b-${e830Id} .pop-menu .pop-item`)).toEqual([
          'Veto',
          'Approve',
          'History',
          'Add to project memory',
        ]);
      },
    );
    When('Bob chooses "Veto", types "Too hidden" and confirms', async () => {
      buttonNamed(one(`#b-${e830Id} .pop-menu`), 'Veto')!.click();
      flushSync();
      const dlg = one<HTMLDialogElement>('dialog[open]');
      fill(dlg.querySelector<HTMLTextAreaElement>('textarea')!, 'Too hidden');
      flushSync();
      dlg
        .querySelector('form')!
        .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      flushSync();
      await vi.waitFor(() => expect(cmdEnvelopes(home, 'board', 'veto')).toHaveLength(1));
    });
    Then('the home receives a signed "board" "veto" for E-830 with the text "Too hidden"', () => {
      const [env] = cmdEnvelopes(home, 'board', 'veto');
      expectSigned(env);
      const cmd = p.decode(p.BoardVeto, env.p);
      expect(cmd).toMatchObject({
        t: 'board',
        op: 'veto',
        g: website,
        id: e830Id,
        text: 'Too hidden',
      });
    });
  });

  Scenario('The history shows every version and restores one (A12.75)', ({ When, Then, And }) => {
    When('Alex presses "v3" on E-825', () => {
      home.holdRevFetch = true;
      one<HTMLButtonElement>(`#b-${e825Id} .meta button.link`).click();
      flushSync();
    });
    Then(
      'the dialog reads "Loading the board…" until the fetch of kind "rev" for E-825 answers',
      async () => {
        const dlg = one<HTMLDialogElement>('dialog[open]');
        expect(read(dlg.querySelector('.loading')!)).toBe('Loading the board…');
        await vi.waitFor(() => expect(home.revHeld).toBe(true));
        expect(read(dlg.querySelector('.loading')!)).toBe('Loading the board…');
        home.releaseRev();
        await vi.waitFor(() => {
          flushSync();
          expect(dlg.querySelectorAll('.revs li')).toHaveLength(3);
        });
        expect(fetchesOf(home, 'rev')).toEqual([
          expect.objectContaining({ t: 'fetch', g: website, kind: 'rev', entry: e825Id }),
        ]);
      },
    );
    And('it then lists "v3", "v2" and "v1" with their writers, times and texts', () => {
      const items = all('dialog[open] .revs li');
      expect(items.map((li) => read(li.querySelector('.head b')!))).toEqual(['v3', 'v2', 'v1']);
      expect(items.map((li) => read(li.querySelector('.head')!))).toEqual([
        expect.stringContaining('Alex'),
        expect.stringContaining('Birch'),
        expect.stringContaining('Atlas'),
      ]);
      for (const li of items) {
        const time = li.querySelector('time')!;
        expect(time.getAttribute('datetime')).toMatch(/^\d{4}-\d{2}-\d{2}T/);
        expect(read(time).length).toBeGreaterThan(0);
      }
      const kept = (li: Element) => {
        const copy = li.querySelector('.text')!.cloneNode(true) as Element;
        for (const gone of copy.querySelectorAll('del, .sr')) gone.remove();
        return read(copy);
      };
      expect(items.map(kept)).toEqual([v3Text, v2Text, v1Text]);
    });
    And(
      'between v2 and v3 the word that came is underlined, and the word that went has a line through it',
      () => {
        const v3 = all('dialog[open] .revs li')[0];
        const ins = v3.querySelector('ins')!;
        const del = v3.querySelector('del')!;
        expect(visibleText(ins)).toBe('use');
        expect(visibleText(del)).toBe('carry');
      },
    );
    When('Alex presses "Restore this version" on v1', async () => {
      const v1 = all('dialog[open] .revs li')[2];
      buttonNamed(v1, 'Restore this version')!.click();
      flushSync();
      await vi.waitFor(() => {
        flushSync();
        expect(cmdEnvelopes(home, 'board', 'put')).toHaveLength(1);
        expect(all('dialog[open]')).toEqual([]);
      });
    });
    Then('the home receives a signed "board" "put" for E-825 with the text of v1', () => {
      const [env] = cmdEnvelopes(home, 'board', 'put');
      expectSigned(env);
      const cmd = p.decode(p.BoardPut, env.p);
      expect(cmd).toMatchObject({
        t: 'board',
        op: 'put',
        g: website,
        id: e825Id,
        req: req3Id,
        kind: 'agreement',
        text: v1Text,
      });
    });
    When('the fetch fails', async () => {
      home.refuseFetch = 'home_unreachable';
      one<HTMLButtonElement>(`#b-${e825Id} .meta button.link`).click();
      flushSync();
      await vi.waitFor(() => {
        flushSync();
        expect(all('dialog[open] .fail[role="alert"]')).toHaveLength(1);
      });
    });
    Then('the dialog shows the failure block with "Try again"', () => {
      const dlg = one<HTMLDialogElement>('dialog[open]');
      expect(read(dlg.querySelector('.fail[role="alert"]')!)).toContain('home_unreachable');
      expect(buttonNamed(dlg, 'Try again')).toBeDefined();
    });
  });

  Scenario('The cost table, the reminder and the archive (A12.76)', ({ When, Then, Given }) => {
    When('Alex presses "37 wake-ups"', async () => {
      one<HTMLButtonElement>(`#req-${req3Id} button.wakes`).click();
      await tick();
      flushSync();
    });
    Then(
      'the table lists "Atlas" with work 20 and "Birch" with work 17, the total 37 and "Remind at 200"',
      () => {
        const pop = one(`#req-${req3Id} .pop`);
        expect('open' in pop.dataset).toBe(true);
        const rows = [...pop.querySelectorAll('tbody tr')].map(rowCells);
        expect(rows).toEqual([
          ['Atlas', '0', '20', '20'],
          ['Birch', '0', '17', '17'],
        ]);
        expect(rowCells(pop.querySelector('tfoot tr')!)).toEqual(['Total', '37']);
        expect(read(pop.querySelector('.remind')!)).toContain('Remind at 200');
      },
    );
    When('Alex changes the reminder to 30', async () => {
      const pop = one(`#req-${req3Id} .pop`);
      pop.querySelector<HTMLButtonElement>('button[aria-label="Change the reminder"]')!.click();
      await tick();
      flushSync();
      fill(pop.querySelector<HTMLInputElement>('input[type="number"]')!, '30');
      flushSync();
      pop
        .querySelector('form.cap')!
        .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      flushSync();
      await vi.waitFor(() => expect(cmdEnvelopes(home, 'req', 'set')).toHaveLength(1));
    });
    Then('the home receives a signed "req" "set" with cap 30', () => {
      const [env] = cmdEnvelopes(home, 'req', 'set');
      expectSigned(env);
      const cmd = p.decode(p.ReqSet, env.p);
      expect(cmd).toMatchObject({ t: 'req', op: 'set', g: website, id: req3Id, cap: 30 });
    });
    When('the home writes REQ-3 over with cap 30', () => {
      home.write(website, req3Row({ cap: 30, over: true }));
      flushSync();
    });
    Then('the head\'s button reads "Over 30"', () => {
      expect(text(`#req-${req3Id} .sec-head .wakes`)).toBe('Over 30');
    });
    Then(
      'the menu of REQ-3 offers "Rename" and "Remind at", and no "Archive" while its tasks run',
      () => {
        openPopover(one<HTMLButtonElement>(`#req-${req3Id} .sec-head button[popovertarget]`));
        expect(texts(`#req-${req3Id} .sec-head .pop-menu .pop-item`)).toEqual([
          'Rename',
          'Remind at',
        ]);
        one(`#req-${req3Id} .sec-head .pop-menu`).hidePopover();
      },
    );
    Given(
      'the home holds an archived REQ-1 "Dark icons" whose entries this browser does not hold',
      async () => {
        reader.drop();
        seedArchivedReq1(home);
        await closePage();
        reader = browser(home);
        homes.push(reader.store);
        await syncHome();
        openPage(`#/groups/${website}/board`);
        expect(find(website)!.entries(req1Id)).toEqual([]);
      },
    );
    When('Alex opens "Archived (1)" and then REQ-1', async () => {
      buttonNamed(one('.board'), 'Archived (1)')!.click();
      flushSync();
      one<HTMLButtonElement>(`#req-${req1Id} .sec-head .chev`).click();
      flushSync();
      await vi.waitFor(() => {
        flushSync();
        expect(all(`#req-${req1Id} #b-${e510Id}`)).toHaveLength(1);
      });
    });
    Then(
      'the browser sends a fetch of kind "board" for REQ-1 and shows its entries without "Write on the board" and with no menu but "History" and "Add to project memory"',
      () => {
        expect(fetchesOf(home, 'board')).toEqual([
          expect.objectContaining({ t: 'fetch', g: website, kind: 'board', req: req1Id }),
        ]);
        expect(text(`#req-${req1Id} #b-${e510Id} .text`)).toBe(
          'Icons follow the dark surface tokens.',
        );
        expect(buttonNamed(one(`#req-${req1Id}`), 'Write on the board')).toBeUndefined();
        openPopover(one<HTMLButtonElement>(`#req-${req1Id} #b-${e510Id} button.more`));
        expect(texts(`#req-${req1Id} #b-${e510Id} .pop-menu .pop-item`)).toEqual([
          'History',
          'Add to project memory',
        ]);
      },
    );
  });

  Scenario('Without a connection the board is read only (A12.77)', ({ When, Then, And }) => {
    When("the connection to the group's home is lost", () => {
      home.write(website, decision12Row());
      flushSync();
      one<HTMLButtonElement>(`#b-${t12Id} .row-btn`).click();
      flushSync();
      reader.drop();
      flushSync();
    });
    Then('the sections and their lines stay', () => {
      expect(text(`#req-${req3Id} .sec-head h3`)).toBe('Show the connection path');
      expect(groupHeaders(req3Id)).toHaveLength(6);
      expect(all(`#req-${req3Id} .entry`)).toHaveLength(5);
    });
    And(
      '"Write on the board", the menus of the entries, the buttons of the cards and the actions of the task card are disabled',
      () => {
        expect(one<HTMLButtonElement>(`#req-${req3Id} button.write`).disabled).toBe(true);
        const menus = all<HTMLButtonElement>('.entry button.more');
        expect(menus.length).toBeGreaterThan(0);
        for (const btn of menus) expect(btn.disabled).toBe(true);
        const cardBtns = all<HTMLButtonElement>('[data-part="decisions"] .slot .card button');
        expect(cardBtns.length).toBeGreaterThan(0);
        for (const btn of cardBtns) expect(btn.disabled).toBe(true);
        const taskActs = all<HTMLButtonElement>(`#b-${t12Id} .tray .menu button.item`);
        expect(taskActs.length).toBeGreaterThan(0);
        for (const btn of taskActs) expect(btn.disabled).toBe(true);
      },
    );
    And(
      'the line "Not connected to this group\'s computer. You can read; changes wait until it is back." stands under the section head',
      () => {
        expect(text(`#req-${req3Id} .sec-body > .offline`)).toBe(
          "Not connected to this group's computer. You can read; changes wait until it is back.",
        );
      },
    );
    When('the connection is back', async () => {
      await syncHome();
    });
    Then('they are enabled and the line is gone', () => {
      expect(one<HTMLButtonElement>(`#req-${req3Id} button.write`).disabled).toBe(false);
      for (const btn of all<HTMLButtonElement>('.entry button.more')) {
        expect(btn.disabled).toBe(false);
      }
      const opts = all<HTMLButtonElement>('[data-part="decisions"] .slot .card button.opt');
      expect(opts.length).toBeGreaterThan(0);
      for (const btn of opts) expect(btn.disabled).toBe(false);
      expect(one<HTMLInputElement>('[data-part="decisions"] .slot .card input').disabled).toBe(
        false,
      );
      const taskActs = all<HTMLButtonElement>(`#b-${t12Id} .tray .menu button.item`);
      expect(taskActs.length).toBeGreaterThan(0);
      for (const btn of taskActs) expect(btn.disabled).toBe(false);
      expect(all(`#req-${req3Id} .offline`)).toEqual([]);
    });
  });

  Scenario(
    'On a phone, and for the keyboard and a screen reader (A12.78)',
    ({ Given, Then, And, When }) => {
      let scrolled: ScrollIntoViewOptions[] = [];
      let copied: string[] = [];
      const dev = devChromium(
        '?nomock#/groups',
        'nav',
        "Promise.all([import('/src/lib/groups.svelte.ts'), import('/features/home.ts')])",
      );

      Given('the same board at 375 px', async () => {
        await closePage();
        homes.push(reader.store);
        openPage(`#/groups/${website}/board`, 375);
      });
      Then(
        'the overview is not drawn for one requirement and the section head scrolls with the page',
        async () => {
          expect(all('.overview')).toEqual([]);
          const layout = await measurePhoneLayout(dev);
          expect(layout.overviewCount).toBe(0);
          expect(layout.headPosition).toBe('static');
          expect(layout.afterTop).toBeLessThan(layout.beforeTop - 50);
          expect(layout.scrollWidth).toBeLessThanOrEqual(375);
          expect(layout.formScrollWidth).toBeLessThanOrEqual(375);
        },
      );
      And('the state words of the tasks are whole, also at 320 px', async () => {
        expect(await cutTaskWords(dev, 375)).toEqual([]);
        expect(await cutTaskWords(dev, 320)).toEqual([]);
      });
      And('the actions of an entry open in a bottom sheet', () => {
        one<HTMLButtonElement>(`#b-${e830Id} button.more`).click();
        flushSync();
        const dlg = one<HTMLDialogElement>('dialog.dlg[open]');
        expect(dlg.querySelector('.pop-sheet')).not.toBeNull();
        expect(texts('dialog.dlg[open] .pop-sheet .pop-item')).toEqual([
          'Edit',
          'Close',
          'Veto',
          'Approve',
          'History',
          'Add to project memory',
        ]);
        buttonNamed(dlg, 'Cancel')!.click();
        flushSync();
      });
      And(
        '"Chat", "Board" and "Live" are links in a navigation, "Board" with aria-current "page"',
        () => {
          const links = all<HTMLAnchorElement>('nav.views a');
          expect(links.map(read)).toEqual(['Chat', 'Board', 'Live']);
          expect(links[0].getAttribute('aria-current')).toBeNull();
          expect(links[1].getAttribute('aria-current')).toBe('page');
        },
      );
      When('Alex presses the chip "E-812" on E-820', async () => {
        scrolled = [];
        const target = one(`#b-${e812Id}`);
        target.scrollIntoView = (opts?: boolean | ScrollIntoViewOptions) => {
          if (opts && typeof opts === 'object') scrolled.push(opts);
        };
        one<HTMLButtonElement>(`#b-${e820Id} button.chip.ref`).click();
        await tick();
        flushSync();
      });
      Then('the row of E-812 is in view and has the focus', () => {
        expect(scrolled).toEqual([{ block: 'center' }]);
        expect(document.activeElement).toBe(one(`#b-${e812Id}`));
      });
      When('Alex presses the chip "t11-proto · 9f2c1ab"', async () => {
        copied = [];
        stubClipboard(async (value) => {
          copied.push(value);
        });
        one<HTMLButtonElement>(`#b-${t11Id} button.chip`).click();
        await vi.waitFor(() => {
          flushSync();
          expect(text('.app > [role="status"]')).toBe('Copied');
        });
      });
      Then('the polite live region says "Copied"', () => {
        expect(copied).toEqual(['9f2c1ab']);
        expect(text('.app > [role="status"]')).toBe('Copied');
      });
      And(
        'the contrast scenario of web_a11y.feature passes on the board in both themes',
        async () => {
          await withBoardPage(
            dev,
            { width: 1280, height: 900, colorScheme: 'light', overCap: true },
            async (page) => {
              await openRefusedEntryForm(page);
              await checkThemeContrast(page, 'light');
              await checkThemeContrast(page, 'dark');
            },
          );
        },
      );
    },
  );
});

describe('States board preview', () => {
  afterEach(() => closePage());

  it('renders the board section as connected with write enabled', async () => {
    openPage('#/states');
    await vi.waitFor(() => {
      flushSync();
      expect(all('#states-board')).toHaveLength(1);
    });
    const section = one('section[aria-labelledby="states-board"]');
    expect(section.querySelectorAll('.overview button.req')).toHaveLength(2);
    expect([...section.querySelectorAll('.offline')]).toEqual([]);
    expect(section.querySelector<HTMLButtonElement>('button.write')!.disabled).toBe(false);
  });
});
