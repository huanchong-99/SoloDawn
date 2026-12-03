// The fixes of the rc.16 front-end preview, as the fix guide (guide.ts) walks them: grouped and
// numbered, each with what was fixed in one line, the finding of the owner's test it answers, how
// the demo gets there and what on the page shows it. Each item's way there is idempotent: it runs
// again after a reload and after the person moved on the page, and only does what is still missing.
import type { Lang } from '../../src/messages/texts';
import { all, first, last, one, says, up, withLabel, type Target } from './guide-find';
import { ids } from './ids';
import { rc16 } from './rc16-secretary';

export interface Text {
  zh: string;
  en: string;
}

export const say = (text: Text, lang: Lang) => (lang === 'en' ? text.en : text.zh);

export type GroupKey = 'chat' | 'secretary' | 'create' | 'account';

export const groups: Record<GroupKey, Text & { fresh?: true }> = {
  chat: { zh: '对话与黑板', en: 'Chat and board' },
  secretary: { zh: '秘书与卡片', en: 'The secretary and its cards' },
  create: { zh: '建群与电脑', en: 'Creating a group and computers' },
  account: { zh: '账号与引导', en: 'Accounts and onboarding', fresh: true },
};

/** What the page must be before an item can show: the demo's world, and the account of this
 *  browser. `in` is any browser that may open the pages (signed in, or a server without
 *  accounts); `signedin` the person's own account with all their devices; `login` a browser not
 *  yet in; `none` a self-hosted server without accounts. */
export interface Need {
  account?: 'in' | 'signedin' | 'login' | 'none';
}

/** Where the page stands, as the needs read it. */
export interface Now {
  mode: string;
  /** The server has accounts. */
  accounts: boolean;
  identity?: string;
  in?: boolean;
}

/** What has to change, and reload the page, before an item can show: nothing when it is met. */
export function unmet(need: Need | undefined, now: Now) {
  if (now.mode !== 'full') return 'full' as const;
  switch (need?.account) {
    case 'in':
      return !now.accounts || now.in ? undefined : ('signedin' as const);
    case 'signedin':
      if (!now.accounts) return 'accounts' as const;
      return now.identity === 'signedin' && now.in ? undefined : ('signedin' as const);
    case 'login':
      if (!now.accounts) return 'accounts' as const;
      return now.identity === 'signedout' && !now.in ? undefined : ('signedout' as const);
    case 'none':
      return now.accounts ? ('noaccounts' as const) : undefined;
  }
}

export type Outcome = 'confirmed' | 'denied' | 'timeout';

/** What an item may do on the way to its fix. The guide carries it out on the page. */
export interface Ctx {
  /** Opens a page of the client by its address. */
  route(hash: string): Promise<void>;
  /** The elements of `target` once they show, none after `ms`. */
  wait(target: Target, ms?: number): Promise<Element[]>;
  /** Clicks the first element of `target` once it shows; whether it did. */
  click(target: Target, ms?: number): Promise<boolean>;
  /** Opens the side column of a group where the window folds it away. */
  side(): Promise<void>;
  /** The tasks of the website group. */
  siteTasks(): { id: string; state: string }[];
  /** The phase of this browser's account, when the server has accounts. */
  phase(): string | undefined;
  /** The outcome the demo gives the login of a new device. */
  outcome(): Outcome | undefined;
  setOutcome(outcome: Outcome): void;
  /** Starts the login again from the login page: the page reloads (`false`) unless it is there. */
  toLogin(): boolean;
  /** Someone logs in to the account on an iPad. */
  someoneLogsIn(): void;
  /** Mina asks the person's Claude Code for help: a card comes to wait. */
  newCard(): void;
  /** The panel's self-hosted switch: the terminal may open over the relay. */
  selfHosted(on: boolean): void;
  /** A computer of the person prints a pairing link and this page opens it (reloads), once per
   *  visit of the item. */
  rejoin(): void;
  /** The person's own account again, with what the demo gave it at start (reloads). */
  resetAccount(): void;
}

/** A step the person can take, or let the guide take, while the fix is not on the page yet. */
export interface Prep {
  target: Target;
  say: Text;
  act?: { label: Text; run(ctx: Ctx): Promise<void> | void };
}

