// A group to walk through how the secretary coordinates (rc.16): it recommends whether to hold a
// design meeting and the person decides; its brief gives each task a model, a thinking level and a
// review method the person may change before one confirmation; a working AI's decision reaches the
// person with the secretary's opinion, and a smaller one the secretary settles and only reports;
// and a small task it adds on its own comes with a report. `group set` keeps the secretary's
// thinking level of any group.
import type * as p from '../../src/lib/proto';
import type { Director } from './director';
import { devices, ids } from './ids';
import type { SimNode } from './node';
import { ai, group, person, row, task as taskRow, type AISpec, type Fields } from './rows';
import { Scene, type Msg } from './scene';
import type { Hands, World } from './world';

const minute = 60_000;

type Card<K extends string> = Extract<p.MsgRow, { kind: K }>;

export const rc16 = {
  g: 'sa2XdAMfFilrrH-ft2IewA',
  req: 'qsloysSgC6eVZCegemk8cg',
  secretary: 'HuA1kPFUTlrYWkripGcdmQ',
  claude: 'rHK6QCzf0j7DHlOOU98y9w',
  codex: 'YaeHMrVBzDZFrH9bomlYdA',
};
const g = rc16.g;
const name = '帮助中心';
const title = '帮助中心的常见问题页';

function members(me: string): AISpec[] {
  const mac = {
    host: devices.macbook,
    hostName: 'MacBook Pro',
    user: me,
    workspace: '/Users/alex/dev/solodawn-site',
  };
  return [
    {
      ...mac,
      id: rc16.secretary,
      name: '秘书',
      cli: 'claude',
      secretary: true,
      model: 'opus',
      effort: 'high',
      tier: 'strong',
      skills: '拆需求、派活、盯进度',
    },
    {
      ...mac,
      id: rc16.claude,
      name: 'Claude Code',
      cli: 'claude',
      model: 'sonnet',
      effort: 'medium',
      skills: '前端、文案',
    },
    {
      id: rc16.codex,
      name: 'Codex',
      cli: 'codex',
      user: me,
      host: devices.office,
      hostName: '办公室台式机',
      workspace: '/home/alex/solodawn-site',
      account: 'team',
      model: 'gpt-5.4',
      effort: 'high',
      tier: 'strong',
      skills: '测试、无障碍',
    },
  ];
}

/** The brief's tasks, each with the secretary's model, level, review method and reason. */
const tasks = [
  {
    title: '常见问题页面和导航入口',
    assignee: rc16.claude,
    reviewer: rc16.codex,
    model: 'sonnet',
    effort: 'medium',
    check: 'browser',
    why: '页面活，Sonnet 够用；改了导航，要在浏览器里实测一遍。',
  },
  {
    title: '页面的单元测试和键盘操作检查',
    assignee: rc16.codex,
    reviewer: rc16.claude,
    model: 'gpt-5.4',
    effort: 'high',
    check: 'test',
    why: '要覆盖键盘和读屏，交给更细的模型，用跑测试来复核。',
  },
  {
    title: '五个问题的文案',
    assignee: rc16.claude,
    reviewer: rc16.codex,
    model: 'haiku',
    effort: '',
    check: 'read',
    why: '纯文案，轻量模型就行；读一遍改动即可复核。',
    depends: [0],
  },
];

const decisionOptions = [
  { id: 'A', label: '只测现代浏览器', effect: '测试快，旧版 Safari 上可能有样式问题。' },
  { id: 'B', label: '加测旧版 Safari', effect: '多花十分钟，覆盖仍在用旧手机的读者。' },
];

const orderOptions = [
  { id: 'A', label: '按被问到的次数', effect: '最常见的问题放最前。' },
  { id: 'B', label: '按主题分组', effect: '同类问题放在一起。' },
];

/** The scripts of the group, and the hands of the world around those of the director. */
export class Secretary extends Scene {
  readonly #director: Director;
  /** The cards the secretary has followed, by card and state: the test home applies an answer to
   *  a card that is already settled, and the secretary acts on each state of a card once. */
  readonly #followed = new Set<string>();

  constructor(world: World, director: Director) {
    super(world);
    this.#director = director;
  }

  /** Puts the group in the world unless it is there, and takes the world's hands. */
  install() {
    if (this.world.mode === 'full' && !this.world.home(g)) this.build();
    const base = this.world.hands;
    this.world.hands = this.#hands(base);
  }

