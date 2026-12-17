import { IDBFactory } from 'fake-indexeddb';
import { flushSync } from 'svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { all, closePage, one, show, text, texts } from '../../../features/page';
import { accounts, type AccountServer } from '../../lib/account';
import type { PairingSession } from '../../lib/onboard.svelte';
import type { Path } from '../../lib/peer';
import { prefs } from '../../lib/prefs.svelte';
import Onboarding from '../../routes/Onboarding.svelte';
import StatusPanel from './StatusPanel.svelte';

afterEach(closePage);

/** The title and the line under it of the connection step, as the panel draws them. */
function connectStep(enrolled: boolean, kind?: Path['kind'], lang: typeof prefs.lang = 'en') {
  prefs.lang = lang;
  const path = kind && { kind, rtt: 4, since: 0 };
  const session = { stage: enrolled ? 'ready' : 'linking', role: 'a', enrolled, path, agents: [] };
  show(StatusPanel, { session: session as unknown as PairingSession });
  const step = all('.link-steps li').at(-2)!;
  return [step.querySelector('b')!.textContent, step.querySelector('.muted')!.textContent];
}

it('names the connection step by the path that carries the connection once it is made', () => {
  expect(connectStep(false, 'direct')).toEqual([
    'Opening a direct connection',
    'Trying UDP, TCP and IPv6 at once. The first that works wins.',
  ]);
  expect(connectStep(true)).toEqual(['Opening a direct connection', 'Enrolled as your device']);
  expect(connectStep(true, 'direct')).toEqual([
    'Direct connection established',
    'Enrolled as your device',
  ]);
  expect(connectStep(true, 'relay')).toEqual([
    'Connected through encrypted relay',
    'Enrolled as your device',
  ]);
  expect(connectStep(true, 'direct', 'zh-CN')).toEqual(['已建立直连', '已登记为你的设备']);
});

it('shows local node copy on Onboarding when served from a local origin and keeps remote copy unchanged', async () => {
  vi.stubGlobal('navigator', { userAgentData: { platform: 'macOS' }, platform: '', userAgent: '' });
  vi.stubGlobal('indexedDB', new IDBFactory());

  vi.stubGlobal('location', new URL('http://localhost:47800/#/onboarding'));
  prefs.lang = 'zh-CN';
  show(Onboarding, {
    params: {},
    net: { source: 'mock', homes: [], path: () => undefined },
  });
  expect(text('.hero p')).toBe(
    '这台电脑上的节点已经装好并正在运行。把这段话发给你的 AI 编程助手，它运行配对命令就能接入。',
  );
  expect(text('.sys-asks .lead')).toBe(
    'AI 运行配对命令、节点开始工作的时候，它们会出现在这台电脑的屏幕上。',
  );
  expect(texts('.howto li b')[2]).toBe('AI 运行配对命令');
  expect(texts('.howto li > div > span')[2]).toBe(
    '节点已经在运行，它只运行配对命令就能接入。要装别的东西之前会先问你。',
  );
  expect(text('#prompt')).toContain('请改运行 solodawn pair-browser');

  prefs.lang = 'en';
  flushSync();
  expect(text('.hero p')).toBe(
    'The node on this computer is already installed and running. Send the prompt below to your AI coding assistant, and it runs the pairing command to connect.',
  );
  expect(text('.sys-asks .lead')).toBe(
    "They appear on this computer's screen while the AI runs the pairing command and the node starts working.",
  );
  expect(texts('.howto li b')[2]).toBe('Your AI runs the pairing command');
  expect(texts('.howto li > div > span')[2]).toBe(
    'The node is already running, so it only runs the pairing command to connect. It asks you before installing anything else.',
  );
  expect(text('#prompt')).toContain('run solodawn pair-browser instead');
  await closePage();

  // closePage unstubs every global, so the Mac platform is stubbed again for the remote origin.
  vi.stubGlobal('navigator', { userAgentData: { platform: 'macOS' }, platform: '', userAgent: '' });
  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#/onboarding'));
  prefs.lang = 'zh-CN';
  show(Onboarding, {
    params: {},
    net: { source: 'mock', homes: [], path: () => undefined },
  });
  expect(text('.hero p')).toBe(
    '每台电脑上要装一个叫「节点」的小程序。你的 AI 编程助手会自己下载、核对、启动并接入，你只需要复制、粘贴。',
  );
  expect(text('.sys-asks .lead')).toBe('AI 安装节点的时候，它们会出现在那台电脑自己的屏幕上。');
  expect(texts('.howto li b')[2]).toBe('AI 帮你装好节点');
  expect(texts('.howto li > div > span')[2]).toBe(
    '它会下载节点、核对校验值、启动并配对。要装别的东西之前会先问你。',
  );
  expect(text('#prompt')).not.toContain('pair-browser');

  prefs.lang = 'en';
  flushSync();
  expect(text('.hero p')).toBe(
    'Each computer runs a small program called a node. Your AI coding assistant installs it, verifies it, and connects it. You only copy and paste.',
  );
  expect(text('.sys-asks .lead')).toBe(
    "They appear on the computer's own screen while the AI installs the node.",
  );
  expect(texts('.howto li b')[2]).toBe('Your AI installs the node');
  expect(text('#prompt')).not.toContain('pair-browser');
});