export interface Item {
  id: string;
  group: GroupKey;
  /** The number of the finding in the owner's test; none for an addition no finding asked. */
  finding?: string;
  title: Text;
  note: Text;
  need?: Need;
  go?(ctx: Ctx): Promise<void>;
  target: Target;
  /** While the target is not there: the first of these that is, with what to do. */
  preps?: Prep[];
  /** A step the person may take at any time, beside the fix. */
  act?: { label: Text; run(ctx: Ctx): Promise<void> | void };
  /** Whether a dialog open on the page belongs to this item and stays open on the way there. */
  keeps?(dialog: Element): boolean;
}

const site = ids.site;
const chat = `#/groups/${site}`;
const board = `#/groups/${site}/board`;
const help = `#/groups/${rc16.g}`;
/** The finished task of the website group, once the guide looked for it. */
let finished: string | undefined;

/** A card of the main line of a chat by what it holds; the newest first. */
const card = (has: string, test: (element: Element) => boolean = () => true) =>
  last('section.card', (each) => Boolean(each.querySelector(has)) && test(each));
const pending = (each: Element) => each.classList.contains('need');

// The secretary's group, step by step: the meeting, the brief, the decision, the added task.
const meetingChoice = one('section.card.need button[data-recommended]');
const briefConfirm = one('section.card.need button.btn-dawn', (each) =>
  Boolean(each.closest('section.card')?.querySelector('.choice')),
);
const decisionPick = one('section.card.need .opts button.opt.rec');
const decisionSend = one('section.card.need button', says(/^(发送回答|Send)/));

const toMeeting: Prep = {
  target: meetingChoice,
  say: {
    zh: '先在会议卡上选「不开会，直接出计划」，约 2 秒后出现任务说明卡。',
    en: 'First choose "No meeting, go to the plan" on the meeting card; the brief comes about 2 s later.',
  },
  act: {
    label: { zh: '替我选「不开会」', en: 'Choose it for me' },
    run: async (ctx) => void (await ctx.click(meetingChoice)),
  },
};
const toConfirm: Prep = {
  target: briefConfirm,
  say: {
    zh: '先在任务说明卡上点「确认开工」，任务派下去后会有拍板卡。',
    en: 'First press "Confirm & start" on the brief; the decisions come once the tasks run.',
  },
  act: {
    label: { zh: '替我确认开工', en: 'Confirm it for me' },
    run: async (ctx) => void (await ctx.click(briefConfirm)),
  },
};
const toDecide: Prep = {
  target: decisionPick,
  say: {
    zh: '先替 Codex 的问题拍板（选 B 再发送），秘书随后会加一个小任务。',
    en: "First decide Codex's question (B, then Send); the secretary then adds a small task.",
  },
  act: {
    label: { zh: '替我选 B 并发送', en: 'Choose B and send for me' },
    run: async (ctx) => {
      if (await ctx.click(decisionPick)) await ctx.click(decisionSend);
    },
  },
};

/** The create-group dialog, opened from the groups page. */
const createDialog = 'dialog[open] button.add';
const openCreate = async (ctx: Ctx) => {
  if (document.querySelector(createDialog)) return;
  await ctx.route('#/groups');
  await ctx.click(one('button', says(/^(新建群|New group)$/)));
};
const keepsCreate = (dialog: Element) => Boolean(dialog.querySelector('button.add'));
/** "Add" of an AI on the office desktop: a second computer. */
const officeAdd = one('dialog[open] button.add[aria-label*="办公室台式机"]');

/** The card of the AI that the relay keeps from its terminal: Codex on the office desktop. */
const relayCard = (root: ParentNode) =>
  [...root.querySelectorAll('#chat-side section.card.member')].filter((each) =>
    each.querySelector('.relay-hint, a.status'),
  );
const openRelayCard = async (ctx: Ctx) => {
  ctx.selfHosted(false);
  await ctx.route(chat);
  await ctx.side();
  // The card with the relay mark, once it shows; else the one with a task link, when the mark
  // never comes (the computer or its AI is offline, which says so in place of the mark).
  const marked = (root: ParentNode) =>
    relayCard(root).filter((each) => each.querySelector('.relay-hint'));
  const hinted = await ctx.wait(marked, 3000);
  const [found] = hinted.length ? hinted : await ctx.wait(relayCard, 1000);
  found?.querySelector<HTMLButtonElement>('button.toggle[aria-expanded="false"]')?.click();
};

/** The login of a new device up to the number it shows, with `outcome` waiting for it. */
async function logIn(ctx: Ctx, outcome: Outcome) {
  const phase = ctx.phase();
  if (phase === 'waiting' && ctx.outcome() === outcome) return;
  if (phase !== 'login' && !ctx.toLogin()) return;
  ctx.setOutcome(outcome);
  await ctx.route('#/onboarding');
  await ctx.click(one('.account-login button.provider'));
  await ctx.click(one('.account-consent .btn-dawn'));
}

