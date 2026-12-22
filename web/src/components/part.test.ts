import { flushSync } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { browser, example, TestHome, user } from '../../features/home';
import { all, closePage, go, one, openPage, read, text } from '../../features/page';
// Chat.svelte loads this page when it is opened: loaded here, no test waits for it to compile.
import './live/Live.svelte';
import { homes } from '../lib/groups.svelte';
import { prefs } from '../lib/prefs.svelte';

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const ke = '1PC8WineBrUQ-apCjx7tug';
const live = `#/groups/${g}/live`;
const terminal = `#/terminal/${g}/${ke}`;

/** After an update of the server, a page that was opened before asks for a file of the old build. */
const gone = () => {
  throw new TypeError('Failed to fetch dynamically imported module');
};
const reload = vi.fn();

beforeEach(async () => {
  const home = new TestHome();
  home.add(g, 'Dinner');
  home.write(g, example('row-member-ai', { id: ke, g, name: 'Ke', user, state: 'idle' }));
  const alex = browser(home);
  homes.push(alex.store);
  await alex.connect();
  await vi.waitFor(() => expect(alex.store.groups[0]?.member(ke)).toBeDefined());
  vi.spyOn(location, 'reload').mockImplementation(reload);
});
afterEach(async () => {
  await closePage();
  vi.doUnmock('./live/Live.svelte');
  vi.doUnmock('@xterm/xterm');
  vi.doUnmock('@xterm/addon-fit');
  reload.mockClear();
});

const settled = (check: () => void) =>
  vi.waitFor(() => {
    flushSync();
    check();
  });

/** The words and the button stand in `place`, in both languages, and only the button reloads. */
async function saysSo(place: string) {
  await settled(() => expect(all(`${place} > [role=alert]`)).toHaveLength(1));
  const words = () => [...one(`${place} > [role=alert]`).children].slice(1).map(read);
  expect(words()).toEqual([
    'This part could not be loaded: this page may be from before an update of SoloDawn, or the network may be down.',
    'Reload the page',
  ]);
  prefs.lang = 'zh-CN';
  flushSync();
  expect(words()).toEqual([
    '这里没有加载出来：这个页面可能是更新前的旧版，也可能是网络断了。',
    '重新加载页面',
  ]);
  expect(reload).not.toHaveBeenCalled();
  one(`${place} > [role=alert] button`).click();
  expect(reload).toHaveBeenCalledOnce();
}

it('says in the place of the live work that it could not be loaded, and keeps the chat', async () => {
  vi.doMock('./live/Live.svelte', gone);
  openPage(live);
  await saysSo('.chat > .stage');
  expect(location.hash).toBe(live);
  expect(all('.talk .scroller, .talk .composer, .views a')).toHaveLength(5);

  // The part can be had again: it comes when the person opens it the next time.
  vi.doUnmock('./live/Live.svelte');
  go(`#/groups/${g}`);
  go(live);
  await settled(() => expect(all('.chat > .stage > .live')).toHaveLength(1));
  expect(all('[role=alert]')).toEqual([]);
});

it('says in the place of the terminal that it could not be loaded, and keeps the way back', async () => {
  vi.doMock('@xterm/xterm', gone);
  openPage(terminal);
  await saysSo('#term');
  expect(location.hash).toBe(terminal);
  expect(one<HTMLAnchorElement>('.takeover a').getAttribute('href')).toBe(`#/groups/${g}`);
});

it('draws the terminal in the same place when it could be loaded', async () => {
  vi.doMock('@xterm/xterm', () => ({
    Terminal: class {
      static strings = {};
      options = {};
      textarea = document.createElement('textarea');
      open = (place: HTMLElement) => place.append('the screen');
      loadAddon() {}
      attachCustomKeyEventHandler() {}
      onData() {}
      onBinary() {}
      onResize() {}
      clear() {}
      dispose() {}
    },
  }));
  vi.doMock('@xterm/addon-fit', () => ({
    FitAddon: class {
      fit() {}
    },
  }));
  openPage(terminal);
  await settled(() => expect(text('#term')).toBe('the screen'));
  expect(all('[role=alert]')).toEqual([]);
});