// The page asks for an account type only of a CLI that offers more than one (PR 629), so the
// last step promises the question only where there is one.
it('says on the last step that the page asks for an account type only where there is a choice', () => {
  vi.stubGlobal('navigator', { userAgentData: { platform: 'macOS' }, platform: '', userAgent: '' });
  vi.stubGlobal('indexedDB', new IDBFactory());
  prefs.lang = 'zh-CN';
  show(Onboarding, { params: {}, net: { source: 'mock', homes: [], path: () => undefined } });
  expect(texts('.howto li b')[3]).toBe('回到这个页面');
  expect(texts('.howto li > div > span')[3]).toBe(
    '连接状态会自己更新。接上以后按页面提示继续：只有能选几种账号类型的 AI，页面才会问你选哪种。',
  );
  prefs.lang = 'en';
  flushSync();
  expect(texts('.howto li > div > span')[3]).toBe(
    "The connection status updates by itself. Once connected, follow the page: it asks for an AI's account type only where there is more than one to choose from.",
  );
});

it('shows link_expired on step 1 for an unpaired browser without Go to chats, and shows already_paired + link when paired', async () => {
  prefs.lang = 'zh-CN';
  show(StatusPanel, {
    session: {
      stage: 'expired',
      role: 'b',
      enrolled: false,
      error: { step: 1, key: 'link_expired' },
      alreadyPaired: false,
      agents: undefined,
    } as unknown as PairingSession,
  });
  expect(all('.link-steps li')[0].querySelector('.muted')!.textContent).toBe('已过期');
  expect(text('[role="alert"]')).toBe('这个配对链接已经用过或已过期');
  expect(all('section.card .note')).toHaveLength(1);
  expect(text('section.card')).not.toContain('等待你的电脑响应');
  expect(all('.done-btn')).toHaveLength(0);
  await closePage();

  show(StatusPanel, {
    session: {
      stage: 'expired',
      role: 'b',
      enrolled: false,
      error: { step: 1, key: 'link_expired' },
      alreadyPaired: true,
      agents: undefined,
    } as unknown as PairingSession,
  });
  expect(all('.link-steps li')[0].querySelector('.muted')!.textContent).toBe('已过期');
  expect(text('[role="alert"]')).toBe('这个配对链接已经用过或已过期');
  expect(text('section.card')).not.toContain('等待你的电脑响应');
  expect(texts('section.card .note span')).toEqual([
    '这个配对链接已经用过或已过期',
    '这个浏览器已经接入这台电脑。',
  ]);
  const goGroups = all<HTMLAnchorElement>('.done-btn');
  expect(goGroups).toHaveLength(1);
  expect(goGroups[0].textContent?.trim()).toBe('去群聊');
  expect(goGroups[0].getAttribute('href')).toBe('#/groups');

  prefs.lang = 'en';
  flushSync();
  expect(text('[role="alert"]')).toBe('This pairing link has already been used or has expired.');
  expect(texts('section.card .note span')).toEqual([
    'This pairing link has already been used or has expired.',
    'This browser is already paired with this computer.',
  ]);
  expect(goGroups[0].textContent?.trim()).toBe('Go to chats');
});

