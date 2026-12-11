import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { all, closePage, one, read, show, texts } from '../../../features/page';
import { Group, Home } from '../../lib/groups.svelte';
import { goldens } from '../../lib/mock';
import { prefs } from '../../lib/prefs.svelte';
import * as p from '../../lib/proto';
import MeetingCard from './MeetingCard.svelte';

type MeetingMsg = Extract<p.MsgRow, { kind: 'meeting' }>;

const g = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const reqId = 'kPU732GUjZ710T7aQ6PQ_g';
const secId = 'qBSFMsr2hHYKOMblEA_kdA';
const atlasId = '1PC8WineBrUQ-apCjx7tug';
const birchId = 'LXCZmuGAXkvO-bSrOkuCfw';
const cedarId = 'ceDar111111111111111AA';
const daveId = 'daVe2222222222222222BB';
const eveId = 'evE33333333333333333CC';

const row = <T extends p.Row>(name: string, changes: Record<string, unknown> = {}) =>
  ({ ...p.decode(p.Row, goldens[name]), g, ...changes }) as T;

function setup(
  role: 'owner' | 'admin' | 'member' = 'owner',
  meUser?: string,
  alexRole: 'owner' | 'admin' | 'member' = 'owner',
) {
  const alex = row<p.HumanMemberRow>('row-member-human', { name: 'Alex', role: alexRole });
  const bob = row<p.HumanMemberRow>('row-member-human', {
    id: 'bob-member-id',
    user: 'bob-user-id',
    name: 'Bob',
    role,
  });
  const viewerUser = meUser ?? alex.user;
  const request = vi.fn().mockResolvedValue({ re: 1, ok: true });
  const home = new Home({
    user: viewerUser,
    sign: async (payload) => ({ p: payload, k: 'k', s: 's' }),
  });
  home.ctl = { request: request as p.Ctl['request'] };
  const group = new Group(home, g);
  group.apply([
    row('row-group', { id: g, secretary: secId }),
    alex,
    ...(meUser ? [bob] : []),
    row('row-member-ai', { id: secId, name: 'Secretary', cli: 'claude', secretary: true }),
    row('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
    row('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude' }),
    row('row-member-ai', { id: cedarId, name: 'Cedar', cli: 'codex' }),
  ]);
  const req = row<p.ReqRow>('row-req', {
    id: reqId,
    num: 3,
    title: 'Show the connection path',
    stage: 'offered',
    requester: alex.id,
    cards: ['D9kkNiEX0DZi8OhuWAqwHA'],
  });
  group.apply([req]);
  return { group, home, alex, bob, req, request };
}

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

