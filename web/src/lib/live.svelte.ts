// What the AIs of a group say and do while they work, as a page that shows it holds it, and how
// far an AI is with a correction (planning/contracts/live.md). The home keeps the work: a page
// reads it from there and hears what comes, and nothing of it stays when the page is gone.
import { untrack } from 'svelte';
import { corrects, type Confirm, type Correcting } from './confirm';
import { lost, Paging, type Group } from './groups.svelte';
import type { Fix, Live, LiveRead, LiveStep, LiveSteps } from './live_shapes';
import { aiMembers, humanMembers } from './members';
import type * as p from './proto';

/** What a page can say of the work of an AI:
 *  - `offline`: the home cannot be reached. What was read is still held.
 *  - `reading`: it is on its way.
 *  - `old`: the computer that keeps this group needs an update.
 *  - `failed`: it could not be read; `retry` tries again.
 *  - `silent`: it is read, and the AI has sent nothing of what it says and does.
 *  - `ready`: there is something to show. */
export type State = 'offline' | 'reading' | 'old' | 'failed' | 'silent' | 'ready';

/** Whose steps: those of one AI, of one task, of one kind. */
type Of = Pick<LiveRead, 'ai' | 'task' | 'k'>;

/** How many steps a page of `live.read` asks for. */
const pageSize = 50;

/** The kinds of step that show an AI at work, and those that say which messages a turn was given
 *  and how it ended. A step of any other kind is skipped. */
const shown = ['say', 'act', 'doc'];
const known = [...shown, 'msg', 'end'];

/** Makes something that keeps `$state` for whoever asks for it first. Svelte tells an effect or a
 *  derived value nothing of state that was made while it ran, so it is made outside of them. */
function outside<T>(make: () => T) {
  let made: T;
  $effect.root(() => {
    made = make();
  })();
  return made!;
}

/** The entry of a map, made when it is first asked for. */
function entry<T>(map: Map<string, T>, key: string, make: () => T) {
  if (!map.has(key)) map.set(key, outside(make));
  return map.get(key)!;
}

/** The live work that this browser has open: one page shows some at a time. */
let onPage = $state.raw<LiveWork>();

/** The live work of one group. A page makes one and hands `watch` to an effect. */
export class LiveWork {
  readonly group: Group;
  /** The people who watch the group now, by user id, the one at this browser included. */
  who = $state.raw<string[]>([]);
  /** Another object each time the home has begun to push: what is read after that misses
   *  nothing. Undefined while it does not push. */
  watched = $state.raw<object>();
  #refused = $state.raw<'old' | 'failed'>();
  /** Another object each time the person tries again. */
  #again = $state.raw({});
  readonly #works = new Map<string, Work>();
  readonly #details = new Map<string, Detail>();

  constructor(group: Group) {
    this.group = group;
  }

  /** Has the home push the group's steps to this browser until the function it returns is called.
   *  In an effect it runs again when the group was read on a new connection. */
  watch() {
    const { home, live } = this.group;
    void this.#again;
    const stop = home.ctl && live ? this.#watch(home.ctl) : undefined;
    onPage = this;
    return () => {
      stop?.();
      if (untrack(() => onPage) === this) onPage = undefined;
    };
  }

