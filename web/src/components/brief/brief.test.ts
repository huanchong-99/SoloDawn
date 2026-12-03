import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, choose, closePage, one, read, show, texts } from '../../../features/page';
import { Group, Home, homes } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { nodes } from '../../lib/nodes.svelte';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import { now, shortWhen } from '../../lib/when';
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
  it('renders REQ tag, Agreements with entry resolution/fallback, after T-12, and Acceptance badge', () => {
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
    expect(split[2]).toContain('Acceptance');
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

    // Plain brief without req renders none of the three additions
    const plain = row<BriefMsg>('row-msg-brief-pending', { id: 'brief-plain' });
    show(BriefCard, { group, msg: plain });
    const plainCard = all('.card')[2];
    expect(plainCard.querySelectorAll('.card-head .mono')).toHaveLength(0);
    expect(plainCard.querySelectorAll('.agreements')).toHaveLength(0);
    expect([...plainCard.querySelectorAll('.split .badge')].map((b) => read(b))).not.toContain(
      'Acceptance',
    );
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
      reviewer: birchId,
      foundation: false,
      depends: [],
      model: 'gpt-5.4',
      effort: 'high',
      check: 'test',
      why: 'Careful work.',
    },
    {
      title: 'Show the path',
      assignee: birchId,
      reviewer: atlasId,
      foundation: false,
      depends: [],
      model: 'sonnet',
      effort: '',
      check: 'browser',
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

  const pendingBrief = (lookup?: { online: boolean; at?: number }) => {
    const base = row<BriefMsg>('row-msg-brief-pending');
    return { ...base, body: { ...base.body, tasks: choiceTasks, ...(lookup ? { lookup } : {}) } };
  };
  const settings = (i: number) => all('.split li')[i].querySelector('.settings')!;
  const changeButton = (title: string) =>
    one<HTMLButtonElement>(`button[aria-label="Change · ${title}"]`);

  it('shows each task with its model, level, review method, reason and consent, and the lookup note', () => {
    const { group, done } = setup();
    show(BriefCard, { group, msg: pendingBrief({ online: true, at: lookupAt }) });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level high Review method Run the tests');
    expect(read(settings(1))).toBe(
      "Model Sonnet Thinking level Not set The CLI's default Review method Try it in a browser",
    );
    expect(texts('.split .consent-note')).toEqual([
      'Needs your consent: uses your browser or screen',
    ]);
    expect(all('.split li')[1].querySelector('.consent-note')).not.toBeNull();
    expect(texts('.split .why')).toEqual(['Careful work.', 'Try it in the page.']);
    expect(read(one('.lookup'))).toBe(
      `Read the models' notes online · ${shortWhen(lookupAt, now(), 'en')}`,
    );
    expect(one('.lookup').classList.contains('offline')).toBe(false);
    expect(one('.lookup svg').innerHTML).toContain('M20 6L9 17l-5-5');
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(settings(0))).toContain('跑测试');
    expect(read(one('.lookup'))).toBe(
      `已联网查过模型说明 · ${shortWhen(lookupAt, now(), 'zh-CN')}`,
    );
    prefs.lang = 'en';
    done();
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
    const [model, effort, check] = [...edit.querySelectorAll('select')];
    expect([...model.options].map((o) => o.textContent)).toEqual([
      "Not set (the AI's own setting)",
      'Sonnet',
      'Opus',
    ]);
    expect(effort.options[0].textContent).toBe("Not set (the CLI's default for this model)");
    choose(model, 'Opus');
    choose(effort, 'max');
    expect([...check.options].map((o) => o.textContent)).toEqual([
      'Read the code',
      'Run the tests',
      'Try it in a browser',
    ]);
    choose(check, 'Read the code');
    expect(read(settings(1))).toBe('Model Opus Thinking level max Review method Read the code');
    expect(texts('.split .was')).toEqual([
      'Changed The secretary chose Sonnet · Not set · Try it in a browser',
    ]);
    expect(document.querySelector('.split .consent-note')).toBeNull();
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
      { model: 'gpt-5.4', effort: 'high', check: 'test' },
      { model: 'opus', effort: 'max', check: 'read' },
    ]);
    done();
  });

  it('says when no review method is chosen, and keeps one it does not know', () => {
    const { group, done } = setup();
    const base = pendingBrief();
    const tasks = [
      { ...choiceTasks[0], check: '' },
      { ...choiceTasks[1], check: 'pair' },
    ];
    show(BriefCard, { group, msg: { ...base, body: { ...base.body, tasks } } });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level high Review method Not chosen');
    expect(read(settings(1))).toBe(
      "Model Sonnet Thinking level Not set The CLI's default Review method pair",
    );
    expect(all('.split .check svg')).toEqual([]);
    expect(all('.split .check.muted')).toHaveLength(1);
    expect(document.querySelector('.split .consent-note')).toBeNull();
    for (const [title, first] of [
      ['Report path changes', 'Not chosen'],
      ['Show the path', 'pair'],
    ]) {
      changeButton(title).click();
      flushSync();
      const check = all<HTMLSelectElement>('.split .edit select').at(-1)!;
      expect([...check.options].map((o) => [o.value, o.textContent])).toEqual([
        [first === 'pair' ? 'pair' : '', first],
        ['read', 'Read the code'],
        ['test', 'Run the tests'],
        ['browser', 'Try it in a browser'],
      ]);
      expect(check.value).toBe(first === 'pair' ? 'pair' : '');
    }
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(settings(0))).toContain('复核方式 未定');
    prefs.lang = 'en';
    done();
  });

  it('says what a task with no model or level runs with, in the values and in the lists', () => {
    const { group, done } = setup();
    const base = pendingBrief();
    const tasks = [choiceTasks[0], { ...choiceTasks[1], model: '', effort: '' }];
    show(BriefCard, { group, msg: { ...base, body: { ...base.body, tasks } } });
    expect(read(settings(1))).toBe(
      "Model Not set The AI's own setting Thinking level Not set The AI's own setting Review method Try it in a browser",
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
    expect(texts('.split .was')).toEqual([
      'Changed The secretary chose Not set · Not set · Try it in a browser',
    ]);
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
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level high Review method Run the tests');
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
    expect(one('.split .edit').querySelectorAll('select')).toHaveLength(1);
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
      { model: 'gpt-5.4-mini', effort: '', check: 'test' },
      { model: 'sonnet', effort: '', check: 'browser' },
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
      { model: 'gpt-5.4', effort: 'low', check: 'read' },
      { model: 'opus', effort: 'max', check: 'test' },
    ];
    const state = base.state as Extract<BriefMsg['state'], { status: 'confirmed' }>;
    const signedAct = JSON.stringify({ t: 'act', action: 'confirm', arg: JSON.stringify(signed) });
    const msg = {
      ...base,
      body: { ...base.body, tasks: choiceTasks },
      state: { ...state, act: { ...state.act, p: signedAct } },
    };
    show(BriefCard, { group, msg });
    expect(read(settings(0))).toBe('Model GPT-5.4 Thinking level low Review method Read the code');
    expect(read(settings(1))).toBe('Model Opus Thinking level max Review method Run the tests');
    expect(document.querySelector('.choice button')).toBeNull();
    done();
  });
});
