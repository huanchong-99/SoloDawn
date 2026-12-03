// The account group of the demo panel marks who this browser is, what becomes of a new device's
// login and the conflict, and sets off a login on another device only on a signed-in browser.
// The pairing part of the demo panel: the code the person types is handed to the computer as they
// typed it, also when the page shows a code and when the panel refreshes while they are away from
// it, and the field is empty again once the computer heard it; an empty field hands over the
// page's code; the panel never takes its own example code.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Events } from './events';
import { relayTerminal } from '../../src/lib/terminal.svelte';
import { Panel } from './panel';
import { accountSim, installAccounts } from './rc16-account';
import type { World } from './world';

const answerRoom = vi.hoisted(() => vi.fn(async () => true));
vi.mock('./session', () => ({ answerRoom }));

const world = {
  mode: 'fresh',
  pace: 1,
  groups: () => [],
  find: () => undefined,
} as unknown as World;
const node = { name: 'MacBook Pro' };
const events = {
  unpaired: () => node,
  computers: () => [],
  movable: () => false,
} as unknown as Events;

const code = 'WXM9-GF9D-4KXZ-WQR5';

beforeEach(() => {
  vi.useFakeTimers();
  answerRoom.mockClear();
});

afterEach(() => {
  document.body.replaceChildren();
  vi.useRealTimers();
});

/** A panel over a page that shows `shown`, opened by the person. */
function open(shown: string) {
  const page = document.createElement('main');
  page.textContent = shown;
  document.body.append(page);
  new Panel(world, events);
  const panel = document.querySelector<HTMLElement>('[data-demo=panel]')!;
  button(panel, '演示').click();
  return panel;
}

const input = (panel: HTMLElement) => panel.querySelector('input')!;
const button = (panel: HTMLElement, label: string) =>
  [...panel.querySelectorAll('button')].find((each) => each.textContent === label)!;

/** Types `text` where a click into the field puts the caret: after what the field holds. */
function type(panel: HTMLElement, text: string) {
  const field = input(panel);
  field.focus();
  field.value += text;
  field.dispatchEvent(new Event('input'));
}

async function handOver(panel: HTMLElement) {
  button(panel, '交给 MacBook Pro').click();
  await vi.advanceTimersByTimeAsync(0);
}

describe('the demo panel pairing a computer', () => {
  it('hands over a code typed while the page shows it, on the first try', async () => {
    const panel = open(`3. 用配对码 ${code}，加上 --rendezvous`);
    type(panel, code);
    await handOver(panel);
    expect(answerRoom).toHaveBeenCalledExactlyOnceWith(node, 'WXM9GF9D4KXZWQR5', 'b');
    expect(panel.textContent).toContain('MacBook Pro 收到了配对码');
    expect(input(panel).value).toBe('');
  });

  it('keeps what the person typed when it refreshes while they are away from it', async () => {
    const panel = open(`用配对码 ${code}`);
    type(panel, 'WXM9-GF9D');
    input(panel).blur();
    await vi.advanceTimersByTimeAsync(2000);
    expect(input(panel).value).toBe('WXM9-GF9D');
  });

  it("hands over the page's code from an empty field, which shows it", async () => {
    const panel = open(`用配对码 ${code}`);
    expect(input(panel)).toMatchObject({ value: '', placeholder: code });
    await handOver(panel);
    expect(answerRoom).toHaveBeenCalledExactlyOnceWith(node, 'WXM9GF9D4KXZWQR5', 'b');
  });

  it('does not take the example code of its own message for a code on the page', async () => {
    const panel = open('配对码已使用并作废。');
    await handOver(panel);
    expect(panel.textContent).toContain('这不是配对码');
    await handOver(panel);
    expect(answerRoom).not.toHaveBeenCalled();
  });
});