it('says that a link or code is open somewhere else', () => {
  prefs.lang = 'en';
  show(StatusPanel, {
    session: {
      stage: 'failed',
      role: 'b',
      enrolled: false,
      error: { step: 1, key: 'in_use' },
      alreadyPaired: false,
      agents: undefined,
    } as unknown as PairingSession,
  });
  expect(all('.link-steps li')[0].querySelector('.muted')!.textContent).toBe('Failed');
  expect(text('[role="alert"]')).toBe(
    'This pairing link or code is already open somewhere else. Continue there, or make a new one.',
  );
  prefs.lang = 'zh-CN';
  flushSync();
  expect(text('[role="alert"]')).toBe(
    '这个配对链接或配对码已经在别处打开了。在那边继续，或者重新生成一个。',
  );
  prefs.lang = 'en';
});

it('shows node name, fingerprint and Trust this computer action in confirm stage (M3)', () => {
  const trustComputer = vi.fn(async () => {});
  prefs.lang = 'en';
  show(StatusPanel, {
    session: {
      stage: 'confirm',
      role: 'b',
      enrolled: false,
      node: { id: 'node-1', name: 'Work Mac $&', fingerprint: '3F9A 0C21 77BE' },
      agents: undefined,
      trustComputer,
    } as unknown as PairingSession,
  });
  expect(text('section[aria-labelledby="st-h"] .badge')).toContain('Confirm computer');
  expect(all('.link-steps li')[2].querySelector('.muted')!.textContent).toBe(
    'Waiting for you to confirm this computer',
  );
  expect(all('.link-steps li')[2].querySelector('.step-dot')?.getAttribute('data-st')).toBe(
    'needyou',
  );
  expect(text('section[aria-labelledby="confirm-h"] .confirm-body')).toBe(
    'Only trust "Work Mac $&" if you opened this pairing link yourself and the fingerprint below matches the computer fingerprint shown where the link was created.',
  );
  expect(text('section[aria-labelledby="confirm-h"] code')).toBe('3F9A 0C21 77BE');
  const btn = all<HTMLButtonElement>('.trust-btn');
  expect(btn).toHaveLength(1);
  expect(btn[0].textContent?.trim()).toBe('Trust this computer');
  btn[0].click();
  expect(trustComputer).toHaveBeenCalledOnce();

  prefs.lang = 'zh-CN';
  flushSync();
  expect(text('section[aria-labelledby="st-h"] .badge')).toContain('等你确认');
  expect(text('section[aria-labelledby="confirm-h"] .confirm-body')).toBe(
    '只有在你亲自打开了这个配对链接，且下方指纹与生成链接处显示的「Work Mac $&」电脑指纹一致时，才点信任。',
  );
  expect(text('section[aria-labelledby="confirm-h"] code')).toBe('3F9A 0C21 77BE');
  expect(btn[0].textContent?.trim()).toBe('信任这台电脑');
});

