// The row cache of every group this browser can read, and the lists the screens draw from it
// (planning/flows/sync.md, planning/contracts/datachannel.md section 4). A cache is never an
// authoritative copy: the home writes, the client applies rows and sends commands.
import { SvelteMap } from 'svelte/reactivity';
import { confirmSentence } from './confirm';
import { encode } from './identity';
import type { Live, LiveStep, TextAt } from './live_shapes';
import { t } from './prefs.svelte';
import type * as p from './proto';
import { leaveGroup } from './route.svelte';

/** The person at this browser: their user id, and this device, which signs their commands. */
export interface Me {
  user: string;
  sign(p: string): Promise<p.Envelope>;
}

export type Member = p.HumanMemberRow | p.AIMemberRow;

/** The answer to a request whose connection was lost before the node answered. `lost` is no code
 *  of the contract: the client words it as a home that cannot be reached. */
export const lost = (): p.ErrorResponse => ({
  re: 0,
  err: { code: 'lost', msg: 'connection lost' },
});

/** A new random id: a command's nonce, which for a `post` is also the message's id and for a
 *  group's `create` the group's (contracts/envelope.md section 1). */
export const newId = () => encode(crypto.getRandomValues(new Uint8Array(16)));

const key = (r: string, id: string | undefined) => `${r} ${id}`;
const shown = (row: p.Row) => !('gone' in row);
const isMsg = (row: p.Row): row is p.MsgRow => row.r === 'msg' && shown(row);
const isMember = (row: p.Row): row is Member => row.r === 'member' && shown(row);
const isReq = (row: p.Row): row is p.ReqRow => row.r === 'req' && shown(row);
const isBoard = (row: p.Row): row is p.BoardRow => row.r === 'board' && shown(row);
const isRev = (row: p.Row): row is p.RevRow => row.r === 'rev' && shown(row);

const legacyStages: Record<string, string> = { accepting: 'working', accepted: 'ready' };

function normalizeRow(row: p.Row): p.Row {
  if (isReq(row) && Object.hasOwn(legacyStages, row.stage)) {
    return { ...row, stage: legacyStages[row.stage] };
  }
  return row;
}

/** How many messages a page of `fetch` asks for. */
const pageSize = 50;

/** How many characters of the words it corrects a message quotes (contracts/messages.md 2.12). */
const quoteSize = 500;

/** Where the reading of one thread, or of the main line, has got to. */
export class Paging {
  /** The `before` of the next page, once a page was read: the lowest `pos` received. */
  before = $state<number>();
  /** Whether the home has older messages. Unknown, so true, until a page says. */
  more = $state(true);
  /** A page is on its way. */
  busy = $state(false);
  /** The home refused a page, or the read of the group: no other is asked for until the group is
   *  read again. */
  failed = $state(false);

  /** Whether a page can be asked for now. */
  get ready() {
    return this.more && !this.busy && !this.failed;
  }
}

function meetingWaitsFor(
  msg: Extract<p.MsgRow, { kind: 'meeting' }>,
  me: p.HumanMemberRow | undefined,
): boolean {
  if (!me) return false;
  return msg.body.requester === me.id || me.role === 'owner' || me.role === 'admin';
}

function cardTargetWaitsFor(msg: p.MsgRow, user: string): boolean {
  if (msg.kind === 'approval') return msg.body.approvers.includes(user);
  if (msg.kind === 'decision' || msg.kind === 'confirm') return msg.body.to.includes(user);
  return false;
}

/** Whether a card waits for this person: a pending brief they asked for, a pending meeting they
 *  requested or may decide as an admin, a pending approval they may give, or a pending decision or
 *  confirmation put to them. */
export function cardWaitsFor(
  msg: p.MsgRow,
  user: string,
  me: p.HumanMemberRow | undefined,
): boolean {
  if (msg.state?.status !== 'pending') return false;
  if (msg.kind === 'brief') return msg.body.requester === me?.id;
  if (msg.kind === 'meeting') return meetingWaitsFor(msg, me);
  return cardTargetWaitsFor(msg, user);
}

const approvalSubject = ({ why, command }: { why?: string; command: string }) => why ?? command;

const summarySubject = (msg: Extract<p.MsgRow, { kind: 'summary' }>) =>
  msg.text || ('title' in msg.body ? msg.body.title : '');