  #watch(ctl: p.Ctl) {
    const { group } = this;
    const hear = (push: Live) => this.#hear(push);
    const ask = (on: boolean) => ctl.request({ t: 'live.watch', g: group.g, on }).catch(lost);
    group.onwork = hear;
    void ask(true).then((answer) => {
      if (group.onwork !== hear) return;
      if (answer.err) return this.#refuse(answer.err);
      this.who = answer.who;
      this.watched = hear;
    });
    return () => {
      this.who = [];
      this.watched = undefined;
      this.#refused = undefined;
      // A page of the same group that opened before this one closed goes on watching.
      if (group.onwork !== hear) return;
      group.onwork = undefined;
      void ask(false);
    };
  }

  #hear({ steps, who }: Live) {
    if (who) this.who = who;
    for (const work of this.#works.values()) work.take(steps);
  }

  /** A home from before live work refuses it with one of two codes. */
  #refuse(error: p.ErrorResponse['err']) {
    this.group.home.follow(this.group.g, error);
    this.#refused = ['forbidden', 'bad_request'].includes(error.code) ? 'old' : 'failed';
  }

  /** Whether the group can be watched: `ready` when it is. */
  get state(): State {
    if (!this.group.home.ctl) return 'offline';
    return this.watched ? 'ready' : (this.#refused ?? 'reading');
  }

  /** Tries again after `failed`. */
  retry() {
    this.#again = {};
  }

  /** The people who watch the group now, as its members. */
  get people() {
    return humanMembers(this.group).filter(({ user }) => this.who.includes(user));
  }

  /** The work of an AI: all of it, that of one task, or of that only the steps of one kind, such
   *  as `doc` for its documents. The same object each time it is asked for the same. */
  work(ai: string, task?: string, k?: string) {
    return entry(this.#works, JSON.stringify([ai, task, k]), () => new Work(this, { ai, task, k }));
  }

  /** What is behind a step that `has` something: the change, the end of the output, or the text of
   *  that version of the document. The same object each time it is asked for the same step. */
  detail({ ai, n }: LiveStep) {
    return entry(this.#details, `${ai} ${n}`, () => new Detail(this, ai, n));
  }

  /** Reads steps from the home. */
  async read(ask: Omit<LiveRead, 't' | 'id' | 'g'>) {
    const { g, home } = this.group;
    const { ctl } = home;
    const answer = await (ctl ? ctl.request({ t: 'live.read', g, ...ask }).catch(lost) : lost());
    if (answer.err) home.follow(g, answer.err);
    return answer;
  }
}

/** A document that an AI wrote: its path, and a `doc` step for each version, newest first. */
export interface Doc {
  path: string;
  versions: LiveStep[];
}

/** The steps of one AI, by `LiveWork.work`. */
export class Work {
  /** The steps read so far and those that came since, oldest first and with none missing between.
   *  A step that is held stays the same object. */
  steps = $state.raw<LiveStep[]>([]);
  /** Where reading back has got to: whether older steps exist (`more`), are on their way (`busy`)
   *  or could not be read (`failed`). */
  readonly paging = new Paging();
  /** When this page got the last of the steps, by its own clock. Of one that it read it knows only
   *  the time that the step has itself, by the clock of the AI's computer. */
  got = $state.raw(0);
  readonly #live: LiveWork;
  readonly #of: Of;
  /** The newest page. */
  #newest = $state.raw<'reading' | 'failed' | 'ready'>('reading');
  /** What the newest page was read under: the `watched` of then, and no such at first. */
  #under: object | undefined = {};
  /** What was pushed while the newest page was on its way. */
  #early!: LiveStep[];

  constructor(live: LiveWork, of: Of) {
    this.#live = live;
    this.#of = of;
  }

  get state(): State {
    if (this.#live.state !== 'ready') return this.#live.state;
    if (this.#newest !== 'ready') return this.#newest;
    return this.steps.some(({ k }) => shown.includes(k)) ? 'ready' : 'silent';
  }

  /** Reads the newest steps when the home has begun to push, once each time. It is for an effect
   *  of the part that shows the work, and keeps it whole over a lost connection. */
  follow() {
    const { watched } = this.#live;
    if (!watched || watched === this.#under) return;
    this.#under = watched;
    this.#early = [];
    this.paging.failed = false;
    untrack(() => void this.#read());
  }

  async #read() {
    const under = this.#under;
    this.#newest = 'reading';
    const answer = await this.#page(0);
    if (under !== this.#under) return;
    if (answer.err) {
      this.#newest = 'failed';
      return;
    }
    this.#join(answer);
    this.#newest = 'ready';
    const last = this.steps.at(-1);
    this.#merge([...this.#mine(answer.steps), ...this.#early]);
    const newest = this.steps.at(-1);
    if (newest !== last && !this.#early.length) this.got = Math.min(Date.now(), newest!.n);
  }

  /** Makes room for the newest page. When it does not reach down to the last step held, what is
   *  between them is not here: the older steps go, and are read back from this page on. */
  #join(page: LiveSteps) {
    const reached = ({ n }: LiveStep) => n >= page.steps.at(-1)!.n;
    if (page.more && !this.steps.some(reached)) this.steps = [];
    if (this.steps.length === 0) this.#back(page);
  }

  #back({ steps, more }: LiveSteps) {
    this.paging.before = steps.at(-1)?.n;
    this.paging.more = more;
  }

  #page(before: number) {
    return this.#live.read({ ...this.#of, before, limit: pageSize });
  }

  /** Reads the steps before those that are held, if there are more. */
  async older() {
    const { paging } = this;
    const { before } = paging;
    if (this.#newest !== 'ready' || !paging.ready) return;
    paging.busy = true;
    const answer = await this.#page(before!);
    paging.busy = false;
    // The newest page left a gap since: reading back goes on from there.
    if (before !== paging.before) return;
    if (answer.err) {
      paging.failed = true;
      return;
    }
    this.#back(answer);
    this.#merge(this.#mine(answer.steps));
  }

  /** Tries again what failed: to watch, to read the newest steps, or to read older ones. */
  retry() {
    if (this.#live.state === 'failed') return this.#live.retry();
    if (this.#newest === 'failed') return void this.#read();
    this.paging.failed = false;
    void this.older();
  }

  /** Takes in the steps of a push that are of this work. One that has not read since the home
   *  began to push would have a gap before them; it reads them when it is shown again. */
  take(steps: LiveStep[]) {
    if (this.#under !== this.#live.watched) return;
    const mine = this.#mine(steps);
    if (!mine.length) return;
    this.got = Date.now();
    if (this.#newest === 'ready') this.#merge(mine);
    else this.#early.push(...mine);
  }

  #mine(steps: LiveStep[]) {
    const { ai, task, k } = this.#of;
    const asked = (step: LiveStep) =>
      step.ai === ai && (!task || step.task === task) && (!k || step.k === k);
    return steps.filter((step) => known.includes(step.k) && asked(step));
  }

  #merge(steps: LiveStep[]) {
    const each = new Map([...steps, ...this.steps].map((step) => [step.n, step]));
    this.steps = [...each.values()].sort((a, b) => a.n - b.n);
  }

  /** The documents among the steps held, the one that changed last first. */
  get docs(): Doc[] {
    const versions = this.steps.filter(({ k }) => k === 'doc').reverse();
    return [...Map.groupBy(versions, ({ text }) => text!)].map(([path, versions]) => ({
      path,
      versions,
    }));
  }
}

/** What is behind one step, by `LiveWork.detail`. */
export class Detail {
  /** `none` until it is asked for; `failed` can be asked for again; `gone` when the home does not
   *  have it any more. */
  state = $state.raw<'none' | 'reading' | 'ready' | 'gone' | 'failed'>('none');
  text = $state.raw('');
  readonly #live: LiveWork;
  readonly #ai: string;
  readonly #n: number;

  constructor(live: LiveWork, ai: string, n: number) {
    this.#live = live;
    this.#ai = ai;
    this.#n = n;
  }

  /** Reads it, unless it is here or on its way. In an effect it tries again by itself when the
   *  home can be reached again. */
  read() {
    void this.#live.group.home.ctl;
    untrack(() => {
      if (['none', 'failed'].includes(this.state)) void this.#read();
    });
  }

  async #read() {
    this.state = 'reading';
    const answer = await this.#live.read({ ai: this.#ai, n: this.#n, before: 0, limit: 1 });
    if (answer.err) {
      this.state = 'failed';
      return;
    }
    const text = answer.steps.at(0)?.more;
    this.text = text ?? '';
    this.state = text === undefined ? 'gone' : 'ready';
  }
}

/** How far an AI is with a correction, by what the rows and the steps held say and no further:
 *  - `asked`, `denied`, `expired`: its owner has not answered, refused, or did not answer while it
 *    could be answered. `card` is the question.
 *  - `sent`: the AI has not been given it yet. It may be starting, paused, offline or taken over.
 *  - `got`: the AI has it and is working. A turn that was interrupted, as for another correction,
 *    does not end that while the AI is at work.
 *  - `changing`: the same, and it has changed what the correction is about, for this correction
 *    (`cameOf`). The steps say so where a page shows the live work; without the step that gave it,
 *    the files that the home counted.
 *  - `changed`: the AI changed files after it, `edits` of them. Whether that is right, a person
 *    judges.
 *  - `answered`: the AI's turn ended, and no change of a file was seen.
 *  - `stopped`: the turn ended before it was finished, and the AI is not at work. */
export interface Correction {
  s:
    | 'asked'
    | 'denied'
    | 'expired'
    | 'sent'
    | 'got'
    | 'changing'
    | 'changed'
    | 'answered'
    | 'stopped';
  /** The AI that is corrected. */
  ai: string;
  card?: Confirm;
  /** The step of its work that says so. */
  n?: number;
  /** The step that gave it to the AI, when that is known here. */
  from?: number;
  edits?: number;
}

/** What a card says of a correction that the AI was not given. */
const unsaid = { pending: 'asked', denied: 'denied', expired: 'expired' } as const;

/** The corrections of an AI that the group holds, oldest first. */
export const correctionsOf = (group: Group, ai: string) =>
  group.main.filter(corrects).filter(({ mentions }) => mentions[0] === ai);

/** The steps that the open page holds of an AI: its tab follows all of them. */
const held = (group: Group, ai: string) =>
  onPage?.group === group ? onPage.work(ai).steps : undefined;

/** The step that gave a correction to the AI, when that is known here. */
const gave = (group: Group, { id, mentions: [ai] }: Correcting, { s, n }: Fix) =>
  s === 'got' ? n : held(group, ai)?.find(({ msg }) => msg === id)?.n;

/** Whether the AI had a correction at a step: it got it before, and was not done with it; one that
 *  was interrupted it may go on with. Where the step that gave it is not held, the words that are
 *  corrected stand for it: they came before. */
const had = (group: Group, msg: Correcting, n: number) =>
  !!msg.fix &&
  (msg.fix.n < n ? msg.fix.s !== 'done' : (gave(group, msg, msg.fix) ?? msg.body.at.n) < n);

/** The corrections that the turn which is still open may be for, as far as the steps held tell:
 *  those that it gave the AI. Without any it goes on with what an earlier turn of its task was
 *  interrupted in, also when turns for other messages came between; one that has ended since and
 *  named no message had nothing left of it. The first turn of a task may be for any that the AI
 *  got. One that was interrupted before it had a task may be among them, and then nobody knows;
 *  after a turn that failed the AI does not go on by itself. */
function inHand(all: Correcting[], steps: LiveStep[]) {
  const isEnd = ({ k }: LiveStep) => k === 'end';
  const began = steps.findLastIndex(isEnd) + 1;
  const given = all.filter(({ fix }) => fix!.n >= steps[began]?.n);
  if (given.length) return given;
  const ends = steps.filter(isEnd);
  const own = ends.filter(({ task }) => task === steps.at(-1)!.task);
  const goesOn = (i: number) => own.slice(i).every(({ msgs }) => msgs);
  if (own.length)
    return all.filter(({ fix }) => own.some((end, i) => end.n === fix!.n && goesOn(i)));
  const over = ends.filter(({ task, text }) => task || text === 'failed');
  const waits = all.filter(({ fix }) => !over.some(({ n }) => n === fix!.n));
  return waits.filter(({ fix }) => waits.length === 1 && fix!.s === 'got');
}

/** The corrections that an AI made a change for, by the number of its step. The end of the turn
 *  that made it names them. Where the page has not read back to that turn, it is the first end
 *  after the change that the rows know. While the turn is open nothing names them: it is known
 *  only when the turn can be for no more than one. */
function reasons(group: Group, ai: string, n: number) {
  const all = correctionsOf(group, ai).filter((msg) => had(group, msg, n));
  const steps = held(group, ai);
  const end = steps?.find((step) => step.k === 'end' && step.n >= n);
  if (end && steps![0].n <= n) return all.filter(({ id }) => end.msgs?.includes(id));
  const over = all.filter(({ fix }) => fix!.n >= n);
  const first = Math.min(...over.map(({ fix }) => fix!.n));
  if (end || over.length) return over.filter(({ fix }) => fix!.n === first);
  const hand = steps ? inHand(all, steps) : all;
  return hand.filter(() => hand.length === 1);
}

/** Whether an AI made a change, by the number of its step, for a correction. */
export const cameOf = (group: Group, { id, mentions: [ai] }: Correcting, n: number) =>
  reasons(group, ai, n).some((msg) => msg.id === id);

/** Whether a step changed what a correction is about: its document, or else any file. */
const changes = ({ k, act, ok, text }: LiveStep, doc?: string) =>
  k === 'doc' ? !doc || text === doc : !doc && act === 'edit' && ok !== false;

/** How far an AI is with a correction that it got; `changed`: whether it changed something for it. */
function reached(group: Group, ai: string, { s, edits }: Fix, changed: () => boolean | undefined) {
  if (s === 'done') return edits ? 'changed' : 'answered';
  const works = aiMembers(group).some(({ id, state }) => id === ai && state === 'working');
  if (s === 'stopped' && !works) return 'stopped';
  return changed() ? 'changing' : 'got';
}

/** What the home noted on a correction, and the steps that the page holds say beyond it. */
function noted(group: Group, msg: Correcting, fix: Fix) {
  const ai = msg.mentions[0];
  const { n, edits } = fix;
  const from = gave(group, msg, fix);
  const since = (step: LiveStep) => changes(step, msg.body.at.doc) && cameOf(group, msg, step.n);
  const changed = () => (from === undefined && !!edits) || held(group, ai)?.some(since);
  return { s: reached(group, ai, fix, changed), n, from, edits } as const;
}

/** How far the AI is with a message that corrects it; undefined for any other message. */
export function correction(group: Group, msg: p.MsgRow): Correction | undefined {
  if (!corrects(msg)) return undefined;
  const ai = msg.mentions[0];
  const card = group.main.find(
    (each): each is Confirm => each.kind === 'confirm' && each.re === msg.id,
  );
  const status = card?.state.status ?? 'confirmed';
  if (status !== 'confirmed') return { s: unsaid[status], ai, card };
  return { ai, card, ...(msg.fix ? noted(group, msg, msg.fix) : { s: 'sent' }) };
}
