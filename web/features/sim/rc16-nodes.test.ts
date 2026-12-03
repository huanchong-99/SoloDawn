// The rc.16 computers of the demo: the office desktop reached only through the relay, the
// self-hosted switch that lets the terminal open over it, and the website group's Codex on a task
// that stays current until the person decides, while Claude Code has none.
import * as v from 'valibot';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { newId } from '../../src/lib/groups.svelte';
import type { Options, Path, Session } from '../../src/lib/peer';
import * as p from '../../src/lib/proto';
import { relayTerminal } from '../../src/lib/terminal.svelte';
import { user } from '../home';
import { Director } from './director';
import { devices, ids } from './ids';
import { installNodes, keepRepo, pathTo, relayed, seedNodes, setSelfHosted } from './rc16-nodes';
import type { Row } from './rows';
import { seed } from './seed';
import { World } from './world';

const g = ids.site;
const direct: Path = { kind: 'direct', rtt: 14, since: 1 };
let world: World;
let director: Director;

beforeEach(() => {
  vi.useFakeTimers();
  world = new World(user, 'full');
  seed(world);
  director = new Director(world);
});

afterEach(() => {
  world.stop();
  relayTerminal.allowed = false;
  localStorage.clear();
  vi.useRealTimers();
});

const ai = (id: string) => world.find<Row>(g, 'member', id)!;
const current = () => world.rows(g).filter((row) => row.r === 'task' && row.state !== 'done');

describe('the rc.16 computers of the demo', () => {
  it('reads every path to the office desktop as a relay path, and others as they are', () => {
    expect(pathTo(devices.office, direct)).toEqual({ kind: 'relay', rtt: 180, since: 1 });
    expect(pathTo(devices.macbook, direct)).toBe(direct);
    expect(pathTo(devices.office, undefined)).toBeUndefined();

    const heard: (Path | undefined)[] = [];
    const peer = vi.fn((_target: string, _listen: unknown, onpath: (path?: Path) => void) => {
      onpath(direct);
      return 'peer';
    });
    const connect = () => ({ peer }) as unknown as Session;
    const session = relayed(connect)({} as Options);
    expect(
      session.peer(
        devices.office,
        () => ({}) as never,
        (path) => heard.push(path),
      ),
    ).toBe('peer');
    session.peer(
      devices.macbook,
      () => ({}) as never,
      (path) => heard.push(path),
    );
    session.peer(devices.office, () => ({}) as never);
    expect(heard.map((path) => path?.kind)).toEqual(['relay', 'direct']);
  });

  it('puts Codex on a task that waits for the decision of the person, once', () => {
    seedNodes(world, director);
    seedNodes(world, director);
    const [task] = current();
    expect(current()).toHaveLength(1);
    expect(task).toMatchObject({ num: 2, state: 'active', assignee: ids.codex });
    expect(ai(ids.codex)).toMatchObject({ state: 'working', task: task.id, path: 'relay' });
    expect(ai(ids.claude).task).toBeUndefined();
    const card = world.find<Row>(g, 'msg', (task.wait as { msg: string }).msg)!;
    expect(card).toMatchObject({ kind: 'decision', thread: task.id, state: { status: 'pending' } });
    for (const row of world.rows(g))
      expect(v.safeParse(p.Row, structuredClone(row)).issues).toBe(undefined);
  });

  it('moves the task on once the person decides', async () => {
    seedNodes(world, director);
    const [task] = current();
    const line = world.node(devices.macbook)!.open(() => {});
    const card = (task.wait as { msg: string }).msg;
    const payload = JSON.stringify({
      n: newId(),
      ts: Date.now(),
      g,
      t: 'act',
      msg: card,
      action: 'choose',
      arg: 'B',
    });
    const answer = line.request({ t: 'cmd', env: { p: payload, k: user, s: 'signature' } });
    await vi.advanceTimersByTimeAsync(10);
    expect(await answer).toMatchObject({ ok: true });
    await vi.advanceTimersByTimeAsync(20_000);
    expect(world.find<Row>(g, 'task', task.id)!.state).toBe('done');
  });

  it('adds nothing to a world that starts empty', () => {
    const empty = new World(user, 'fresh');
    seedNodes(empty, new Director(empty));
    expect(empty.groups()).toEqual([]);
    empty.stop();
  });

  it('keeps the self-hosted switch in this browser, and reads it back when the demo starts', () => {
    setSelfHosted(localStorage, true);
    expect([relayTerminal.allowed, localStorage.getItem('sd-demo-self-hosted')]).toEqual([
      true,
      'on',
    ]);
    relayTerminal.allowed = false;
    installNodes(world, director, localStorage);
    expect(relayTerminal.allowed).toBe(true);
    setSelfHosted(localStorage, false);
    installNodes(world, director, localStorage);
    expect(current()).toHaveLength(1);
    expect(relayTerminal.allowed).toBe(false);
  });

  it('keeps the shared repository a group set gives, beside the other fields', () => {
    keepRepo(world, director);
    const repo = 'https://github.com/example/project';
    expect(director.people.group({ g, repo, name: 'Site' })).toEqual({ ok: true });
    expect(world.find<Row>(g, 'group', g)).toMatchObject({ repo, name: 'Site' });
    director.people.group({ g, name: 'Site 2' });
    expect(world.find<Row>(g, 'group', g)).toMatchObject({ repo, name: 'Site 2' });
  });
});