function extraSubject(group: Group, msg: p.MsgRow): string {
  if (msg.kind === 'confirm') return confirmSentence(group, msg);
  if (msg.kind === 'summary') return summarySubject(msg);
  return msg.text;
}

/** What a card is about, in one line: the title of a brief or a meeting, the reason or else the
 *  request of an approval, the question of a decision, the request of a confirmation. For a
 *  summary, its text or else the requirement title. For any other message, its text. */
export function subject(group: Group, msg: p.MsgRow): string {
  if (msg.kind === 'brief' || msg.kind === 'meeting') return msg.body.title;
  if (msg.kind === 'approval') return approvalSubject(msg.body);
  if (msg.kind === 'decision') return msg.body.question;
  return extraSubject(group, msg);
}

/** One group as this browser holds it. */
export class Group {
  home = $state.raw<Home>()!;
  readonly g: string;
  /** Every row and deletion marker held, by type and id. A marker stays, unseen, so that an
   *  older copy of its row arriving later cannot bring the row back. */
  readonly rows = new SvelteMap<string, p.Row>();
  /** The `since` of the next `sync`: 0 at the start and from every `reset`, S at `synced`, then
   *  the `seq` of each live row applied. Rows before `synced` and pages never move it. */
  cursor = 0;
  name = $state('');
  /** The group has been read: what is not held now, the read did not bring. */
  live = $state(false);
  /** A read of the group waits for its answer. Whatever the answer, or none when the connection is
   *  gone, the read has ended; one that another read overtook leaves it to that one. */
  reading = $state(false);
  /** Hears the live work that the home pushes, while a page watches it (live.svelte.ts). */
  onwork?: (push: Live) => void;
  // What the answer to a read or a page must still find when it arrives: each read of the group
  // makes a new one, so an answer that was overtaken changes nothing.
  #read = {};
  // Replaced when a read of the group ends: whoever draws from a paging then holds a new one, and
  // asks for its first page from the rows that the read brought.
  #paging = $state.raw(new Map<string | null, Paging>());

  constructor(home: Home, g: string) {
    this.home = home;
    this.g = g;
  }