it('lists the five managed CLIs in ai_none and shows Which AIs can join only for owner pairing', async () => {
  prefs.lang = 'en';
  show(StatusPanel, {
    session: {
      stage: 'ready',
      role: 'a',
      enrolled: true,
      agents: [],
    } as unknown as PairingSession,
  });
  expect(all('.link-steps li').at(-1)!.textContent).toContain(
    'No Claude Code, Codex, OpenCode, Qwen Code or DSH found yet',
  );
  prefs.lang = 'zh-CN';
  flushSync();
  expect(all('.link-steps li').at(-1)!.textContent).toContain(
    '还没发现 Claude Code、Codex、OpenCode、Qwen Code 或 DSH',
  );
  await closePage();

  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#/onboarding'));
  prefs.lang = 'en';
  show(Onboarding, {
    params: {},
    net: { source: 'mock', homes: [], path: () => undefined },
  });
  expect(all('section.which')).toHaveLength(1);
  expect(text('section.which h2#which-h')).toBe('Which AIs can join');
  expect(texts('section.which li b')).toEqual([
    'Found by itself: Claude Code, Codex, OpenCode, Qwen Code and DSH.',
    'Any other AI that can use MCP tools, such as Antigravity, Cursor or a desktop agent.',
  ]);
  expect(texts('section.which li > div > span')).toEqual([
    'The secretary is one of these.',
    'It joins a group as a working AI: you give it a prompt and it connects itself.',
  ]);
  prefs.lang = 'zh-CN';
  flushSync();
  expect(text('section.which h2#which-h')).toBe('哪些 AI 能加入');
  await closePage();

  // Browser pairing (role === 'b') hides the "Which AIs can join" section.
  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#pair=7K2M-9QXD-4F8T-WB3N'));
  vi.stubGlobal(
    'WebSocket',
    class {
      close() {}
    },
  );
  prefs.lang = 'en';
  show(Onboarding, {
    params: {},
    net: { source: 'live', homes: [], path: () => undefined },
  });
  expect(all('section.browser-card')).toHaveLength(1);
  expect(all('section.which')).toEqual([]);
});

it('tells a browser that rejoins a computer already set up that everything is kept', () => {
  const driver = { accounts: ['personal', 'team', 'api_key'] };
  const agents = [{ agent: 'claude', account: 'personal', driver }];
  show(StatusPanel, {
    session: { stage: 'ready', role: 'b', enrolled: true, agents } as unknown as PairingSession,
  });
  expect(text('.rejoined')).toBe('Reconnected: your groups and AIs are all here');
  expect(all('section.card[aria-labelledby^=acct-h]')).toEqual([]);
  expect(one<HTMLAnchorElement>('.done-btn').getAttribute('href')).toBe('#/groups');
  prefs.lang = 'zh-CN';
  flushSync();
  expect(text('.rejoined')).toBe('已接回，你的群和 AI 都在');
});

it('does not call a browser that joins a computer without AIs a rejoin', () => {
  show(StatusPanel, {
    session: { stage: 'ready', role: 'b', enrolled: true, agents: [] } as unknown as PairingSession,
  });
  expect(document.querySelector('.rejoined')).toBeNull();
  expect(one<HTMLAnchorElement>('.done-btn').getAttribute('href')).toBe('#/nodes');
});

it('still asks for an undeclared AI account when a browser joins a computer by link', () => {
  const driver = { accounts: ['personal', 'team', 'api_key'] };
  const agents = [{ agent: 'claude', account: null, driver }];
  show(StatusPanel, {
    session: { stage: 'ready', role: 'b', enrolled: true, agents } as unknown as PairingSession,
  });
  expect(all('section.card[aria-labelledby^=acct-h]')).toHaveLength(1);
  expect(one<HTMLAnchorElement>('.done-btn').getAttribute('href')).toBe('#/nodes');
});

