// The computers of the rc.16 demo: the office desktop is reached only through the relay, as a
// computer behind a strict firewall is, and its Codex works on a task of the website group that
// waits for the person's decision, while Claude Code on the other computer has no current task. The
// panel's self-hosted switch lets the terminal open over the relay, as a self-hosted server will.
import { simulate, type Options, type Path, type Session } from '../../src/lib/peer';
import { relayTerminal } from '../../src/lib/terminal.svelte';
import { words } from './content';
import type { Director } from './director';
import { devices, ids } from './ids';
import { task } from './rows';
import { fakeConnect } from './session';
import type { World } from './world';

/** The computers a browser reaches only through the relay. */
export const relayOnly = new Set([devices.office]);
const done = 'rc16-nodes';
const selfHostedKey = 'sd-demo-self-hosted';
const title = '部署脚本改用共享代码库';

/** The path a browser reads to `target`: through the relay for a computer reached only so. */
export const pathTo = (target: string, path: Path | undefined): Path | undefined =>
  path && relayOnly.has(target) ? { ...path, kind: 'relay', rtt: 180 } : path;

/** The demo's `connect` with every path to a relay-only computer read as a relay path. */
export const relayed =
  (connect: (options: Options) => Session) =>
  (options: Options): Session => {
    const session = connect(options);
    const peer = session.peer.bind(session);
    session.peer = (target, listen, onpath = () => {}) =>
      peer(target, listen, (path) => onpath(pathTo(target, path)));
    return session;
  };

/** Turns the self-hosted switch on or off, and remembers it in this browser. */
export function setSelfHosted(storage: Storage, on: boolean) {
  relayTerminal.allowed = on;
  storage.setItem(selfHostedKey, on ? 'on' : 'off');
}

/** The website group's Codex, on the relay-only computer, at work on a task that waits for the
 *  person's decision, so that the task stays current until they decide. Once per world. */
export function seedNodes(world: World, director: Director) {
  if (world.mode !== 'full' || world.memory.done.includes(done)) return;
  world.memory.done.push(done);
  const g = ids.site;
  const num = Math.max(0, ...director.tasksOf(g).map((each) => each.num)) + 1;
  const spec = { g, num, title, assignee: ids.codex, reviewer: ids.claude };
  const id = world.write(g, task(spec)).id as string;
  world.memory.flags[id] = ['script:decide', 'started', 'coded', 'ask'];
  director.post('task', { g, by: 'system', id }, { task: id });
  const { question, context, options } = words;
  const body = { task: id, question, context, options, recommended: 'B', to: [world.me] };
  const say = { g, by: ids.codex, thread: id, main: true };
  const card = director.post('decision', say, body, { status: 'pending' });
  director.setTask(g, id, {
    wait: { kind: 'decision', msg: card.id, who: [world.me], since: card.ts },
  });
  director.setAI(g, ids.codex, { state: 'working', task: id, path: 'relay' });
}

/** The demo keeps the shared repository a `group set` gives, as the create dialog sets it on a
 *  new group across computers. */
export function keepRepo(world: World, director: Director) {
  const group = director.people.group.bind(director.people);
  director.people.group = (payload) => {
    const answer = group(payload);
    if ('repo' in payload)
      world.change(payload.g as string, 'group', payload.g as string, { repo: payload.repo });
    return answer;
  };
}

/** Registers the rc.16 computers in the demo, after its own `simulate`: the relay paths, the
 *  self-hosted switch as this browser left it, the shared repository of `group set`, and the task
 *  of the relay-only computer's AI. */
export function installNodes(world: World, director: Director, storage: Storage = localStorage) {
  relayTerminal.allowed = storage.getItem(selfHostedKey) === 'on';
  simulate(relayed(fakeConnect(world)));
  keepRepo(world, director);
  seedNodes(world, director);
  world.save();
}
