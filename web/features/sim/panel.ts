// The demo panel: a small button at the edge of the page that opens what the person can set off
// outside the browser (events.ts), the pairing code for a computer, the end of an invitation code,
// the speed of the scripts and a fresh start. Plain DOM in the colours of the client, so that it
// stays out of the client's code.
import { newSecret, parseSecret, shown } from '../../src/lib/pairing';
import { prefs } from '../../src/lib/prefs.svelte';
import { relayTerminal } from '../../src/lib/terminal.svelte';
import { ids } from './ids';
import type { Events } from './events';
import { endCode } from './people';
import { setSelfHosted } from './rc16-nodes';
import { accountSim, type AccountSim, type Identity, type Outcome } from './rc16-account';
import { answerRoom } from './session';
import { address, type Mode, type World } from './world';

type Child = Node | string;

function el(tag: string, style: string, ...children: Child[]) {
  const made = document.createElement(tag);
  made.setAttribute('style', style);
  made.append(...children);
  return made;
}

const buttonStyle =
  'display:block;width:100%;text-align:left;margin:4px 0;padding:7px 10px;border-radius:8px;border:0;background:var(--surface-2);color:var(--text);font:inherit;cursor:pointer';
const headStyle = 'margin:12px 0 2px;font-size:12px;color:var(--text-2);font-weight:600';

function button(label: string, act: () => unknown) {
  const made = el('button', buttonStyle, label) as HTMLButtonElement;
  made.type = 'button';
  made.onclick = () => void act();
  return made;
}

/** The pairing code shown on the page outside the panel, if any: four groups of four (pairing.ts
 *  `shown`). The panel's own text holds an example code. */
const codeOnPage = (panel: Element) => {
  const page = [...document.body.children].filter((each) => each !== panel);
  const text = page.map((each) => (each as HTMLElement).innerText).join('\n');
  return /\b[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}\b/.exec(text)?.[0] ?? '';
};

/** Where the panel keeps, across the reload, the pairing link a computer printed. */
const recovering = 'sd-demo-recover';

const restart = (mode: Mode) => {
  location.href = `${address(mode)}&reset`;
};

/** The fix guide (guide.ts) as the panel shows it: its entry point beside the panel's button and
 *  its switch in the sheet. */
export interface GuideLink {
  readonly state: { on: boolean };
  pill(): HTMLElement;
  toggle(): void;
  /** Calls `changed` whenever the guide opens or closes, by any way. */
  listen(changed: () => void): void;
}