  #hands(base: Hands): Hands {
    return {
      command: (node, payload) => this.command(payload) ?? base.command(node, payload),
      applied: (node, payload) => this.applied(node, payload, base),
      info: (node) => base.info(node),
      workspaces: (node, agent) => base.workspaces(node, agent),
      watchStart: (node, group, member) => base.watchStart(node, group, member),
      channel: (node, label) => base.channel(node, label),
      heard: (node, frame) => base.heard(node, frame),
    };
  }

  /** The group as the person finds it: their request, and the secretary's meeting card. */
  build(now = Date.now()) {
    this.world.node(devices.macbook)!.groups.set(g, { name, seq: 0, rows: new Map() });
    const spec = { g, name, home: devices.macbook, secretary: rc16.secretary };
    this.world.write(g, {
      ...group({ ...spec, created: now - 90 * minute }),
      secretary_effort: 'high',
    });
    this.world.write(g, person(g, ids.me, this.world.me, 'Alex', 'owner'));
    for (const each of members(this.world.me)) this.world.write(g, ai(g, each));
    const text = '@秘书 帮助中心加一个「常见问题」页面，先放五个最常被问到的问题。';
    this.post('text', { g, by: ids.me, text, mentions: [rc16.secretary], ts: now - 6 * minute });
    const card = this.post(
      'meeting',
      { g, by: rc16.secretary, ts: now - 5 * minute },
      {
        req: rc16.req,
        title,
        topic: '页面放在哪、先放哪五个问题、怎么验收。',
        attendees: [rc16.claude, rc16.codex],
        requester: ids.me,
        recommend: 'skip',
        reason: '需求清楚、只动帮助中心一处，开会的收获抵不上时间，建议直接出计划。',
      },
      { status: 'pending' },
    );
    this.#req(now, card.id, 'offered');
  }

  #req(created: number, card: string, stage: string) {
    const fields = { g, id: rc16.req, num: 1, title, stage, requester: ids.me, cards: [card] };
    this.world.write(g, row('row-req', { ...fields, meeting: null, cost: [], created }));
  }

  /** A meeting card of the group: the home answers it here, as no meeting runs in the demo. */
  command(payload: Fields) {
    if (payload.t === 'group' && payload.op === 'set' && 'secretary_effort' in payload)
      return this.#effort(payload);
    if (payload.g !== g || payload.t !== 'act') return undefined;
    const card = this.message(g, payload.msg as string) as p.MsgRow | undefined;
    if (card?.kind !== 'meeting' || card.state.status !== 'pending') return undefined;
    this.decide(g, card.id, this.#met(card, payload));
    this.world.after(2000, () => this.#brief(card));
    return { ok: true };
  }

  /** `group set` of the secretary's level: the director sets the rest. */
  #effort(payload: Fields) {
    const { secretary_effort: effort, ...rest } = payload;
    this.#director.people.group(rest);
    this.world.change(payload.g as string, 'group', payload.g as string, {
      secretary_effort: effort || undefined,
    });
    return { ok: true };
  }

  #met(card: Card<'meeting'>, payload: Fields): Fields {
    const act = { p: JSON.stringify(payload), k: this.world.me, s: 'demo' };
    const base = { by: ids.me, at: Date.now(), act };
    if (payload.action !== 'start') return { status: 'skipped', ...base };
    const attendees = (payload.arg as string | undefined)?.split(',') ?? card.body.attendees;
    return { status: 'ended', ...base, attendees, end: 'ready', rounds: 1 };
  }

  #brief(meeting: p.MsgRow, revising?: p.MsgRow) {
    this.#req(meeting.ts, meeting.id, 'planning');
    const say = {
      g,
      by: rc16.secretary,
      text: '计划出来了：三个任务，每个都写了模型、思考等级和复核方式，你可以逐个改。',
    };
    this.post(
      'brief',
      say,
      {
        title,
        goal: '帮助中心有一个常见问题页，导航里能找到，先放五个最常被问到的问题。',
        criteria: ['导航里能进到常见问题页', '五个问题都能展开和收起', '键盘能操作，读屏能读出'],
        scope: { in: ['帮助中心', '导航'], out: ['首页', '价格页'] },
        tasks: tasks.map(({ depends = [], ...each }) => ({ ...each, foundation: false, depends })),
        pass: 90,
        requester: ids.me,
        replaces: revising?.id ?? null,
        req: rc16.req,
        lookup: revising ? { online: false } : { online: true, at: Date.now() - 2 * minute },
      },
      { status: 'pending' },
    );
  }

  /** After a command the test home applied: a card of this group is the secretary's to follow. */
  applied(node: SimNode, payload: Fields, base: Hands) {
    const card = (
      payload.g === g && payload.t === 'act' ? this.message(g, payload.msg as string) : undefined
    ) as p.MsgRow | undefined;
    if (card?.kind !== 'brief' && card?.kind !== 'decision') return base.applied(node, payload);
    const key = `${card.id} ${card.state.status}`;
    if (this.#followed.has(key)) return;
    this.#followed.add(key);
    if (card.kind === 'brief') this.#briefed(card);
    else this.#decided(card);
  }

  #briefed(card: Card<'brief'>) {
    if (card.state.status === 'confirmed') return this.#confirmed(card);
    const meeting = this.world.rows(g).find((each) => each.kind === 'meeting') as Msg;
    this.post('text', { g, by: rc16.secretary, text: '好，按你的意见改一版。' });
    this.world.after(2000, () => this.#brief(meeting, card));
  }

  /** The tasks of the brief, then the decision the second one asks, and the one the secretary
   *  settles itself. */
  #confirmed(card: p.MsgRow) {
    const text = '收到，按你确认的模型、思考等级和复核方式派下去了。';
    this.post('text', { g, by: rc16.secretary, text });
    const made: string[] = [];
    for (const [i, entry] of tasks.entries()) made.push(this.#task(card, entry, i, made));
    this.#ask(made[1]);
    this.#settled(made[0]);
    for (const id of made) this.#director.tasks.kick(g, id);
  }

  #task(brief: p.MsgRow, entry: (typeof tasks)[number], i: number, made: string[]) {
    const depends = (entry.depends ?? []).map((index) => made[index]);
    const { title: name, assignee, reviewer } = entry;
    const spec = { g, num: i + 1, title: name, assignee, reviewer, brief: brief.id, depends };
    const id = this.world.write(g, taskRow(spec, depends.length ? 'depends' : undefined)).id;
    this.post('task', { g, by: 'system', id }, { task: id });
    return id;
  }

  /** The decision Codex asks, which reaches the person with the secretary's opinion. */
  #ask(task: string) {
    const card = this.post(
      'decision',
      { g, by: rc16.codex, thread: task, main: true },
      {
        task,
        question: '测试要不要覆盖旧版 Safari？',
        context: '帮助中心的读者里，还有一成用的是旧版 Safari。',
        options: decisionOptions,
        recommended: 'B',
        to: [this.world.me],
        opinion:
          '我建议 B：多花十分钟，换来旧手机读者也能正常展开问题。这会改动测试范围，所以请你定。',
      },
      { status: 'pending' },
    );
    this.setTask(g, task, { wait: this.#director.tasks.wait(g, task) });
    return card;
  }

  /** A question inside the secretary's authority: it decides, and only reports. */
  #settled(task: string) {
    const state = {
      status: 'decided',
      by: rc16.secretary,
      at: Date.now(),
      act: { p: '{}', k: this.world.me, s: 'demo' },
      choice: 'A',
    };
    this.post(
      'decision',
      { g, by: rc16.claude, thread: task, main: true },
      {
        task,
        question: '常见问题按什么顺序排？',
        options: orderOptions,
        recommended: 'A',
        to: [this.world.me],
        opinion: '按被问到的次数排；这是页面里的小取舍，在我能定的范围内。',
        settled: true,
      },
      state,
    );
  }

  /** The person decided Codex's question: it goes on, and the secretary adds a small task. */
  #decided(card: Card<'decision'>) {
    const task = card.body.task!;
    const choice = card.state.status === 'decided' ? card.state.choice : undefined;
    const label = decisionOptions.find((each) => each.id === choice)?.label ?? card.state.status;
    this.post('progress', { g, by: rc16.codex, thread: task, text: `好，按「${label}」来。` });
    this.setTask(g, task, { wait: this.#director.tasks.wait(g, task) });
    this.#director.tasks.kick(g, task);
    this.world.after(2000, () => this.#added(this.task(g, task)!.brief!));
  }

  /** A small task the secretary adds on its own, and its report of it. */
  #added(brief: string) {
    const num = Math.max(0, ...this.tasksOf(g).map((each) => each.num)) + 1;
    const spec = {
      g,
      num,
      title: '页面底部加「没找到答案？」反馈入口',
      assignee: rc16.claude,
      reviewer: rc16.codex,
      brief,
      origin: 'added',
    };
    const busy = this.#director.tasks.busy(g, rc16.claude) ? 'busy' : undefined;
    const id = this.world.write(g, taskRow(spec, busy)).id;
    this.post('task', { g, by: 'system', id }, { task: id });
    const text = `我加了个小任务 T-${num}：${spec.title}。`;
    this.post(
      'summary',
      { g, by: rc16.secretary, thread: id, main: true, text },
      {
        added: id,
        model: 'sonnet',
        effort: 'low',
        why: '读者找不到答案时要有去处；只是一个链接，不用等你确认。',
      },
    );
    this.#director.tasks.kick(g, id);
  }
}