it('asks only where there is a choice, and says which AI has neither a sign-in nor a key', () => {
  prefs.lang = 'en';
  const keyed = { accounts: ['api_key'] };
  const choice = { accounts: ['personal', 'team', 'api_key'] };
  const agents = [
    { agent: 'dsh', account: 'api_key', login_ok: false, driver: keyed },
    { agent: 'qwen', account: 'api_key', login_ok: true, driver: keyed },
    { agent: 'claude', account: null, login_ok: false, driver: choice },
    { agent: 'codex', account: 'team', login_ok: true, driver: choice },
  ];
  const node = { name: 'Work Mac $&' };
  show(StatusPanel, {
    session: { stage: 'accounts', role: 'a', node, agents } as unknown as PairingSession,
  });
  const cards = 'section.card[aria-labelledby^=acct-h]';
  expect(texts(`${cards} h2`)).toEqual([
    'DSH',
    'How does Claude Code sign in?',
    'How does Codex sign in?',
  ]);
  const [dsh, claude, codex] = all(cards);
  const [parts, note] = ['fieldset, .hint', '.note[data-tone="danger"]'];
  expect(dsh.querySelectorAll(parts)).toHaveLength(0);
  expect(dsh.querySelector(note)!.textContent!.trim().replace(/\s+/g, ' ')).toBe(
    'DSH has no working sign-in or API key. On Work Mac $&, sign in, or give it a valid key if it uses an API key.',
  );
  expect(claude.querySelectorAll(parts)).toHaveLength(2);
  expect(claude.querySelector(note)).not.toBeNull();
  expect(codex.querySelectorAll(parts)).toHaveLength(2);
  expect(codex.querySelector(note)).toBeNull();
});

it('lets the owner of an older node answer for a CLI of one type, in words that fit DSH', () => {
  prefs.lang = 'en';
  const agents = [
    { agent: 'dsh', account: null, login_ok: true, driver: { accounts: ['api_key'] } },
  ];
  show(StatusPanel, {
    session: { stage: 'accounts', role: 'a', agents } as unknown as PairingSession,
  });
  expect(texts('fieldset.acct label b')).toEqual(["DSH's own sign-in"]);
  expect(all('.note')).toHaveLength(0);
});

it('reminds to answer the AI in its own chat, which can be put away', async () => {
  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#/onboarding'));
  for (const [lang, ask] of [
    [
      'en',
      'While installing, the AI may stop in its own chat to ask you something, such as whether to start at login. Go back to the AI and answer it there; this page may not tell you.',
    ],
    [
      'zh-CN',
      'AI 安装时可能会在它自己的对话里停下来问你，比如要不要开机自启。请回到 AI 那边回答它，网页上不一定会提示。',
    ],
  ] as const) {
    prefs.lang = lang;
    show(Onboarding, { params: {}, net: { source: 'mock', homes: [], path: () => undefined } });
    expect(text('.prompt .ask-back')).toBe(ask);
    expect(document.querySelector('.account-login')).toBeNull();
    one<HTMLButtonElement>('.ask-back button').click();
    flushSync();
    expect(document.querySelector('.ask-back')).toBeNull();
    await closePage();
  }
});

it('says what the server keeps: nothing when self-hosted, only the account on the official one', async () => {
  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#/onboarding'));
  prefs.lang = 'zh-CN';
  show(Onboarding, { params: {}, net: { source: 'mock', homes: [], path: () => undefined } });
  expect(texts('.trust li > span')[1]).toBe('它不存任何数据；走中继时也只看得到密文。');
  await closePage();
  accounts.provide({} as AccountServer, { phase: 'in' });
  for (const [lang, trust] of [
    [
      'en',
      'It stores your account, never your chats or code; through a relay it sees only ciphertext.',
    ],
    ['zh-CN', '只存账号，不存你的聊天和代码；走中继时也只看得到密文。'],
  ] as const) {
    prefs.lang = lang;
    show(Onboarding, { params: {}, net: { source: 'mock', homes: [], path: () => undefined } });
    expect(texts('.trust li > span')[1]).toBe(trust);
    await closePage();
  }
});

it('opens on the login on a server with accounts, before any pairing', async () => {
  vi.stubGlobal('indexedDB', new IDBFactory());
  vi.stubGlobal('location', new URL('https://rv.example/#/onboarding'));
  prefs.lang = 'en';
  accounts.provide({} as AccountServer, { phase: 'login' });
  show(Onboarding, { params: {}, net: { source: 'mock', homes: [], path: () => undefined } });
  expect(text('.account-login h1')).toBe('Log in to SoloDawn');
  expect(document.querySelector('#prompt')).toBeNull();
  expect(texts('header a')).not.toContain('I already have a node');
});
