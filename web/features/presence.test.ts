// What the chat shows of the work in flight, laid out by a real browser: the task strip that stays
// while the main line scrolls, its tray, and the row of an AI that is replying. The derivations
// are tested in src/lib/presence.test.ts and the behaviour in web_task.feature and
// web_chat.feature; the test DOM lays nothing out, so place and motion are checked here.
import { chromium, type Browser, type Page } from 'playwright';
import { createServer, type ViteDevServer } from 'vite';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';

describe('the work in flight in Chromium', () => {
  let server: ViteDevServer;
  let browser: Browser;

  beforeAll(async () => {
    server = await createServer({ logLevel: 'warn', server: { host: '127.0.0.1', port: 0 } });
    await server.listen();
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
  }, 30_000);

  afterAll(async () => {
    await browser?.close();
    await server?.close();
  });

  /** The chat of "Website": an approval that waits for the reader, the cards of T-12 and T-15,
   *  then 40 messages. T-12 is at work with Codex on it, T-15 is queued, T-16 waits for that
   *  approval, and the secretary is in a turn of its group session. `more` queued tasks follow
   *  from T-20. */
  async function open(
    width: number,
    height: number,
    reducedMotion: 'reduce' | 'no-preference',
    more = 0,
  ) {
    const ctx = await browser.newContext({ viewport: { width, height }, locale: 'en-US' });
    const page = await ctx.newPage();
    await page.emulateMedia({ reducedMotion });
    await page.goto(`${server.resolvedUrls!.local[0]}?nomock#/groups/${g}`);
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
            ...example('row-task'), id, num, title, state, step: 'work', wait,
            assignee: 'codex', reviewer: 'claude', review: undefined, report: undefined,
            thread: { count: 0, rounds: 0 },
          });
        ai('sec', 'Secretary', 'claude', { secretary: true, state: 'working' });
        ai('codex', 'Codex', 'codex', { state: 'working', task: 't12' });
        ai('claude', 'Claude Code', 'claude', { state: 'waiting' });
        home.write(g, example('row-group', { g, name: 'Website', secretary: 'sec' }));
        task('t12', 12, 'Show connection path', 'active');
        task('t15', 15, 'Add path badge', 'queued');
        const asks = { kind: 'approval', msg: 'ap-1', who: [user], since: Date.now() };
        task('t16', 16, 'Install the checker', 'active', asks);
        for (let i = 0; i < ${more}; i += 1) task('more-' + i, 20 + i, 'Queued task number ' + (20 + i), 'queued');
        home.write(g, example('row-msg-approval-pending', { id: 'ap-1' }));
        home.write(g, example('row-msg-task', { id: 'msg-t12', body: { task: 't12' } }));
        home.write(g, example('row-msg-task', { id: 'msg-t15', body: { task: 't15' } }));
        for (let i = 0; i < 40; i += 1) home.say(g, owner, 'Message ' + (i + 1));
        const reader = browser(home);
        homes.push(reader.store);
        await reader.connect();
      })()`,
    );
    await page.locator('.flight .chip').first().waitFor();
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

  it.each([
    [1920, 1000],
    [1440, 900],
    [820, 900],
    [375, 812],
  ])(
    'keeps the strip in place while the main line scrolls, and opens the tray over it at %d px',
    async (width, height) => {
      const page = await open(width, height, 'no-preference');
      const strip = await box(page, '.flight');
      const head = await box(page, '.chat-head');
      const line = await box(page, '.scroller');
      // Above what scrolls, as wide as the chat's column, and under the waiting bar: what waits
      // for the person is the first line under the head.
      const waiting = await box(page, '.chat nav.needbar');
      expect(waiting.top).toBe(head.bottom);
      expect(strip.top).toBe(waiting.bottom);
      expect(strip.bottom).toBeLessThanOrEqual(line.top);
      expect([strip.left, strip.right]).toEqual([head.left, head.right]);

      // The main line scrolls to its start; the strip and its chips stay.
      const moved = await page.locator('.scroller').evaluate((el) => {
        el.scrollTo({ top: -el.scrollHeight, behavior: 'instant' });
        return el.scrollHeight > el.clientHeight && el.scrollTop < 0;
      });
      expect(moved).toBe(true);
      expect(await box(page, '.flight')).toEqual(strip);
      const chip = await box(page, '.flight .chip');
      expect(await page.locator('.flight .chip').first().isVisible()).toBe(true);
      expect(chip.top).toBeGreaterThanOrEqual(strip.top);
      expect(chip.bottom).toBeLessThanOrEqual(strip.bottom);
      expect(await page.locator('.flight .toggle').isVisible()).toBe(true);
      expect((await box(page, '.flight .toggle')).right).toBeLessThanOrEqual(strip.right);
      // An edge fades only while it hides chips: at 1920 px the three have the room they need.
      // From 820 px no title of theirs is cut.
      const chips = page.locator('.flight .chips');
      const row = await chips.evaluate((el) => ({
        hides: el.scrollWidth - el.clientWidth > 1,
        more: el.getAttribute('data-more'),
        faded: getComputedStyle(el).maskImage !== 'none',
      }));
      expect(row).toEqual({ hides: width < 1920, more: row.hides ? 'end' : '', faded: row.hides });
      const cut = await page
        .locator('.flight .chip .cut')
        .evaluateAll((els) => els.filter((el) => el.scrollWidth > el.clientWidth).length);
      if (width > 640) expect(cut).toBe(0);

      // The tray lies over the line: nothing under it moves, and the composer stays in view.
      await page.locator('.flight .chip', { hasText: 'T-12' }).click();
      const tray = page.locator('.flight .tray');
      await tray.locator('.thread .composer').waitFor();
      await still(page);
      expect(await box(page, '.scroller')).toEqual(line);
      const laid = await box(page, '.flight .tray');
      const composer = await box(page, '.dock > .composer');
      expect(laid.top).toBeGreaterThanOrEqual(strip.bottom);
      expect(laid.bottom).toBeLessThanOrEqual(composer.top);
      expect(laid.left).toBeGreaterThanOrEqual(strip.left);
      expect(laid.right).toBeLessThanOrEqual(strip.right);
      // It leaves the waiting bar in view, and stands in the column of the main line's cards:
      // a card under it is covered from side to side.
      expect(await box(page, '.chat nav.needbar')).toEqual(waiting);
      const under = await box(page, '.line .msg.sys > .card');
      expect(laid.left).toBeLessThan(under.left);
      expect(laid.right).toBeGreaterThan(under.right);
      expect(under.left - laid.left).toBeLessThanOrEqual(8);
      expect(await tray.getByRole('button', { name: 'Actions on T-12' }).isVisible()).toBe(true);
      // Nothing is wider than the page.
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      await page.context().close();
    },
  );

  it('reaches every chip of 13 tasks with a wheel that goes up and down, and fades the edges', async () => {
    const page = await open(1440, 900, 'no-preference', 10);
    const chips = page.locator('.flight .chips');
    const state = () =>
      chips.evaluate((el) => ({
        left: el.scrollLeft,
        room: el.scrollWidth - el.clientWidth,
        more: el.getAttribute('data-more'),
        faded: getComputedStyle(el).maskImage !== 'none',
      }));
    expect(await page.locator('.flight .chip').count()).toBe(13);
    expect(await state()).toMatchObject({ left: 0, more: 'end', faded: true });
    const { room } = await state();
    expect(room).toBeGreaterThan(500);

    await chips.hover();
    await page.mouse.wheel(0, 300);
    await expect.poll(async () => (await state()).left).toBe(300);
    expect(await state()).toMatchObject({ more: 'start end', faded: true });
    // The main line under the pointer's wheel did not move for it.
    expect(await page.locator('.scroller').evaluate((el) => el.scrollTop)).toBe(0);
    await page.mouse.wheel(0, 5000);
    await expect.poll(async () => (await state()).more).toBe('start');
    expect((await state()).left).toBe(room);
    const [last, row] = [await box(page, '.flight .chip'), await box(page, '.flight .chips')];
    expect(last.right).toBeLessThanOrEqual(row.right);
    await page.mouse.wheel(0, -5000);
    await expect.poll(async () => (await state()).more).toBe('end');
    await page.context().close();
  });

  it('puts the keyboard in the tray when a chip opens it: the menu is the next stop', async () => {
    const page = await open(1440, 900, 'no-preference', 10);
    await page.locator('.flight .chip', { hasText: 'T-12' }).focus();
    await page.keyboard.press('Enter');
    const tray = page.locator('.flight .tray');
    await expect.poll(() => tray.evaluate((el) => el === document.activeElement)).toBe(true);
    await page.keyboard.press('Tab');
    expect(await page.evaluate(() => document.activeElement?.getAttribute('aria-label'))).toBe(
      'Actions on T-12',
    );
    // The button at the end opens the task that waits for the reader, beyond no edge here; a
    // chip beyond the edge comes into view when its card opens.
    await page.keyboard.press('Escape');
    await tray.waitFor({ state: 'detached' });
    await page.locator('.flight .chips').evaluate((el) => (el.scrollLeft = el.scrollWidth));
    await page.locator('.flight .toggle').click();
    await expect.poll(() => tray.locator('.card-head .mono').textContent()).toBe('T-16');
    const [chip, row] = [await box(page, '.flight .chip.on'), await box(page, '.flight .chips')];
    expect(chip.left).toBeGreaterThanOrEqual(row.left - 1);
    expect(chip.right).toBeLessThanOrEqual(row.right);
    await page.context().close();
  });

  it('closes the menu of the tray at the first Escape and the tray at the second', async () => {
    const page = await open(1440, 900, 'no-preference');
    await page.locator('.flight .chip', { hasText: 'T-12' }).click();
    const tray = page.locator('.flight .tray');
    await tray.getByRole('button', { name: 'Actions on T-12' }).click();
    const menu = tray.locator('.menu');
    await menu.locator('.item', { hasText: 'Pause' }).waitFor();
    await page.keyboard.press('Escape');
    await menu.locator('.item', { hasText: 'Pause' }).waitFor({ state: 'hidden' });
    expect(await tray.count()).toBe(1);
    await page.keyboard.press('Escape');
    await tray.waitFor({ state: 'detached' });
    expect(await page.evaluate(() => document.activeElement?.getAttribute('aria-label'))).toContain(
      'T-12 Show connection path',
    );
    await page.context().close();
  });

  it('gives way when a link of the card leads to a card of the main line', async () => {
    const page = await open(1440, 900, 'no-preference');
    await page.locator('.flight .chip', { hasText: 'T-16' }).click();
    const tray = page.locator('.flight .tray');
    await tray.getByRole('link', { name: 'Waiting for your approval' }).click();
    await tray.waitFor({ state: 'detached' });
    // The card that waits is in view and has the focus; the strip stands where it stood.
    const card = page.locator('#m-ap-1');
    await still(page);
    expect(await card.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    const line = await box(page, '.scroller');
    await expect
      .poll(async () => (await box(page, '#m-ap-1')).top, { timeout: 5000 })
      .toBeGreaterThanOrEqual(line.top);
    expect((await box(page, '#m-ap-1')).bottom).toBeLessThanOrEqual(line.bottom);
    expect((await box(page, '.flight')).bottom).toBeLessThanOrEqual(line.top);
    await page.context().close();
  });

  it('shows who is replying under the newest message, with dots that breathe', async () => {
    const page = await open(1440, 900, 'no-preference');
    const row = await box(page, '.line .replying');
    const last = await box(page, '.line .msg');
    const composer = await box(page, '.dock > .composer');
    const line = await box(page, '.scroller');
    expect(await page.locator('.line .replying .say').textContent()).toBe('Secretary is replying');
    expect(row.top).toBeGreaterThanOrEqual(last.bottom);
    expect(row.bottom).toBeLessThanOrEqual(composer.top);
    expect(row.top).toBeGreaterThanOrEqual(line.top);
    // The three dots loop, in transform and opacity alone; the chip of the task at work breathes.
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
    const chips = await page
      .locator('.flight .chip .st')
      .evaluateAll((els) =>
        els.map((el) => [
          el.getAttribute('data-st'),
          el.querySelector('i')!.getAnimations().length,
        ]),
      );
    expect(chips).toEqual([
      ['working', 1],
      ['waiting', 0],
      ['needyou', 0],
    ]);
    await page.context().close();
  });

  it('moves nothing of them under reduced motion', async () => {
    const page = await open(1440, 900, 'reduce');
    await page.locator('.flight .chip', { hasText: 'T-12' }).click();
    await page.locator('.flight .tray .ti.working').waitFor();
    const running = await page.evaluate(
      () =>
        [...document.querySelectorAll('.flight, .flight *, .line .replying, .line .replying *')]
          .flatMap((el) => el.getAnimations())
          .filter((a) => a.playState === 'running').length,
    );
    expect(running).toBe(0);
    expect(await page.locator('.line .replying .say').isVisible()).toBe(true);
    await page.context().close();
  });
});
