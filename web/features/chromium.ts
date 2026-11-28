import { type Browser, chromium } from 'playwright';
import { createServer, type ViteDevServer } from 'vite';
import { afterAll, beforeAll } from 'vitest';

/** A development server and Chromium for the steps that measure the real layout of `hash`.
 *  Compiling the client on its first load takes seconds on a busy runner, more than a step's
 *  5 s, so the hook loads `hash` once until `ready` shows and the steps load a compiled client. */
export function devChromium(hash: string, ready: string) {
  const dev = { browser: undefined as unknown as Browser, url: '' };
  let server: ViteDevServer | undefined;

  beforeAll(async () => {
    server = await createServer({
      mode: 'development',
      server: { host: '127.0.0.1', port: 0 },
      logLevel: 'silent',
    });
    await server.listen();
    dev.url = `${server.resolvedUrls!.local[0]}${hash}`;
    dev.browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
    const page = await dev.browser.newPage();
    await page.goto(dev.url);
    await page.locator(ready).first().waitFor();
    await page.close();
  }, 30_000);

  afterAll(async () => {
    await dev.browser?.close();
    await server?.close();
  });

  return dev;
}
