import { afterEach, describe, expect, it, vi } from 'vitest';
import { watch } from '../../features/watch.svelte';
import { Group, Home, homes, lost } from './groups.svelte';
import { goldens } from './mock';
import type { Net, Path } from './net.svelte';
import { externalsOn, indicator, Nodes, nodes, outdated } from './nodes.svelte';
import * as p from './proto';

const user = 'akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs';
const deviceId = 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q';
const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';

const signed: string[] = [];
const me = {
  user,
  sign: async (payload: string) => {
    signed.push(payload);
    return { p: payload, k: 'this-browser', s: 'signature' };
  },
};

interface Pending {
  req: Record<string, unknown>;
  answer(frame: object): void;
  fail(): void;
}

function connection() {
  const asked: Pending[] = [];
  const ctl = {
    request: (req: Record<string, unknown>) =>
      new Promise((answer, fail) => asked.push({ req, answer, fail: () => fail(new Error()) })),
  } as p.Ctl;
  return { ctl, asked };
}

const settle = () => new Promise((done) => setTimeout(done));

function welcome(changes: object = {}): p.Welcome {
  return {
    ...p.decode(p.Welcome, goldens.welcome),
    groups: [],
    ...changes,
  };
}

function connectHome(home: Home, changes: object = {}) {
  const { ctl, asked } = connection();
  const link = home.connect();
  link.online(ctl, welcome(changes));
  return { ctl, asked, link };
}

function hostAnswer(changes: object = {}): p.HostInfo {
  return {
    ...p.decode(p.HostInfo, goldens['host-info-answer']),
    ...changes,
  };
}

function netWith(homes: Home[], paths = new Map<Home, Path | undefined>()): Net {
  return {
    source: 'live',
    homes,
    path: (home) => paths.get(home),
  };
}

afterEach(() => {
  signed.length = 0;
  vi.restoreAllMocks();
});

describe('indicator', () => {
  it('is undefined when no home is known', () => {
    expect(indicator(netWith([]))).toBeUndefined();
  });

  it('reports down when every known home is unreachable', () => {
    const first = new Home(me);
    const second = new Home(me);
    expect(indicator(netWith([first, second]))).toStrictEqual({ st: 'down' });
  });

  it('reports linking when any connected home still has no selected candidate pair', () => {
    const ready = new Home(me);
    const selecting = new Home(me);
    connectHome(ready);
    connectHome(selecting);
    const paths = new Map<Home, Path | undefined>([
      [ready, { kind: 'direct', rtt: 14, since: 100 }],
      [selecting, undefined],
    ]);
    expect(indicator(netWith([ready, selecting], paths))).toStrictEqual({ st: 'linking' });
    expect(indicator(netWith([selecting], paths))).toStrictEqual({ st: 'linking' });
  });

  it('reports limited when all connected homes have paths and at least one is relayed', () => {
    const direct = new Home(me);
    const relayed = new Home(me);
    connectHome(direct);
    connectHome(relayed);
    const paths = new Map<Home, Path | undefined>([
      [direct, { kind: 'direct', rtt: 12, since: 100 }],
      [relayed, { kind: 'relay', rtt: 210, since: 200 }],
    ]);
    expect(indicator(netWith([direct, relayed], paths))).toStrictEqual({ st: 'limited' });
    expect(indicator(netWith([relayed], paths))).toStrictEqual({ st: 'limited' });
  });

  it('reports ok with the first measured rtt, or undefined rtt, and some while a home is away', () => {
    const unmeasured = new Home(me);
    const measured = new Home(me);
    const offline = new Home(me);
    connectHome(unmeasured);
    connectHome(measured);
    const paths = new Map<Home, Path | undefined>([
      [unmeasured, { kind: 'direct', rtt: undefined, since: 100 }],
      [measured, { kind: 'direct', rtt: 18, since: 100 }],
    ]);
    expect(indicator(netWith([unmeasured, measured, offline], paths))).toStrictEqual({
      st: 'some',
    });
    expect(indicator(netWith([unmeasured, measured], paths))).toStrictEqual({ st: 'ok', rtt: 18 });
    expect(indicator(netWith([unmeasured], paths))).toStrictEqual({
      st: 'ok',
      rtt: undefined,
    });
  });

  it('reflects only the open group home when a group is given', () => {
    const up = new Home(me);
    const down = new Home(me);
    connectHome(up, { groups: [{ g: 'g-up', name: 'Up', seq: 0 }] });
    const downConn = connectHome(down, { groups: [{ g: website, name: 'Website', seq: 0 }] });
    downConn.asked[0].answer({ t: 'synced', re: 1, ok: true, g: website, seq: 0 });
    downConn.link.offline();

    const paths = new Map<Home, Path | undefined>([[up, { kind: 'direct', rtt: 9, since: 50 }]]);
    const net = netWith([up, down], paths);
    expect(indicator(net)).toStrictEqual({ st: 'some' });
    expect(indicator(net, down.groups[0])).toStrictEqual({ st: 'down' });
    expect(indicator(net, up.groups[0])).toStrictEqual({ st: 'ok', rtt: 9 });
  });
});