describe('MeetingCard', () => {
  it('renders pending meeting controls for requester/admin, enforces 1-4 selection, and sends start/skip', async () => {
    const { group, alex, request } = setup();
    group.apply([
      row('row-member-ai', { id: daveId, name: 'Dave', cli: 'codex' }),
      row('row-member-ai', { id: eveId, name: 'Eve', cli: 'claude' }),
    ]);
    const msg = row<MeetingMsg>('row-msg-meeting-pending', {
      body: {
        req: reqId,
        title: 'Show the connection path',
        topic: 'Where the path is read',
        // Includes a departed/non-working AI id that must not consume one of the 4 slots.
        attendees: ['departed-ai-id', atlasId, birchId],
        requester: alex.id,
      },
    });
    show(MeetingCard, { group, msg });

    expect(one('.card').classList.contains('need')).toBe(true);
    expect(texts('.card-head .kind')).toEqual(['Design meeting']);
    expect(texts('.card-head .mono')).toEqual(['REQ-3']);
    expect(texts('.card-head .badge')).toEqual(['Waiting for you']);
    expect(read(one('.attendee.host'))).toContain('Secretary');
    expect(read(one('.attendee.host'))).toContain('host');
    expect(one('.attendee.host').tagName).not.toBe('BUTTON');

    const pickBtn = (name: string) =>
      all<HTMLButtonElement>('.attendee.pick').find((el) => read(el).includes(name))!;
    expect(pickBtn('Atlas').getAttribute('aria-pressed')).toBe('true');
    expect(pickBtn('Birch').getAttribute('aria-pressed')).toBe('true');
    expect(pickBtn('Cedar').getAttribute('aria-pressed')).toBe('false');
    expect(pickBtn('Atlas').querySelector('svg.i.sm')).not.toBeNull();
    expect(pickBtn('Cedar').querySelector('svg.i.sm')).toBeNull();

    // Selecting 4 working AIs disables adding a 5th; deselecting all disables Start.
    pickBtn('Cedar').click();
    pickBtn('Dave').click();
    flushSync();
    expect(pickBtn('Cedar').querySelector('svg.i.sm')).not.toBeNull();
    expect(pickBtn('Eve').disabled).toBe(true);
    for (const name of ['Atlas', 'Birch', 'Cedar', 'Dave']) pickBtn(name).click();
    flushSync();
    const startBtn = all<HTMLButtonElement>('.card-foot button').find((el) =>
      read(el).includes('Start the meeting'),
    )!;
    expect(startBtn.disabled).toBe(true);

    pickBtn('Atlas').click();
    pickBtn('Cedar').click();
    flushSync();
    expect(startBtn.disabled).toBe(false);
    startBtn.focus();
    startBtn.click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(1));
    await tick();
    expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({
      t: 'act',
      g,
      msg: msg.id,
      action: 'start',
      arg: `${atlasId},${cedarId}`,
    });
    expect(document.activeElement).not.toBe(document.body);

    const skipBtn = all<HTMLButtonElement>('.card-foot button').find((el) =>
      read(el).includes('No meeting, go to the plan'),
    )!;
    request.mockResolvedValueOnce({ re: 2, err: { code: 'conflict', msg: 'closed' } });
    skipBtn.click();
    await vi.waitFor(() => expect(one('[role="alert"]').textContent).toContain('conflict'));
  });

  it('pins who may act (plain-member requester or non-requester admin), canStop, and offline disabling', async () => {
    // 1. Plain member who IS the requester gets pending controls, started Stop, and offline disabling.
    const requesterView = setup('member', undefined, 'member');
    requesterView.group.apply([
      {
        ...requesterView.req,
        seq: requesterView.req.seq + 1,
        stage: 'meeting',
        meeting: {
          card: 'D9kkNiEX0DZi8OhuWAqwHA',
          attendees: [atlasId, cedarId],
          round: 2,
          at: cedarId,
          ready: [],
          since: 1763700300000,
        },
      },
    ]);
    const pendingMsg = row<MeetingMsg>('row-msg-meeting-pending', {
      body: {
        req: reqId,
        title: 'Show the connection path',
        topic: 'Where the path is read',
        attendees: [atlasId, birchId],
        requester: requesterView.alex.id,
      },
    });
    const startedMsg = row<MeetingMsg>('row-msg-meeting-started', {
      body: pendingMsg.body,
      state: {
        ...(p.decode(p.MsgRow, goldens['row-msg-meeting-started']).state as object),
        attendees: [atlasId, cedarId],
      },
    });
    show(MeetingCard, { group: requesterView.group, msg: pendingMsg });
    expect(texts('.card-head .badge')).toEqual(['Waiting for you']);
    expect(all('.attendee.pick')).toHaveLength(3);
    expect(texts('.card-foot button')).toEqual(['Start the meeting', 'No meeting, go to the plan']);

    const savedCtl = requesterView.group.home.ctl;
    requesterView.group.home.ctl = undefined;
    flushSync();
    expect(all<HTMLButtonElement>('.attendee.pick').every((b) => b.disabled)).toBe(true);
    expect(all<HTMLButtonElement>('.card-foot button').every((b) => b.disabled)).toBe(true);

    requesterView.group.home.ctl = savedCtl;
    await closePage();
    show(MeetingCard, { group: requesterView.group, msg: startedMsg });
    expect(texts('.card-foot button')).toEqual(['End the meeting']);
    expect(one<HTMLButtonElement>('.card-foot button').disabled).toBe(false);
    requesterView.group.home.ctl = undefined;
    flushSync();
    expect(one<HTMLButtonElement>('.card-foot button').disabled).toBe(true);

    // 2. Admin who is NOT the requester also gets pending controls and started Stop.
    await closePage();
    const adminView = setup('admin', 'bob-user-id');
    adminView.group.apply([
      {
        ...adminView.req,
        seq: adminView.req.seq + 1,
        stage: 'meeting',
        meeting: {
          card: 'D9kkNiEX0DZi8OhuWAqwHA',
          attendees: [atlasId, cedarId],
          round: 2,
          at: cedarId,
          ready: [],
          since: 1763700300000,
        },
      },
    ]);
    show(MeetingCard, { group: adminView.group, msg: pendingMsg });
    expect(texts('.card-head .badge')).toEqual(['Waiting for you']);
    expect(all('.attendee.pick')).toHaveLength(3);
    expect(texts('.card-foot button')).toEqual(['Start the meeting', 'No meeting, go to the plan']);
    await closePage();
    show(MeetingCard, { group: adminView.group, msg: startedMsg });
    expect(read(one('.card-foot a'))).toBe('Open board');
    expect(texts('.card-foot button')).toEqual(['End the meeting']);

    // 3. Non-requester plain member gets zero buttons on both pending and started cards (canStop pinned).
    await closePage();
    const memberView = setup('member', 'bob-user-id');
    memberView.group.apply([
      {
        ...memberView.req,
        seq: memberView.req.seq + 1,
        stage: 'meeting',
        meeting: {
          card: 'D9kkNiEX0DZi8OhuWAqwHA',
          attendees: [atlasId, cedarId],
          round: 2,
          at: cedarId,
          ready: [],
          since: 1763700300000,
        },
      },
    ]);
    show(MeetingCard, { group: memberView.group, msg: pendingMsg });
    expect(one('.card').classList.contains('need')).toBe(false);
    expect(texts('.card-head .badge')).toEqual(['Waiting for Alex']);
    expect(all('button')).toEqual([]);
    expect(texts('.attendee')).toHaveLength(3);
    await closePage();
    show(MeetingCard, { group: memberView.group, msg: startedMsg });
    expect(read(one('.card-foot a'))).toBe('Open board');
    expect(one<HTMLAnchorElement>('.card-foot a').getAttribute('href')).toBe(
      `#/groups/${g}/board/3`,
    );
    expect(all('button')).toEqual([]);
  });

  it('renders started, missing-live started, ended, and skipped states in English and Chinese', async () => {
    const { group, alex, req, request } = setup();
    group.apply([
      {
        ...req,
        seq: req.seq + 1,
        stage: 'meeting',
        meeting: {
          card: 'D9kkNiEX0DZi8OhuWAqwHA',
          attendees: [atlasId, cedarId],
          round: 2,
          at: cedarId,
          ready: [],
          since: 1763700300000,
        },
      },
    ]);
    const started = row<MeetingMsg>('row-msg-meeting-started', {
      state: {
        ...(p.decode(p.MsgRow, goldens['row-msg-meeting-started']).state as object),
        attendees: [atlasId, cedarId],
      },
    });
    show(MeetingCard, { group, msg: started });
    expect(texts('.card-head .badge')).toEqual(['Round 2 of 3']);
    expect(one('.card-head .badge').getAttribute('data-tone')).toBe('sky');
    expect(read(one('.st[data-st="working"]'))).toBe('Speaking: Cedar');
    expect(texts('dl dt')).not.toContain('Speaking');
    expect(read(one('.card-foot a'))).toBe('Open board');
    expect(one<HTMLAnchorElement>('.card-foot a').getAttribute('href')).toBe(
      `#/groups/${g}/board/3`,
    );
    const stopBtn = one<HTMLButtonElement>('.card-foot button');
    expect(read(stopBtn)).toBe('End the meeting');
    stopBtn.click();
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(1));
    expect(JSON.parse(request.mock.calls[0][0].env.p)).toMatchObject({
      t: 'act',
      g,
      msg: started.id,
      action: 'stop',
    });

    prefs.lang = 'zh-CN';
    flushSync();
    expect(texts('.card-head .badge')).toEqual(['第 2 轮，共 3 轮']);
    expect(read(one('.st[data-st="working"]'))).toBe('正在发言：Cedar');
    expect(texts('dl dt')).not.toContain('发言');
    expect(read(one('.card-foot a'))).toBe('打开黑板');

    // Started card without live req.meeting omits round number rather than claiming Round 1 of 3.
    group.apply([{ ...req, seq: req.seq + 2, stage: 'meeting', meeting: null }]);
    flushSync();
    expect(texts('.card-head .badge')).toEqual(['进行中']);
    prefs.lang = 'en';
    flushSync();
    expect(texts('.card-head .badge')).toEqual(['In progress']);

    await closePage();
    prefs.lang = 'en';
    const endedOne = row<MeetingMsg>('row-msg-meeting-ended', {
      body: {
        req: reqId,
        title: 'Show the connection path',
        topic: 'Topic',
        attendees: [atlasId],
        requester: alex.id,
      },
      state: {
        ...(p.decode(p.MsgRow, goldens['row-msg-meeting-ended']).state as object),
        rounds: 1,
      },
    });
    show(MeetingCard, { group, msg: endedOne });
    expect(texts('.card-head .badge')).toEqual(['1 round · the plan follows']);
    expect(one('.card').classList.contains('settled')).toBe(true);
    expect(all('button')).toEqual([]);

    await closePage();
    const skipped = row<MeetingMsg>('row-msg-meeting-skipped', {
      body: {
        req: reqId,
        title: 'Show the connection path',
        topic: 'Topic',
        attendees: [atlasId],
        requester: alex.id,
      },
    });
    show(MeetingCard, { group, msg: skipped });
    expect(texts('.card-head .badge')).toEqual(['Not held']);
    expect(all('button')).toEqual([]);
  });
});

