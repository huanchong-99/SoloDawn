import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, choose, closePage, one, read, show, texts } from '../../../features/page';
import { Group, Home, homes } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { lookupDay, now } from '../../lib/when';
import BriefCard from './BriefCard.svelte';

type BriefMsg = Extract<p.MsgRow, { kind: 'brief' }>;

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const reqId = 'w_e99TfEZyQ5LEQo5H4EwQ';
const atlasId = '1PC8WineBrUQ-apCjx7tug';
const birchId = 'LXCZmuGAXkvO-bSrOkuCfw';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const entryId = '0dCNuUaePpCdy5onb6L8QQ';

const row = <T extends p.Row>(name: string, changes: Record<string, unknown> = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

describe('BriefCard requirement extensions', () => {
  it('renders REQ tag, Agreements with entry resolution/fallback, and after T-12', () => {
    const human = row<p.HumanMemberRow>('row-member-human');
    const home = new Home({ user: human.user, sign: async () => ({ p: '', k: '', s: '' }) });
    const group = new Group(home, g);
    group.apply([
      human,
      row('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
      row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude' }),
      row('row-req', { id: reqId, num: 3 }),
      row('row-task', { id: taskId, num: 12 }),
      row('row-board-agreement', {
        id: entryId,
        pos: 825,
        req: reqId,
        text: 'Existing agreement text.',
        to: [birchId],
      }),
    ]);

    const msg = row<BriefMsg>('row-msg-brief-req');
    show(BriefCard, { group, msg });

    expect(texts('.card-head .mono')).toEqual(['REQ-3']);
    const split = texts('.split li');
    expect(split[0]).toContain('(after T-12)');
    expect(texts('.agreements li')).toEqual([
      'Path events use fields path, rtt_ms, since, limited. Atlas',
      'E-825 Existing agreement text. Birch',
    ]);
    expect(all('.agreements .av')).toHaveLength(2);

    // Fallback when referenced board entry is not cached in group.rows: never leak raw IDs
    group.rows.delete(`board ${entryId}`);
    const fallback = row<BriefMsg>('row-msg-brief-req', { id: 'brief-fallback' });
    show(BriefCard, { group, msg: fallback });
    const missingItem = all('.agreements')[1].querySelectorAll('li')[1];
    expect(read(missingItem)).toBe('An entry of the board');
    expect(missingItem.textContent).not.toContain(entryId.slice(0, 7));
    expect(missingItem.querySelector('.grow')?.classList.contains('muted')).toBe(true);
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(missingItem)).toBe('黑板上的一条');
    prefs.lang = 'en';
    flushSync();

    // Plain brief without req renders none of the additions
    const plain = row<BriefMsg>('row-msg-brief-pending', { id: 'brief-plain' });
    show(BriefCard, { group, msg: plain });
    const plainCard = all('.card')[2];
    expect(plainCard.querySelectorAll('.card-head .mono')).toHaveLength(0);
    expect(plainCard.querySelectorAll('.agreements')).toHaveLength(0);
    expect(plainCard.querySelector('.split')?.textContent).not.toContain('after T-');
    expect(one('.card')).toBeTruthy();
  });
});

describe('BriefCard task choices', () => {
  const lookupAt = 1763600000000;
  const choiceTasks = [
    {
      title: 'Report path changes',
      assignee: atlasId,
      depends: [],
      model: 'gpt-5.4',
      effort: 'high',
      why: 'Careful work.',
    },
    {
      title: 'Show the path',
      assignee: birchId,
      depends: [],
      model: 'sonnet',
      effort: '',
      why: 'Try it in the page.',
    },
  ];

  function setup() {
    const human = row<p.HumanMemberRow>('row-member-human');
    const home = new Home({
      user: human.user,
      sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
    });
    home.device = 'brief-host';
    const request = vi.fn().mockResolvedValue({ re: 1, ok: true });
    home.ctl = { request: request as p.Ctl['request'] };
    homes.push(home);
    const info = p.decode(p.HostInfoPush, goldens['host-info-push']);
    const agent = info.agents[0];
    info.agents = [
      {
        ...agent,
        agent: 'codex',
        models: [{ model: 'gpt-5.4', name: 'GPT-5.4', efforts: ['low', 'high'], tier: 'strong' }],
      },
      {
        ...agent,
        agent: 'claude',
        models: [
          { model: 'sonnet', name: 'Sonnet', efforts: ['medium'], tier: 'standard' },
          { model: 'opus', name: 'Opus', efforts: ['max'], tier: 'strong' },
        ],
      },
    ];
    nodes.infos.set(home, info);
    const group = new Group(home, g);
    group.apply([
      human,
      row('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex', host: home.device }),
      row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude', host: home.device }),
    ]);
    const done = () => homes.splice(homes.indexOf(home), 1);
    return { group, request, done };
  }

  const pendingBrief = (lookup?: { online: boolean; at?: number }, ts?: number) => {
    const base = row<BriefMsg>('row-msg-brief-pending', ts === undefined ? {} : { ts });
    return { ...base, body: { ...base.body, tasks: choiceTasks, ...(lookup ? { lookup } : {}) } };
  };
  const settings = (i: number) => all('.split li')[i].querySelector('.settings')!;
  const changeButton = (title: string) =>
    one<HTMLButtonElement>(`button[aria-label="Change · ${title}"]`);

  it('shows each task with its model, level, reason, and the lookup note', () => {
    const { group, done } = setup();
    const msg = pendingBrief({ online: true, at: lookupAt });
    const msgTs = msg.ts;
    show(BriefCard, { group, msg });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level high');
    expect(read(settings(1))).toBe("Model Sonnet Thinking level Not set The CLI's default");
    expect(texts('.split .why')).toEqual(['Careful work.', 'Try it in the page.']);
    expect(read(one('.lookup'))).toBe(
      `Read the models' notes online · ${lookupDay(lookupAt, msgTs, now(), 'en')}`,
    );
    expect(one('.lookup').classList.contains('offline')).toBe(false);
    expect(one('.lookup svg').innerHTML).toContain('M20 6L9 17l-5-5');
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(one('.lookup'))).toBe(
      `已联网查过模型说明 · ${lookupDay(lookupAt, msgTs, now(), 'zh-CN')}`,
    );
    prefs.lang = 'en';
    done();
  });

  // At 10:07 in Bangkok the secretary named the day; the card said it read the notes at 07:00,
  // that day's 00:00 UTC (issues/pending/2026-12-17-brief-card-shows-a-day-as-a-time.md).
  // Midday UTC is the same date from UTC-11 to UTC+11, so the card reads alike in the zone of any
  // machine that runs it; lookupDay's own tests name their zones.
  it('says the day the secretary read the notes on, never a time of day', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(Date.UTC(2026, 11, 17, 12, 7));
    const posted = Date.UTC(2026, 11, 17, 12, 6);
    try {
      const { group, done } = setup();
      show(BriefCard, {
        group,
        msg: pendingBrief({ online: true, at: Date.UTC(2026, 11, 17) }, posted),
      });
      expect(read(one('.lookup'))).toBe("Read the models' notes online · Dec 17");
      prefs.lang = 'zh-CN';
      flushSync();
      expect(read(one('.lookup'))).toBe('已联网查过模型说明 · 12月17日');
      await closePage();
      prefs.lang = 'en';
      show(BriefCard, { group, msg: pendingBrief({ online: true, at: posted }, posted) });
      expect(read(one('.lookup'))).toBe("Read the models' notes online · Dec 17");
      done();
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([{ online: false }, { online: true }])(
    'says the secretary judged alone for %j',
    (lookup) => {
      const { group, done } = setup();
      show(BriefCard, { group, msg: pendingBrief(lookup) });
      expect(read(one('.lookup'))).toBe(
        "Could not look online: these are the secretary's own judgement",
      );
      expect(one('.lookup').classList.contains('offline')).toBe(true);
      expect(one('.lookup svg').innerHTML).toContain('<circle');
      done();
    },
  );

  it('confirms without choices when nothing changed, and leaves old briefs as they were', async () => {
    const { group, request, done } = setup();
    show(BriefCard, { group, msg: row<BriefMsg>('row-msg-brief-pending') });
    expect(document.querySelector('.settings')).toBeNull();
    expect(document.querySelector('.lookup')).toBeNull();
    await closePage();
    show(BriefCard, { group, msg: pendingBrief() });
    changeButton('Show the path').click();
    flushSync();
    one<HTMLButtonElement>('.card-foot .btn-dawn').click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
    const sent = JSON.parse(request.mock.calls[0][0].env.p);
    expect([sent.action, sent.arg]).toEqual(['confirm', undefined]);
    done();
  });

  it('lets the person change any task from the CLI catalog and confirms every choice at once', async () => {
    const { group, request, done } = setup();
    show(BriefCard, { group, msg: pendingBrief() });
    const opener = changeButton('Show the path');
    expect(opener.getAttribute('aria-expanded')).toBe('false');
    opener.click();
    flushSync();
    expect(opener.getAttribute('aria-expanded')).toBe('true');
    const edit = document.getElementById(opener.getAttribute('aria-controls')!)!;
    // The fields come before the button that closes them, in the order of the keyboard too.
    expect(edit.compareDocumentPosition(opener) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(document.activeElement).toBe(edit.querySelector('select'));
    const [model, effort] = [...edit.querySelectorAll('select')];
    expect([...model.options].map((o) => o.textContent)).toEqual([
      "Not set (the AI's own setting)",
      'Sonnet',
      'Opus',
    ]);
    expect(effort.options[0].textContent).toBe("Not set (the CLI's default for this model)");
    choose(model, 'Opus');
    choose(effort, 'max');
    expect(read(settings(1))).toBe('Model Opus Thinking level max');
    expect(texts('.split .was')).toEqual(['Changed The secretary chose Sonnet · Not set']);
    expect(read(one('.card-foot .hint'))).toBe(
      'You changed 1 of the tasks; one confirmation starts them all',
    );
    expect(opener.getAttribute('aria-label')).toBe('Done · Show the path');
    opener.click();
    flushSync();
    expect(document.getElementById(opener.getAttribute('aria-controls') ?? 'none')).toBeNull();
    changeButton('Report path changes').click();
    flushSync();
    expect(all('.split .edit')).toHaveLength(1);
    one<HTMLButtonElement>('.card-foot .btn-dawn').click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
    const sent = JSON.parse(request.mock.calls[0][0].env.p);
    expect(sent).toMatchObject({ t: 'act', action: 'confirm' });
    expect(JSON.parse(sent.arg)).toEqual([
      { model: 'gpt-5.4', effort: 'high' },
      { model: 'opus', effort: 'max' },
    ]);
    done();
  });

  it('says what a task with no model or level runs with, in the values and in the lists', () => {
    const { group, done } = setup();
    const base = pendingBrief();
    const tasks = [choiceTasks[0], { ...choiceTasks[1], model: '', effort: '' }];
    show(BriefCard, { group, msg: { ...base, body: { ...base.body, tasks } } });
    expect(read(settings(1))).toBe(
      "Model Not set The AI's own setting Thinking level Not set The AI's own setting",
    );
    expect(all('.split li')[1].querySelectorAll('.settings dd.muted')).toHaveLength(2);
    changeButton('Show the path').click();
    flushSync();
    const [model, effort] = [...all('.split .edit')[0].querySelectorAll('select')];
    expect([model.value, model.options[0].textContent]).toEqual([
      '',
      "Not set (the AI's own setting)",
    ]);
    expect([effort.disabled, effort.options[0].textContent]).toEqual([
      true,
      "Not set (the AI's own setting)",
    ]);
    choose(model, 'Sonnet');
    expect([effort.disabled, effort.options[0].textContent]).toEqual([
      false,
      "Not set (the CLI's default for this model)",
    ]);
    expect(read(settings(1))).toContain("Thinking level Not set The CLI's default");
    expect(texts('.split .was')).toEqual(['Changed The secretary chose Not set · Not set']);
    expect(document.querySelector('.split .typed')).toBeNull();
    prefs.lang = 'zh-CN';
    flushSync();
    expect(effort.options[0].textContent).toBe('不指定（用这个模型的 CLI 默认）');
    expect(model.options[0].textContent).toBe('不指定（用这个 AI 自己的设置）');
    expect(read(settings(1))).toContain('思考等级 不指定 用 CLI 默认');
    prefs.lang = 'en';
    done();
  });

  it("offers a colleague's AI what its member row lists, and lets it be typed when it lists nothing", async () => {
    const { group, request, done } = setup();
    const offers = row<p.AIMemberRow>('row-member-ai-offers').offers!;
    // The two AIs stand on a colleague's computer, whose models this browser cannot read.
    const seq = 1 + Math.max(...[...group.rows.values()].map((each) => each.seq));
    group.apply([
      row('row-member-ai', {
        id: atlasId,
        name: 'Atlas',
        cli: 'codex',
        host: 'colleague',
        offers,
        seq,
      }),
      row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude', host: 'colleague', seq }),
    ]);
    show(BriefCard, { group, msg: pendingBrief() });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level high');
    changeButton('Report path changes').click();
    flushSync();
    const [model, effort] = [...one('.split .edit').querySelectorAll('select')];
    expect([...model.options].map((o) => [o.value, o.textContent])).toEqual([
      ['', "Not set (the AI's own setting)"],
      ['gpt-5.4', 'GPT-5.4'],
      ['gpt-5.4-mini', 'GPT-5.4 mini'],
    ]);
    expect([...effort.options].map((o) => o.textContent)).toEqual([
      "Not set (the CLI's default for this model)",
      'low',
      'medium',
      'high',
    ]);
    choose(model, 'GPT-5.4 mini');
    expect([effort.disabled, effort.value]).toEqual([true, '']);
    expect(document.querySelector('.split .typed')).toBeNull();
    changeButton('Show the path').click();
    flushSync();
    expect(one('.split .edit').querySelectorAll('select')).toHaveLength(0);
    const [typedModel, typedEffort] = [
      ...one('.split .edit').querySelectorAll<HTMLInputElement>('input'),
    ];
    expect([typedModel.value, typedEffort.value]).toEqual(['sonnet', '']);
    expect(read(one('.split .typed'))).toBe(
      "Leave a field empty to not set it: the model is then the AI's own setting, and a model without a level runs at its CLI's default level.",
    );
    one<HTMLButtonElement>('.card-foot .btn-dawn').click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
    const sent = JSON.parse(request.mock.calls[0][0].env.p);
    expect(JSON.parse(sent.arg)).toEqual([
      { model: 'gpt-5.4-mini', effort: '' },
      { model: 'sonnet', effort: '' },
    ]);
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(one('.split .typed'))).toBe(
      '留空就是不指定：模型用这个 AI 自己的设置；只填了模型时，思考等级用这个模型的 CLI 默认。',
    );
    prefs.lang = 'en';
    done();
  });

  it('shows the confirmed choices the person signed, with no way to change them', () => {
    const { group, done } = setup();
    const base = row<BriefMsg>('row-msg-brief-confirmed');
    const signed = [
      { model: 'gpt-5.4', effort: 'low' },
      { model: 'opus', effort: 'max' },
    ];
    const state = base.state as Extract<BriefMsg['state'], { status: 'confirmed' }>;
    const signedAct = JSON.stringify({ t: 'act', action: 'confirm', arg: JSON.stringify(signed) });
    const msg = {
      ...base,
      body: { ...base.body, tasks: choiceTasks },
      state: { ...state, act: { ...state.act, p: signedAct } },
    };
    show(BriefCard, { group, msg });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level low');
    expect(read(settings(1))).toBe('Model Opus Thinking level max');
    expect(document.querySelector('.choice button')).toBeNull();
    done();
  });
});

describe('BriefCard summary line, reason, folding, and split toggle', () => {
  function setupBrief() {
    const human = row<p.HumanMemberRow>('row-member-human');
    const request = vi.fn().mockResolvedValue({ re: 1, ok: true });
    const home = new Home({
      user: human.user,
      sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
    });
    home.ctl = { request: request as p.Ctl['request'] };
    const group = new Group(home, g);
    group.apply([
      human,
      row('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
      row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude' }),
    ]);
    return { group, request };
  }

  it('computes line 1 for 1 task vs N tasks across M distinct AIs and renders optional reason', () => {
    const { group } = setupBrief();
    const base = row<BriefMsg>('row-msg-brief-pending');
    const single = {
      ...base,
      body: {
        ...base.body,
        reason: 'One small module.',
        tasks: [{ title: 'Fix path', assignee: atlasId, depends: [] }],
      },
    };
    show(BriefCard, { group, msg: single });
    expect(texts('.card > p')).toEqual(['Not split: goes straight to Atlas', 'One small module.']);
    expect(one<HTMLDetailsElement>('details.fold').open).toBe(false);

    prefs.lang = 'zh-CN';
    flushSync();
    expect(texts('.card > p')).toEqual(['没拆，直接交给 Atlas', 'One small module.']);

    prefs.lang = 'en';
    const multi = {
      ...base,
      id: 'brief-multi',
      body: {
        ...base.body,
        reason: undefined,
        tasks: [
          { title: 'Task 1', assignee: atlasId, depends: [] },
          { title: 'Task 2', assignee: birchId, depends: [0] },
          { title: 'Task 3', assignee: atlasId, depends: [1] },
        ],
      },
    };
    show(BriefCard, { group, msg: multi });
    expect(texts('.card:last-of-type > p')).toEqual(['Split into 3 tasks, 2 AIs work on it']);
    prefs.lang = 'zh-CN';
    flushSync();
    expect(texts('.card:last-of-type > p')).toEqual(['拆成 3 个任务，2 个 AI 一起干']);
    prefs.lang = 'en';

    const multiOneAI = {
      ...base,
      id: 'brief-multi-one-ai',
      body: {
        ...base.body,
        reason: undefined,
        tasks: [
          { title: 'Task 1', assignee: atlasId, depends: [] },
          { title: 'Task 2', assignee: atlasId, depends: [0] },
          { title: 'Task 3', assignee: atlasId, depends: [1] },
        ],
      },
    };
    show(BriefCard, { group, msg: multiOneAI });
    expect(texts('.card:last-of-type > p')).toEqual(['Split into 3 tasks, 1 AI works on it']);
    prefs.lang = 'zh-CN';
    flushSync();
    expect(texts('.card:last-of-type > p')).toEqual(['拆成 3 个任务，1 个 AI 干']);
    prefs.lang = 'en';
  });

  it('sends fixed revise text for "Don\'t split" / "Split it" and hides buttons when superseded', async () => {
    const { group, request } = setupBrief();
    const base = row<BriefMsg>('row-msg-brief-pending');
    show(BriefCard, { group, msg: base });
    const noSplit = all<HTMLButtonElement>('.card-foot button').find(
      (b) => b.textContent?.trim() === "Don't split",
    )!;
    noSplit.click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(1));
    expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({
      t: 'act',
      action: 'revise',
      text: "Don't split; make it one task.",
    });

    await closePage();
    const single = {
      ...base,
      body: {
        ...base.body,
        tasks: [{ title: 'Fix path', assignee: atlasId, depends: [] }],
      },
    };
    show(BriefCard, { group, msg: single });
    prefs.lang = 'zh-CN';
    flushSync();
    const splitIt = all<HTMLButtonElement>('.card-foot button').find(
      (b) => b.textContent?.trim() === '拆开做',
    )!;
    splitIt.click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
    expect(JSON.parse(request.mock.calls[1][0].env.p)).toMatchObject({
      t: 'act',
      action: 'revise',
      text: '拆成几个任务来做。',
    });

    await closePage();
    prefs.lang = 'en';
    show(BriefCard, { group, msg: row<BriefMsg>('row-msg-brief-superseded') });
    expect(texts('.card-head .badge')).toEqual(['Superseded']);
    expect(all('button')).toEqual([]);
  });
});

describe('BriefCard note field', () => {
  it('stays open on the Escape that cancels a candidate of an input method', () => {
    const human = row<p.HumanMemberRow>('row-member-human');
    const home = new Home({ user: human.user, sign: async () => ({ p: '', k: '', s: '' }) });
    home.ctl = { request: vi.fn() as unknown as p.Ctl['request'] };
    const group = new Group(home, g);
    group.apply([human]);
    show(BriefCard, { group, msg: row<BriefMsg>('row-msg-brief-pending') });
    all<HTMLButtonElement>('button')
      .find((each) => read(each) === 'Change it')!
      .click();
    flushSync();
    const escape = (keyCode: number) => {
      one('textarea').dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', keyCode, bubbles: true, cancelable: true }),
      );
      flushSync();
    };

    escape(229);
    expect(all('textarea')).toHaveLength(1);
    escape(27);
    expect(all('textarea')).toHaveLength(0);
  });
});