const waitingNote: Text = {
  zh: '演示里新设备在等你确认：约 6 秒后由另一台设备确认或拒绝，超时要 20 秒。',
  en: 'The new device waits in the demo: another device confirms or refuses it in about 6 s; a timeout takes 20 s.',
};

export const items: Item[] = [
  // Chat and board
  {
    id: 'board-back',
    group: 'chat',
    finding: '8',
    title: { zh: '黑板页的「返回对话」', en: '"Back to the chat" on the board' },
    note: {
      zh: '黑板页左上角的返回箭头在任何宽度都在，点了回到这个群的对话；以前回到群列表，或者干脆没有。',
      en: "On the board the back arrow shows at every width and returns to this group's chat; before, it went to the group list or was missing.",
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(board),
    target: one('.chat-head > a.icon-btn'),
  },
  {
    id: 'task-steps',
    group: 'chat',
    finding: '13',
    title: { zh: '对话里任务行下的进度条', en: 'A step bar under each task row in the chat' },
    note: {
      zh: '任务行底边多了一条三段进度：完成是绿、进行中是蓝、等你是琥珀，跟黑板卡片一样实时变化。',
      en: 'Each task row has a three-step bar along its bottom edge: done green, current blue, waiting on you amber, live like the board card.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(chat),
    target: up(last('.chat .task .task-steps'), '.task'),
  },
  {
    id: 'waiting-strip',
    group: 'chat',
    finding: '20',
    title: { zh: '「等你处理」横条更醒目', en: 'A louder "Waiting on you" strip' },
    note: {
      zh: '有卡片等你时，横条是琥珀色底加实心计数；每来一张新卡闪一次。点横条上的卡片会跳到那张卡，卡片边框亮一圈再淡去。',
      en: 'While cards wait, the strip is an amber band with a filled count; each new card pulses once. A chip jumps to its card, whose border glows and fades.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(chat),
    target: one('.needbar'),
    act: {
      label: { zh: '来一张新卡（看脉冲）', en: 'Bring a new card (see the pulse)' },
      run: (ctx) => ctx.newCard(),
    },
  },
  {
    id: 'done-task',
    group: 'chat',
    finding: '18',
    title: { zh: '做完的任务卡还能点开看过程', en: 'A finished task card still opens' },
    note: {
      zh: '黑板上已完成的任务可以再展开，看它的完整过程；输入框是只读的。',
      en: 'A finished task on the board opens again with its whole thread; its composer is read-only.',
    },
    need: { account: 'in' },
    go: async (ctx) => {
      finished = ctx.siteTasks().find((each) => each.state === 'done')?.id;
      await ctx.route(board);
      if (!finished) return;
      const row = await ctx.wait(one(`#b-${CSS.escape(finished)} button.row-btn`));
      if (row[0]?.getAttribute('aria-expanded') === 'false') (row[0] as HTMLElement).click();
    },
    target: (root) =>
      finished
        ? one(`#b-${CSS.escape(finished)}`, (each) => Boolean(each.querySelector('.tray')))(root)
        : [],
  },
  {
    id: 'task-link',
    group: 'chat',
    finding: '18',
    title: { zh: '直达某张任务卡的链接', en: 'A link straight to a task card' },
    note: {
      zh: '地址带上 ?task=<任务> 就打开黑板、展开这张卡并滚到它。对话里的「打开黑板」和 AI 卡片上的「查看当前任务工作状态」都用它。',
      en: 'An address with ?task=<task> opens the board, expands that card and scrolls to it. "Open board" in the chat and "View current task status" use it.',
    },
    need: { account: 'in' },
    go: async (ctx) => {
      const open = ctx.siteTasks().find((each) => each.state !== 'done');
      if (open) await ctx.route(`${board}?task=${encodeURIComponent(open.id)}`);
    },
    target: (root) => {
      const hash = location.hash;
      const task = new URLSearchParams(hash.slice(hash.indexOf('?') + 1)).get('task');
      return task ? one(`#b-${CSS.escape(task)}`)(root) : [];
    },
  },

  // The secretary and its cards
  {
    id: 'meeting',
    group: 'secretary',
    finding: '9',
    title: {
      zh: '会议卡：秘书推荐、蓝色高亮、不预选',
      en: 'Meeting card: the secretary recommends, nothing preselected',
    },
    note: {
      zh: '秘书先说建议和理由，再给两个选择。推荐的那个是蓝边加「推荐」标签，但不会替你选中，由你决定。',
      en: 'The secretary gives its advice and reason first, then the two choices. The recommended one has a blue border and a tag, but is never preselected.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: first(card('button[data-recommended]', pending), card('button[data-recommended]')),
  },
  {
    id: 'brief-tasks',
    group: 'secretary',
    finding: '10',
    title: {
      zh: '任务说明卡：每个任务的模型、思考等级、复核方式和理由',
      en: 'Brief: model, thinking level, review method and reason per task',
    },
    note: {
      zh: '秘书给每个任务定好模型、思考等级和复核方式（读代码、跑测试、浏览器实测），并写一句理由。要用你浏览器的复核方式会单独提示需要你同意。',
      en: 'The secretary sets each task’s model, thinking level and review method (read, test, try in a browser), with a reason. A review that uses your browser says it needs your consent.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: (root) => card('.choice')(root).flatMap((each) => one('.choice')(each)),
    preps: [toMeeting],
  },
  {
    id: 'brief-lookup',
    group: 'secretary',
    finding: '11',
    title: { zh: '联网查过的模型说明', en: 'The models’ notes, read online' },
    note: {
      zh: '「模型说明」一行写清秘书是否联网查过各模型的说明、什么时候查的；查不到时会说这是它自己的判断。',
      en: 'The "Model notes" row says whether the secretary read the models’ notes online and when; if it could not, it says this is its own judgement.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: (root) => card('dd.lookup')(root).flatMap((each) => withLabel(one('dd.lookup'))(each)),
    preps: [toMeeting],
  },
  {
    id: 'brief-confirm',
    group: 'secretary',
    finding: '10 · 11',
    title: { zh: '逐个调整，一次确认', en: 'Change any task, confirm once' },
    note: {
      zh: '每个任务右边的「调整」可以改模型、等级和复核方式；改完点一次「确认开工」，全部按你的选择派下去。',
      en: '"Change" beside each task edits its model, level and review method; one "Confirm & start" sends every task as you set it.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: first(
      (root) =>
        card(
          '.choice',
          pending,
        )(root).flatMap((each) => [
          ...one('.choice .act button')(each),
          ...one('button.btn-dawn')(each),
        ]),
      card('.choice'),
    ),
    preps: [toMeeting],
  },
  {
    id: 'decision-opinion',
    group: 'secretary',
    finding: '12',
    title: { zh: '拍板先过秘书', en: 'A decision comes through the secretary' },
    note: {
      zh: '干活的 AI 要你拍板时，卡片先写是谁问的，再给秘书的意见，推荐项有标签；还是由你来选。',
      en: 'When a working AI needs your decision, the card says who asked and gives the secretary’s opinion first; its pick is tagged, and you choose.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: first(
      card('.opinion', (each) => pending(each) && Boolean(each.querySelector('.opts'))),
    ),
    preps: [toConfirm, toMeeting],
  },
  {
    id: 'decision-settled',
    group: 'secretary',
    finding: '12',
    title: { zh: '「秘书已处理」的汇报', en: '"Settled by the secretary"' },
    note: {
      zh: '在秘书权限内的小问题，它自己定了，只发一张「知会你」的汇报：选了什么、为什么，没有按钮。',
      en: 'A small question within its authority the secretary settles itself and only reports: what it chose and why, with no buttons.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: card('.settled-note'),
    preps: [toConfirm, toMeeting],
  },
  {
    id: 'added-task',
    group: 'secretary',
    finding: '12',
    title: { zh: '秘书追加任务的汇报', en: 'The report of a task the secretary added' },
    note: {
      zh: '秘书自己加的小任务会发一份汇报：谁来做、模型和思考等级、为什么，以及「在黑板上看」。',
      en: 'A small task the secretary adds comes with a report: who does it, model and level, why, and "See it on the board".',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route(help),
    target: last('section.card.report'),
    preps: [toDecide, toConfirm, toMeeting],
  },
  {
    id: 'secretary-effort',
    group: 'secretary',
    finding: '10',
    title: {
      zh: '群组详情里的「秘书的思考等级」',
      en: '"Secretary thinking level" in the group details',
    },
    note: {
      zh: '群资料里秘书下面多了一行：秘书协调这个群时用的思考等级，可以改；各个 AI 自己的等级不受影响。',
      en: 'Under the secretary in the group details: the thinking level it coordinates at, which you can change; each AI keeps its own.',
    },
    need: { account: 'in' },
    go: async (ctx) => {
      await ctx.route(help);
      await ctx.side();
    },
    target: withLabel(up(one('#chat-side .group-details .effort-hint'), 'dd')),
  },

  // Creating a group and computers
  {
    id: 'create-add',
    group: 'create',
    finding: '4',
    title: { zh: '建群时「+ 添加」同种 AI', en: '"+ Add" another AI of the same kind' },
    note: {
      zh: '每种 AI 旁边有「添加」：第一次点是勾上，再点就多加一个，各自有名字、文件夹和设置。',
      en: 'Each CLI has "Add": the first press ticks it, later presses add another, each with its own name, folder and settings.',
    },
    need: { account: 'in' },
    go: openCreate,
    keeps: keepsCreate,
    target: one(createDialog),
  },
  {
    id: 'create-turns',
    group: 'create',
    finding: '4',
    title: { zh: '超出同时运行上限时的轮流提示', en: 'Over the limit, the AIs take turns' },
    note: {
      zh: '一台电脑上的 AI 超过它同时能跑的数量时，不拦你，只提示一句「最多同时跑 N 个，超出的会轮流工作」。',
      en: 'More AIs on a computer than it runs at once is never blocked; one line says it runs at most N at once and the others take turns.',
    },
    need: { account: 'in' },
    go: openCreate,
    keeps: keepsCreate,
    target: one('dialog[open] .hint.turns'),
    preps: [
      {
        target: one(createDialog),
        say: {
          zh: '在 MacBook Pro 的 Claude Code 上连点几次「添加」，超过 4 个就会出现提示。',
          en: 'Press "Add" on Claude Code of the MacBook Pro a few times; past 4 the line shows.',
        },
        act: {
          label: { zh: '替我加到 5 个', en: 'Add up to 5 for me' },
          run: async (ctx) => {
            for (let i = 0; i < 6 && !document.querySelector('dialog[open] .hint.turns'); i++)
              await ctx.click(one(createDialog));
          },
        },
      },
    ],
  },
  {
    id: 'create-repo',
    group: 'create',
    finding: '17',
    title: { zh: '跨两台电脑时的共享代码库', en: 'A shared repository across two computers' },
    note: {
      zh: '选的 AI 在两台以上电脑上时，会出现「共享代码库」：第一次有一段说明为什么要填、填什么；以后只留一行提示。不填也能建，但秘书不会派跨电脑的任务。',
      en: 'With AIs on two or more computers, a "Shared repository" field appears: the first time with why and what to enter, later one line. Empty still creates the group, but the secretary refuses cross-computer tasks.',
    },
    need: { account: 'in' },
    go: openCreate,
    keeps: keepsCreate,
    target: one('dialog[open] section.repo'),
    preps: [
      {
        target: officeAdd,
        say: {
          zh: '选上两台电脑上的 AI（比如 MacBook Pro 和办公室台式机各一个，点它们的「添加」），共享代码库就会出现。',
          en: 'Pick AIs on two computers (one on the MacBook Pro and one on the office desktop, by their "Add"); the shared repository appears.',
        },
        act: {
          label: { zh: '替我各选一个', en: 'Pick them for me' },
          run: async (ctx) => {
            if (!document.querySelector('dialog[open] .ai.on')) await ctx.click(one(createDialog));
            await ctx.click(officeAdd);
          },
        },
      },
    ],
  },
  {
    id: 'relay-hint',
    group: 'create',
    title: {
      zh: '中继时「打开终端」旁的感叹号',
      en: 'The mark beside "Open terminal" over a relay',
    },
    note: {
      zh: '办公室台式机只能走中继，终端打不开；旁边的感叹号说明原因：自部署时可以打开。演示面板里的「自部署服务器：允许终端走中继」就是这个开关（指引已把它关上）。',
      en: 'The office desktop is reached only through the relay, so its terminal is closed; the mark says why: a self-hosted server can allow it. The demo panel’s self-hosted switch is that setting (the guide turned it off).',
    },
    need: { account: 'in' },
    go: openRelayCard,
    target: (root) =>
      relayCard(root).flatMap((each) => {
        const mark = one('.relay-hint')(each);
        const button = mark[0]?.previousElementSibling;
        return button && mark.length ? [button, ...mark] : mark;
      }),
  },
  {
    id: 'task-status',
    group: 'create',
    finding: '18',
    title: { zh: '「查看当前任务工作状态」按钮', en: '"View current task status"' },
    note: {
      zh: 'AI 卡片底部「打开终端」旁边：直接打开黑板上这个 AI 当前任务的卡片，走中继也能用；没有当前任务时是灰的并写明原因。',
      en: 'Beside "Open terminal" on an AI\'s card: opens the board card of its current task, also over a relay; without a current task it is disabled with the reason.',
    },
    need: { account: 'in' },
    go: openRelayCard,
    target: (root) => relayCard(root).flatMap((each) => one('a.status')(each)),
  },
  {
    id: 'manage-devices',
    group: 'create',
    title: { zh: '电脑页的「管理我的设备」', en: '"Manage my devices" on the computers page' },
    note: {
      zh: '电脑页浏览器和手机那一块的右上角，直接去设置里的「我的设备」。',
      en: 'At the head of the browsers and phones card: straight to My devices in the settings.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route('#/nodes'),
    target: one('a.manage[href="#/settings"]'),
  },

  // Accounts and onboarding (new)
  {
    id: 'settings-account',
    group: 'account',
    finding: '21',
    title: { zh: '设置里的「账号」', en: 'Account in the settings' },
    note: {
      zh: '设置页的账号卡：头像、名字、账号用来做什么、绑定的谷歌 / GitHub 登录、「再绑一个」和「退出登录」。',
      en: 'The account card of the settings: picture, name, what the account is for, the Google and GitHub logins, "Add another" and "Log out".',
    },
    need: { account: 'signedin' },
    go: (ctx) => ctx.route('#/settings'),
    target: one('.account-card'),
  },
  {
    id: 'settings-devices',
    group: 'account',
    finding: '21',
    title: {
      zh: '「我的设备」：移除，最后一台不能删',
      en: 'My devices: remove, never the last one',
    },
    note: {
      zh: '账号下的电脑和浏览器都在这里，标出「这台设备」；可以移除，移除前再确认一次；只剩最后一台时「移除」是灰的并说明原因。',
      en: 'Every computer and browser of the account, with "This device"; each can be removed after a confirmation; the last one cannot, and says why.',
    },
    need: { account: 'signedin' },
    go: (ctx) => ctx.route('#/settings'),
    target: one('.card.set.devices'),
  },
  {
    id: 'invite-account',
    group: 'account',
    title: { zh: '按账号邀请', en: 'Invite by account' },
    note: {
      zh: '邀请对话框第一栏「按账号」：输入对方的谷歌邮箱或 GitHub 名字查找，找到就直接发邀请；下面是等对方接受的邀请，可撤回。试试 mina@example.com。',
      en: 'The first tab of the invitation dialog: find a person by their Google address or GitHub name and send; pending invitations below can be withdrawn. Try mina@example.com.',
    },
    need: { account: 'signedin' },
    go: async (ctx) => {
      if (document.querySelector('dialog[open] .account-invite')) return;
      await ctx.route(chat);
      await ctx.side();
      await ctx.click(one('#chat-side button', says(/^\+?\s*(邀请|Invite)$/)));
    },
    keeps: (dialog) => Boolean(dialog.querySelector('.account-invite')),
    target: one('dialog[open] .account-invite'),
  },
  {
    id: 'received',
    group: 'account',
    title: { zh: '收到的邀请', en: 'An invitation received' },
    note: {
      zh: '别人按账号邀请你时，群列表上方出现一张卡：谁邀请你进哪个群、还剩几天，「忽略」或「接受」；接受时填一个在群里的名字。',
      en: 'When someone invites your account, a card shows above the groups: who invites you to what, the days left, Ignore or Accept; accepting asks for your name there.',
    },
    need: { account: 'signedin' },
    go: (ctx) => ctx.route('#/groups'),
    target: one('.account-received'),
    preps: [
      {
        target: one('.app'),
        say: {
          zh: '这张邀请已经处理过了。恢复演示账号的初始状态就会再出现（页面会刷新）。',
          en: 'This invitation was answered already. Resetting the demo account brings it back (the page reloads).',
        },
        act: {
          label: { zh: '恢复这张邀请', en: 'Bring it back' },
          run: (ctx) => ctx.resetAccount(),
        },
      },
    ],
  },
  {
    id: 'avatars',
    group: 'account',
    title: { zh: '头像和账号标记', en: 'Pictures and account tags' },
    note: {
      zh: '有账号的人显示账号头像，名字下面一行小字写是谷歌还是 GitHub 账号；没有账号的人还是首字头像。右上角也换成了你的头像，点开是账号菜单。',
      en: 'People with an account show its picture, and a small line under the name says Google or GitHub; others keep their initial. The top bar shows your picture, which opens the account menu.',
    },
    need: { account: 'signedin' },
    go: async (ctx) => {
      await ctx.route(chat);
      await ctx.side();
    },
    target: up(all('#chat-side .account-tag'), 'li'),
  },
  {
    id: 'login-request',
    group: 'account',
    title: { zh: '「是不是你在登录？」确认卡', en: '"Is this you logging in?"' },
    note: {
      zh: '新设备登录你的账号时，已登录的设备会弹出这张卡：选中新设备上显示的数字（演示里是 47）才放行；选错或点「不是我」就拒绝，并提醒你检查账号安全。',
      en: 'When a new device logs in, a device already in asks: pick the number the new device shows (47 in the demo) to let it in; a wrong number or "Not me" refuses it, with advice to secure the account.',
    },
    need: { account: 'signedin' },
    go: async (ctx) => {
      await ctx.route('#/groups');
      if (!document.querySelector('.dlg.ask')) ctx.someoneLogsIn();
    },
    keeps: (dialog) => dialog.matches('.dlg.ask'),
    target: first(one('.dlg.ask .account-choices'), one('.dlg.ask')),
  },
  {
    id: 'login',
    group: 'account',
    title: {
      zh: '谷歌 / GitHub 登录（官方服务必须登录）',
      en: 'Google or GitHub login (required on the official service)',
    },
    note: {
      zh: '官方服务先登录：账号只用来在新设备上找到你的电脑；真正指挥电脑靠每台设备自己的密钥。这一步指引把演示切成「未登录的新浏览器」（页面会刷新）。',
      en: 'The official service asks for a login first: the account only finds your computers; each device’s own key commands them. The guide switches the demo to a browser not logged in (the page reloads).',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() !== 'login') ctx.toLogin();
      await ctx.route('#/onboarding');
    },
    target: one('.account-login .providers'),
  },
  {
    id: 'trust',
    group: 'account',
    title: {
      zh: '信任说明：只存账号，不存聊天和代码',
      en: 'Trust line: the account only, never chats or code',
    },
    note: {
      zh: '登录页和引导页的信任说明改成「只存账号，不存你的聊天和代码；走中继时也只看得到密文」。',
      en: 'The trust line of the login and onboarding pages now says the server stores the account, never your chats or code, and sees only ciphertext through a relay.',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() !== 'login') ctx.toLogin();
      await ctx.route('#/onboarding');
    },
    target: one('.account-login .hint'),
  },
  {
    id: 'waiting',
    group: 'account',
    title: { zh: '新设备等待确认：大号数字', en: 'A new device waits: the big number' },
    note: {
      zh: '在新设备上登录已有账号后，它显示一个两位数，等你在已登录的设备上从三个数里选中它；下面是倒计时、指纹和暂时不可用的电脑。这一步演示 20 秒后超时。',
      en: 'A new device logged in to an existing account shows a two-figure number until a device already in picks it from three; then the countdown, the fingerprint and the computers it will reach. Here it times out after 20 s.',
    },
    need: { account: 'login' },
    go: (ctx) => logIn(ctx, 'timeout'),
    target: one('.account-waiting .code'),
  },
  {
    id: 'timeout',
    group: 'account',
    title: { zh: '等待超时', en: 'The wait times out' },
    note: {
      zh: '没人确认就超时：时钟图标、说明，以及「重新发送」和「我的设备都不在手边」。演示里要等 20 秒。',
      en: 'Nobody confirmed: a clock, what happened, "Send again" and "None of my devices are at hand". It takes 20 s in the demo.',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() !== 'timeout') await logIn(ctx, 'timeout');
    },
    target: one('.account-timeout'),
    preps: [{ target: one('.account-waiting'), say: waitingNote }],
  },
  {
    id: 'denied',
    group: 'account',
    title: { zh: '被拒绝', en: 'Refused' },
    note: {
      zh: '另一台设备点了「不是我」或选错数字：红色盾牌、说明和重新发送。演示约 6 秒后出现。',
      en: 'Another device said "Not me" or picked a wrong number: the red shield, what happened and "Send again". About 6 s in the demo.',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() !== 'denied') await logIn(ctx, 'denied');
    },
    target: one('.account-denied'),
    preps: [{ target: one('.account-waiting'), say: waitingNote }],
  },
  {
    id: 'confirmed',
    group: 'account',
    title: { zh: '确认成功', en: 'Confirmed' },
    note: {
      zh: '确认后同一张卡原地变化：数字换成对勾，电脑一台台变成「可用」，再浮出这些电脑带来的群。演示约 6 秒后出现。',
      en: 'Confirmed, the same card changes in place: a tick replaces the number, each computer turns "Available", then the groups they bring rise in. About 6 s in the demo.',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() !== 'confirmed') await logIn(ctx, 'confirmed');
    },
    target: one('.account-confirmed'),
    preps: [{ target: one('.account-waiting'), say: waitingNote }],
  },
  {
    id: 'recovery',
    group: 'account',
    title: { zh: '找回：设备都不在手边', en: 'Recovery: no device at hand' },
    note: {
      zh: '点「我的设备都不在手边」：电脑还在，就在电脑上运行两条命令之一把这个浏览器接回去；都没了，才从头开始（要再确认一次）。',
      en: '"None of my devices are at hand": with a computer still there, one of two commands on it takes this browser back; with everything gone, start over after a second confirmation.',
    },
    need: { account: 'login' },
    go: async (ctx) => {
      if (ctx.phase() === 'recovery') return;
      if (!['waiting', 'denied', 'timeout'].includes(ctx.phase() ?? ''))
        await logIn(ctx, 'timeout');
      await ctx.click(one('.flow button.away'));
    },
    target: one('.account-recovery'),
  },
  {
    id: 'ask-back',
    group: 'account',
    finding: '15',
    title: {
      zh: '引导页提醒：AI 会在它自己的对话里停下来问你',
      en: 'Onboarding: the AI may stop to ask in its own chat',
    },
    note: {
      zh: '提示词上方多了一条提醒：AI 安装时可能在它自己的对话里停下来问你（比如要不要开机自启），要回到 AI 那边回答。可以点 × 收起。',
      en: 'Above the prompt: while installing, the AI may stop in its own chat to ask (such as starting at login); answer it there. × puts it away.',
    },
    need: { account: 'in' },
    go: (ctx) => ctx.route('#/onboarding'),
    target: one('.note.ask-back'),
  },
  {
    id: 'rejoined',
    group: 'account',
    finding: '7',
    title: {
      zh: '「已接回，你的群和 AI 都在」',
      en: '"Reconnected: your groups and AIs are all here"',
    },
    note: {
      zh: '用电脑上 solodawn pair-browser 打印的链接接回一台已经设置好的电脑时，不再重新问账号类型，直接说已接回，并给出去群聊的按钮。指引会模拟这条命令（页面会刷新）。',
      en: 'A link printed by solodawn pair-browser on a computer already set up takes this browser back without asking the account types again, and says so with the way to the groups. The guide plays the command (the page reloads).',
    },
    need: { account: 'in' },
    go: async (ctx) => ctx.rejoin(),
    target: (root) => {
      const line = one('.rejoined')(root);
      return line.length ? [...line, ...one('.rejoined + a.btn')(root)] : [];
    },
  },
  {
    id: 'self-hosted',
    group: 'account',
    title: { zh: '自部署、没有账号时的样子', en: 'Self-hosted, without accounts' },
    note: {
      zh: '自部署的服务器没有账号：没有登录页、账号菜单和「按账号邀请」，浏览器和电脑照旧用配对码配对；信任说明写「它不存任何数据」。指引会切到这个模式（页面会刷新）；要回来，下一条或演示面板「账号」里选「已登录的老用户」。',
      en: 'A self-hosted server has no accounts: no login, account menu or invitation by account; browsers pair with computers by code as before, and the trust line says it stores nothing. The guide switches to it (the page reloads); to come back, pick the signed-in user in the panel.',
    },
    need: { account: 'none' },
    go: (ctx) => ctx.route('#/onboarding'),
    target: one('.trust li:nth-child(2)'),
  },
];

/** The number of an item in the whole list, from 1. */
export const numberOf = (item: Item) => items.indexOf(item) + 1;

/** The items in their groups, in the order of the list. */
export function grouped(list: Item[] = items) {
  const order: GroupKey[] = [];
  for (const item of list) if (!order.includes(item.group)) order.push(item.group);
  return order.map((key) => ({ key, items: list.filter((item) => item.group === key) }));
}

/** The index `step` places from `at`, around the ends of the list. */
export const stepFrom = (at: number, step: number, length = items.length) =>
  (((at + step) % length) + length) % length;