describe('MeetingCard recommendation', () => {
  const recommending = (alex: string, recommend?: 'start' | 'skip', reason?: string) =>
    row<MeetingMsg>('row-msg-meeting-pending', {
      body: {
        req: reqId,
        title: 'Show the connection path',
        topic: 'Topic',
        attendees: [atlasId],
        requester: alex,
        ...(recommend ? { recommend } : {}),
        ...(reason ? { reason } : {}),
      },
    });
  const button = (label: string) =>
    all<HTMLButtonElement>('.card-foot button').find((el) => read(el).includes(label))!;

  it.each([
    ['skip', 'No meeting, go to the plan', 'Start the meeting', 'going straight to the plan'],
    ['start', 'Start the meeting', 'No meeting, go to the plan', 'recommends a meeting'],
  ] as const)(
    'marks %s as recommended with its reason and preselects neither',
    (recommend, marked, other, advice) => {
      const { group, alex } = setup();
      show(MeetingCard, { group, msg: recommending(alex.id, recommend, 'Small and clear.') });
      expect(read(one('.advice'))).toContain(advice);
      expect(read(one('.advice'))).toContain('Small and clear.');
      expect(all('.card-foot .btn-dawn')).toEqual([]);
      expect(button(marked).dataset.recommended).toBe('true');
      expect(button(other).dataset.recommended).toBeUndefined();
      expect(button(other).getAttribute('aria-describedby')).toBeNull();
      const described = document.getElementById(button(marked).getAttribute('aria-describedby')!)!;
      expect(described).toBe(one('.advice'));
      expect(read(button(marked))).toContain('Recommended');
      expect(button(marked).querySelector('.rec-tag')!.textContent).toBe('Recommended');
      expect(button(other).querySelector('.rec-tag')).toBeNull();
      expect(document.activeElement).not.toBe(button(marked));
    },
  );

  it('describes the recommendation without a reason, and keeps the old card without one', async () => {
    const { group, alex } = setup();
    show(MeetingCard, { group, msg: recommending(alex.id, 'skip') });
    const skip = button('No meeting, go to the plan');
    expect(read(document.getElementById(skip.getAttribute('aria-describedby')!)!)).toBe(
      'The secretary recommends going straight to the plan',
    );
    expect(read(one('.advice'))).toBe('The secretary recommends going straight to the plan');
    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(one('.advice'))).toBe('秘书建议不开会，直接出计划');
    expect(texts('.card-foot .rec-tag')).toEqual(['推荐']);
    expect(read(button('不开会，直接出计划'))).toBe('不开会，直接出计划 推荐');
    prefs.lang = 'en';
    await closePage();
    show(MeetingCard, { group, msg: recommending(alex.id) });
    expect(document.querySelector('.advice')).toBeNull();
    expect(button('Start the meeting').classList.contains('btn-dawn')).toBe(true);
    expect(all('.card-foot .rec-tag')).toEqual([]);
  });

  it('shows no recommendation once the card is decided', () => {
    const { group, alex } = setup();
    const skipped = row<MeetingMsg>('row-msg-meeting-skipped', {
      body: { ...recommending(alex.id, 'skip', 'Small.').body },
    });
    show(MeetingCard, { group, msg: skipped });
    expect(document.querySelector('.advice')).toBeNull();
  });

  it('renders direct-started meeting (body.start: true, no state.act) in English and Chinese', () => {
    const { group, req } = setup();
    group.apply([
      {
        ...req,
        seq: req.seq + 1,
        stage: 'meeting',
        meeting: {
          card: 'D9kkNiEX0DZi8OhuWAqwHA',
          attendees: [atlasId, birchId],
          round: 1,
          at: atlasId,
          ready: [],
          since: 1763700300000,
        },
      },
    ]);
    const selfStarted = row<MeetingMsg>('row-msg-meeting-started-self');
    show(MeetingCard, { group, msg: selfStarted });
    expect(texts('.card-head .badge')).toEqual(['Round 1 of 3']);
    expect(read(one('.card-foot .hint'))).toBe('Started directly by Secretary');
    expect(read(one('.card-foot a'))).toBe('Open board');
    expect(texts('.card-foot button')).toEqual(['End the meeting']);

    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(one('.card-foot .hint'))).toBe('由 Secretary 直接开始');
    prefs.lang = 'en';
  });

  it('renders direct-started meeting once ended (body.start: true, no state.act)', () => {
    const { group } = setup();
    const selfEnded = row<MeetingMsg>('row-msg-meeting-ended-self');
    expect(selfEnded.state.status).toBe('ended');
    if (selfEnded.state.status === 'ended') {
      expect(selfEnded.state.act).toBeUndefined();
    }
    show(MeetingCard, { group, msg: selfEnded });
    expect(one('.card').classList.contains('settled')).toBe(true);
    expect(texts('.card-head .badge')).toEqual(['1 round · the plan follows']);
    expect(document.querySelector('.card-foot')).toBeNull();
  });
});
