// The live work of the demo world (contracts/live.md): what the hosts of its AIs would send while
// they work. An AI on a task tells its steps as its script moves on. In the group of the shared
// dinner a whole story runs once somebody opens its live work: Ke writes the rules for splitting
// the bill, gets them wrong, is told so and writes them again, while Ma builds the page.
import type { LiveStep } from '../../src/lib/live_shapes';
import { words } from './content';
import { ids, users } from './ids';
import { Scene, type Task } from './scene';

/** What a step says beside its time, its AI and its task. */
type Told = Omit<LiveStep, 'n' | 'ai' | 'task'>;

const say = (text: string): Told => ({ k: 'say', text });
const read = (text: string): Told => ({ k: 'act', act: 'read', text });
const search = (text: string): Told => ({ k: 'act', act: 'search', text });
const run = (text: string, more: string, ok = true): Told => ({
  k: 'act',
  act: 'run',
  text,
  more,
  ok,
});
const edit = (text: string, add: number, del: number, more: string): Told => ({
  k: 'act',
  act: 'edit',
  text,
  add,
  del,
  more,
  ok: true,
});
const doc = (text: string, more: string): Told => ({ k: 'doc', text, more });
const end = (edits: number): Told => ({ k: 'end', text: 'completed', edits });

const rulesPath = '记账规则.md';
const example = (rows: [string, string, string, string][]) =>
  [
    '| 谁 | 点了什么 | 价钱 | 该付 |',
    '| --- | --- | ---: | ---: |',
    ...rows.map((row) => `| ${row.join(' | ')} |`),
  ].join('\n');

const rulesFirst = `# 记账规则

几个人拼一顿饭，每个人最后付多少，按这里算。

## 怎么分钱

按人头平均分：总价除以人数，每个人付一样多。

## 举个例子

三个人吃一顿，菜和酒水一共 480。

${example([
  ['你', '冬阴功', '180', '160'],
  ['阿杰', '炒河粉', '90', '160'],
  ['小美', '芒果饭', '120', '160'],
  ['大家', '酒水', '90', ''],
  ['**合计**', '', '**480**', '**480**'],
])}
`;

const rulesAgain = `# 记账规则

几个人拼一顿饭，每个人最后付多少，按这里算。

## 怎么分钱

谁点的谁付，只有酒水平摊。

服务费 10%，按每个人自己的金额加。

## 举个例子

三个人吃一顿，菜和酒水一共 480。加上服务费是 528。

${example([
  ['你', '冬阴功', '180', '231'],
  ['阿杰', '炒河粉', '90', '132'],
  ['小美', '芒果饭', '120', '165'],
  ['大家', '酒水', '90', '每人摊 30'],
  ['**合计**', '', '**480**', '**528**'],
])}
`;

const rulesChange = `@@ -5,7 +5,9 @@
 ## 怎么分钱
 
-按人头平均分：总价除以人数，每个人付一样多。
+谁点的谁付，只有酒水平摊。
+
+服务费 10%，按每个人自己的金额加。
 
 ## 举个例子
 
@@ -13,9 +15,9 @@
 | --- | --- | ---: | ---: |
-| 你 | 冬阴功 | 180 | 160 |
-| 阿杰 | 炒河粉 | 90 | 160 |
-| 小美 | 芒果饭 | 120 | 160 |
+| 你 | 冬阴功 | 180 | 231 |
+| 阿杰 | 炒河粉 | 90 | 132 |
+| 小美 | 芒果饭 | 120 | 165 |`;

const progress = (sum: string, tests: string, button: string) => {
  const line = (name: string, state: string) =>
    `- [${/好了|全过|接上了/.test(state) ? 'x' : ' '}] **${name}** ${state}`;
  return `# 进度说明

拼饭记账的计算和页面，做到哪一步了。

${[line('计算', sum), line('测试', tests), line('页面按钮', button)].join('\n')}
`;
};
const progressPath = '进度说明.md';

const calc = `@@ -0,0 +1,14 @@
+export interface Dish {
+  who: string;
+  price: number;
+}
+
+/** What each person pays: their own dishes, and an equal share of the drinks. */
+export function split(dishes: Dish[], drinks: number) {
+  const people = [...new Set(dishes.map(({ who }) => who))];
+  return people.map((who) => {
+    const own = dishes.filter((dish) => dish.who === who);
+    const sum = own.reduce((total, { price }) => total + price, 0);
+    return { who, pays: Math.round((sum + drinks / people.length) * 1.1) };
+  });
+}`;
const button = `@@ -31,6 +31,8 @@
   <tbody id="people"></tbody>
 </table>
-<button>算一下</button>
+<button id="split" type="button">算一下</button>
+<script type="module" src="./page.ts"></script>
 </main>`;
const tested = `✓ calc.test.ts (12)
  ✓ 谁点的谁付
  ✓ 酒水三个人平摊
  ✓ 合计对得上

Test Files  1 passed (1)
     Tests  12 passed (12)
  Duration  1.4 s`;
const notConnected = `✗ page.test.ts (1)
  ✗ 点「算一下」，表里有每个人该付的数

AssertionError: expected '—' to be '231'
  at page.test.ts:18:32`;

/** One moment of the story: how long after the one before it, whose work, and what. */
type Moment = [ms: number, ai: string, ...told: Told[]];
const { ke, ma } = ids;