describe('Nodes', () => {
  it('refreshes the model list explicitly without adding refresh to ordinary reads', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const { asked } = connectHome(home, { owner: true });
    store.sync([home]);
    expect(asked.map((ask) => ask.req)).toEqual([{ t: 'host.info' }]);
    asked[0].answer(hostAnswer());
    await settle();
    const refreshing = store.refresh(home);
    expect(asked.map((ask) => ask.req)).toEqual([
      { t: 'host.info' },
      { t: 'host.info', refresh: true },
    ]);
    const answer = hostAnswer({ agents: [] });
    asked[1].answer(answer);
    await refreshing;
    const { re, ok, ...info } = answer;
    expect(store.infos.get(home)).toEqual(info);
  });

  it('tells the system of an owned computer from its host.info, and of no other device', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const { asked } = connectHome(home, { owner: true });
    store.sync([home]);
    asked[0].answer(hostAnswer({ device: 'D1', os: 'Linux' }));
    await settle();
    expect(store.osOf('D1')).toBe('Linux');
    expect(store.osOf('D2')).toBe(undefined);
  });

  it('exports a shared Nodes instance', () => {
    expect(nodes).toBeInstanceOf(Nodes);
  });

  it('queries host.info once per online owner connection and stores the state without re or ok', async () => {
    const store = new Nodes();
    const offline = new Home(me);
    const foreign = new Home(me);
    const owned = new Home(me);
    const foreignConn = connectHome(foreign, { owner: false });
    const ownedConn = connectHome(owned, { owner: true });

    const seen: number[] = [];
    const stop = watch(() => {
      seen.push(store.infos.size);
    });

    store.sync([offline, foreign, owned]);
    // Calling sync again with the same active ctl sends no duplicate request.
    store.sync([offline, foreign, owned]);
    expect(foreignConn.asked).toEqual([]);
    expect(ownedConn.asked.map((ask) => ask.req)).toStrictEqual([{ t: 'host.info' }]);

    const answer = hostAnswer();
    ownedConn.asked[0].answer(answer);
    await settle();

    const { re: _re, ok: _ok, ...expected } = answer;
    expect(store.infos.get(owned)).toStrictEqual(expected);
    expect(seen.at(-1)).toBe(1);

    // Passing again = true re-reads host.info on the same ctl while still skipping non-owners.
    store.sync([offline, foreign, owned], true);
    expect(foreignConn.asked).toEqual([]);
    expect(ownedConn.asked).toHaveLength(2);
    const refreshed = hostAnswer({ open: 4 });
    ownedConn.asked[1].answer(refreshed);
    await settle();
    const { re: _re2, ok: _ok2, ...expectedRefreshed } = refreshed;
    expect(store.infos.get(owned)).toStrictEqual(expectedRefreshed);

    // Default again = false still skips an unchanged ctl afterwards.
    store.sync([offline, foreign, owned]);
    expect(ownedConn.asked).toHaveLength(2);
    stop();
  });

  it('queries host.info again after an owner home goes offline and reconnects, even with the same ctl', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const { ctl, asked, link } = connectHome(home, { owner: true });

    store.sync([home]);
    expect(asked).toHaveLength(1);

    link.offline();
    store.sync([home]);
    expect(asked).toHaveLength(1);

    // Reconnect using the exact same ctl instance.
    home.ctl = ctl;
    store.sync([home]);
    expect(asked).toHaveLength(2);
  });

  it('ignores a host.info answer that arrives after the connection changed, failed, or errored', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const first = connectHome(home, { owner: true });
    store.sync([home]);

    const second = connectHome(home, { owner: true });
    store.sync([home]);
    // Late answer from the replaced connection is dropped.
    first.asked[0].answer(hostAnswer());
    await settle();
    expect(store.infos.size).toBe(0);

    // Error answer on the active connection is ignored.
    second.asked[0].answer({ re: 1, err: { code: 'forbidden', msg: 'denied' } });
    await settle();
    expect(store.infos.size).toBe(0);

    // Rejected request on a third connection is caught and ignored.
    const third = connectHome(home, { owner: true });
    store.sync([home]);
    third.asked[0].fail();
    await settle();
    expect(store.infos.size).toBe(0);
  });

  describe('tell', () => {
    const notes = 'cccccccccccccccccccccc';
    const studio = 'dddddddddddddddddddddd';
    const listing = (g: string, name: string) => ({ groups: [{ g, name, seq: 0 }] });
    /** The commands a connection was asked, without nonce and time. */
    const told = (asked: Pending[]) =>
      asked
        .filter(({ req }) => req.t === 'cmd')
        .map(({ req }) => {
          const { n, ts, ...rest } = JSON.parse((req.env as p.Envelope).p);
          expect(n).toMatch(/^[A-Za-z0-9_-]{21}[AQgw]$/);
          expect(ts).toBe(1763600000000);
          return rest;
        });
    const notice = (to: string, g: string, home: string, name: string) => ({
      t: 'home.add',
      to,
      g,
      home,
      name,
      addrs: [`ws://${location.host}/rv`],
    });

    let store: Nodes;
    let stop: () => void;

    /** Keeps the homes told, as the shell does, and answers with their connections. */
    function keepTold(homes: Home[]) {
      vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
      store = new Nodes();
      const ends = [watch(() => store.sync(homes)), watch(() => store.tell(homes))];
      stop = () => ends.forEach((end) => end());
    }
    afterEach(() => stop());

    /** Answers the last `host.info` asked with the homes the node knows. */
    async function knows(asked: Pending[], homes: p.HostInfo['homes']) {
      await settle();
      asked.findLast(({ req }) => req.t === 'host.info')!.answer(hostAnswer({ homes }));
      await settle();
    }

    it('names the home of a foreign group to each owned node that lacks it, and no own one', async () => {
      const foreign = new Home(me);
      const first = new Home(me);
      const second = new Home(me);
      const foreignConn = connectHome(foreign, {
        device: 'foreign',
        owner: false,
        ...listing(website, 'Website'),
      });
      const firstConn = connectHome(first, {
        device: 'first',
        groups: [
          { g: notes, name: 'Notes', seq: 0 },
          { g: studio, name: 'Studio', seq: 0 },
        ],
      });
      const secondConn = connectHome(second, { device: 'second', groups: [] });
      keepTold([foreign, first, second]);
      await knows(firstConn.asked, []);
      await knows(secondConn.asked, []);
      expect(told(firstConn.asked)).toEqual([notice('first', website, 'foreign', 'Website')]);
      expect(told(secondConn.asked)).toEqual([notice('second', website, 'foreign', 'Website')]);

      // The rows of the two groups of `first` arrive: the AIs of `second` that join them name
      // their home in `host.join`.
      for (const group of first.groups)
        group.apply([{ ...p.decode(p.GroupRow, goldens['row-group']), id: group.g }]);
      await settle();
      expect(told(firstConn.asked)).toHaveLength(1);
      expect(told(secondConn.asked)).toEqual([notice('second', website, 'foreign', 'Website')]);
      expect(told(foreignConn.asked)).toEqual([]);
    });

    it('tells nothing that host.info lists, and nothing before it has been read', async () => {
      const foreign = new Home(me);
      const own = new Home(me);
      connectHome(foreign, { device: 'foreign', owner: false, ...listing(website, 'Website') });
      const { asked } = connectHome(own, { device: 'own' });
      keepTold([foreign, own]);
      await settle();
      expect(told(asked)).toEqual([]);
      await knows(asked, [{ g: website, home: 'foreign', name: 'Website' }]);
      expect(told(asked)).toEqual([]);
    });

    it('asks a node that refuses once per connection, and tells the others', async () => {
      const foreign = new Home(me);
      const refusing = new Home(me);
      const other = new Home(me);
      const { link: foreignLink } = connectHome(foreign, {
        device: 'foreign',
        owner: false,
        ...listing(website, 'Website'),
      });
      const before = connectHome(refusing, { device: 'refusing' });
      const otherConn = connectHome(other, { device: 'other' });
      keepTold([foreign, refusing, other]);
      await knows(before.asked, []);
      await knows(otherConn.asked, []);
      const refused = notice('refusing', website, 'foreign', 'Website');
      expect(told(before.asked)).toEqual([refused]);
      before.asked.at(-1)!.answer({ re: 2, err: { code: 'bad_request', msg: '' } });
      await settle();
      expect(told(otherConn.asked)).toEqual([notice('other', website, 'foreign', 'Website')]);

      // An unchanged `host.info` sends nothing again, and a new group sends only itself.
      store.sync([refusing], true);
      await knows(before.asked, []);
      expect(told(before.asked)).toEqual([refused]);
      foreignLink.push({
        t: 'groups',
        groups: [
          { g: website, name: 'Website', seq: 0 },
          { g: notes, name: 'Notes', seq: 0 },
        ],
      });
      await settle();
      expect(told(before.asked)).toEqual([refused, notice('refusing', notes, 'foreign', 'Notes')]);

      // The next connection tells again what its own `host.info` lacks, and waits for that.
      before.link.offline();
      const after = connectHome(refusing, { device: 'refusing' });
      await settle();
      expect(told(after.asked)).toEqual([]);
      await knows(after.asked, [{ g: notes, home: 'foreign', name: 'Notes' }]);
      expect(told(after.asked)).toEqual([refused]);
    });
  });

  it('hands the homes that a computer knows to whoever dials them', async () => {
    const home = new Home(me);
    home.onhomes = vi.fn();
    const { asked } = connectHome(home, { device: 'own' });
    new Nodes().sync([home]);
    const known = [{ g: 'g', home: 'foreign', name: 'Website' }];
    asked[0].answer(hostAnswer({ homes: known }));
    await settle();
    expect(home.onhomes).toHaveBeenCalledExactlyOnceWith(known);
  });

  it('lists owned homes with their info and path and excludes foreign homes', async () => {
    const store = new Nodes();
    const online = new Home(me);
    const onlineFlagged = new Home(me);
    const reaching = new Home(me);
    const pending = new Home(me);
    const foreign = new Home(me);
    const onlineConn = connectHome(online, { owner: true });
    connectHome(onlineFlagged, { owner: true });
    onlineFlagged.reaching = true;
    reaching.owner = true;
    reaching.reaching = true;
    const pendingConn = connectHome(pending, { owner: true });
    connectHome(foreign, { owner: false });

    store.sync([online, onlineFlagged, reaching, pending, foreign]);
    const answer = hostAnswer();
    onlineConn.asked[0].answer(answer);
    await settle();
    pendingConn.link.offline();

    const directPath: Path = { kind: 'direct', rtt: 8, since: 500 };
    const net = netWith(
      [online, onlineFlagged, reaching, pending, foreign],
      new Map([[online, directPath]]),
    );
    const { re: _re, ok: _ok, ...onlineInfo } = answer;

    expect(store.list(net)).toStrictEqual([
      { home: online, info: onlineInfo, path: directPath, online: true, connecting: false },
      { home: onlineFlagged, info: undefined, path: undefined, online: true, connecting: false },
      { home: reaching, info: undefined, path: undefined, online: false, connecting: true },
      { home: pending, info: undefined, path: undefined, online: false, connecting: false },
    ]);
  });

  it('sends agent.set and refreshes host.info on success, without refreshing on failure', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true });

    const call = store.setAccount(home, deviceId, 'codex', 'api_key');
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    expect(JSON.parse(signed[0])).toStrictEqual({
      t: 'agent.set',
      n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
      ts: 1763600000000,
      to: deviceId,
      agent: 'codex',
      account: 'api_key',
    });
    asked[0].answer({ re: 1, ok: true });

    await vi.waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1].req).toStrictEqual({ t: 'host.info' });
    const updated = hostAnswer({ open: 3 });
    asked[1].answer(updated);

    expect(await call).toStrictEqual({ re: 1, ok: true });
    const { re: _re, ok: _ok, ...expected } = updated;
    expect(store.infos.get(home)).toStrictEqual(expected);

    // Refused agent.set returns the error and does not re-read host.info.
    const errFrame = { re: 2, err: { code: 'conflict', msg: 'denied' } };
    const refused = store.setAccount(home, deviceId, 'codex', 'team');
    await vi.waitFor(() => expect(asked).toHaveLength(3));
    asked[2].answer(errFrame);
    expect(await refused).toStrictEqual(errFrame);
    expect(asked).toHaveLength(3);

    // Offline home returns lost() without sending cmd or host.info.
    link.offline();
    expect(await store.setAccount(home, deviceId, 'codex', 'personal')).toStrictEqual(lost());
    expect(asked).toHaveLength(3);
  });

  it('sends agent.recheck without re-reading host.info, and surfaces errors or lost', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true });

    const call = store.recheck(home, deviceId, 'claude');
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0].req).toStrictEqual({
      t: 'cmd',
      env: { p: signed[0], k: 'this-browser', s: 'signature' },
    });
    const payload = JSON.parse(signed[0]) as Record<string, unknown>;
    expect(p.decode(p.AgentRecheck, signed[0])).toStrictEqual(payload);
    expect(payload).toStrictEqual({
      t: 'agent.recheck',
      n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
      ts: 1763600000000,
      to: deviceId,
      agent: 'claude',
    });
    asked[0].answer({ re: 1, ok: true });
    expect(await call).toStrictEqual({ re: 1, ok: true });
    expect(asked).toHaveLength(1);

    // Refused agent.recheck returns the error frame.
    const errFrame = { re: 2, err: { code: 'busy', msg: 'busy' } };
    const busy = store.recheck(home, deviceId, 'claude');
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    asked[1].answer(errFrame);
    expect(await busy).toStrictEqual(errFrame);

    // Disconnected request failure returns lost().
    const dropped = store.recheck(home, deviceId, 'claude');
    await vi.waitFor(() => expect(asked).toHaveLength(3));
    asked[2].fail();
    expect(await dropped).toStrictEqual(lost());

    // Offline home returns lost() without sending.
    link.offline();
    expect(await store.recheck(home, deviceId, 'claude')).toStrictEqual(lost());
    expect(asked).toHaveLength(3);
  });

  it('sends agent.defaults and refreshes host.info on success, without refreshing on failure or disconnect', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true });

    const defaults: p.Profile = {
      model: 'opus',
      effort: 'high',
      tier: 'strong',
      skills: 'Go backend, protocol design',
    };
    const call = store.setDefaults(home, deviceId, 'claude', defaults);
    let settled = false;
    void call.then(() => {
      settled = true;
    });
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0].req).toStrictEqual({
      t: 'cmd',
      env: { p: signed[0], k: 'this-browser', s: 'signature' },
    });
    const payload = JSON.parse(signed[0]) as Record<string, unknown>;
    expect(p.decode(p.AgentDefaults, signed[0])).toStrictEqual(payload);
    expect(payload).toStrictEqual({
      t: 'agent.defaults',
      n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
      ts: 1763600000000,
      to: deviceId,
      agent: 'claude',
      model: 'opus',
      effort: 'high',
      tier: 'strong',
      skills: 'Go backend, protocol design',
    });
    asked[0].answer({ re: 1, ok: true });

    await vi.waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1].req).toStrictEqual({ t: 'host.info' });
    expect(settled).toBe(false);
    const updated = hostAnswer({ open: 3 });
    asked[1].answer(updated);

    expect(await call).toStrictEqual({ re: 1, ok: true });
    const { re: _re, ok: _ok, ...expected } = updated;
    expect(store.infos.get(home)).toStrictEqual(expected);

    // Refused agent.defaults returns the error and does not re-read host.info.
    const errFrame = { re: 2, err: { code: 'bad_request', msg: 'bad' } };
    const refused = store.setDefaults(home, deviceId, 'claude', defaults);
    await vi.waitFor(() => expect(asked).toHaveLength(3));
    asked[2].answer(errFrame);
    expect(await refused).toStrictEqual(errFrame);
    expect(asked).toHaveLength(3);

    // Disconnected request failure returns lost() and does not re-read host.info.
    const failed = store.setDefaults(home, deviceId, 'claude', defaults);
    await vi.waitFor(() => expect(asked).toHaveLength(4));
    asked[3].fail();
    expect(await failed).toStrictEqual(lost());
    expect(asked).toHaveLength(4);

    // Offline home returns lost() without sending cmd or host.info.
    link.offline();
    expect(await store.setDefaults(home, deviceId, 'claude', defaults)).toStrictEqual(lost());
    expect(asked).toHaveLength(4);
  });

  it('gives the members of the CLI on that computer its account type, and no other', async () => {
    const store = new Nodes();
    const first = new Home(me);
    const second = new Home(me);
    const links = [first, second].map((home, i) =>
      connectHome(home, { groups: [{ g: `group-${i}`, name: `Group ${i}`, seq: 0 }] }),
    );
    homes.push(first, second);
    const member = (id: string, g: string, changes: object = {}) => ({
      ...p.decode(p.AIMemberRow, goldens['row-member-ai']),
      ...{ id, g, host: deviceId, cli: 'codex', account: 'personal' },
      ...changes,
    });
    first.groups[0].apply([
      member('a', 'group-0'),
      member('same', 'group-0', { account: 'api_key' }),
      member('cli', 'group-0', { cli: 'claude' }),
      member('host', 'group-0', { host: 'elsewhere' }),
    ]);
    second.groups[0].apply([member('b', 'group-1', { account: 'team' })]);
    expect(
      outdated(deviceId, 'codex', 'api_key').map(({ group, ai }) => [group.name, ai.id]),
    ).toEqual([
      ['Group 0', 'a'],
      ['Group 1', 'b'],
    ]);

    const commands = ({ asked }: (typeof links)[number]) =>
      asked.filter(({ req }) => req.t === 'cmd');
    const call = store.correct(deviceId, 'codex', 'api_key');
    await vi.waitFor(() => expect(links.flatMap(commands)).toHaveLength(2));
    expect(signed.map((payload) => JSON.parse(payload))).toEqual(
      ['a', 'b'].map((id, i) => ({
        t: 'member',
        n: expect.any(String),
        ts: expect.any(Number),
        g: `group-${i}`,
        op: 'set',
        id,
        account: 'api_key',
      })),
    );
    commands(links[0])[0].answer({ re: 1, ok: true });
    commands(links[1])[0].answer({ re: 1, err: { code: 'forbidden', msg: 'no' } });
    expect(await call).toStrictEqual({ code: 'forbidden', msg: 'no' });

    const again = store.correct(deviceId, 'codex', 'api_key');
    await vi.waitFor(() => expect(links.flatMap(commands)).toHaveLength(4));
    for (const link of links) commands(link)[1].answer({ re: 2, ok: true });
    expect(await again).toBeUndefined();
    homes.length = 0;
  });

  it('signs and sends pair.browser and returns link and expires, or the error response', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true });

    const call = store.pairBrowser(home, deviceId);
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    const payload = JSON.parse(signed[0]) as Record<string, unknown>;
    expect(payload).toStrictEqual({
      t: 'pair.browser',
      n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
      ts: 1763600000000,
      to: deviceId,
    });
    expect(asked[0].req).toStrictEqual({
      t: 'cmd',
      env: { p: signed[0], k: 'this-browser', s: 'signature' },
    });

    asked[0].answer(p.decode(p.CmdResult, goldens['cmd-pair-link']));
    expect(await call).toStrictEqual({
      link: 'https://rv.example/#pair=7K2M-9QXD-4F8T-WB3N',
      expires: 1763600600000,
    });

    // An error response from the node is returned as-is.
    const refused = store.pairBrowser(home, deviceId);
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    const errFrame = { re: 8, err: { code: 'conflict', msg: 'expired' } };
    asked[1].answer(errFrame);
    expect(await refused).toStrictEqual(errFrame);

    // Rejected request resolves to lost().
    const failing = store.pairBrowser(home, deviceId);
    await vi.waitFor(() => expect(asked).toHaveLength(3));
    asked[2].fail();
    expect(await failing).toStrictEqual(lost());

    // Offline home resolves to lost() without sending.
    link.offline();
    expect(await store.pairBrowser(home, deviceId)).toStrictEqual(lost());
    expect(asked).toHaveLength(3);
  });

  it('asks a computer for the folders a CLI was used in, each with who has it there', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true });
    const group = new Group(home, website);
    const ai = p.decode(p.AIMemberRow, goldens['row-member-ai']);
    const scout = p.decode(p.AIMemberRow, goldens['row-member-ai-external']);
    group.apply([ai, scout]);
    store.infos.set(home, hostAnswer({ homes: [{ g: 'other-group', home: 'x', name: 'Docs' }] }));

    const listing = store.folders(home, 'claude', group);
    expect(asked.map((ask) => ask.req)).toEqual([{ t: 'host.workspaces', agent: 'claude' }]);
    asked[0].answer(p.decodeAnswer('host.workspaces', goldens['host-workspaces-answer']));
    expect(await listing).toEqual([
      // Two AIs of the group share it, and both are named.
      { path: '/home/dev/website', used: 1763599940000, ais: [ai.name, scout.name] },
      { path: '/home/dev/notes', used: 1763513600000 },
    ]);

    // While a group is being made, an AI's folder is another group's, named from host.info.
    expect(store.holder(home, '/home/dev/website')).toEqual({ other: 'rZNvy-1jH6Z-BcPqA5U5BQ' });
    const info = hostAnswer();
    store.infos.set(home, info);
    expect(store.holder(home, '/home/dev/website')).toEqual({ other: 'Website' });
    expect(store.holder(home, '/home/dev/notes', group)).toEqual({});
    expect(store.holder(new Home(me), '/home/dev/website', group)).toEqual({});

    const refused = store.folders(home, 'nobody');
    const error = { re: 2, err: { code: 'bad_request', msg: 'no such agent' } };
    asked[1].answer(error);
    expect(await refused).toEqual(error);
    const failing = store.folders(home, 'claude');
    asked[2].fail();
    expect(await failing).toEqual(lost());
    link.offline();
    expect(await store.folders(home, 'claude')).toEqual(lost());
    expect(asked).toHaveLength(3);
  });

  it('takes the AIs of a computer offline and back online, and reads host.info after each', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1763600000000);
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true, device: deviceId });
    signed.length = 0;

    for (const [offline, t] of [
      [true, 'host.offline'],
      [false, 'host.online'],
    ] as const) {
      const call = store.setOffline(home, offline);
      await vi.waitFor(() => expect(asked).toHaveLength(1));
      expect(asked[0].req).toStrictEqual({
        t: 'cmd',
        env: { p: signed[0], k: 'this-browser', s: 'signature' },
      });
      const payload = JSON.parse(signed[0]) as Record<string, unknown>;
      expect(p.decode(p.HostCommandOnly, signed[0])).toStrictEqual(payload);
      expect(payload).toStrictEqual({
        t,
        n: expect.stringMatching(/^[A-Za-z0-9_-]{21}[AQgw]$/),
        ts: 1763600000000,
        to: deviceId,
      });
      asked[0].answer({ re: 1, ok: true });
      await vi.waitFor(() => expect(asked).toHaveLength(2));
      expect(asked[1].req).toStrictEqual({ t: 'host.info' });
      asked[1].answer(hostAnswer({ offline }));
      expect(await call).toStrictEqual({ re: 1, ok: true });
      expect(store.infos.get(home)!.offline).toBe(offline);
      asked.length = signed.length = 0;
    }

    // A refusal, and a connection lost, are returned; nothing is read.
    const refused = store.setOffline(home, true);
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    const errFrame = { re: 2, err: { code: 'forbidden', msg: 'not the owner' } };
    asked[0].answer(errFrame);
    expect(await refused).toStrictEqual(errFrame);
    link.offline();
    expect(await store.setOffline(home, true)).toStrictEqual(lost());
    expect(asked).toHaveLength(1);
    expect(store.infos.get(home)!.offline).toBe(false);
  });

  it('reads host.info on the connection that took the command', async () => {
    const store = new Nodes();
    let sign = (_: p.Envelope) => {};
    const home = new Home({ ...me, sign: () => new Promise((done) => (sign = done)) });
    const before = connectHome(home, { owner: true, device: deviceId });
    const call = store.setOffline(home, true);
    before.link.offline();
    const { asked } = connectHome(home, { owner: true, device: deviceId });
    sign({ p: '', k: 'this-browser', s: 'signature' });
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    asked[0].answer({ re: 1, ok: true });
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    asked[1].answer(hostAnswer({ offline: true }));
    await call;
    expect(store.infos.get(home)!.offline).toBe(true);
  });

  it('applies pushed host.info only for online owner homes and updates infos without re-firing onhomes', () => {
    const store = new Nodes();
    const owner = new Home(me);
    const foreign = new Home(me);
    const offline = new Home(me);
    connectHome(owner, { owner: true, device: deviceId });
    connectHome(foreign, { owner: false, device: deviceId });
    const seenHomes: p.HostInfoPush['homes'][] = [];
    owner.onhomes = (list) => seenHomes.push(list);
    foreign.onhomes = (list) => seenHomes.push(list);
    const push = p.decode(p.HostInfoPush, goldens['host-info-push']);

    store.receive(foreign, push);
    store.receive(offline, push);
    expect(store.infos.size).toBe(0);
    expect(seenHomes).toEqual([]);

    store.receive(owner, push);
    expect(store.infos.get(owner)).toStrictEqual(push);
    expect(seenHomes).toEqual([]);
  });

  it('sends host.permit with optional fields, returns answers, and turns disconnects/offline into lost', async () => {
    const store = new Nodes();
    const home = new Home(me);
    const { asked, link } = connectHome(home, { owner: true, device: deviceId });

    const bare = store.permit(home);
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0].req).toStrictEqual({ t: 'host.permit' });
    asked[0].answer({ re: 1, ok: true });
    expect(await bare).toStrictEqual({ re: 1, ok: true });

    const open = store.permit(home, { open: 'full_disk', lang: 'zh-CN' });
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1].req).toStrictEqual({
      t: 'host.permit',
      open: 'full_disk',
      lang: 'zh-CN',
    });
    const refusal = { re: 2, err: { code: 'permission', msg: 'denied' } } as const;
    asked[1].answer(refusal);
    expect(await open).toStrictEqual(refusal);

    const dropped = store.permit(home, { path: '/Users/me/site' });
    await vi.waitFor(() => expect(asked).toHaveLength(3));
    expect(asked[2].req).toStrictEqual({ t: 'host.permit', path: '/Users/me/site' });
    asked[2].fail();
    link.offline();
    expect(await dropped).toStrictEqual(lost());
    expect(await store.permit(home)).toStrictEqual(lost());
  });
});