  /** Every message held, in the order of creation. */
  #msgs = $derived([...this.rows.values()].filter(isMsg).sort((a, b) => a.pos - b.pos));
  /** The main line: messages outside a thread, and cards raised from one. */
  main = $derived(this.#msgs.filter((msg) => msg.thread === null || msg.main));
  /** The members that have not left, by name. */
  members = $derived(
    [...this.rows.values()].filter(isMember).sort((a, b) => a.name.localeCompare(b.name)),
  );
  /** The person at this browser as a member of the group. */
  me = $derived(
    this.members.find(
      (member): member is p.HumanMemberRow =>
        member.kind === 'human' && member.user === this.home.me.user,
    ),
  );
  /** Every requirement held, newest first. */
  reqs = $derived([...this.rows.values()].filter(isReq).sort((a, b) => b.pos - a.pos));
  /** Every non-gone board entry held, oldest first. */
  #boards = $derived([...this.rows.values()].filter(isBoard).sort((a, b) => a.pos - b.pos));
  /** The cards that cannot move until this person acts, oldest first. */
  waiting = $derived(this.#msgs.filter((msg) => cardWaitsFor(msg, this.home.me.user, this.me)));
  /** The group's own row, once it has arrived. */
  info = $derived.by(() => this.rows.get(key('group', this.g)) as p.GroupRow | undefined);
  /** When the main line last got a message; before the first one, when the group was made. */
  latest = $derived(this.main.at(-1)?.ts ?? this.info?.created ?? 0);
  /** Where the first page of the main line starts, fixed when its read ends so arriving
   *  messages do not move the gap. */
  #floor = $state(0);
  /** The `pos` where the next page of the main line starts; 0 once its last page is in. A
   *  message of the main line with a lower `pos` stands above a gap. */
  gap = $derived.by(() => {
    const paging = this.paging();
    return paging.more ? (paging.before ?? this.#floor) : 0;
  });

  /** The messages of one task's thread, in the order of creation. */
  thread(task: string) {
    return this.#msgs.filter((msg) => msg.thread === task);
  }

  /** A member by id; undefined for one that left, and for `system`. */
  member(id: string | undefined) {
    return this.members.find((member) => member.id === id);
  }

  /** The last row held here of each member that left, by id, oldest first: its marker carries no
   *  name. */
  readonly #former = new SvelteMap<string, Member>();

  /** What to call a member: its name; of one that left, the name it had when this browser last
   *  held its row; else "former member". What a removed person wrote stays theirs (people.md 2.4). */
  nameOf(id: string | undefined) {
    return (this.member(id) ?? this.#former.get(id!))?.name ?? t('chat.gone');
  }

  /** A person's display name in this group by user id, also of one that left while this browser
   *  held their row (the name they left with last); undefined for one it never held. */
  personName(user: string) {
    const person = (member: Member) => member.kind === 'human' && member.user === user;
    return (this.members.find(person) ?? [...this.#former.values()].findLast(person))?.name;
  }

  /** Non-gone written board entries for `req`. */
  entries(req: string): p.BoardRow[] {
    return this.#boards.filter((row) => row.req === req);
  }

  /** A task by id; undefined when absent or deleted. */
  task(id: string | undefined) {
    const row = this.rows.get(key('task', id));
    return row && shown(row) ? (row as p.TaskRow) : undefined;
  }

  /** The paging of a thread, or of the main line (null). */
  paging(thread: string | null = null) {
    const known = this.#paging.get(thread);
    if (known) return known;
    const fresh = new Paging();
    this.#paging.set(thread, fresh);
    return fresh;
  }

  #archivedReq(req: string): boolean {
    const row = this.rows.get(key('req', req));
    return Boolean(row && isReq(row) && row.stage === 'archived');
  }

  #dropEntries(req: string) {
    for (const [rowKey, row] of this.rows) {
      if (isBoard(row) && row.req === req) this.rows.delete(rowKey);
    }
  }

  #advance(row: p.Row, live: boolean) {
    if (live) this.cursor = Math.max(this.cursor, row.seq);
  }

  #stale = (held: p.Row | undefined, row: p.Row) => held !== undefined && held.seq >= row.seq;
  #droppedBoard = (row: p.Row) => isBoard(row) && this.#archivedReq(row.req);
  #archived = (row: p.Row) => isReq(row) && row.stage === 'archived';

  #applyRow(row: p.Row, live: boolean) {
    if (row.r === 'rev') return this.#advance(row, live);
    const held = this.rows.get(key(row.r, row.id));
    if (this.#stale(held, row)) return;
    if (this.#droppedBoard(row)) return this.#advance(row, live);
    this.#keepName(held, row);
    this.rows.set(key(row.r, row.id), normalizeRow(row));
    if (this.#archived(row)) this.#dropEntries(row.id);
    this.#advance(row, live);
  }

  /** Takes rows in. A row replaces the copy held only with a higher `seq`; an equal or lower one
   *  changes nothing and does not move the cursor. `rev` rows and `board` rows of archived
   *  requirements are not cached; archiving a requirement drops its held `board` rows. */
  apply(rows: p.Row[], live = this.live) {
    for (const row of rows) this.#applyRow(row, live);
  }

  #keepName(held: p.Row | undefined, row: p.Row) {
    if (held && isMember(held) && !shown(row)) this.#former.set(held.id, held);
  }

  /** The home said to drop the cache: the cursor returns to 0 with it. */
  reset() {
    this.rows.clear();
    this.cursor = 0;
  }

  /** Reads the group from the cursor on and subscribes to its changes. Until `synced` the rows
   *  that arrive are not live, so a read that breaks off leaves the cursor where it was: at 0
   *  after a `reset`, unchanged in a delta. An answer that comes too late moves nothing: the read
   *  that overtook it will. Paging starts again at `synced`, from what the read brought. */
  async sync(ctl: p.Ctl) {
    const read = (this.#read = {});
    const cold = this.cursor === 0;
    this.live = false;
    this.reading = true;
    const answer = await ctl
      .request({ t: 'sync', g: this.g, since: this.cursor, state_only: false })
      .catch(lost);
    if (read === this.#read) this.reading = false;
    if (this.#late(read, ctl)) return;
    if (answer.err) {
      this.home.refused(this, answer.err);
      // Nothing can page the group until a read succeeds: the top says so, not that it loads.
      this.paging().failed = true;
      return;
    }
    this.home.answered(this);
    this.cursor = answer.seq;
    this.live = true;
    this.#paging = new Map([[null, new Paging()]]);
    this.#floor = cold ? this.#start(null) : 0;
    for (const row of this.#requests()) void this.#fetchRow(read, ctl, row);
    for (const task of this.#noticed()) void this.older(task);
  }

  /** The active tasks whose thread ends with a notice. A read brings no message of a thread, and
   *  what a notice says is in its row alone: after a turn that failed, the task's card and the
   *  AI's card say that the task stands still (`stalled`, lib/members.ts). So the newest page of
   *  each such thread is read with the group. */
  #noticed() {
    return [...this.rows.values()]
      .filter((row): row is p.TaskRow => row.r === 'task' && shown(row))
      .filter((task) => task.state === 'active' && task.thread.last?.kind === 'system')
      .map((task) => task.id);
  }

  /** The requests of the waiting confirm cards that are not held: a read brings every pending card,
   *  but no message of a thread. Of a task without a brief the request is its `task` message, and
   *  the task row that says the same is always held. */
  #requests() {
    const ids = this.waiting.flatMap((msg) => (msg.kind === 'confirm' && msg.re) || []);
    return [...new Set(ids)].filter((id) => !this.rows.has(key('msg', id)) && !this.task(id));
  }

  /** Fetches a message that is not held; whether it is held, or the home has answered. */
  async seek(id: string) {
    if (this.rows.has(key('msg', id))) return true;
    const ctl = this.home.ctl;
    return ctl ? this.#fetchRow(this.#read, ctl, id) : false;
  }

  /** Fetches one message; whether the home answered, a refusal too, and not too late. */
  async #fetchRow(read: object, ctl: p.Ctl, row: string) {
    const answer = await ctl
      .request({ t: 'fetch', g: this.g, r: 'msg', row, before: 0, limit: 1 })
      .catch(lost);
    if (this.#late(read, ctl)) return false;
    if (!answer.err) this.apply(answer.rows, false);
    return answer.err?.code !== 'lost';
  }

  /** Whether an answer comes too late: the group was read again since it was asked for, or the
   *  connection it was asked on is no longer the home's. */
  #late(read: object, ctl: p.Ctl) {
    return read !== this.#read || ctl !== this.home.ctl;
  }

  /** Where the first page of a thread, or of the main line, starts. A cold read brings the
   *  newest 50 of the main line and, beside them, every card still pending, however old
   *  (planning/flows/sync.md A): the oldest of the newest 50 held is the oldest message with
   *  nothing missing after it, so the page before it is the first worth asking for. What is held
   *  of a thread can have a gap anywhere: a thread is read from its newest page, `before: 0`. */
  #start(thread: string | null) {
    if (thread !== null) return 0;
    return this.main.at(-pageSize)?.pos ?? this.main.at(0)?.pos ?? 0;
  }

  /** The connection a page can be asked on now. None while the group is being read: the rows a
   *  first page would start from may be about to be dropped by a `reset`, and the page would
   *  then leave a gap that nothing fills. None while the home cannot be reached. */
  #pageable(paging: Paging) {
    return this.live && paging.ready ? this.home.ctl : undefined;
  }

  /** Fetches the page of messages before the ones read so far, of a thread or of the main line.
   *  Does nothing while the group is being read, while a page is on its way, when the home has
   *  no more or refused one, or cannot be reached. A page that comes too late is dropped: after
   *  a reset it could bring back a row whose deletion the client can no longer be told about. */
  async older(thread: string | null = null) {
    const paging = this.paging(thread);
    const ctl = this.#pageable(paging);
    if (!ctl) return;
    const read = this.#read;
    const before = paging.before ?? this.#start(thread);
    paging.busy = true;
    const answer = await ctl
      .request({ t: 'fetch', g: this.g, thread, before, limit: pageSize })
      .catch(lost);
    paging.busy = false;
    if (this.#late(read, ctl)) return;
    if (answer.err) {
      this.home.follow(this.g, answer.err);
      paging.failed = true;
      return;
    }
    this.#page(paging, answer, before);
  }

  #page(paging: Paging, answer: p.Fetched, before: number) {
    this.apply(answer.rows, false);
    // An empty page is the end, whatever it says: nothing would move the next request on.
    paging.more = answer.rows.length > 0 && answer.more;
    // A page is newest first, so its last row has the lowest pos.
    paging.before = (answer.rows.at(-1) as p.MsgRow | undefined)?.pos ?? before;
  }

  /** Fetches every stored version of one board entry, newest first (`fetch` kind `rev`). */
  versions(entry: string): Promise<p.RevRow[]> {
    return this.#fetchKind('rev', { entry }, isRev);
  }

  /** Fetches every written entry of one archived requirement, newest first (`fetch` kind `board`). */
  archived(req: string): Promise<p.BoardRow[]> {
    return this.#fetchKind('board', { req }, isBoard);
  }

  async #fetchKindPage(
    read: object,
    ctl: p.Ctl,
    kind: 'rev' | 'board',
    params: { entry: string } | { req: string },
    before: number,
  ): Promise<p.Fetched> {
    const answer = await ctl
      .request({ t: 'fetch', g: this.g, kind, ...params, before, limit: pageSize })
      .catch(lost);
    if (this.#late(read, ctl)) throw Object.assign(new Error(lost().err.msg), { code: 'lost' });
    if (answer.err) {
      this.home.follow(this.g, answer.err);
      throw Object.assign(new Error(answer.err.msg), { code: answer.err.code });
    }
    return answer;
  }

  async #fetchKind<R extends p.RevRow | p.BoardRow>(
    kind: 'rev' | 'board',
    params: { entry: string } | { req: string },
    match: (row: p.Row) => row is R,
  ): Promise<R[]> {
    const read = this.#read;
    const ctl = this.home.ctl;
    if (!ctl) throw Object.assign(new Error(lost().err.msg), { code: 'lost' });
    const collected: R[] = [];
    let before = 0;
    for (;;) {
      const answer = await this.#fetchKindPage(read, ctl, kind, params, before);
      collected.push(...answer.rows.filter(match));
      if (!answer.more) break;
      before = Math.min(...(answer.rows as { pos: number }[]).map((row) => row.pos));
    }
    return collected.sort((a, b) => b.pos - a.pos);
  }

  /** Posts a text message to the main line, or to a task's thread. The row comes back from the
   *  home like any other. */
  post(
    text: string,
    mentions: string[],
    thread: string | null = null,
    { re = null, ...body }: { re?: string | null; at?: TextAt } = {},
  ) {
    return this.home.command({
      t: 'post',
      g: this.g,
      kind: 'text',
      thread,
      main: false,
      text,
      mentions,
      re,
      body,
    });
  }

  /** Posts what is wrong with the words `quote` of a step of an AI's work, to that AI
   *  (contracts/commands.md 1.3): in the thread of the step's task while the AI is at it, else in
   *  the main line, where the home shows it in any case. It names the task in both. */
  correct({ ai, n, task, k, text: path }: LiveStep, quote: string, text: string) {
    const row = this.task(task);
    const open = row?.assignee === ai && row.state !== 'done' && row.state !== 'cancelled';
    const doc = k === 'doc' ? path : undefined;
    const at = { n, doc, quote: [...quote].slice(0, quoteSize).join('') };
    return this.post(text, [ai], open ? row.id : null, { re: task, at });
  }
}

/** What the person fills in to create a group: its name and their own name in it. People and AIs
 *  are added after it exists (contracts/commands.md 1.1). */
export type NewGroup = Pick<p.GroupCreate, 'name' | 'member_name'>;

/** One connection to a node, from before it exists until it is gone. */
export interface Link {
  /** The connection's push handler. */
  push(frame: p.Push): void;
  /** The node answered `hello` on this connection, which is the home's from now on: every group
   *  is read again from its cursor. The last connection to call this wins, so the code that owns
   *  the connections calls it only for the one that is to become the home's: for a probe of a
   *  better path, when it takes over, not while the connection it may replace still serves. */
  online(ctl: p.Ctl, welcome: p.Welcome): void;
  /** This connection is gone. The rows stay. */
  offline(): void;
}

/** One node this browser connects to, with the groups homed on it. The code that owns the
 *  connections makes one `Home` per node and one `connect()` per connection. */
export class Home {
  hostInfo = $state.raw<p.HostInfoPush>();
  readonly terminalSizes = new SvelteMap<string, p.PTYResize>();
  readonly me: Me;
  /** The connection, or undefined while the node cannot be reached: its groups are then shown
   *  from the rows held, read-only. */
  ctl = $state.raw<p.Ctl>();
  /** This tab dialled the node and has not yet heard whether it can be reached. */
  reaching = $state(false);
  /** The groups homed here that this person may read, as the node last listed them. */
  groups = $state.raw<Group[]>([]);
  /** The node's device id and name, and whether this person owns it: only then can a group be
   *  created here. */
  device = $state('');
  name = $state('');
  owner = $state(false);
  // The connection that is the home's now: the last one to come online, until it is gone.
  #link: Link | undefined;
  // The groups held that the node's last list does not have: one that moved here and is not
  // imported yet, and one that left the list, until the node has said where it went.
  #unlisted = new Map<string, 'arrives' | 'leaves'>();
  onmove?: (g: string, device: string) => void;
  /** Called after one or more groups were permanently deleted on this home. */
  ondeleted?: (ids: string[]) => void;
  /** Hears the groups whose home the node knows, from each `host.info` of it. */
  onhomes?: (known: p.HostInfoPush['homes']) => void;

  constructor(me: Me) {
    this.me = me;
  }

  /** A connection to the node that is about to be made. Only the last one to call `online`
   *  counts: what an earlier one still pushes is dropped, and its going leaves the home online. */
  connect(): Link {
    const link: Link = {
      push: (frame) => {
        if (this.#link === link) this.#push(frame);
      },
      online: (ctl, welcome) => {
        this.#link = link;
        this.reaching = false;
        this.ctl = ctl;
        this.device = welcome.device;
        this.name = welcome.name;
        this.owner = welcome.owner;
        this.#dropDeleted(welcome.deleted);
        this.#list(welcome.groups);
        this.#readAll(this.groups);
        if (welcome.deleted?.length) this.ondeleted?.(welcome.deleted);
      },
      offline: () => {
        if (this.#link !== link) return;
        this.#link = undefined;
        this.ctl = undefined;
      },
    };
    return link;
  }

  /** A push of the home's connection. A group new in a `groups` push, or gone from it, is read at
   *  once; rows for a group that is not held are dropped. */
  #push(frame: p.Push) {
    this.#hostPush(frame);
    if (frame.t === 'groups') {
      this.#dropDeleted(frame.deleted);
      this.#readAll(this.#list(frame.groups));
      if (frame.deleted?.length) this.ondeleted?.(frame.deleted);
    }
    this.#groupPush(frame);
  }

  #groupPush(frame: p.Push) {
    if (frame.t === 'rows') this.#find(frame.g)?.apply(frame.rows);
    if (frame.t === 'reset') this.#find(frame.g)?.reset();
    if (frame.t === 'live') this.#find(frame.g)?.onwork?.(frame);
  }

  #hostPush(frame: p.Push) {
    if (frame.t === 'host.info') {
      this.hostInfo = frame;
      this.onhomes?.(frame.homes);
    }
    if (frame.t === 'pty.resize') this.terminalSizes.set(`${frame.g}:${frame.ai}`, frame);
  }

  /** Sends a signed command and answers what the node answered (contracts/commands.md). `n` is
   *  its nonce: a command sent again with the same one has no second effect. */
  async command(fields: { t: string; g: string; [field: string]: unknown }, n = newId()) {
    const { t, g, ...rest } = fields;
    const env = await this.me.sign(JSON.stringify({ t, n, ts: Date.now(), g, ...rest }));
    const ctl = this.ctl;
    const answer = await (ctl ? ctl.request({ t: 'cmd', env }).catch(lost) : lost());
    if (ctl === this.ctl && answer.err) this.follow(g, answer.err);
    return answer;
  }

  follow(g: string, error: p.ErrorResponse['err']) {
    if (error.code === 'deleted') {
      this.#dropDeleted([g]);
      this.ondeleted?.([g]);
      return;
    }
    if (error.code === 'moved' && error.home && error.home !== this.device) {
      this.onmove?.(g, error.home);
    }
  }

  #dropDeleted(ids?: string[]) {
    if (!ids?.length) return;
    for (const g of ids) {
      this.#unlisted.delete(g);
      const group = this.#find(g);
      if (group) {
        group.reset();
        this.#drop(group);
      }
      leaveGroup(g);
    }
  }

  move(g: string, destination: Home) {
    const group = this.#find(g);
    if (!group) return;
    this.#drop(group);
    if (!destination.#find(g)) destination.#unlisted.set(g, 'arrives');
    destination.groups = [...destination.groups.filter((item) => item.g !== g), group];
    group.home = destination;
    if (destination.ctl) void group.sync(destination.ctl);
  }

  /** The node refused a read. A group that left its list is gone, unless it moved. */
  refused(group: Group, error: p.ErrorResponse['err']) {
    this.follow(group.g, error);
    if (this.#unlisted.get(group.g) === 'leaves') this.#drop(group);
  }

  /** The node answered a read: it holds the group, whatever its last list says. */
  answered(group: Group) {
    this.#unlisted.delete(group.g);
  }

  /** A group whose home is this node, by what another node knows: shown by its name until this
   *  node can be reached and lists it. A node that can be reached is asked where it went. */
  expect(g: string, name: string) {
    if (find(g)) return;
    const group = new Group(this, g);
    group.name = name;
    this.groups = [...this.groups, group];
    if (!this.ctl) return;
    this.#unlisted.set(g, 'leaves');
    void group.sync(this.ctl);
  }

  /** Makes this node the home of a new group, whose id is the command's nonce. Answers with that
   *  id and what the node said; the group itself arrives in a `groups` push. */
  async create(group: NewGroup) {
    const g = newId();
    return { g, answer: await this.command({ t: 'group', g, op: 'create', ...group }, g) };
  }

  #find(g: string) {
    return this.groups.find((group) => group.g === g);
  }

  /** Reads groups on the home's connection, which a frame of it or its `online` vouches for. */
  #readAll(groups: Group[]) {
    const ctl = this.ctl!;
    for (const group of groups) void group.sync(ctl);
  }

  #drop(group: Group) {
    this.groups = this.groups.filter((item) => item !== group);
  }

