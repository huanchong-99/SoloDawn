import 'fake-indexeddb/auto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { IDBFactory } from 'fake-indexeddb';
import { flushSync, tick } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import { expect, vi } from 'vitest';
import { find, type Home, homes } from '../src/lib/groups.svelte';
import type { Path, Source } from '../src/lib/net.svelte';
import { nodes } from '../src/lib/nodes.svelte';
import { accents, announcement, prefs } from '../src/lib/prefs.svelte';
import * as p from '../src/lib/proto';
import { reminderKinds } from '../src/lib/push';
import { ActHome, browser, example, ownedNode, owner, user } from './home';
import { all, closePage, field, fill, go, one, openPage, read, text, texts, type } from './page';
import { FakePC } from './peer-fakes';

const feature = await loadFeature('../features/web_a11y.feature');

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const docs = 'ZG9jcy1ncm91cC0wMDAwMQ';
const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const codex = '1PC8WineBrUQ-apCjx7tug';
const claude = 'LXCZmuGAXkvO-bSrOkuCfw';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const briefId = 'KaiCW9JC8UOG7lKNduDo8Q';
const approvalId = 'netluHiPQf-UoheEIBfbLw';
const decisionId = 'hq411Ypqo7V0LflO-dcWIg';
const req3Id = 'w_e99TfEZyQ5LEQo5H4EwQ';
const req4Id = 'req-4-export-csv';
const reqTaskId = 'L9B9YjOaMg_DDo33YLJPkA';
const claimId = '4YuzcPL24dPeYI3-P46eQA';
const boardDecId = 'Qqma4ORmx2x8hsnZpGmJiA';
const boardApprovalId = 'ap-req-3';
const paths = new SvelteMap<Home, Path | undefined>();
const tab = new SvelteMap<'other', boolean>();

vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => ({
      net: {
        source,
        homes,
        path: (home: Home) => (home.ctl ? paths.get(home) : undefined),
        get otherTab() {
          return tab.get('other') ?? false;
        },
        useHere: () => tab.set('other', false),
      },
      stop: () => {},
    }),
  };
});

class QuietSocket {
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  send() {}
  close() {}
}

/** The text of the elements that `aria-labelledby` or `aria-describedby` of an element names. */
const pointed = (el: Element, attr: 'aria-labelledby' | 'aria-describedby') =>
  (el.getAttribute(attr) ?? '')
    .split(' ')
    .filter(Boolean)
    .map((id) => read(document.getElementById(id)!))
    .join(' ');
const described = (el: Element) => pointed(el, 'aria-describedby');
/** The text of an element as a screen reader reads it: without what is hidden from it. */
function heard(el: Element) {
  const copy = el.cloneNode(true) as Element;
  for (const hidden of copy.querySelectorAll('[aria-hidden="true"]')) hidden.remove();
  return read(copy);
}
/** What names an element: the parts it points at, its `aria-label`, its label, or its text. */
const named = (el: Element) =>
  pointed(el, 'aria-labelledby') ||
  el.getAttribute('aria-label') ||
  heard((el as HTMLInputElement).labels?.[0] ?? el);

const buttonNamed = (root: ParentNode, label: string) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((btn) =>
    named(btn).includes(label),
  )!;

type Rgb = [number, number, number];

function parseHex(hex: string): Rgb {
  const raw = hex.trim().slice(1);
  return [0, 2, 4].map((idx) => Number.parseInt(raw.slice(idx, idx + 2), 16) / 255) as Rgb;
}

const mixRgb = (fg: Rgb, weight: number, bg: Rgb): Rgb =>
  fg.map((ch, idx) => ch * weight + bg[idx] * (1 - weight)) as Rgb;

const channelLum = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);

function contrast(a: Rgb, b: Rgb): number {
  const lumA = 0.2126 * channelLum(a[0]) + 0.7152 * channelLum(a[1]) + 0.0722 * channelLum(a[2]);
  const lumB = 0.2126 * channelLum(b[0]) + 0.7152 * channelLum(b[1]) + 0.0722 * channelLum(b[2]);
  return (Math.max(lumA, lumB) + 0.05) / (Math.min(lumA, lumB) + 0.05);
}

// sRGB from OKLCH, unclipped: a channel outside 0 to 1 is a colour sRGB cannot show.
function parseOklch(l: number, c: number, h: number): Rgb {
  const [a, b] = [c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)];
  const [lc, mc, sc] = [
    l + 0.3963377774 * a + 0.2158037573 * b,
    l - 0.1055613458 * a - 0.0638541728 * b,
    l - 0.0894841775 * a - 1.291485548 * b,
  ].map((v) => v ** 3);
  return [
    4.0767416621 * lc - 3.3077115913 * mc + 0.2309699292 * sc,
    -1.2684380046 * lc + 2.6097574011 * mc - 0.3413193965 * sc,
    -0.0041960863 * lc - 0.7034186147 * mc + 1.707614701 * sc,
  ].map((v) => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055)) as Rgb;
}

const lastNumber = (css: string, name: string) =>
  Number([...css.matchAll(new RegExp(`--${name}:\\s*([\\d.]+)\\s*;`, 'g'))].at(-1)?.[1]);

// A tinted token: light-dark() of two oklch(L calc(C * var(--tint)) var(--hue)).
const tinted = String.raw`oklch\(([\d.]+) calc\(([\d.]+) \* var\(--tint\)\) var\(--hue\)\)`;

function addTintedTokens(css: string, mode: 'light' | 'dark', palette: Record<string, Rgb>) {
  const [hue, tint] = [lastNumber(css, 'hue'), lastNumber(css, 'tint')];
  for (const match of css.matchAll(
    new RegExp(String.raw`--([\w-]+):\s*light-dark\(\s*${tinted},\s*${tinted}\s*\)`, 'g'),
  )) {
    const [l, c] = mode === 'light' ? [match[2], match[3]] : [match[4], match[5]];
    palette[match[1]] = parseOklch(Number(l), Number(c) * tint, hue);
  }
}

// A fill mixed from two colours: color-mix(in srgb, var(--fg) N%, var(--bg)).
const mixed = String.raw`color-mix\(in srgb,\s*var\(--([\w-]+)\)\s*(\d+)%,\s*var\(--([\w-]+)\)\)`;