describe('the self-hosted switch of the demo panel', () => {
  afterEach(() => {
    relayTerminal.allowed = false;
    localStorage.clear();
  });

  it('lets the terminal open over the relay while it is on, and says whether it is', () => {
    const panel = open('');
    const toggle = () =>
      button(panel, '自部署服务器：允许终端走中继（关）') ??
      button(panel, '自部署服务器：允许终端走中继（开）');
    expect(toggle().getAttribute('aria-pressed')).toBe('false');
    toggle().click();
    expect([relayTerminal.allowed, localStorage.getItem('sd-demo-self-hosted')]).toEqual([
      true,
      'on',
    ]);
    expect([toggle().textContent, toggle().getAttribute('aria-pressed')]).toEqual([
      '自部署服务器：允许终端走中继（开）',
      'true',
    ]);
    toggle().click();
    expect([relayTerminal.allowed, toggle().getAttribute('aria-pressed')]).toEqual([
      false,
      'false',
    ]);
  });
});

describe('the demo panel account group', () => {
  beforeEach(() => {
    localStorage.clear();
    installAccounts(world, new URLSearchParams('demo&reset'));
  });

  it('marks who this browser is and what becomes of its login', () => {
    const panel = open('');
    expect(button(panel, '✓ 新用户')).toBeDefined();
    expect(button(panel, '已登录的老用户')).toBeDefined();
    button(panel, '新设备登录：超时（20 秒）').click();
    expect(accountSim()!.saved.outcome).toBe('timeout');
    expect(button(panel, '✓ 新设备登录：超时（20 秒）')).toBeDefined();
    button(panel, '账号冲突').click();
    expect(accountSim()!.saved.conflict).toBe(true);
    button(panel, '✓ 账号冲突').click();
    expect(accountSim()!.saved.conflict).toBe(false);
  });

  it('asks a signed-in browser whether the iPad logging in is them', () => {
    const panel = open('');
    const asks = vi.spyOn(accountSim()!, 'someoneLogsIn');
    button(panel, '有人正在登录（在这里弹出确认）').click();
    expect(asks).not.toHaveBeenCalled();
    expect(panel.textContent).toContain('先登录');
    accountSim()!.saved.in = true;
    accountSim()!.provide();
    button(panel, '有人正在登录（在这里弹出确认）').click();
    expect(asks).toHaveBeenCalledOnce();
    expect(panel.textContent).toContain('它显示的数字是 47');
  });

  it('lets a computer of the person take this browser back by a pairing link', async () => {
    const anyAccount = { accounts: ['personal', 'team', 'api_key'] };
    const keyOnly = { accounts: ['api_key'] };
    const agents = [
      { account: null, driver: anyAccount },
      { account: 'team', driver: anyAccount },
      { account: null, driver: keyOnly },
    ];
    const home = { name: 'MacBook Pro', device: 'mbp', paired: true, down: false, agents };
    vi.spyOn(events, 'computers').mockReturnValue([home] as never);
    const panel = open('');
    const reload = vi.fn();
    vi.stubGlobal(
      'location',
      Object.assign(new URL('http://demo.test/?demo#/onboarding'), { reload }),
    );
    button(panel, '在电脑上运行 solodawn pair-browser（设备都不在手边时）').click();
    expect(reload).toHaveBeenCalledOnce();
    expect(location.hash).toMatch(/^#pair=[0-9A-Z]{4}(-[0-9A-Z]{4}){3}$/);
    const secret = location.hash.slice('#pair='.length).replaceAll('-', '');
    vi.unstubAllGlobals();
    // The page opened again: its panel answers for the computer, once.
    document.body.replaceChildren();
    open('');
    await vi.advanceTimersByTimeAsync(0);
    expect(answerRoom).toHaveBeenCalledExactlyOnceWith(home, secret, 'a');
    expect(sessionStorage.getItem('sd-demo-recover')).toBeNull();
    // A computer set up before has declared its AIs, each as its CLI allows: nothing is asked
    // again.
    expect(agents.map((each) => each.account)).toEqual(['personal', 'team', 'api_key']);
  });

  it('offers a server without accounts when there is none', () => {
    history.replaceState(null, '', '/?demo');
    installAccounts(world, new URLSearchParams('demo&noaccounts'));
    const panel = open('');
    expect(button(panel, '✓ 服务器没有账号功能（自部署）')).toBeDefined();
    expect(button(panel, '新用户')).toBeUndefined();
  });
});