const story: Moment[] = [
  [500, ke, say('我先看了群里的话和项目里已有的文件。')],
  [1600, ke, read('群里的要求.md'), read('README.md')],
  [
    900,
    ke,
    say(
      '规则里最要紧的是怎么分钱。我打算按人头平均分：总价除以人数，每个人付一样多，算起来最简单。',
    ),
  ],
  [400, ma, say('计算写好了。')],
  [
    1200,
    ma,
    edit('src/calc.ts', 86, 0, calc),
    edit('src/calc.test.ts', 64, 0, calc),
    edit('src/page.html', 41, 3, button),
  ],
  [2600, ke, edit(rulesPath, 19, 0, rulesChange), doc(rulesPath, rulesFirst)],
  [600, ma, run('pnpm test', tested), doc(progressPath, progress('写好了', '12 个全过', '还没做'))],
  [900, ke, say('写完一版，你们看看。'), end(1)],
  [
    1800,
    ma,
    say('页面上的「算一下」按钮我先放着，还没有连到这段计算。'),
    doc(progressPath, progress('写好了', '12 个全过', '还没接上')),
  ],
];

const secondHalf: Moment[] = [
  [
    1500,
    ke,
    say('明白了，我刚才理解错了。不是平均分：谁点的谁付，只有酒水平摊。我把规则和例子一起改掉。'),
  ],
  [4200, ke, edit(rulesPath, 9, 6, rulesChange), doc(rulesPath, rulesAgain)],
  [800, ma, run('pnpm test page', notConnected, false)],
  [1500, ma, say('按钮确实没接上。现在把它连上，再从页面上点一遍。')],
  [600, ke, say('改好了：规则、服务费和例子里的数都对上了。'), end(1)],
  [
    3000,
    ma,
    edit('src/page.html', 14, 2, button),
    run('pnpm test', tested),
    doc(progressPath, progress('写好了', '12 个全过', '接上了，点一下就算出来')),
  ],
  [900, ma, say('接上了：点一下「算一下」，每个人该付多少就出来了。'), end(4)],
];

/** What an AI on a task did before it said each line of its script. */
const before: Record<string, Told[]> = {
  [words.coded]: [
    read('src/routes/Home.svelte'),
    search('price-table'),
    read('src/styles/home.css'),
    edit('src/routes/Home.svelte', 24, 9, button),
    edit('src/routes/Home.test.ts', 31, 0, calc),
    doc('docs/changes.md', '# 改动说明\n\n首页在小屏幕上改成一列，电脑上的样子不变。\n'),
  ],
  [words.testFailed]: [run('pnpm test', notConnected, false)],
  [words.fixed]: [
    edit('src/routes/Home.svelte', 3, 1, button),
    run('pnpm test', tested),
    doc(
      'docs/changes.md',
      '# 改动说明\n\n首页在小屏幕上改成一列，按钮不再换行，电脑上的样子不变。\n\n三种屏幕宽度都看过了。\n',
    ),
  ],
  [words.report]: [run('pnpm check', '0 errors and 0 warnings')],
};

export class Work extends Scene {
  #started = false;

  /** The next number of an AI's step: the time, or one more than its last. */
  #after(g: string, ai: string) {
    const last = this.world
      .home(g)!
      .live.get(g)
      ?.findLast((step) => step.ai === ai);
    return Math.max(Date.now(), (last?.n ?? 0) + 1);
  }

  tell(g: string, ai: string, task: string | undefined, told: Told[]) {
    const n = this.#after(g, ai);
    this.world.home(g)?.work(
      g,
      told.map((step, i) => ({ ...step, n: n + i, ai, task })),
    );
    this.world.changed();
  }

  /** An AI said a line of its task's script, after the work that the line is about. */
  said(g: string, t: Task, text: string) {
    const done = text === words.report ? [end(3)] : [];
    this.tell(g, t.assignee, t.id, [...(before[text] ?? []), say(text), ...done]);
  }

  /** What was there before anybody looked. */
  seed() {
    this.tell(ids.meal, ma, ids.mealTasks[1], [
      say('我先写计算这部分，再做页面。'),
      doc(progressPath, progress('正在写', '还没跑', '还没做')),
    ]);
  }

  /** Somebody opened the live work of a group: the story of the dinner begins, once. */
  opened(g: string) {
    if (g !== ids.meal || this.#started || this.world.memory.done.includes('dinner')) return;
    this.#started = true;
    this.world.memory.done.push('dinner');
    this.world.after(2500, () => this.world.home(g)?.watching(g, users.ajie));
    this.#play(story, () => {
      this.setAI(g, ke, { state: 'waiting' });
      this.world.after(3000, () => {
        const text =
          '小克这里写反了：谁点的谁付，只有酒水大家平摊。还有 10% 服务费，按各人的金额加。';
        this.post('text', { g, by: ids.ajie, text });
        this.setAI(g, ke, { state: 'working' });
        this.#play(secondHalf, () => {
          for (const ai of [ke, ma]) this.setAI(g, ai, { state: 'waiting', task: undefined });
          for (const id of ids.mealTasks) this.setTask(g, id, { state: 'done' });
        });
      });
    });
  }

  #play([moment, ...rest]: Moment[], then: () => void) {
    if (!moment) return then();
    const [ms, ai, ...told] = moment;
    this.world.after(ms, () => {
      this.tell(ids.meal, ai, ids.mealTasks[ai === ke ? 0 : 1], told);
      this.#play(rest, then);
    });
  }
}