function parsePalette(css: string, mode: 'light' | 'dark'): Record<string, Rgb> {
  const palette: Record<string, Rgb> = {};
  for (const match of css.matchAll(
    /--([\w-]+):\s*light-dark\((#[0-9a-f]{6}),\s*(#[0-9a-f]{6})\)/gi,
  )) {
    palette[match[1]] = parseHex(mode === 'light' ? match[2] : match[3]);
  }
  addTintedTokens(css, mode, palette);
  for (const match of css.matchAll(/--([\w-]+):\s*(#[0-9a-f]{6})\s*;/gi)) {
    palette[match[1]] = parseHex(match[2]);
  }
  for (const match of css.matchAll(new RegExp(String.raw`--([\w-]+):\s*${mixed}`, 'gi'))) {
    palette[match[1]] = mixRgb(palette[match[2]], Number(match[3]) / 100, palette[match[4]]);
  }
  // A fill mixed in other parts in each theme: light-dark() of two color-mix().
  for (const match of css.matchAll(
    new RegExp(String.raw`--([\w-]+):\s*light-dark\(\s*${mixed},\s*${mixed}\s*\)`, 'gi'),
  )) {
    const [fg, part, bg] = mode === 'light' ? match.slice(2, 5) : match.slice(5, 8);
    palette[match[1]] = mixRgb(palette[fg], Number(part) / 100, palette[bg]);
  }
  return palette;
}

// Text, icons and badges: 4.5 to 1. Every surface is tinted with the theme colour, so each text
// colour is held on each surface it can stand on.
const surfaces = [
  'bg',
  'surface',
  'surface-2',
  'surface-3',
  'raised',
  'raised-2',
  'mine',
  'sky-soft',
];
const textPairs: [string, string][] = [
  ...['text', 'text-2', 'text-3', 'sky', 'dawn-text', 'ok', 'danger'].flatMap((fg) =>
    surfaces.map((bg): [string, string] => [fg, bg]),
  ),
  ['text', 'ok-soft'],
  ['text', 'danger-soft'],
  ['text', 'dawn-soft'],
  ['dawn-text', 'dawn-soft'],
  ['ok', 'ok-soft'],
  ['danger', 'danger-soft'],
  ['on-sky', 'sky'],
  ['on-dawn', 'dawn'],
  ['on-ok', 'ok'],
  ['on-danger', 'danger'],
  ['term-fg', 'term-bg'],
  ['term-dim', 'term-bg'],
  ['term-green', 'term-bg'],
  ['term-yellow', 'term-bg'],
  ['term-blue', 'term-bg'],
  ['term-red', 'term-bg'],
];
// Control borders and the focus ring: 3 to 1. The accent against the hairline and the inset fill
// keeps a chosen border and the ring seen with a neutral accent too.
const uiPairs: [string, string][] = [
  ['line-strong', 'bg'],
  ['line-strong', 'surface'],
  ['line-strong', 'surface-2'],
  ['line-strong', 'surface-3'],
  ['line-strong', 'raised'],
  ['sky', 'bg'],
  ['sky', 'surface'],
  ['sky', 'surface-2'],
  ['sky', 'raised'],
  ['sky', 'line'],
];

function expectContrast(
  where: string,
  palette: Record<string, Rgb>,
  pairs: [string, string][],
  least: number,
) {
  for (const [fg, bg] of pairs) {
    expect(contrast(palette[fg], palette[bg]), `${where} ${fg} on ${bg}`).toBeGreaterThanOrEqual(
      least,
    );
  }
}

// The hue of a colour in degrees, as HSL has it.
function hue([r, g, b]: Rgb): number {
  const max = Math.max(r, g, b);
  const span = max - Math.min(r, g, b);
  if (span === 0) return 0;
  const sector =
    max === r
      ? (g - b) / span + (g < b ? 6 : 0)
      : max === g
        ? (b - r) / span + 2
        : (r - g) / span + 4;
  return sector * 60;
}

function hueDistance(a: Rgb, b: Rgb): number {
  const apart = Math.abs(hue(a) - hue(b));
  return Math.min(apart, 360 - apart);
}

interface WriteCancelSnap {
  statusBefore: string;
  statusAfterTyping: string;
  counterLive: Element | null;
  writeFocus: Element | null;
}

interface PhoneBoardSnap {
  full: string | undefined;
  inert: boolean[];
  focus: Element | null;
  boardInertAfter: boolean;
}

function openReq3() {
  const chev = one<HTMLButtonElement>(`#req-${req3Id} .chev`);
  if (chev.getAttribute('aria-expanded') === 'false') {
    chev.click();
    flushSync();
  }
}

function expectBoardLandmarksEn() {
  expect(named(one('nav.views'))).toBe('Views of the group');
  const boardLink = one('nav.views a[aria-current="page"]');
  expect(boardLink.getAttribute('href')).toBe(`#/groups/${website}/board`);
  expect(one('nav.views .need').getAttribute('aria-hidden')).toBe('true');
  expect(text('nav.views .sr')).toBe('(1 needs you)');
  expect(named(boardLink)).toBe('Board (1 needs you)');
  expect(named(one('div.board[role="region"]'))).toBe('Board');
  expect(named(one('section.overview'))).toBe('Requirements');
  expect(named(one(`#req-${req3Id}`))).toBe('REQ-3 Show the connection path');
  expect(read(one(`#b-${claimId} .meta .sr`))).toContain('E-812');
  expect(read(one(`#b-${boardDecId} .meta .sr`))).toContain('E-830');
}

function expectBoardGroupsAndControls() {
  const parts = all(`#req-${req3Id} .part`);
  expect(parts.length).toBeGreaterThanOrEqual(2);
  for (const part of parts) {
    const heading = part.querySelector('h4')!;
    expect(part.tagName).toBe('DIV');
    expect(part.getAttribute('role')).toBe('group');
    expect(part.getAttribute('aria-labelledby')).toBe(heading.id);
    expect(named(part)).toBe(read(heading));
  }
  const controls = all('.board button, .board a, .board input, .board textarea');
  expect(controls.length).toBeGreaterThan(0);
  for (const el of controls) expect(named(el).length).toBeGreaterThan(0);
}

function expectBoardLandmarksZh() {
  prefs.lang = 'zh-CN';
  flushSync();
  expect(named(one('nav.views'))).toBe('群的视图');
  expect(text('nav.views .sr')).toBe('(1 件等你)');
  expect(named(one('nav.views a[aria-current="page"]'))).toBe('黑板 (1 件等你)');
  expect(named(one('div.board[role="region"]'))).toBe('黑板');
  expect(named(one('section.overview'))).toBe('需求');
  prefs.lang = 'en';
  flushSync();
}

async function exerciseWriteCancel(sec: Element): Promise<WriteCancelSnap> {
  const statusBefore = text('.app > [role="status"]');
  buttonNamed(sec, 'Write on the board').click();
  flushSync();
  const form = one(`#req-${req3Id} form.write`);
  fill(form.querySelector<HTMLTextAreaElement>('textarea')!, 'Draft board note.');
  flushSync();
  for (const el of form.querySelectorAll('button, input, textarea')) {
    expect(named(el).length).toBeGreaterThan(0);
  }
  const counterLive = form.querySelector('.left')!.closest('[aria-live], [role="status"]');
  const statusAfterTyping = text('.app > [role="status"]');
  buttonNamed(form, 'Cancel').click();
  flushSync();
  await tick();
  await tick();
  return { statusBefore, statusAfterTyping, counterLive, writeFocus: document.activeElement };
}

async function exerciseEditCancel(entryId: string): Promise<Element | null> {
  const menu = one(`#b-${entryId} .pop-menu`);
  menu.hidePopover = vi.fn();
  buttonNamed(menu, 'Edit').click();
  flushSync();
  await tick();
  const form = one(`#b-${entryId} form.write`);
  buttonNamed(form, 'Cancel').click();
  flushSync();
  await tick();
  await tick();
  return document.activeElement;
}

async function exercisePhoneBoardPanel(): Promise<PhoneBoardSnap> {
  const saved = [...homes];
  await closePage();
  homes.push(...saved);
  openPage(`#/groups/${website}/board`, 390);
  one<HTMLButtonElement>('.side-open').click();
  await tick();
  flushSync();
  const inert = [one('.board-place'), one('.chat-head'), one('.top')].map((el) =>
    el.hasAttribute('inert'),
  );
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  flushSync();
  await tick();
  await tick();
  flushSync();
  return {
    full: one('.app').dataset.full,
    inert,
    focus: document.activeElement,
    boardInertAfter: one('.board-place').hasAttribute('inert'),
  };
}

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let home: ActHome;
  let reader: ReturnType<typeof browser>;

  async function syncHome() {
    const expected = home.synced + home.groups.size;
    await reader.connect();
    await vi.waitFor(() => expect(home.synced).toBe(expected));
    await new Promise((later) => setTimeout(later));
    flushSync();
  }

  async function seedGroups() {
    home = new ActHome('workstation');
    home.add(website, 'Website');
    home.add(docs, 'Docs');
    home.write(
      website,
      example('row-member-ai', {
        id: secretary,
        name: 'Secretary',
        cli: 'claude',
        secretary: true,
      }),
    );
    home.write(website, example('row-member-ai', { id: codex, name: 'Codex', cli: 'codex' }));
    home.write(
      website,
      example('row-member-ai', { id: claude, name: 'Claude Code', cli: 'claude' }),
    );
    home.write(
      website,
      example('row-member-human', { id: 'mina-m', user: 'mina-u', name: 'Mina' }),
    );
    home.write(website, example('row-task'));
    home.write(website, example('row-msg-task', { id: 'msg-task-12', body: { task: taskId } }));
    home.write(website, example('row-msg-brief-pending', { id: briefId, by: secretary }));
    home.write(website, example('row-msg-approval-pending', { id: approvalId }));
    home.write(
      website,
      example('row-msg-approval-pending', {
        id: 'ap-mina',
        body: {
          ...(example('row-msg-approval-pending').body as Record<string, unknown>),
          approvers: ['mina-u'],
        },
      }),
    );
    home.write(
      website,
      example('row-msg-decision-pending', {
        id: decisionId,
        body: {
          task: taskId,
          question: 'Where should the path appear?',
          options: [
            { id: 'A', label: 'Top banner', effect: 'Always visible.' },
            { id: 'B', label: 'Connection indicator', effect: 'Quiet.' },
          ],
          recommended: 'B',
          to: [user],
        },
      }),
    );
    home.write(website, example('row-msg-summary', { id: 'sum-1', text: 'Merged cleanly.' }));
    home.say(docs, owner, 'Docs ready.');
    reader = browser(home);
    homes.push(reader.store);
    paths.set(reader.store, { kind: 'direct', rtt: 12, since: Date.now() });
    await syncHome();
  }

  async function seedBoard() {
    home = new ActHome('workstation');
    home.add(website, 'Website');
    home.write(
      website,
      example('row-member-ai', {
        id: secretary,
        name: 'Secretary',
        cli: 'claude',
        secretary: true,
      }),
    );
    home.write(website, example('row-member-ai', { id: codex, name: 'Codex', cli: 'codex' }));
    home.write(
      website,
      example('row-member-ai', { id: claude, name: 'Claude Code', cli: 'claude' }),
    );
    home.write(
      website,
      example('row-req', {
        id: req3Id,
        num: 3,
        title: 'Show the connection path',
        stage: 'working',
        requester: owner,
        cards: [],
      }),
    );
    home.write(
      website,
      example('row-req', {
        id: req4Id,
        num: 4,
        title: 'Export as CSV',
        stage: 'offered',
        requester: owner,
        cards: [],
        cost: [],
        cap: 0,
        over: false,
      }),
    );
    home.write(website, example('row-task-req', { id: reqTaskId, req: req3Id }));
    home.write(
      website,
      example('row-board-claim', {
        id: claimId,
        pos: 812,
        req: req3Id,
        task: reqTaskId,
        by: codex,
        ed: codex,
      }),
    );
    home.write(
      website,
      example('row-board-decision', {
        id: boardDecId,
        pos: 830,
        req: req3Id,
        by: secretary,
        ed: secretary,
      }),
    );
    home.write(
      website,
      example('row-msg-approval-pending', {
        id: boardApprovalId,
        thread: reqTaskId,
        body: {
          ...(example('row-msg-approval-pending').body as Record<string, unknown>),
          task: reqTaskId,
          approvers: [user],
        },
      }),
    );
    reader = browser(home);
    homes.push(reader.store);
    paths.set(reader.store, { kind: 'direct', rtt: 12, since: Date.now() });
    await syncHome();
  }

  AfterEachScenario(async () => {
    vi.useRealTimers();
    prefs.lang = 'en';
    prefs.theme = 'auto';
    announcement.text = '';
    await closePage();
    paths.clear();
    tab.clear();
    nodes.infos.clear();
    localStorage.clear();
  });

  Background(({ Given }) => {
    Given('a browser set to English', () => {
      prefs.lang = 'en';
    });
  });

  Scenario(
    'Onboarding and settings expose landmarks, live announcements, names and language marks',
    ({ Given, When, Then, And }) => {
      Given('a fresh pairing browser on a 390 px phone', () => {
        vi.useFakeTimers();
        FakePC.reset();
        vi.stubGlobal('indexedDB', new IDBFactory());
        vi.stubGlobal('WebSocket', QuietSocket);
        vi.stubGlobal('RTCPeerConnection', FakePC);
        Object.defineProperty(navigator, 'clipboard', {
          configurable: true,
          value: { writeText: vi.fn().mockResolvedValue(undefined) },
        });
      });
      When('the person opens the client at "#/onboarding"', () => {
        openPage('#/onboarding', 390);
      });
      Then(
        'the live status region stands outside the hidden top bar and announces theme, language and copy changes',
        async () => {
          expect(one('.app').dataset.full).toBe('always');
          const live = one('.app > [role="status"]');
          expect(live.closest('.bar')).toBeNull();
          buttonNamed(one('.onboarding .top'), 'Toggle theme').click();
          flushSync();
          expect(live.textContent).toBe('Theme: Dark');
          buttonNamed(one('.onboarding .top'), '中').click();
          flushSync();
          expect(live.textContent).toBe('语言: 简体中文');
          buttonNamed(one('.onboarding .top'), 'EN').click();
          flushSync();
          one<HTMLButtonElement>('.prompt header button').click();
          await vi.advanceTimersByTimeAsync(0);
          flushSync();
          expect(live.textContent).toBe('Copied');
        },
      );
      And(
        'the pairing prompt region is focusable and named "Prompt for your AI", and the pairing steps keep their list role inside a polite status region',
        () => {
          const prompt = one('#prompt');
          expect(prompt.tabIndex).toBe(0);
          expect(prompt.getAttribute('role')).toBe('region');
          expect(named(prompt)).toBe('Prompt for your AI');
          const steps = one('ol.link-steps');
          expect(steps.getAttribute('role')).toBeNull();
          expect(steps.parentElement?.getAttribute('role')).toBe('status');
          expect(steps.parentElement?.getAttribute('aria-live')).toBe('polite');
          expect(steps.querySelectorAll('li')).toHaveLength(4);
        },
      );
      And(
        'every control on onboarding has an accessible name, and renewing an expired code keeps focus on the prompt action button',
        async () => {
          for (const el of all('.onboarding button, .onboarding a')) {
            expect(named(el).length).toBeGreaterThan(0);
          }
          const langBtn = all<HTMLButtonElement>('.onboarding .top button')[0];
          expect(named(langBtn).startsWith('中')).toBe(true);
          expect(
            [...langBtn.querySelectorAll<HTMLElement>('[lang]')].map((part) => part.lang),
          ).toEqual(['zh-CN', 'en', 'zh-CN']);

          const actionBtn = one<HTMLButtonElement>('.prompt header button');
          actionBtn.focus();
          await vi.advanceTimersByTimeAsync(600_000);
          flushSync();
          expect(named(actionBtn)).toBe('New pairing code');
          expect(document.activeElement).toBe(actionBtn);
          actionBtn.click();
          flushSync();
          expect(named(actionBtn)).toBe('Copy prompt');
          expect(document.activeElement).toBe(actionBtn);
        },
      );
      When('the person opens "#/settings" on a 1440 px desktop', async () => {
        vi.useRealTimers();
        await closePage();
        openPage('#/onboarding', 1440);
        go('#/settings');
      });
      Then(
        'focus moves to the main landmark named "Settings", the skip button returns focus there, and each language choice is marked in its own language',
        () => {
          const main = one('main');
          expect(document.activeElement).toBe(main);
          expect(named(main)).toBe('Settings');
          const skip = one<HTMLButtonElement>('button.skip');
          skip.focus();
          skip.click();
          expect(document.activeElement).toBe(main);
          expect(texts('fieldset legend')).toEqual(['Theme', 'Theme colour', 'Language']);
          const langMarks = all('input[name="lang"]').map((input) =>
            input.closest('[lang]')?.getAttribute('lang'),
          );
          expect(langMarks).toEqual(['zh-CN', 'en']);
        },
      );
      And(
        'the reminder switch is named "Browser notifications" and its choices form a group named "Notify me when"',
        () => {
          expect(named(one('[role="switch"]'))).toBe('Browser notifications');
          const choices = one('[aria-labelledby="s-noti"] [role="group"]');
          expect(named(choices)).toBe('Notify me when');
          expect(choices.querySelectorAll('input[type="checkbox"]')).toHaveLength(
            reminderKinds.length,
          );
        },
      );
    },
  );

  Scenario(
    'Group list, waiting digest, create-group dialog, chat and cards name every control and link descriptions',
    ({ Given, When, Then }) => {
      Given(
        'two groups "Website" and "Docs" with waiting brief, approval and decision cards, a locked approval, a task and a summary',
        seedGroups,
      );
      When('the person opens "#/groups" on a 1280 px desktop', () => {
        openPage('#/groups', 1280);
      });
      Then(
        'the group list and waiting digest expose named landmarks, and each digest action starts with "Open" and names its card and group',
        () => {
          expect(named(one('section.list'))).toBe('Group list');
          expect(named(one('section.digest'))).toBe('Waiting on you');
          const openLinks = all('.digest .todo a');
          expect(openLinks).toHaveLength(3);
          expect(openLinks.map((link) => named(link))).toEqual([
            'Open · Confirm start · Show connection paths · Website',
            'Open · Approval · Time the path change in a browser. · Website',
            'Open · Your call · Where should the path appear? · Website',
          ]);
          for (const link of openLinks) expect(read(link)).toBe('Open');
        },
      );
      When('the person opens "New group"', () => {
        buttonNamed(one('section.list'), 'New group').click();
        flushSync();
      });
      Then(
        'the dialog is named "New group" and every field is named by its label without concatenating its hint',
        () => {
          const dlg = one<HTMLDialogElement>('dialog');
          expect(dlg.open).toBe(true);
          expect(named(dlg)).toBe('New group');
          const controls = [...dlg.querySelectorAll('input, select, textarea')];
          expect(controls.map((el) => named(el))).toEqual([
            'Group name',
            'Your name in the group',
            'Mina',
            'Also make an invitation code',
          ]);
          expect(controls.map((el) => described(el))).toEqual(['', '', '', '']);
        },
      );
      When('the person opens the chat of "Website" on a 1280 px desktop', () => {
        go(`#/groups/${website}`);
      });
      Then(
        'the chat, main line, waiting bar, composer and every card expose localized accessible names and linked status descriptions in English and Chinese',
        () => {
          expect(named(one('section.chat'))).toBe('Website');
          expect(named(one('.scroller'))).toBe('Main line');
          expect(named(one('nav.needbar'))).toBe('Waiting on you');
          expect(named(field())).toBe('Message');
          for (const btn of all('.chat button, .chat a')) {
            expect(named(btn).length).toBeGreaterThan(0);
          }

          type('a'.repeat(9000));
          expect(field().getAttribute('aria-invalid')).toBe('true');
          expect(described(field())).toContain('Too long to send');
          type('');
          expect(field().getAttribute('aria-invalid')).toBeNull();

          expect(named(one(`#m-${briefId} section.card`))).toBe(
            'Task brief · Show connection paths',
          );
          expect(named(one(`#m-${approvalId} section.card`))).toBe('Approval');
          expect(described(one(`#m-${approvalId} .btn-dawn`))).toBe('Applies to this one request');
          expect(described(one('#m-ap-mina .card-foot button'))).toBe(
            "Only the computer's owner Mina can approve",
          );
          expect(named(one(`#m-${decisionId} section.card`))).toBe('Your call');
          const decInput = one<HTMLInputElement>(`#m-${decisionId} input`);
          fill(decInput, 'z'.repeat(1023));
          flushSync();
          expect(decInput.getAttribute('aria-invalid')).toBe('true');
          expect(described(decInput)).toBe('Too long: shorten your answer to fit 1 KB.');
          fill(decInput, '');
          flushSync();
          // A task is one line in the chat; its link to the board is described by the task.
          const toBoard = one('#m-msg-task-12 .task-row .board-link');
          expect(named(toBoard)).toBe('Open board');
          expect(described(toBoard)).toBe('T-12 Show connection path');
          expect(named(one('#m-sum-1 section.card'))).toBe('Done · T-12 · Show connection path');

          prefs.lang = 'zh-CN';
          flushSync();
          expect(named(one('.scroller'))).toBe('主线');
          expect(named(one(`#m-${briefId} section.card`))).toBe('任务说明 · Show connection paths');
          expect(named(one('#m-sum-1 section.card'))).toBe(
            '完成总结 · T-12 · Show connection path',
          );
          expect(named(one('#m-msg-task-12 .task-row .board-link'))).toBe('打开黑板');
        },
      );
    },
  );

  Scenario(
    'Acting on cards, threads and computer accounts never drops focus to the document body',
    ({ Given, And, When, Then }) => {
      Given(
        'two groups "Website" and "Docs" with waiting brief, approval and decision cards, a locked approval, a task and a summary',
        seedGroups,
      );
      And(
        'the chat of "Website" is open with 60 earlier progress messages on task 12',
        async () => {
          reader.drop();
          homes.length = 0;
          for (let i = 1; i <= 60; i++) {
            home.write(
              website,
              example('row-msg-progress', {
                id: `p-${i}`,
                thread: taskId,
                by: codex,
                text: `progress ${i}`,
              }),
            );
          }
          reader = browser(home);
          homes.push(reader.store);
          await syncHome();
          openPage(`#/groups/${website}`, 1280);
        },
      );
      When(
        'the person opens "Change it" on the brief card, presses Escape, reopens, cancels, and then confirms the brief',
        async () => {
          const briefCard = one(`#m-${briefId} section.card`);
          const change = buttonNamed(briefCard, 'Change it');
          change.focus();
          change.click();
          flushSync();
          const area = briefCard.querySelector<HTMLTextAreaElement>('textarea')!;
          expect(document.activeElement).toBe(area);

          const esc = new KeyboardEvent('keydown', {
            key: 'Escape',
            bubbles: true,
            cancelable: true,
          });
          area.dispatchEvent(esc);
          flushSync();
          expect(esc.defaultPrevented).toBe(true);
          expect(document.activeElement).toBe(buttonNamed(briefCard, 'Change it'));

          const reopen = buttonNamed(briefCard, 'Change it');
          reopen.focus();
          reopen.click();
          flushSync();
          buttonNamed(briefCard, 'Cancel').click();
          flushSync();
          expect(document.activeElement).toBe(buttonNamed(briefCard, 'Change it'));

          const confirm = buttonNamed(briefCard, 'Confirm & start');
          confirm.focus();
          confirm.click();
          await vi.waitFor(() => expect(briefCard.classList.contains('settled')).toBe(true));
          await tick();
          await tick();
          flushSync();
        },
      );
      Then(
        'focus moves to the note field, returns to "Change it" on Escape and Cancel while marking Escape handled, and lands on the folded brief summary on confirm',
        () => {
          expect(document.activeElement).toBe(one(`#m-${briefId} summary`));
          expect(document.activeElement).not.toBe(document.body);
        },
      );
      When(
        'the person approves the approval card and chooses an option on the decision card from the keyboard',
        async () => {
          const apCard = one(`#m-${approvalId} section.card`);
          home.refuse = 'conflict';
          const approveBtn = buttonNamed(apCard, 'Approve');
          approveBtn.focus();
          approveBtn.click();
          await vi.waitFor(() => expect(apCard.querySelector('[role="alert"]')).not.toBeNull());
          await tick();
          flushSync();
          expect(document.activeElement).toBe(buttonNamed(apCard, 'Approve'));

          home.refuse = undefined;
          home.hold = true;
          buttonNamed(apCard, 'Approve').click();
          flushSync();
          expect(document.activeElement).toBe(apCard);
          home.release?.();
          home.hold = false;
          await vi.waitFor(() => expect(apCard.querySelector('.card-foot')).toBeNull());
          await tick();
          flushSync();
          expect(document.activeElement).toBe(apCard);

          const decCard = one(`#m-${decisionId} section.card`);
          const optA = buttonNamed(decCard, 'A · Top banner');
          optA.focus();
          optA.click();
          await vi.waitFor(() => expect(decCard.querySelector('.opt.chosen')).not.toBeNull());
          await tick();
          await tick();
          flushSync();
          expect(document.activeElement).toBe(decCard);
        },
      );
      Then(
        'focus stays on each card instead of falling to the document body, and returns to the action button when the home refuses an action',
        () => {
          expect(document.activeElement).toBe(one(`#m-${decisionId} section.card`));
          expect(document.activeElement).not.toBe(document.body);
        },
      );
      When(
        'the person scrolls back, activates "Back to the latest", follows task 12\'s line to its card on the board and loads the remaining earlier messages of its thread',
        async () => {
          const scroller = one('.scroller');
          scroller.scrollTo = ((opts?: ScrollToOptions) => {
            scroller.scrollTop = opts?.top ?? 0;
            scroller.dispatchEvent(new Event('scroll'));
          }) as typeof scroller.scrollTo;
          scroller.scrollTop = -400;
          scroller.dispatchEvent(new Event('scroll'));
          flushSync();
          const latest = one<HTMLButtonElement>('.latest');
          latest.focus();
          latest.click();
          flushSync();
          expect(document.activeElement).toBe(scroller);

          // The task's line leads to its card on the board, whose thread is open.
          one<HTMLAnchorElement>('#m-msg-task-12 .task-row .board-link').click();
          await vi.waitFor(() => {
            flushSync();
            const btn = document.querySelector<HTMLButtonElement>(
              `#b-${taskId} .tray .tpage button`,
            );
            expect(btn?.disabled).toBe(false);
          });
          const olderBtn = one<HTMLButtonElement>(`#b-${taskId} .tray .tpage button`);
          olderBtn.focus();
          olderBtn.click();
          await vi.waitFor(() => {
            flushSync();
            expect(all(`#b-${taskId} .tray .tpage`)).toEqual([]);
          });
          await tick();
          await tick();
          flushSync();
        },
      );
      Then(
        '"Back to the latest" returns focus to the main line and finishing thread paging moves focus to the task\'s thread summary',
        () => {
          expect(document.activeElement).toBe(one(`#b-${taskId} .tray details.fold > summary`));
          expect(document.activeElement).not.toBe(document.body);
        },
      );
      When(
        'the person opens "#/nodes", declares an AI account type from the keyboard, copies the link of "Add a browser", closes the dialog and opens it again',
        async () => {
          await closePage();
          const rig = ownedNode('workstation', 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q');
          rig.home.add(website, 'Website');
          homes.push(rig.store);
          await rig.connect();
          paths.set(rig.store, { kind: 'direct', rtt: 5, since: Date.now() });
          Object.defineProperty(navigator, 'clipboard', {
            configurable: true,
            value: { writeText: vi.fn().mockResolvedValue(undefined) },
          });
          openPage('#/nodes', 1280);
          await vi.waitFor(() => {
            flushSync();
            expect(all('.card.node input[value="team"]')).toHaveLength(1);
          });

          const radio = one<HTMLInputElement>('.card.node input[value="team"]');
          radio.focus();
          radio.checked = true;
          radio.dispatchEvent(new Event('change', { bubbles: true }));
          await vi.waitFor(() => {
            flushSync();
            expect(document.activeElement).toBe(radio);
          });
          expect(radio.disabled || radio.closest('fieldset')!.disabled).toBe(false);
          expect(radio.checked).toBe(true);

          buttonNamed(one('.page-head'), 'Add a browser').click();
          flushSync();
          one('dialog form').dispatchEvent(
            new Event('submit', { bubbles: true, cancelable: true }),
          );
          await vi.waitFor(() => {
            flushSync();
            expect(all('dialog .pair-box button')).toHaveLength(1);
          });
          one<HTMLButtonElement>('dialog .pair-box button').click();
          await tick();
          flushSync();
          one<HTMLButtonElement>('dialog .btn-primary').click();
          flushSync();
          expect(one<HTMLDialogElement>('dialog').open).toBe(false);
          buttonNamed(one('.page-head'), 'Add a browser').click();
          flushSync();
        },
      );
      Then(
        'choosing the account keeps focus on the choice, copying the pairing link announces "Copied", and the dialog is open again',
        () => {
          expect(text('.app > [role="status"]')).toBe('Copied');
          expect(one<HTMLDialogElement>('dialog').open).toBe(true);
        },
      );
    },
  );

  Scenario(
    "Usage bars, calls, project memory and notifications name their parts and keep the keyboard's place",
    ({ Given, And, When, Then }) => {
      const closers = () => all<HTMLButtonElement>('.toast:not([inert]) .icon-btn');
      const mention = (id: string) =>
        home.write(
          website,
          example('row-msg-text', {
            id,
            thread: taskId,
            by: codex,
            mentions: [owner],
            ts: Date.now(),
          }),
        );

      Given(
        'two groups "Website" and "Docs" with waiting brief, approval and decision cards, a locked approval, a task and a summary',
        seedGroups,
      );
      And(
        'a waiting call in task 12\'s thread and a note, with the chat of "Website" open on a 1280 px desktop and task 12\'s line followed to its card on the board',
        async () => {
          home.write(
            website,
            example('row-member-ai', {
              id: claude,
              name: 'Claude Code',
              usage: { window_pct: 100 },
            }),
          );
          home.write(website, example('row-msg-call-waiting', { id: 'call-1', ts: Date.now() }));
          home.write(website, example('row-note'));
          openPage(`#/groups/${website}`, 1280);
          // The thread of a task is on the board: the task's line leads to its card there.
          one<HTMLAnchorElement>('#m-msg-task-12 .task-row .board-link').click();
          const memory = one<HTMLDetailsElement>('.groupinfo details.fold');
          memory.open = true;
          memory.dispatchEvent(new Event('toggle'));
          await vi.waitFor(() => {
            flushSync();
            expect(all(`#b-${taskId} .tray .thread .call`)).toHaveLength(1);
          });
        },
      );
      Then(
        'each usage bar is a meter named "Quota used" whose value text is its percentage, with its reset date and time when one is known',
        () => {
          const meters = all('.members [role="meter"]').map((meter) => [
            named(meter),
            meter.getAttribute('aria-valuenow'),
            meter.getAttribute('aria-valuetext'),
          ]);
          // The golden's reset is on a day long past: its date is said.
          const resets = expect.stringMatching(/^63% · Resets [A-Z][a-z]{2} \d{1,2}, \d\d:\d\d$/);
          expect(meters).toEqual([
            ['Quota used', '63', resets],
            ['Quota used', '100', '100%'],
            ['Quota used', '63', resets],
          ]);
        },
      );
      And(
        'the call\'s waiting line stands in no live region and keeps "Depth 1" in one piece',
        () => {
          expect(text('.thread .call .depth')).toBe('Depth 1');
          expect(one('.thread .call').closest('[aria-live], [role="status"]')).toBeNull();
        },
      );
      And('each delete action of the project memory names its entry', () => {
        expect(all('.groupinfo .del').map(named)).toEqual([
          'Delete note: Path events include the connection id.',
        ]);
      });
      When(
        "the person goes back to the chat and a decision and two mentions arrive in task 12's thread",
        async () => {
          go(`#/groups/${website}`);
          await vi.waitFor(() => {
            flushSync();
            expect(all('.dock textarea')).toHaveLength(1);
          });
          home.write(
            website,
            example('row-msg-decision-pending', { id: 'dec-2', thread: taskId, main: false }),
          );
          mention('men-1');
          mention('men-2');
          flushSync();
        },
      );
      Then(
        'the notifications hang under the chat\'s head in a polite region of their own, and "Open" and "Dismiss notification" are described by their notification',
        () => {
          const stack = one('.notify');
          expect(stack.classList.contains('chat')).toBe(true);
          expect(stack.getAttribute('aria-live')).toBe('polite');
          expect(stack.contains(one('.app > [role="status"]'))).toBe(false);
          const title = 'Your call · Where should the path appear?';
          expect(texts('.toast:not([inert]) b')[0]).toBe(title);
          expect(described(one('.toast a'))).toBe(title);
          expect(named(closers()[0])).toBe('Dismiss notification');
          expect(described(closers()[0])).toBe(title);
        },
      );
      const landed: number[] = [];
      When(
        'the person closes the second notification from the keyboard, then the last, then the one that is left',
        () => {
          for (const at of [1, 1, 0]) {
            const closer = closers()[at];
            closer.focus();
            closer.click();
            flushSync();
            landed.push(closers().indexOf(document.activeElement as HTMLButtonElement));
          }
        },
      );
      Then(
        'focus moves to the next close button, then to the one before, then to the main landmark',
        () => {
          expect(landed).toEqual([1, 0, -1]);
          expect(document.activeElement).toBe(one('main'));
        },
      );
      When('two more mentions arrive and the person closes the first with the pointer', () => {
        mention('men-3');
        mention('men-4');
        flushSync();
        closers()[0].click();
        flushSync();
      });
      Then('focus stays on the main landmark', () => {
        expect(closers()).toHaveLength(1);
        expect(document.activeElement).toBe(one('main'));
      });
    },
  );

  Scenario(
    'The other-tab page is named and can be left from the keyboard',
    ({ Given, When, Then }) => {
      Given(
        'two groups "Website" and "Docs" with waiting brief, approval and decision cards, a locked approval, a task and a summary',
        seedGroups,
      );
      When(
        'the person opens the group list on a 1280 px desktop and another tab takes the connection',
        () => {
          openPage('#/groups', 1280);
          tab.set('other', true);
          flushSync();
        },
      );
      Then(
        'the other-tab page is the only main landmark, named by its heading and focused, with "Use here" and no navigation, connection indicator or notification',
        () => {
          const page = one('main');
          expect(all('main')).toEqual([page]);
          expect(page.classList.contains('tab-page')).toBe(true);
          expect(named(page)).toBe('SoloDawn is open in another tab.');
          expect(document.activeElement).toBe(page);
          expect(buttonNamed(page, 'Use here')).toBeInstanceOf(HTMLButtonElement);
          expect(all('nav, .conn, .notify, .toast')).toEqual([]);
        },
      );
      When('the person chooses "Use here"', () => {
        const use = buttonNamed(one('.tab-page'), 'Use here');
        use.focus();
        use.click();
        flushSync();
      });
      Then('focus moves to the main landmark', async () => {
        expect(all('.tab-page')).toEqual([]);
        await vi.waitFor(() => expect(document.activeElement).toBe(one('main')));
      });
    },
  );

  Scenario(
    'Phone, tablet and desktop widths adapt whole-screen mode, connection indicator placement and side panel reachability',
    ({ Given, When, Then, And }) => {
      interface WidthSnap {
        full: string | undefined;
        barConn: number;
        headConn: string[];
        openBehindInert: boolean[];
        afterEscFocus: string | null;
      }
      const snaps = new Map<number, WidthSnap>();

      Given('a group "Website" with a side panel area and an active home connection', async () => {
        const rig = ownedNode('workstation', 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q');
        rig.home.add(website, 'Website');
        homes.push(rig.store);
        await rig.connect();
        paths.set(rig.store, { kind: 'direct', rtt: 14, since: Date.now() });
        await vi.waitFor(() => expect(find(website)?.info).toBeDefined());
      });
      When(
        'the person opens the chat of "Website" at 390, 820, 1024 and 1440 px widths',
        async () => {
          const saved = [...homes];
          for (const width of [390, 820, 1024, 1440]) {
            await closePage();
            homes.push(...saved);
            openPage(`#/groups/${website}`, width);
            one<HTMLButtonElement>('.side-open').click();
            await tick();
            flushSync();
            const openBehindInert = [...all('.chat > :not(.side)'), one('.notify')].map((el) =>
              el.hasAttribute('inert'),
            );
            window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
            flushSync();
            await tick();
            await tick();
            flushSync();
            snaps.set(width, {
              full: one('.app').dataset.full,
              barConn: all('.bar .conn').length,
              headConn: all('.chat-head .conn').map((el) => named(el)),
              openBehindInert,
              afterEscFocus: document.activeElement?.getAttribute('aria-label') ?? null,
            });
          }
        },
      );
      Then(
        'on a 390 px phone the shell uses phone whole-screen mode and places the named connection indicator in the chat head',
        () => {
          const phone = snaps.get(390)!;
          expect(phone.full).toBe('phone');
          expect(phone.barConn).toBe(0);
          expect(phone.headConn).toEqual(['Connection status: direct, 14 ms']);
        },
      );
      And(
        'at 390 and 820 px the open side panel makes the parts behind it and the notifications inert and Escape returns focus to "People and details"',
        () => {
          for (const width of [390, 820]) {
            const snap = snaps.get(width)!;
            expect(snap.openBehindInert).toEqual([true, true, true, true]);
            expect(snap.afterEscFocus).toBe('People and details');
          }
          expect(snaps.get(820)!.barConn).toBe(1);
          expect(snaps.get(820)!.headConn).toEqual([]);
        },
      );
      And(
        'at 1024 and 1440 px the side panel stands beside the main line and nothing is inert, the notifications included',
        () => {
          for (const width of [1024, 1440]) {
            expect(snaps.get(width)!.openBehindInert).toEqual([false, false, false, false]);
          }
        },
      );
    },
  );

  Scenario(
    'The group board exposes landmarks, live announcements, focus return and phone inertness',
    ({ Given, When, Then }) => {
      let writeSnap: WriteCancelSnap;
      let editFocus: Element | null;
      let phoneSnap: PhoneBoardSnap;

      Given(
        'a group "Website" with requirements REQ-3 and REQ-4, a task of REQ-3 and written board entries',
        seedBoard,
      );
      When('the person opens the board of "Website" on a 1280 px desktop', () => {
        openPage(`#/groups/${website}/board`, 1280);
        openReq3();
      });
      Then(
        'the view switcher, board, overview, requirement section, entry groups and controls expose localized accessible names in English and Chinese',
        () => {
          expectBoardLandmarksEn();
          expectBoardGroupsAndControls();
          expectBoardLandmarksZh();
        },
      );
      When("a pending decision card for the reader arrives on REQ-3's task", () => {
        home.write(
          website,
          example('row-msg-decision-pending', {
            id: 'dec-req-3',
            thread: reqTaskId,
            main: false,
            body: {
              task: reqTaskId,
              question: 'Keep the CSV header row?',
              options: [
                { id: 'A', label: 'Keep header', effect: 'Self-describing.' },
                { id: 'B', label: 'Rows only', effect: 'Compact.' },
              ],
              recommended: 'A',
              to: [user],
            },
          }),
        );
        flushSync();
      });
      Then('the live status region announces "REQ-3: a decision waits for you"', () => {
        expect(text('.app > [role="status"]')).toBe('REQ-3: a decision waits for you');
      });
      When(
        'the person opens "Write on the board", types into its field and cancels, then opens "Edit" on an entry and cancels',
        async () => {
          writeSnap = await exerciseWriteCancel(one(`#req-${req3Id}`));
          editFocus = await exerciseEditCancel(claimId);
        },
      );
      Then(
        'the byte counter stands outside any live region without changing the live status, and cancelling returns focus to "Write on the board" and to the entry row',
        () => {
          expect(writeSnap.counterLive).toBeNull();
          expect(writeSnap.statusAfterTyping).toBe(writeSnap.statusBefore);
          expect(writeSnap.writeFocus).toBe(
            buttonNamed(one(`#req-${req3Id}`), 'Write on the board'),
          );
          expect(writeSnap.writeFocus).not.toBe(document.body);
          expect(editFocus).toBe(one(`#b-${claimId}`));
          expect(editFocus).not.toBe(document.body);
        },
      );
      When(
        'the person opens the board of "Website" on a 390 px phone, opens "People and details" and presses Escape',
        async () => {
          phoneSnap = await exercisePhoneBoardPanel();
        },
      );
      Then(
        'the open side panel makes the board, chat head and top area inert and Escape returns focus to "People and details"',
        () => {
          expect(phoneSnap.full).toBe('phone');
          expect(phoneSnap.inert).toEqual([true, true, true]);
          expect(phoneSnap.focus).toBe(one('.side-open'));
          expect(named(phoneSnap.focus!)).toBe('People and details');
          expect(phoneSnap.boardInertAfter).toBe(false);
        },
      );
    },
  );

  Scenario(
    'Design tokens meet WCAG 2.1 AA contrast in both themes and reduced motion stills scripted scrolling and transitions',
    ({ When, Then, And }) => {
      let palettes: [string, 'light' | 'dark', Record<string, Rgb>][];

      When(
        'the colour tokens of "src/styles/tokens.css" are evaluated in light and dark themes with each theme colour of "src/styles/accents.css"',
        () => {
          const read = (file: string) => readFileSync(join(process.cwd(), file), 'utf8');
          const tokens = read('src/styles/tokens.css');
          const blocks = [
            ...read('src/styles/accents.css').matchAll(/\[data-accent='([\w-]+)'\]\s*\{([^}]*)\}/g),
          ];
          expect(blocks.map(([, accent]) => accent)).toEqual(accents);
          palettes = blocks.flatMap(([, accent, body]) =>
            (['light', 'dark'] as const).map(
              (mode) => [accent, mode, parsePalette(tokens + body, mode)] as const,
            ),
          ) as typeof palettes;
        },
      );
      Then(
        'every text and badge colour pair meets at least 4.5 to 1 contrast and every control border and focus ring meets at least 3 to 1 contrast',
        () => {
          for (const [accent, mode, palette] of palettes) {
            expectContrast(`${accent} ${mode}`, palette, textPairs, 4.5);
            expectContrast(`${accent} ${mode}`, palette, uiPairs, 3);
          }
        },
      );
      And(
        'the waiting signal stays at least 45 degrees of hue away from the accent in every theme colour',
        () => {
          for (const [accent, mode, palette] of palettes) {
            expect(
              hueDistance(palette.dawn, palette.sky),
              `${accent} ${mode} dawn from sky`,
            ).toBeGreaterThanOrEqual(45);
          }
        },
      );
      And(
        'every surface, hairline and text has a colour of its own in each theme colour, inside sRGB',
        () => {
          // Not --mine and --sky-soft: they are the accent's own fills.
          const tokens = [
            ...surfaces.slice(0, -2),
            'line',
            'line-strong',
            'text',
            'text-2',
            'text-3',
          ];
          for (const mode of ['light', 'dark']) {
            for (const token of tokens) {
              const colours = palettes
                .filter(([, m]) => m === mode)
                .map(([, , palette]) => palette[token]);
              for (const colour of colours) {
                expect(Math.min(...colour), `${mode} ${token}`).toBeGreaterThanOrEqual(0);
                expect(Math.max(...colour), `${mode} ${token}`).toBeLessThanOrEqual(1);
              }
              const distinct = new Set(
                colours.map((rgb) => rgb.map((v) => Math.round(v * 255)).join()),
              );
              expect(distinct.size, `${mode} ${token}`).toBe(accents.length);
            }
          }
        },
      );
      When('the system asks for reduced motion', () => {
        vi.resetModules();
        vi.stubGlobal('matchMedia', (query: string) => ({
          matches: query.includes('prefers-reduced-motion: reduce') || query.includes('min-width'),
          addEventListener() {},
          removeEventListener() {},
        }));
      });
      Then(
        'jumping to a message, returning to the latest message and switching preferences run without smooth scrolling or view transitions, and the stylesheet keeps a single reduced-motion rule',
        async () => {
          const freshSvelte = await import('svelte');
          const { jumpToMessage: jump } = await import('../src/lib/jump');
          const { shift: runShift } = await import('../src/lib/motion');
          const { default: Chat } = await import('../src/components/chat/Chat.svelte');
          await seedGroups();
          vi.stubGlobal(
            'IntersectionObserver',
            class {
              observe() {}
              disconnect() {}
            },
          );
          const mounted = freshSvelte.mount(Chat, {
            target: document.body,
            props: {
              group: reader.store.groups[0],
              net: {
                source: 'mock',
                homes,
                path: (home: Home) => (home.ctl ? paths.get(home) : undefined),
              },
            },
          });
          freshSvelte.flushSync();

          const scroller = one('.scroller');
          let scrollBehavior: ScrollBehavior | undefined;
          scroller.scrollTo = ((opts?: ScrollToOptions) => {
            scrollBehavior = opts?.behavior;
          }) as typeof scroller.scrollTo;
          jump(new MouseEvent('click', { cancelable: true }), approvalId, 'approval');
          expect(scrollBehavior).toBe('auto');

          scrollBehavior = undefined;
          scroller.scrollTo = ((opts?: ScrollToOptions) => {
            scrollBehavior = opts?.behavior;
            scroller.scrollTop = 0;
            scroller.dispatchEvent(new Event('scroll'));
          }) as typeof scroller.scrollTo;
          scroller.scrollTop = -360;
          scroller.dispatchEvent(new Event('scroll'));
          freshSvelte.flushSync();
          one<HTMLButtonElement>('.latest').click();
          expect(scrollBehavior).toBe('auto');

          const startTransition = vi.fn();
          Object.defineProperty(document, 'startViewTransition', {
            configurable: true,
            value: startTransition,
          });
          let ran = false;
          runShift(() => {
            ran = true;
          });
          expect(ran).toBe(true);
          expect(startTransition).not.toHaveBeenCalled();
          Reflect.deleteProperty(document, 'startViewTransition');
          await freshSvelte.unmount(mounted);

          const baseCss = readFileSync(join(process.cwd(), 'src/styles/base.css'), 'utf8');
          expect(baseCss.match(/@media\s*\(prefers-reduced-motion:\s*reduce\)/g)).toHaveLength(1);
        },
      );
    },
  );
});