  /** Whether this node can be reached and has a group in its last list. */
  #lists(g: string) {
    return this.ctl && this.#find(g) && !this.#unlisted.has(g);
  }

  /** A group new in this node's list. One that another home still holds was moved or restored
   *  here from a copy (contracts/step-2/export.md sections 3 and 4), whose rows may be older, so
   *  it is read from the start. */
  #enter(g: string) {
    const group = find(g);
    if (!group) return new Group(this, g);
    group.home.#drop(group);
    group.home = this;
    group.cursor = 0;
    return group;
  }

  /** Replaces the list. A group listed before keeps its rows; one that another home within reach
   *  lists is left to that home. Returned are the groups to read: the new ones, and those that left
   *  the list, of which only the answer says whether they moved (contracts/step-2/export.md
   *  section 3). */
  #list(listed: p.Welcome['groups']) {
    const held = this.groups;
    const unread: Group[] = [];
    const own = listed.filter(({ g }) => !homes.some((home) => home !== this && home.#lists(g)));
    const next = own.map(({ g, name }) => {
      const group = this.#find(g) ?? this.#enter(g);
      if (this.#unlisted.delete(g) || !held.includes(group)) unread.push(group);
      group.name = name;
      return group;
    });
    const left = held.filter((group) => !next.includes(group));
    this.groups = [...next, ...left];
    return [...unread, ...left.filter(({ g }) => this.#leaves(g))];
  }

  /** Whether a group held but not listed is on its way out, not on its way in. */
  #leaves(g: string) {
    if (this.#unlisted.get(g) === 'arrives') return false;
    this.#unlisted.set(g, 'leaves');
    return true;
  }
}

/** Every node this browser connects to. */
export const homes: Home[] = $state([]);

/** The end of onboarding asks the group list to open the create-group dialog when it shows. */
export const creating = $state({ open: false });

/** Whether the create-group dialog was asked for since the group list last showed; clears it. */
export function takeCreate() {
  const asked = creating.open;
  creating.open = false;
  return asked;
}

/** Asking a group's member panel to open the add-AI dialog when its chat shows. */
export const addingAI = $state<{ g?: string }>({});

/** Whether the add-AI dialog was asked for on `g`; clears it when matching. */
export function takeAddAI(g: string): boolean {
  if (addingAI.g !== g) return false;
  addingAI.g = undefined;
  return true;
}

/** Every group this person may read, the one with the newest main-line message first. */
export const recent = () =>
  homes.flatMap((home) => home.groups).sort((a, b) => b.latest - a.latest);

/** A group by id. */
export const find = (g: string | undefined) =>
  homes.flatMap((home) => home.groups).find((group) => group.g === g);