export class Panel {
  #box = el(
    'div',
    'position:fixed;left:10px;bottom:90px;z-index:9999;font-size:13px;line-height:1.4',
  );
  #open = false;
  #note = '';
  /** What the person typed into the code field. A render (every 2 s while the panel is open)
   *  writes it back, and the page's code is only the placeholder, so that typing a code never adds
   *  to one already in the field. */
  #typed = '';

  constructor(
    readonly world: World,
    readonly events: Events,
    readonly guide?: GuideLink,
  ) {
    this.#box.dataset.demo = 'panel';
    document.body.append(this.#box);
    this.render();
    // The guide's switch follows the guide, also when Escape or its own close button closed it.
    guide?.listen(() => this.render());
    void this.#resume();
    addEventListener('hashchange', () => this.render());
    setInterval(() => {
      if (this.#open && !this.#box.matches(':hover, :focus-within')) this.render();
    }, 2000);
  }

  #say(note: string) {
    this.#note = note;
    this.render();
  }

  render() {
    const toggle = button(this.#open ? '收起演示面板' : '演示', () => {
      this.#open = !this.#open;
      this.render();
    });
    toggle.setAttribute(
      'style',
      `${buttonStyle};width:auto;border-radius:10px;box-shadow:var(--shadow-pop);background:var(--raised)`,
    );
    toggle.setAttribute('aria-expanded', String(this.#open));
    const body = this.#open ? [this.#sheet()] : [];
    const row = this.guide
      ? [el('div', 'display:flex;align-items:center', toggle, this.guide.pill())]
      : [toggle];
    this.#box.replaceChildren(...body, ...row);
  }

  #sheet() {
    const note = this.#note ? [el('p', 'margin:8px 0 0;color:var(--dawn-text)', this.#note)] : [];
    return el(
      'div',
      'width:280px;max-height:70vh;overflow:auto;margin-bottom:8px;padding:12px;border-radius:14px;background:var(--raised);color:var(--text);box-shadow:var(--shadow-pop)',
      el('b', '', '演示面板'),
      el(
        'p',
        'margin:4px 0 0;color:var(--text-2)',
        '模拟浏览器以外发生的事。没有真的电脑、AI 或网络。',
      ),
      ...this.#fixGuide(),
      ...this.#pairing(),
      ...this.#computers(),
      this.#selfHosted(),
      ...this.#groups(),
      ...this.#codes(),
      ...this.#mina(),
      ...this.#accounts(),
      el('div', headStyle, '提醒与速度'),
      button('模拟一条提醒（网页关着时会收到）', () => this.#remind()),
      button(this.world.pace < 1 ? '恢复正常速度' : '快进（AI 动作快 3 倍）', () => {
        this.world.pace = this.world.pace < 1 ? 1 : 0.33;
        this.render();
      }),
      el('div', headStyle, '重新开始'),
      button('重置演示（回到最初的样子）', () => restart(this.world.mode)),
      button('从空白开始：引导和配对', () => restart('fresh')),
      button('看配对失败的样子', () => restart('pairfail')),
      ...(this.world.mode === 'full' ? [] : [button('回到完整演示', () => restart('full'))]),
      ...note,
    );
  }

  /** The switch of the fix guide: arrows and frames over what this round fixed. */
  #fixGuide() {
    const guide = this.guide;
    if (!guide) return [];
    const on = guide.state.on;
    const made = button(`修复指引：逐条指出本轮修了什么${on ? '（开）' : '（关）'}`, () => {
      guide.toggle();
      this.render();
    });
    made.setAttribute('aria-pressed', String(on));
    return [el('div', headStyle, '修复指引'), made];
  }

  #pairing() {
    const node = this.events.unpaired();
    if (!node) return [];
    const input = el('input', `${buttonStyle};cursor:text`) as HTMLInputElement;
    input.value = this.#typed;
    input.placeholder = codeOnPage(this.#box) || '例如 7K2M-9QXD-4F8T-WB3N';
    input.oninput = () => {
      this.#typed = input.value;
    };
    return [
      el('div', headStyle, `配对：${node.name}`),
      el(
        'p',
        'margin:0;color:var(--text-2)',
        '把引导页的配对码交给这台电脑上的 AI（这里代替你在电脑上操作）。',
      ),
      input,
      button(`交给 ${node.name}`, () => this.#pair(this.#typed || codeOnPage(this.#box))),
    ];
  }

  async #pair(code: string) {
    const node = this.events.unpaired()!;
    let secret: string;
    try {
      secret = parseSecret(code.trim());
    } catch {
      return this.#say('这不是配对码：要 16 个字符，例如 7K2M-9QXD-4F8T-WB3N。');
    }
    const heard = await answerRoom(node, secret, 'b');
    if (heard) this.#typed = '';
    this.#say(
      heard
        ? `${node.name} 收到了配对码，看引导页。`
        : '没有浏览器在等这个码：先打开引导页，再把码交过来。',
    );
  }

  #computers() {
    const own = this.events.computers().filter((node) => node.paired);
    if (!own.length) return [];
    return [
      el('div', headStyle, '电脑'),
      ...own.map((node) =>
        button(node.down ? `${node.name}：恢复网络` : `${node.name}：断网`, () => {
          this.events.setDown(node.device, !node.down);
          this.render();
        }),
      ),
    ];
  }

  /** The switch a self-hosted server will have: the terminal may open over the relay. */
  #selfHosted() {
    const on = relayTerminal.allowed;
    const made = button('自部署服务器：允许终端走中继', () => {
      setSelfHosted(localStorage, !on);
      this.render();
    });
    made.setAttribute('aria-pressed', String(on));
    made.textContent = `${made.textContent}${on ? '（开）' : '（关）'}`;
    return made;
  }

  #groups() {
    const groups = this.world.groups().filter((g) => this.events.movable(g));
    if (!groups.length) return [];
    return [
      el('div', headStyle, '在电脑上用命令行搬家'),
      ...groups.map((g) => {
        const name = this.world.home(g)!.groups.get(g)!.name;
        return button(`把「${name}」搬到另一台电脑`, () =>
          this.#say(`已导出，正在 ${this.events.move(g)} 上导入「${name}」…`),
        );
      }),
    ];
  }

  /** An open invitation code reaches its end: an hour or more passes in a click. */
  #codes() {
    const open = this.world.groups().filter((g) => this.world.code(g));
    if (!open.length) return [];
    return [
      el('div', headStyle, '邀请码'),
      ...open.map((g) => {
        const name = this.world.home(g)!.groups.get(g)!.name;
        return button(`让「${name}」的邀请码到期`, () => {
          endCode(this.world, g);
          this.#say(`「${name}」的邀请码已到期：再用它加入，不会有回应。`);
        });
      }),
    ];
  }

  #mina() {
    const ai = this.world.find<{ state: string }>(ids.site, 'member', ids.minaAi);
    if (!ai) return [];
    const taken = ai.state === 'takeover';
    return [
      el('div', headStyle, 'Mina'),
      button(taken ? 'Mina 交还她的终端' : 'Mina 接管她的 AI 的终端', () => {
        this.events.minaTerminal(!taken);
        this.render();
      }),
      button('Mina 请你的 Claude Code 帮忙', () => this.events.minaAsks()),
    ];
  }

  /** The account world (rc16-account.ts): who this browser is, a login on another device, what
   *  becomes of this browser's own login, a conflict, and a server without accounts. */
  #accounts() {
    const sim = accountSim();
    const head = el('div', headStyle, '账号');
    const selfHosted = '服务器没有账号功能（自部署）';
    const mode = address(this.world.mode);
    if (!sim) return [head, button(`✓ ${selfHosted}`, () => location.assign(mode))];
    const { identity, outcome, conflict } = sim.saved;
    const mark = (on: boolean, label: string) => (on ? `✓ ${label}` : label);
    const be = (to: Identity, label: string) =>
      button(mark(identity === to, label), () => (sim.become(to), location.reload()));
    const end = (to: Outcome, label: string) =>
      button(
        mark(outcome === to, `新设备登录：${label}`),
        () => (sim.setOutcome(to), this.render()),
      );
    return [
      head,
      be('signedout', '未登录的新浏览器'),
      be('signedin', '已登录的老用户'),
      be('new', '新用户'),
      button('有人正在登录（在这里弹出确认）', () => this.#ask(sim)),
      end('confirmed', '确认'),
      end('denied', '拒绝'),
      end('timeout', '超时（20 秒）'),
      button(mark(conflict, '账号冲突'), () => (sim.setConflict(!conflict), this.render())),
      button('在电脑上运行 solodawn pair-browser（设备都不在手边时）', () => this.recover()),
      button(selfHosted, () => location.assign(`${mode}&noaccounts`)),
    ];
  }

  /** The way back when no device is at hand: a computer of the person prints a pairing link,
   *  this page opens it, and the computer answers in its room with its own key. */
  recover() {
    const node = this.events.computers().find((each) => each.paired && !each.down);
    if (!node) {
      this.#say('没有在线的电脑能接回这个浏览器。');
      return false;
    }
    const secret = newSecret(crypto);
    // A link is read when the page opens: the page opens it again, and the panel of the new page
    // answers for the computer (#resume).
    sessionStorage.setItem(recovering, JSON.stringify({ device: node.device, secret }));
    location.hash = `#pair=${shown(secret)}`;
    location.reload();
    return true;
  }

  /** The computer that printed the pairing link answers in its room once the page is there. */
  async #resume() {
    const kept = sessionStorage.getItem(recovering);
    sessionStorage.removeItem(recovering);
    if (!kept) return;
    const { device, secret } = JSON.parse(kept) as { device: string; secret: string };
    const node = this.events.computers().find((each) => each.device === device);
    if (!node) return;
    // A computer that prints the link was set up before: the account type of each of its AIs is
    // declared (the first its CLI allows), so the browser is taken back without asking again.
    for (const agent of node.agents ?? [])
      if (agent.account === null) agent.account = agent.driver?.accounts[0] ?? 'personal';
    this.#say(`${node.name} 打印了配对链接，这个页面已经打开它。`);
    for (let tries = 0; tries < 20; tries++) {
      if (await answerRoom(node, secret, 'a')) return;
      await new Promise((resolve) => setTimeout(resolve, 300));
    }
    this.#say('配对链接没有接上，再试一次。');
  }

  #ask(sim: AccountSim) {
    if (!sim.saved.in) return this.#say('先登录：只有已登录的设备会被问「是不是你在登录？」。');
    sim.someoneLogsIn();
    this.#say('iPad 正在登录，看页面上的确认卡片：它显示的数字是 47。');
  }

  #remind() {
    const shown = this.events.remind(prefs.lang);
    this.#say(
      shown
        ? '提醒已发出，看系统通知。点它会打开对应的卡片。'
        : '没有发出：先在「设置 → 通知」里打开浏览器提醒，并允许这个网页发通知。',
    );
  }
}