describe('externalsOn', () => {
  const extMemberId = 'NgjkvQ5pMXc2nhf0jN91Dg';
  const secondMemberId = '222222222222222222222A';
  const secondGroupId = 'BBBBBBBBBBBBBBBBBBBBBA';

  afterEach(() => {
    homes.length = 0;
  });

  function makeInfo(changes: Partial<p.HostInfoPush> = {}): p.HostInfoPush {
    return {
      ...p.decode(p.HostInfoPush, goldens['host-info-push']),
      ...changes,
    };
  }

  it('returns [] when info is missing or has no external agent', () => {
    expect(externalsOn({ info: undefined, online: true })).toEqual([]);
    const base = makeInfo();
    const managedOnly = makeInfo({
      agents: base.agents.filter((entry) => entry.agent !== 'external'),
    });
    expect(externalsOn({ info: managedOnly, online: true })).toEqual([]);
  });

  it('returns one entry per external membership with name, tool, live state and task from the live AI row', () => {
    const home = new Home(me);
    const group = new Group(home, website);
    group.name = 'Website Live';
    const task = p.decode(p.TaskRow, goldens['row-task']);
    const ai = {
      ...p.decode(p.AIMemberRow, goldens['row-member-ai-external']),
      id: extMemberId,
      g: website,
      name: 'Scout',
      tool: 'Cursor',
      state: 'working',
      task: task.id,
    };
    const otherAi = {
      ...p.decode(p.AIMemberRow, goldens['row-member-ai-external']),
      id: secondMemberId,
      g: secondGroupId,
      name: 'Atlas',
      tool: undefined,
      state: 'waiting',
      task: undefined,
    };
    const secondGroup = new Group(home, secondGroupId);
    secondGroup.name = 'Blog';
    group.apply([task, ai]);
    secondGroup.apply([otherAi]);

    const base = makeInfo();
    const ext = base.agents.find((entry) => entry.agent === 'external')!;
    const info = makeInfo({
      agents: [
        ...base.agents.filter((entry) => entry.agent !== 'external'),
        {
          ...ext,
          groups: [
            {
              g: website,
              member: extMemberId,
              workspace: '/home/dev/website',
              level: 3,
              state: 'offline',
              queued: 0,
              watchers: [],
            },
            {
              g: secondGroupId,
              member: secondMemberId,
              workspace: '/home/dev/blog',
              level: 3,
              state: 'offline',
              queued: 0,
              watchers: [],
            },
          ],
        },
      ],
    });

    const groupsById = new Map<string, Group>([
      [website, group],
      [secondGroupId, secondGroup],
    ]);
    expect(externalsOn({ info, online: true }, (g) => groupsById.get(g))).toEqual([
      {
        g: website,
        groupName: 'Website Live',
        member: extMemberId,
        name: 'Scout',
        tool: 'Cursor',
        state: 'working',
        task,
        workspace: '/home/dev/website',
        group,
        ai,
      },
      {
        g: secondGroupId,
        groupName: 'Blog',
        member: secondMemberId,
        name: 'Atlas',
        tool: undefined,
        state: 'waiting',
        task: undefined,
        workspace: '/home/dev/blog',
        group: secondGroup,
        ai: otherAi,
      },
    ]);
  });

  it('marks every membership offline when the computer is offline', () => {
    const home = new Home(me);
    const group = new Group(home, website);
    group.name = 'Website';
    const ai = {
      ...p.decode(p.AIMemberRow, goldens['row-member-ai-external']),
      id: extMemberId,
      g: website,
      name: 'Scout',
      tool: 'Cursor',
      state: 'waiting',
    };
    group.apply([ai]);
    home.groups = [group];
    homes.push(home);

    const base = makeInfo();
    const ext = base.agents.find((entry) => entry.agent === 'external')!;
    const info = makeInfo({
      agents: [
        ...base.agents.filter((entry) => entry.agent !== 'external'),
        {
          ...ext,
          groups: [
            {
              g: website,
              member: extMemberId,
              workspace: '/home/dev/website',
              level: 3,
              state: 'working',
              queued: 0,
              watchers: [],
            },
          ],
        },
      ],
    });

    // Uses the default `find` resolver against `homes`.
    expect(externalsOn({ info, online: false })).toEqual([
      {
        g: website,
        groupName: 'Website',
        member: extMemberId,
        name: 'Scout',
        tool: 'Cursor',
        state: 'offline',
        task: undefined,
        workspace: '/home/dev/website',
        group,
        ai,
      },
    ]);
  });

  it('falls back groupName to info.homes then g, and ignores a non-AI member row', () => {
    const home = new Home(me);
    const humanGroup = new Group(home, secondGroupId);
    humanGroup.name = 'Humans';
    const task = p.decode(p.TaskRow, goldens['row-task']);
    const human = {
      ...p.decode(p.HumanMemberRow, goldens['row-member-human']),
      id: secondMemberId,
      g: secondGroupId,
    };
    humanGroup.apply([task, human]);

    const base = makeInfo();
    const ext = base.agents.find((entry) => entry.agent === 'external')!;
    const unknownGroupId = 'CCCCCCCCCCCCCCCCCCCCCA';
    const info = makeInfo({
      homes: [
        { g: 'DDDDDDDDDDDDDDDDDDDDDA', home: deviceId, name: 'Unrelated' },
        { g: website, home: deviceId, name: 'Website From Info' },
      ],
      agents: [
        {
          ...ext,
          groups: [
            {
              g: website,
              member: extMemberId,
              workspace: '/home/dev/website',
              level: 3,
              state: 'waiting',
              queued: 0,
              watchers: [],
            },
            {
              g: unknownGroupId,
              member: '333333333333333333333A',
              workspace: '/home/dev/raw',
              level: 3,
              state: 'paused',
              queued: 0,
              watchers: [],
            },
            {
              g: secondGroupId,
              member: secondMemberId,
              workspace: '/home/dev/human',
              level: 3,
              state: 'working',
              task: task.id,
              queued: 0,
              watchers: [],
            },
          ],
        },
      ],
    });

    expect(
      externalsOn({ info, online: true }, (g) => (g === secondGroupId ? humanGroup : undefined)),
    ).toEqual([
      {
        g: website,
        groupName: 'Website From Info',
        member: extMemberId,
        name: undefined,
        tool: undefined,
        state: 'waiting',
        task: undefined,
        workspace: '/home/dev/website',
        group: undefined,
        ai: undefined,
      },
      {
        g: unknownGroupId,
        groupName: unknownGroupId,
        member: '333333333333333333333A',
        name: undefined,
        tool: undefined,
        state: 'paused',
        task: undefined,
        workspace: '/home/dev/raw',
        group: undefined,
        ai: undefined,
      },
      {
        g: secondGroupId,
        groupName: 'Humans',
        member: secondMemberId,
        name: undefined,
        tool: undefined,
        state: 'working',
        task,
        workspace: '/home/dev/human',
        group: humanGroup,
        ai: undefined,
      },
    ]);
  });
});
