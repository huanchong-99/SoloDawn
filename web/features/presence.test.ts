// What the chat shows of the work in flight, laid out by a real browser: the compact task rows
// and the row of an AI that is replying. The derivations are tested in src/lib/presence.test.ts
// and the behaviour in web_task.feature and web_chat.feature; the test DOM lays nothing out, so
// place and motion are checked here.
import type { Page } from 'playwright';
import { describe, expect, it } from 'vitest';
import { devChromium } from './chromium';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

describe('the work in flight in Chromium', () => {
  const dev = devChromium(
    '?nomock#/groups',
    'nav',
    `Promise.all([import('/src/lib/groups.svelte.ts'), import('/features/home.ts')])`,
  );

  /** The chat of "Website": an approval that waits for the reader, the rows of T-12, T-15 and
   *  T-16, then 40 messages. T-12 is at work with Codex on it, T-15 is queued, T-16 (a long title)
   *  waits for that approval, and the secretary is in a turn of its group session. */
  async function open(
    width: number,
    height: number,
    reducedMotion: 'reduce' | 'no-preference',
    locale = 'en-US',
  ) {
    const ctx = await dev.browser.newContext({ viewport: { width, height }, locale });
    const page = await ctx.newPage();
    await page.emulateMedia({ reducedMotion });
    await page.goto(`${dev.url}/${g}`);
    await page.evaluate(
      `(async () => {
        const g = ${JSON.stringify(g)};
        const { homes } = await import('/src/lib/groups.svelte.ts');
        const { browser, example, owner, user, TestHome } = await import('/features/home.ts');
        const home = new TestHome();
        home.add(g, 'Website');
        const ai = (id, name, cli, changes) =>
          home.write(g, example('row-member-ai', { id, name, cli, task: undefined, since: Date.now(), ...changes }));
        const task = (id, num, title, state, wait = null) =>
          home.write(g, {
            ...example('row-task'), id, num, title, state, wait,
            assignee: 'codex', report: undefined,
            thread: { count: 0, rounds: 0 },
          });
        ai('sec', 'Secretary', 'claude', { secretary: true, state: 'working' });
        ai('codex', 'Codex', 'codex', { state: 'working', task: 't12' });
        ai('claude', 'Claude Code', 'claude', { state: 'waiting' });
        home.write(g, example('row-group', { g, name: 'Website', secretary: 'sec' }));
        task('t12', 12, 'Show connection path', 'active');
        task('t15', 15, 'Add path badge', 'queued');
        const asks = { kind: 'approval', msg: 'ap-1', who: [user], since: Date.now() };
        task('t16', 16, 'Install the link checker and wire its report into the review', 'active', asks);
        home.write(g, example('row-msg-approval-pending', { id: 'ap-1' }));
        home.write(g, example('row-msg-task', { id: 'msg-t12', body: { task: 't12' } }));
        home.write(g, example('row-msg-task', { id: 'msg-t15', body: { task: 't15' } }));
        home.write(g, example('row-msg-task', { id: 'msg-t16', body: { task: 't16' } }));
        for (let i = 0; i < 40; i += 1) home.say(g, owner, 'Message ' + (i + 1));
        const reader = browser(home);
        homes.push(reader.store);
        await reader.connect();
      })()`,
    );
    await page.locator('.line .task-row').first().waitFor();
    await page.locator('.line .replying').waitFor();
    await still(page);
    return page;
  }

  /** What arrives has arrived: every animation that ends has ended. What loops is left alone. */
  const still = (page: Page) =>
    page.evaluate(async () => {
      await new Promise((frame) => requestAnimationFrame(frame));
      const ending = document
        .getAnimations()
        .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity);
      await Promise.all(ending.map((animation) => animation.finished.catch(() => undefined)));
    });

  const box = (page: Page, selector: string) =>
    page
      .locator(selector)
      .last()
      .evaluate((el) => {
        const { left, top, right, bottom } = el.getBoundingClientRect();
        return { left, top, right, bottom };
      });

  it('shows who is replying under the newest message, with dots that breathe', async () => {
    const page = await open(1440, 900, 'no-preference');
    expect(await page.locator('.flight').count()).toBe(0);
    const row = await box(page, '.line .replying');
    const last = await box(page, '.line .msg');
    const composer = await box(page, '.dock > .composer');
    const line = await box(page, '.scroller');
    expect(await page.locator('.line .replying .say').textContent()).toBe('Secretary is replying');
    expect(row.top).toBeGreaterThanOrEqual(last.bottom);
    expect(row.bottom).toBeLessThanOrEqual(composer.top);
    expect(row.top).toBeGreaterThanOrEqual(line.top);
    // The three dots loop, in transform and opacity alone.
    const dots = await page.locator('.line .replying .bubble i').evaluateAll((els) =>
      els.map((el) =>
        el.getAnimations().map((a) => [
          a.effect!.getComputedTiming().iterations,
          (a.effect as KeyframeEffect)
            .getKeyframes()
            .flatMap((frame) => Object.keys(frame))
            .filter((key) => !['offset', 'easing', 'composite', 'computedOffset'].includes(key))
            .every((key) => ['opacity', 'transform'].includes(key)),
        ]),
      ),
    );
    expect(dots).toEqual([[[Infinity, true]], [[Infinity, true]], [[Infinity, true]]]);
    await page.context().close();
  });

  it('moves nothing of them under reduced motion', async () => {
    const page = await open(1440, 900, 'reduce');
    const running = await page.evaluate(
      () =>
        [
          ...document.querySelectorAll(
            '.line .replying, .line .replying *, .line .task-row .st, .line .task-row .st *',
          ),
        ]
          .flatMap((el) => el.getAnimations())
          .filter((a) => a.playState === 'running').length,
    );
    expect(running).toBe(0);
    expect(await page.locator('.line .replying .say').isVisible()).toBe(true);
    await page.context().close();
  });

  const taskRows = (page: Page) =>
    page.locator('.line .task-row').evaluateAll((els) =>
      els.map((el) => {
        const title = el.querySelector<HTMLElement>('.title')!;
        const words = el.querySelector<HTMLElement>('.words')!;
        return {
          id: el.querySelector('.mono')!.textContent,
          height: el.getBoundingClientRect().height,
          overflow: el.scrollWidth - el.clientWidth,
          titleWhole: title.scrollWidth <= title.clientWidth + 1,
          wordsWhole: words.clientWidth > 0 && words.scrollWidth <= words.clientWidth,
          wordsWidth: words.getBoundingClientRect().width,
          wordsBelow: words.getBoundingClientRect().top >= title.getBoundingClientRect().bottom,
          nameShown: getComputedStyle(el.querySelector('.who .name')!).display !== 'none',
        };
      }),
    );

  // The chat between its two side columns leaves a row about 470 px. The title takes its own width
  // first; the state words get what it leaves, so a short title is whole and a long one leaves the
  // words no room at all.
  it('gives the title of a task row its room before the state words at 1280 px', async () => {
    const page = await open(1280, 812, 'no-preference');
    const rows = await taskRows(page);
    expect(rows.map((row) => row.id)).toEqual(['T-12', 'T-15', 'T-16']);
    for (const row of rows) {
      expect(row.height, row.id!).toBe(40);
      expect(row.overflow, row.id!).toBeLessThanOrEqual(1);
      expect(row.nameShown, row.id!).toBe(true);
      // The words never sit beside a cut title.
      expect(row.titleWhole || row.wordsWidth === 0, row.id!).toBe(true);
    }
    // The short titles are whole and keep some words beside them; the long one takes it all.
    const [t12, t15, t16] = rows;
    expect([t12.titleWhole, t15.titleWhole, t16.titleWhole]).toEqual([true, true, false]);
    expect(t15.wordsWidth).toBeGreaterThan(0);
    expect(t16.wordsWidth).toBe(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(1280);
    await page.context().close();
  });

  // On a phone the title leaves the words no room, so they have the line under it.
  for (const [width, locale] of [
    [375, 'en-US'],
    [375, 'zh-CN'],
    [320, 'en-US'],
    [320, 'zh-CN'],
  ] as const) {
    it(`shows the state words of a task row whole under its title at ${width} px (${locale})`, async () => {
      const page = await open(width, 812, 'no-preference', locale);
      const rows = await taskRows(page);
      expect(rows.map((row) => row.id)).toEqual(['T-12', 'T-15', 'T-16']);
      for (const row of rows) {
        expect(row, row.id!).toMatchObject({
          wordsWhole: true,
          wordsBelow: true,
          nameShown: false,
        });
        expect(row.overflow, row.id!).toBeLessThanOrEqual(1);
      }
      expect(rows[1].titleWhole).toBe(true);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      await page.context().close();
    });
  }
});
