import 'fake-indexeddb/auto';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
// The tests load the client afresh. Loaded here first, it is compiled before a test's time limit
// runs; main.ts itself would start it.
import './lib/boot';

// `import('./main')` runs main.ts once per module registry. The `load` below leaves its copy, made
// with a faked `boot`, in the registry; without a fresh registry the first case would import that
// copy, which starts nothing, whenever it runs after the second.
beforeEach(() => {
  vi.resetModules();
});

it('starts the client in the page body', async () => {
  // No rendezvous runs here; a self-hosted one answers that it has no accounts.
  vi.stubGlobal('fetch', async () => new Response('404 page not found', { status: 404 }));
  await import('./main');
  await vi.waitFor(() => expect(document.body.querySelector('nav')).not.toBeNull());
});

/** Loads main.ts afresh at `search`, in development or not, and returns what it called, in order. */
async function load(search: string, dev: boolean): Promise<string[]> {
  const calls: string[] = [];
  vi.resetModules();
  vi.stubEnv('DEV', dev);
  history.replaceState(null, '', search || location.pathname);
  vi.doMock('./lib/boot', () => ({
    boot: (root: HTMLElement) => calls.push(`boot ${root.tagName}`),
  }));
  vi.doMock('../features/sim/install', () => ({ install: async () => void calls.push('install') }));
  await import('./main');
  await vi.waitFor(() => expect(calls.at(-1)).toMatch(/^boot/));
  return calls;
}

afterEach(() => {
  vi.doUnmock('./lib/boot');
  vi.doUnmock('../features/sim/install');
  vi.unstubAllEnvs();
  history.replaceState(null, '', location.pathname);
});

it('plays the demo world at ?demo on a development server, and only there', async () => {
  expect(await load('?demo', true)).toEqual(['install', 'boot BODY']);
  expect(await load('', true)).toEqual(['boot BODY']);
  expect(await load('?other', true)).toEqual(['boot BODY']);
  expect(await load('?demo', false)).toEqual(['boot BODY']);
});

it('hands the install entry the window and the standalone display mode before boot', async () => {
  const mode = { query: '' };
  const media = vi
    .spyOn(window, 'matchMedia')
    .mockImplementation((query) => ({ ...mode, query }) as unknown as MediaQueryList);
  const heard: unknown[][] = [];
  const order: string[] = [];
  vi.doMock('./lib/appinstall.svelte', () => ({
    appInstall: {
      listen: (...args: unknown[]) => {
        order.push('listen');
        heard.push(args);
      },
    },
  }));
  vi.doMock('./lib/boot', () => ({
    boot: (root: HTMLElement) => order.push(`boot ${root.tagName}`),
  }));
  vi.stubEnv('DEV', false);
  await import('./main');
  await vi.waitFor(() => expect(order).toContain('boot BODY'));
  expect(order).toEqual(['listen', 'boot BODY']);
  expect(heard).toEqual([
    [
      window,
      {
        query: '(display-mode: standalone), (display-mode: minimal-ui), (display-mode: fullscreen)',
      },
    ],
  ]);
  vi.doUnmock('./lib/appinstall.svelte');
  media.mockRestore();
});
