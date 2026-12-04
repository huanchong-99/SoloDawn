# Contract: the group board

One board per group, in a section per requirement: where the work of a
group is seen and acted on. This file holds the rows of the board, the
commands that write them, the rules the home applies, the design meeting,
what a requirement adds to the task machine, the tools, and what a turn
carries. Rules: R-170 to R-179 of `product-rules.md`; the decision and what
it reversed are in the
[record](../../docs/decisions/proposed/feature/2026-11-29-group-board.md).

It adds to the contracts of steps 1 to 3; each section names the file it
adds to, and that file shows the table that changes with a pointer here.
Presence follows `contracts/conventions.md` section 2. In an example, the
order of the fields is their order on the wire. Member names in examples
("Atlas", "Birch", "Cedar", "Secretary", "Alex", "Bob") are made up.

## 1. The board in one page

1. **One board per group, in sections.** A section is a **requirement**:
   one request of a person and everything done for it. A group also has one
   standing section, General, for tasks that belong to no requirement.
2. **Tasks are entries of the board.** Each section shows, in six groups,
   the tasks of the requirement and what members wrote: who has what, who
   waits for whom, what is submitted, what a review scored, what was sent
   back, what is done. A task is shown from its task row by one mapping
   (section 3); nothing is stored twice, and the task machine
   (`contracts/task-machine.md`) is not replaced. There is no other task
   view.
3. **Three row types**: `req` (a requirement and its state), `board` (a
   written entry as it stands) and `rev` (one stored version of an entry).
   `req` and `board` are state rows, as `task` is.
4. **Five kinds are written** by members: claim, agreement, blocked,
   question, decision. The sixth group, Done, is the platform's: a task
   that passed its review. The home checks the form of an entry and wakes
   an AI in six cases, each judged without reading text (R-2).
5. **The design meeting** is a card the secretary posts for every new
   requirement. The card has no default: the secretary recommends holding
   the meeting or going without, with its reason, and the requester starts
   it or skips it. Its outcome is one brief that also carries the
   interface agreements.
6. **The task machine keeps one assignee and one reviewer per task.** New:
   a task belongs to a requirement; it may come after any existing task;
   the secretary may add a task to a confirmed requirement; a requirement
   with several tasks ends with an acceptance task.
7. **A turn shows the board**: every task, review and meeting turn, and
   every turn of the secretary (section 9).

## 2. Rows (adds to `contracts/rows.md`)

### 2.1 Why rows

The home rules on entries (a collision of claims, "what a blocked entry
waited for is settled", the release of a stale claim), every host shows the
board in the turns of its sessions, and the browser draws tasks and entries in one view.
State rows are in the home's memory, on every host through its state sync
and in the browser from its first read, as task rows are. So an entry is a
row, not a message in a thread. The board reuses the store, the sequence
numbers, `sync`, `rows`, `fetch`, receipts, the size limits and the
outbound secret check.

### 2.2 `req`: a requirement, the board's section

`row-req.json`:

```json
{"r":"req","id":"Rq7…","seq":905,"pos":870,"g":"Qm1…","num":3,
 "title":"Show the connection path; warn when relayed",
 "stage":"working","requester":"<member id>",
 "cards":["<meeting card id>","<brief id>"],
 "meeting":null,
 "cost":[{"ai":"<member id>","meet":3,"work":14}],
 "cap":200,"over":false,
 "created":1763700000000,"archived":null}
```

`row-req-meeting.json`, while its first meeting runs:

```json
{"r":"req","id":"Rq8…","seq":960,"pos":955,"g":"Qm1…","num":4,
 "title":"Export as CSV",
 "stage":"meeting","requester":"<member id>",
 "cards":["<meeting card id>"],
 "meeting":{"card":"<meeting card id>","attendees":["<member id>","<member id>"],
            "round":1,"at":"<member id>","ready":[],"since":1763700300000},
 "cost":[{"ai":"<member id>","meet":1,"work":0}],
 "cap":200,"over":false,
 "created":1763700250000,"archived":null}
```

| Field | Values |
| --- | --- |
| `pos` | the group sequence number when the requirement was created; it never changes |
| `num` | per-group counter, shown as `REQ-3`; `0` for General. The counter is the optional field `reqs` of the group row (2.7) |
| `title` | 1 to 120 characters, one line |
| `stage` | `offered`, `meeting`, `planning`, `working`, `ready`, `accepting`, `accepted`, `archived`; General is always `open` (2.5) |
| `requester` | member id of the person the requirement is for; `""` for General |
| `cards` | ids of the messages the section pins, oldest first: its meeting cards and its briefs. The newest confirmed brief is "the plan" on top of the section |
| `meeting` | `null`, or the running meeting (6.3). `card` is the meeting card. `attendees` are the working AIs in the order they speak; the secretary speaks after them and is not listed. `round` counts from 1. `at` is whose turn it is, `since` when that turn began. `ready` lists who passed ready in this round |
| `cost` | one entry per AI woken for the requirement, with its `meet` and `work` wake-ups (section 12); `[]` at first |
| `cap` | wake-ups at which the requester is reminded; `0` for none; 200 when created |
| `over` | `true` once the reminder of the current `cap` was sent |
| `archived` | the time, or `null` |

No optional field.

- **General** has the group's id as its `id`, `num` 0, the title `General`,
  `requester` `""`, `cards` `[]`, `cap` 0 and the stage `open`. The home
  writes it with the first written entry that needs it. Tasks without `req`
  belong to it without a row.
- A requirement is created by the card of `offer_meeting` (6.1), and only by
  it. Its id follows from the nonce `n` of that command: the canonical
  spelling of the first 16 bytes of the SHA-256 of `SoloDawn req <n>`, as a
  task's id follows from its brief.

### 2.3 `board`: a written entry as it stands

`row-board-claim.json`:

```json
{"r":"board","id":"Bd4…","seq":930,"pos":812,"g":"Qm1…","req":"Rq7…",
 "kind":"claim","status":"open","rev":2,
 "text":"Emit a path event on every switch, also back to direct.",
 "by":"<member id>","ts":1763700100000,"ed":"<member id>","at":1763700200000,
 "refs":[],"to":[],"ok":null,
 "task":"<task id>","what":"internal/conn/switch.go"}
```

`row-board-claim-waiting.json`, a claim behind another claim:

```json
{"r":"board","id":"Bd5…","seq":934,"pos":934,"g":"Qm1…","req":"Rq7…",
 "kind":"claim","status":"waiting","rev":1,
 "text":"Read the path from the switch for the indicator.",
 "by":"<member id>","ts":1763700210000,"ed":"<member id>","at":1763700210000,
 "refs":[],"to":[],"ok":null,
 "task":"<task id>","what":"internal/conn/switch.go","wait":"Bd4…"}
```

`row-board-agreement.json`, approved by a person:

```json
{"r":"board","id":"Bd6…","seq":941,"pos":825,"g":"Qm1…","req":"Rq7…",
 "kind":"agreement","status":"open","rev":3,
 "text":"Path events use fields path, rtt_ms, since.",
 "by":"<member id>","ts":1763700120000,"ed":"<member id>","at":1763700400000,
 "refs":[],"to":["<member id>","<member id>"],
 "ok":{"by":"<member id>","at":1763700400000}}
```

`row-board-blocked.json`, closed by the home when what it waited for was
settled:

```json
{"r":"board","id":"Bd7…","seq":952,"pos":820,"g":"Qm1…","req":"Rq7…",
 "kind":"blocked","status":"closed","rev":2,
 "text":"Cannot wire the indicator before the event exists.",
 "by":"<member id>","ts":1763700110000,"ed":"system","at":1763700500000,
 "refs":["Bd4…","<task id>"],"to":[],"ok":null,
 "task":"<task id>","why":"unblocked"}
```

`row-board-question.json`:

```json
{"r":"board","id":"Bd8…","seq":936,"pos":822,"g":"Qm1…","req":"Rq7…",
 "kind":"question","status":"open","rev":1,
 "text":"Which fields does the path event carry?",
 "by":"<member id>","ts":1763700115000,"ed":"<member id>","at":1763700115000,
 "refs":[],"to":["<member id>"],"ok":null,
 "task":"<task id>"}
```

`row-board-decision.json`, written by an AI with a decided decision card:

```json
{"r":"board","id":"Bd9…","seq":945,"pos":830,"g":"Qm1…","req":"Rq7…",
 "kind":"decision","status":"open","rev":1,
 "text":"The relay notice goes under the top bar: it must be seen at once.",
 "by":"<member id>","ts":1763700130000,"ed":"<member id>","at":1763700130000,
 "refs":["Bd8…"],"to":[],
 "ok":{"by":"<member id>","at":1763700125000,"card":"<msg id>"}}
```

`row-board-vetoed.json`:

```json
{"r":"board","id":"Bda…","seq":948,"pos":832,"g":"Qm1…","req":"Rq7…",
 "kind":"decision","status":"vetoed","rev":2,
 "text":"The indicator hides on small screens.",
 "by":"<member id>","ts":1763700140000,"ed":"<member id>","at":1763700450000,
 "refs":[],"to":[],"ok":null,
 "veto":{"by":"<member id>","at":1763700450000,"text":"Too hidden"}}
```

| Field | Values |
| --- | --- |
| `pos` | the group sequence number when the entry was created; it never changes. An entry is named `E-<pos>` to AIs and people (`E-812`), so no counter is needed |
| `req` | the requirement it belongs to; the group's id for General |
| `kind` | `claim`, `agreement`, `blocked`, `question`, `decision`. It never changes |
| `status` | `open`; `waiting` (a claim behind another claim, 5.5); `closed`; `vetoed` |
| `rev` | the number of this version, from 1 |
| `text` | at most 600 bytes of UTF-8, and 1,200 for an agreement or a decision; at most 6 lines; not empty |
| `by`, `ts` | who wrote the entry first, and when |
| `ed`, `at` | who wrote this version, and when; `"system"` when the home did |
| `refs` | entry ids and task ids, at most 8. For `blocked`: what it waits for. For `agreement` and `decision`: the questions it answers. Else: what it is about |
| `to` | member ids of AIs, at most 8: who a question asks, whom an agreement or a decision binds. `[]` for a claim and a blocked entry |
| `ok` | `null`, or `{"by":"<member id>","at":<time>}`: the person who approved an agreement or a decision; with `card`, optional, when a decision card carried the approval |

Optional:

| Field | Present |
| --- | --- |
| `task` | when the entry belongs to a task: written in a task or review session |
| `what` | on a claim: what is claimed, 1 to 200 bytes, one line: a module name of the plan, or a path from the repository root |
| `wait` | on a claim with status `waiting`: the id of the claim that holds the part. When the part gets a new holder, the home writes each claim that still waits for it as a new version whose `wait` is that holder (`ed` `"system"`, no `why`), with no item and no notice |
| `veto` | while the status is `vetoed`: `{"by":"<member id>","at":<time>}`, with `text`, optional, when the person gave a reason (at most 300 bytes) |
| `why` | on a version in which the home closed the entry: `answered`, `unblocked`, `released`. A version the home writes to open a waiting claim (W5) or to point its `wait` at a new holder has no `why` |

The five written kinds:

| Kind | Says | Needs | Ends as |
| --- | --- | --- | --- |
| `claim` | "this part is mine now", finer than a task: a file, a module | `what` | `closed` by its author, or by the home (5.7) |
| `agreement` | an interface or a rule that parts share | — | stays; a change is a new version (5.4, W4) |
| `blocked` | "I cannot go on before these are settled", for what no task wait says | `refs`, at least one | `closed` by the home when all of them are settled |
| `question` | something open | — (`to` names who should answer) | `closed` by an agreement or a decision that names it |
| `decision` | a choice and its reason, and who made it | — | stays; binding for everyone only with `ok` (5.3) |

"Done" is not written. A task that passed its review is the done entry of
its part (3.1).

### 2.4 `rev`: one stored version

Every write of an entry writes two rows in one transaction: the entry as it
stands (`board`, with a new `seq`) and that version by itself.

`row-rev.json`:

```json
{"r":"rev","id":"Bd4…:2","seq":931,"pos":931,"g":"Qm1…","entry":"Bd4…","req":"Rq7…","n":2,
 "kind":"claim","status":"open","text":"…","by":"<member id>","ts":1763700200000,
 "refs":[],"to":[],"ok":null,"what":"internal/conn/switch.go"}
```

| Field | Values |
| --- | --- |
| `id` | the entry's id, `:` and the version number, as a `device` row is named (`contracts/rows.md` section 3) |
| `entry`, `req` | the entry and its requirement |
| `n` | the version number: the entry's `rev` when this version was written |
| `by`, `ts` | who wrote this version, and when: the entry's `ed` and `at` then |
| `kind`, `status`, `text`, `refs`, `to`, `ok` | as the entry had them in this version |

Optional: `what`, `wait`, `veto` and `why`, each as the entry had it in this
version. A version has no `task`: an entry's task never changes and is read
from the entry.

A `rev` row never changes and is no state row: a client reads the versions
of one entry with `fetch` when a person opens its history. "Show the
original" is version 1; "restore" is an ordinary write of that version's
text.

### 2.5 The stage of a requirement

Stored in the row, written only by the home:

| Stage | When |
| --- | --- |
| `offered` | the card of `offer_meeting` waits for the requester |
| `meeting` | the first meeting runs |
| `planning` | the meeting ended or was skipped, and no task exists yet |
| `working` | a task of the requirement that is no acceptance task is not final |
| `accepting` | every other task is final and an acceptance task is not final |
| `accepted` | an acceptance task is `done` |
| `ready` | every task is final and none of the two lines above holds |
| `archived` | archived (7.6) |

From `planning` on, the stage is one pure function of the requirement's
task rows: the first that holds of `working`, `accepting`, `accepted`,
`ready`, applied whenever a result changes one of those rows. A meeting
inside a requirement that already works (6.6) sets `meeting` and leaves the
stage. General has no stages.

### 2.6 Storage, sync and retention (adds to `contracts/storage.md`, `contracts/datachannel.md`)

- **Columns** of `row`: `final` is 1 for a `req` row whose `stage` is
  `archived`. `keep`, `thread`, `in_main` and `pending` stay 0 for the three
  types.
- **State rows.** The state rows of a group are `group`, `member`, `device`,
  `task`, `req`, and the `board` rows whose requirement is not archived.
  The home holds them in memory; `sync` with `state_only: true` carries
  them and no `rev` row.
- **A full reader gets `rev` rows too.** A browser reads with
  `state_only: false` (`web/src/lib/groups.svelte.ts:208`). Its first read
  holds the state rows, the pending cards and the newest page of the main
  line, so no `rev` row (`synCold`, `internal/home/sync.go:98-106`). But a
  later read from its cursor returns every row written since
  (`synDelta`, `sync.go:80-83`), and every live push carries every row of
  a result to a full reader (`rowFrames`, `internal/home/run_push.go:96-99`).
  So each write of an entry also pushes its `rev` row to every connected
  browser, and a read from a cursor can carry `rev` rows and the `board`
  rows of a requirement that was archived since. The home withholds
  neither. A client therefore accepts a `rev` row wherever rows arrive and
  need not keep it: the history of an entry is read with `fetch`.
- **Archiving rewrites no entry.** When a `req` row arrives archived, the
  home drops the requirement's entries from its memory. A host and a
  browser hold the archived `req` row and leave its entries out: those
  they hold, and those that arrive later for it. After a new read they get
  them with `fetch`.
- **`fetch`** gains two kinds.

  `fetch-board.json`, the entries of one requirement, archived or not, paged
  by `pos`, newest first:

  ```json
  {"t":"fetch","id":11,"g":"Qm1…","before":0,"limit":50,"kind":"board","req":"Rq7…"}
  ```

  `fetch-rev.json`, the versions of one entry, newest first:

  ```json
  {"t":"fetch","id":12,"g":"Qm1…","before":0,"limit":50,"kind":"rev","entry":"Bd4…"}
  ```

  `req` is there exactly with `kind: board`, `entry` exactly with
  `kind: rev`; else `bad_request`. The answer is the usual `fetched`.
- **Retention.** The `req`, `board` and `rev` rows of a requirement that is
  not archived are never deleted. Its task rows follow the rule of tasks
  (`contracts/storage.md` section 4): a finished task leaves
  `retention_days` after it finished unless an unfinished task depends on
  it, so a requirement that stays open longer than that loses its oldest
  finished tasks from its section and from the list of parts. An archived
  requirement leaves with its `board` and `rev` rows
  once it has been archived for `retention_days` (R-135); its `req` row
  leaves when no task names it. Of General, closed entries leave by their
  last change, with their versions. A message named in the `cards` of a
  requirement that is not archived is kept, as a brief with an unfinished
  task is (`contracts/storage.md` section 4). What must outlive an archive
  is written into the notes when it is archived (7.6, R-102).
- **Sizes.** An entry row is under 2.5 KiB. A requirement holds at most 200
  entries that are not closed and 1,000 in all (`limit` beyond), so a first
  read grows by at most about 0.5 MiB per open requirement, in `rows`
  frames of 60 KiB.

### 2.7 The group row and the task row (adds to `contracts/rows.md` sections 1 and 4)

The group row gains two optional fields, after `created`; a third,
`secretary_effort`, follows them since rc.16 (`contracts/rows.md` section
1, `contracts/step-3/profiles.md` section 10). `row-group-repo.json`:

```json
{"r":"group","id":"Qm1…","seq":940,"name":"Website",
 "home":"<device id>","secretary":"<member id>",
 "pass":90,"pass_foundation":70,
 "limits":{"rounds":10,"wakes_per_hour":20,"turn_minutes":60,"failures":3,
           "review_rounds":5,"ask_depth":4,"ask_wait_s":45,"approval_wait_s":600,
           "idle_notice_minutes":30},
 "paused":null,"created":1763500000000,
 "reqs":3,"repo":"git@example.com:team/website.git"}
```

| Field | Present |
| --- | --- |
| `reqs` | once a requirement was created: the last requirement number given out |
| `repo` | while the group has a shared repository declared (section 10): one line of text, at most 300 characters |

`limits` does not change.

The task row gains five optional fields, after `created` and in this order,
and one value of `origin`.

`row-task-req.json`, a done task of a requirement:

```json
{"r":"task","id":"t11…","seq":921,"g":"Qm1…","num":11,
 "title":"Proto: the path event",
 "origin":"brief","brief":"<msg id>",
 "state":"done","step":"review","report":"<msg id>",
 "assignee":"<member id>","reviewer":"<member id>",
 "foundation":false,"pass":90,"depends":[],
 "review":{"round":1,"failed":0,"score":94,"ok":true,"by":"<member id>","report":"<msg id>","at":1763700600000},
 "wait":null,"failures":0,
 "thread":{"count":5,"rounds":0,
           "last":{"by":"system","kind":"system","text":"","ts":1763700600000}},
 "stats":{"started":1763700050000,"ended":1763700600000},
 "created":1763700050000,
 "req":"Rq7…","branch":"t11-proto","commit":"9f2c1ab"}
```

`row-task-accept.json`, an acceptance task that waits for the other tasks:

```json
{"r":"task","id":"t15…","seq":915,"g":"Qm1…","num":15,
 "title":"Accept: the connection path, whole",
 "origin":"brief","brief":"<msg id>",
 "state":"queued","step":"work",
 "assignee":"<member id>","reviewer":"<member id>",
 "foundation":false,"pass":90,"depends":[],
 "wait":{"kind":"depends","since":1763700050000},"failures":0,
 "thread":{"count":0,"rounds":0},
 "stats":{"started":1763700050000,"ended":null},
 "created":1763700050000,
 "req":"Rq7…","accept":true}
```

`row-task-added.json`, a rework task the secretary added:

```json
{"r":"task","id":"t19…","seq":980,"g":"Qm1…","num":19,
 "title":"Fix the event order",
 "origin":"added","brief":"<msg id>","plan":"Order the path events by since.",
 "state":"active","step":"work",
 "assignee":"<member id>","reviewer":"<member id>",
 "foundation":false,"pass":90,"depends":[],
 "wait":null,"failures":0,
 "thread":{"count":0,"rounds":0},
 "stats":{"started":1763700900000,"ended":null},
 "created":1763700900000,
 "req":"Rq7…","fixes":"t12…"}
```

| Field | Present |
| --- | --- |
| `req` | when the task belongs to a requirement; absent for a task of General |
| `accept` | `true` on an acceptance task (7.4) |
| `fixes` | on a rework task: the task it reworks (7.5) |
| `branch`, `commit` | once a report gave them: those of the task's latest report (7.7) |

`origin` gains the value `added`: a task the secretary added to a
requirement (7.2). An added task has `brief`, the newest confirmed brief of
its requirement, and `plan`.

Since rc.16 three more optional fields follow `commit`: `model`, `effort`
and `check`, what the secretary or the person chose for the task (7.1,
7.2; `contracts/rows.md` section 4, with `row-task-choice.json`).

### 2.8 Protocol version and older data (adds to `contracts/datachannel.md` section 3)

**The protocol version is 5.** A `hello` with another `v` is answered
`version`, so a group works again when all its nodes and browsers are
updated. Two reasons made the step to 4 necessary, with the board:

- a browser of the release before refuses a `rows` frame that holds a row
  type it does not know: its row union is closed;
- a host of the release before cannot compose a turn from an item whose
  `why` it does not know, holds the batch and tries it again for good.

And two the step to 5, with the secretary's choices (rc.16):

- a browser of the release before refuses a `rows` frame that holds a
  decision card in the state `asked`: its card states are closed too, so
  the whole frame is lost and not only that card;
- a host of the release before starts a task with its member's own model
  and tells a reviewer no review method: the person's choice on the brief
  would be dropped without a word.

**No migration.** The new fields of the group row and the task row are
optional and no member of `limits` is added, so stored rows decode as they
are, and an export file of the release before is still accepted
(`contracts/step-2/export.md` section 5). The same holds for version 5:
every field it adds to a row, a body or a command is optional.

## 3. Tasks on the board

### 3.1 One mapping, used by every reader

The task machine writes everything the board shows of a task into the
**task row**: assignee and reviewer, `state`, `step`, `wait`, `depends`,
`review` and the fields of 2.7. Task rows are state rows. So a task is
shown as an entry of its requirement's section by this table, and nothing
is stored twice. A host (turn text, `board_read`) and the browser use the
same table and test it with the same cases.

A task is shown **once**, in the first group whose condition holds:

| # | Task row | Group | The entry says |
| --- | --- | --- | --- |
| 1 | `done` | **Done** (完成) | `passed <score> of <pass>`; an acceptance task: `REQ-<num> accepted`. Then, when the row has them, ` · ` and `branch <branch>`, `commit <commit>`, joined by `, ` |
| 2 | `cancelled` | Claims, under "Closed" | `cancelled`; an acceptance task that a failed review ended (`accept`, and `review.ok` false): `not passed, <score> of <pass>` |
| 3 | `queued`, wait `depends` | **Blocked** (卡住) | `waits for T-<num>`, naming the tasks of `depends` that are not `done`, lowest number first, joined by `, `; an acceptance task: `waits for the other tasks` |
| 4 | `queued`, wait `busy` | Blocked | `waits for the folder: T-<num> ("<assignee>")`, naming the started task that has the folder |
| 5 | `failed` | Blocked | `stopped; waits for a person` |
| 6 | `paused` | Blocked | wait `manual`: `paused by "<name>"`, the member `wait.by`; wait `rounds`: `paused after <limits.rounds> rounds`; wait `preempted`: `interrupted by its owner` |
| 7 | `active` with a wait | Blocked | wait `approval`, `decision` or `confirm` (`contracts/step-2/confirm.md` section 6): `waits for "<name>" (<kind>)`, naming the people of `wait.who` in its order, joined by `, `; wait `reviewer`: `waits for a reviewer` |
| 8 | `active`, step `review` | **Claims** (认领) | `submitted · in review by "<reviewer>"` |
| 9 | `active`, step `work`, last review not passed (`review.ok` false) | Claims | `sent back · <score> of <pass> · round <review.failed> of <limits.review_rounds>` |
| 10 | `active`, step `work` | Claims | `working` |

- Every task entry starts with `T-<num> "<title>" · "<assignee>", review
  "<reviewer>"`; a task without a reviewer has no `, review …` part. Names
  are the display names of the member rows.
- `<score>` is `review.score` and `<pass>` the task's `pass`.
- A task without `req` is shown in General. General is shown while it
  holds any entry or task row, finished ones included: a finished task stays
  in its group (Done, or Claims under "Closed") until retention removes it
  (2.6).
- A task row that the table cannot word (for example `paused`, wait
  `manual` without `by`) is shown as `T-<num> <title> · <state>`, without
  quotes or names: in Done for `done`, in Claims for `active` without a
  wait, else in Blocked.
- The owner's words for the six groups are 认领 (Claims), 约定 (Agreements),
  完成 (Done), 卡住 (Blocked), 待定问题 (Questions) and 决定 (Decisions).
- While the group is paused, the browser words a task of rows 8 to 10
  (`active`, no wait) `group paused` (群已暂停), in the same group; rows with
  a wait are unchanged. Hosts take no turns then, so only the browser shows it.

**Cases.** Both readers run these. Unless a case says otherwise the task is
T-12 "Node: report path changes" of REQ-3, assignee "Atlas", reviewer
"Birch", `pass` 90, in a group with `limits.rounds` 10 and
`limits.review_rounds` 5.

| Case | Task row | Group | Words |
| --- | --- | --- | --- |
| M1 | `done`, `review` score 94, ok | Done | `passed 94 of 90` |
| M2 | M1 with `branch` `t11-proto`, `commit` `9f2c1ab` | Done | `passed 94 of 90 · branch t11-proto, commit 9f2c1ab` |
| M3 | `done`, `accept` | Done | `REQ-3 accepted` |
| M4 | `cancelled`, no `review` | Claims, closed | `cancelled` |
| M5 | `cancelled`, `accept`, `review` score 62, not ok | Claims, closed | `not passed, 62 of 90` |
| M6 | `cancelled`, no `accept`, `review` score 62, not ok | Claims, closed | `cancelled` |
| M7 | `queued`, wait `depends`, `depends` T-9 (done), T-11 (active), T-10 (queued) | Blocked | `waits for T-10, T-11` |
| M8 | `queued`, wait `depends`, `accept` | Blocked | `waits for the other tasks` |
| M9 | `queued`, wait `busy`; T-9 of "Atlas" is active in the same folder | Blocked | `waits for the folder: T-9 ("Atlas")` |
| M10 | `failed` | Blocked | `stopped; waits for a person` |
| M11 | `paused`, wait `manual` with `by` = "Alex" | Blocked | `paused by "Alex"` |
| M12 | `paused`, wait `rounds` | Blocked | `paused after 10 rounds` |
| M13 | `paused`, wait `preempted` | Blocked | `interrupted by its owner` |
| M14 | `active`, wait `approval`, `who` = "Alex" | Blocked | `waits for "Alex" (approval)` |
| M15 | `active`, wait `decision`, `who` = "Alex", "Bob" | Blocked | `waits for "Alex", "Bob" (decision)` |
| M16 | `active`, wait `confirm`, `who` = "Bob" | Blocked | `waits for "Bob" (confirm)` |
| M17 | `active`, step `review`, wait `reviewer`, no reviewer | Blocked | `waits for a reviewer` |
| M18 | `active`, step `review`, wait `null` | Claims | `submitted · in review by "Birch"` |
| M19 | `active`, step `work`, `review` score 62, not ok, `failed` 2 | Claims | `sent back · 62 of 90 · round 2 of 5` |
| M20 | `active`, step `work`, no `review` | Claims | `working` |
| M21 | `active`, step `work`, `review` score 62, not ok, wait `approval`, `who` = "Alex" | Blocked | `waits for "Alex" (approval)` |
| M22 | M20 without `req` | Claims, in General | `working` |
| M23 | M20 without a reviewer | Claims | `working`, and the entry starts `T-12 "Node: report path changes" · "Atlas"` |

Cards that wait for a person are shown under **Decisions** (决定) as "waits
for Alex": the pending brief and meeting card of the requirement's `cards`,
and the pending decision, approval and confirm cards of its tasks. The
browser holds every pending card from its first read. A host does not hold
messages: for an AI, "who must decide" is the task line's `waits for
"Alex"` and the requirement's stage.

### 3.2 What the platform writes

Nothing new, except two fields. Every line of 3.1 is a task row the machine
writes, in the transaction of the command that caused it, pushed to every
host and browser of the group at once.

- A report carries `branch` and `commit`, and task-machine row 5 writes them
  into the task row (4.1, 7.7). With a shared repository both are required
  (section 10).
- A task's open claims are closed by the home when the task is final (5.7).

### 3.3 What people do there

- A task entry opens the task card: state, steps, the wait in words, the
  review verdict, reassign, pause, resume and cancel, and the thread with
  its composer. The thread is the task's conversation and its history: the
  task message, each report, each review with its remarks, the home's
  notices.
- The plan of a section mounts the brief card and the meeting card in place:
  confirm, send back, start, skip and stop work on the board.
- A decision, approval or confirm card of a task is mounted in its entry
  under Decisions, with its own buttons.

### 3.4 What leaves the chat

- The chat has no task strip above the main line.
- A `task` message in the main line is one line, `T-12 "title" · Atlas ·
  working`, with the task's state as it is now and a link to its entry on
  the board. It draws no card.
- The waiting bar stays: it is what needs the person now, across tasks, and
  each of its items leads to its card.
- A jump to an approval, decision or confirm card of a task, or to a task's
  thread (from the waiting bar, a reminder or a notification), opens the
  board at the card's requirement, opens the task's entry and then scrolls
  to the card. A jump to a plain message of the chat is as before.
- Briefs, meeting cards, decision, approval and confirm cards and summaries
  still appear in the main line (R-30); the same cards are mounted on the
  board.

### 3.5 What AIs read and do

- The section a turn carries has the task lines of 3.1 in the same groups
  as the written entries; later turns list the tasks whose line changed;
  the secretary's digest counts them (section 9). `board_read` returns them
  as entries (8.1).
- An AI moves a task with the tools it has: `submit_task`, `submit_review`,
  `start_task`, and for the secretary `set_task`, `add_task`. The board
  shows the result at once.
- An AI writes no `blocked` entry for what a task line already says.
- `list_tasks` and `read_thread` stay as they are: for the whole group, and
  for the full text of a report or a review, which a turn does not carry.

## 4. Wire

### 4.1 Home commands (adds to `contracts/commands.md` section 1)

Two new types, each with `op`: `board` and `req`.

**`board`**

| `op` | Fields | By | Effect |
| --- | --- | --- | --- |
| `put` | `id`, `req`, `kind`, `text`, `status` (`open` or `closed`), `refs`, `named`; optional `task`, `what`, `card` | a person, or an AI | creates the entry `id`, or writes a new version of it (5.1) |
| `ok` | `id` | a person | approves an agreement or a decision: `ok` is set; a veto of that person, or any veto when an admin sends it, is lifted (below) |
| `veto` | `id`, optional `text` | a person | `status` `vetoed`, `veto` set (5.4, W6). On an entry that is `vetoed` or `closed` already: `conflict` |

`ok` and `veto` each write a new version of the entry, in the person's
name. What `ok` does, by the entry:

| The entry | `ok` |
| --- | --- |
| an agreement or a decision, not vetoed | `ok` is set to the person |
| an agreement or a decision, vetoed | `ok` is set to the person. When the person is the vetoer or an admin, the veto is lifted as well; otherwise the entry stays `vetoed` |
| a claim, a blocked entry or a question, vetoed | by the vetoer or an admin: the veto is lifted and `ok` stays `null`, since these kinds are not approved. By anyone else: `forbidden` |
| a claim, a blocked entry or a question, not vetoed | `conflict`: nothing to approve and nothing to lift |
| a closed entry | `conflict` |

A lifted veto removes `veto` and sets the `status` to `open`. For a claim
whose `what` an open claim of another member holds by then, it is
`waiting` with `wait`, as for a new claim (5.5).

`board-put.json`:

```json
{"t":"board","n":"…","ts":1763700100000,"g":"Qm1…","as":"<member id>","op":"put",
 "id":"Bd4…","req":"Rq7…","kind":"claim",
 "text":"Emit a path event on every switch.",
 "status":"open","refs":[],"named":[],
 "task":"<task id>","what":"internal/conn/switch.go"}
```

`board-ok.json` and `board-veto.json`:

```json
{"t":"board","n":"…","ts":1763700400000,"g":"Qm1…","op":"ok","id":"Bd9…"}
{"t":"board","n":"…","ts":1763700450000,"g":"Qm1…","op":"veto","id":"Bda…","text":"Too hidden"}
```

- `id` of a `put` is a random id the sender chose for a new entry, or the id
  of the entry to change.
- `named`: member ids of AIs, the entry's `to` (2.3). The command does not
  call it `to`, because a payload's `to` is its receiving device
  (`contracts/envelope.md` section 3) and a list there fails the envelope's
  checks. The `board_put` tool keeps the argument `to`, and the host sends
  it as `named` (8.1).
- `card`, optional: the id of a decision card (5.1, check 8).
- No result field: the sender reads the entry row, which reaches it before
  the answer (`contracts/datachannel.md` section 5).

**`req`**

| `op` | Fields | By | Effect |
| --- | --- | --- | --- |
| `set` | `id`, any of `title`, `cap` | the requester, or an admin | row updated; a `cap` of 0 or above the wake-ups spent sets `over` false |
| `archive` | `id`, `keep` (entry ids, may be `[]`) | the secretary, the requester, or an admin | 7.6 |
| `pass` | `id`, `ready` | the AI whose turn it is in the running meeting | 6.3 |

`req-set.json`, `req-archive.json` and `req-pass.json`:

```json
{"t":"req","n":"…","ts":1763700700000,"g":"Qm1…","op":"set","id":"Rq7…","cap":300}
{"t":"req","n":"…","ts":1763701900000,"g":"Qm1…","as":"<member id>","op":"archive","id":"Rq7…","keep":["Bd6…"]}
{"t":"req","n":"…","ts":1763700350000,"g":"Qm1…","as":"<member id>","op":"pass","id":"Rq8…","ready":true}
```

`req set` with a `title` outside the rule of 2.2, or a `cap` below 0, is
`bad_request`; by anyone else than the requester or an admin, `forbidden`;
on an archived requirement or on General, `conflict`.

**`task add`**, a new `op` of `task`. By the secretary. Result: `num`.
Section 7.2.

`task-add.json`:

```json
{"t":"task","n":"…","ts":1763700900000,"g":"Qm1…","as":"<member id>","op":"add",
 "id":"t19…","req":"Rq7…","title":"Fix the event order",
 "plan":"Order the path events by since.",
 "assignee":"<member id>","reviewer":"<member id>",
 "after":[],"foundation":false,"fixes":"t12…"}
```

| Field | Values |
| --- | --- |
| `id` | the id of the new task, a random id |
| `req` | the requirement it is added to |
| `title`, `plan` | as in `task start` |
| `assignee`, `reviewer` | working AIs of the group that differ |
| `after` | task ids, may be `[]`: the tasks it comes after |
| `foundation` | as in a brief's entry |
| `accept` | optional, `true`: the task is an acceptance task (7.4) |
| `fixes` | optional: the task it reworks (7.5) |

**Changed commands**

| Command | Change |
| --- | --- |
| `post` kind `brief` | body gains optional `req`, optional `agreements`, and per task optional `after` and `accept` (4.2, 7.1) |
| `post` kind `meeting` | new kind, by the secretary (4.2, 6.1) |
| `act` | new actions on a meeting card: `start` (`arg`, optional: the attendees' member ids joined by `,`; absent for the card's own), `skip`, `stop`. By the requester or an admin (6.2) |
| `post` kind `report` | body gains optional `branch` and `commit` (7 to 40 hexadecimal characters) |
| `post` kind `review` | a signed item gains optional `task` (a task id): the part it faults (7.4) |
| `post` kind `summary` | with `thread` `null` and the signed body `{"req":"<id>"}` it is the summary of a requirement (4.2) |
| `group set` | optional `repo` (text, at most 300 characters; `""` removes it) |

`post-meeting.json`:

```json
{"t":"post","n":"…","ts":1763700250000,"g":"Qm1…","as":"<member id>",
 "kind":"meeting","thread":null,"main":false,"text":"",
 "mentions":["<member id>"],"re":null,
 "body":{"title":"Export as CSV",
         "topic":"Which columns, which encoding, where the button goes.",
         "attendees":["<member id>","<member id>"],"requester":"<member id>"}}
```

`post-report-branch.json`:

```json
{"t":"post","n":"…","ts":1763700580000,"g":"Qm1…","as":"<member id>",
 "kind":"report","thread":"<task id>","main":false,
 "text":"Path events are sent on every switch. Ran go test ./...: 42 passed.",
 "mentions":[],"re":null,
 "body":{"branch":"t12-path","commit":"9f2c1ab"}}
```

`act-start.json`, `act-skip.json` and `act-stop.json`:

```json
{"t":"act","n":"…","ts":1763700300000,"g":"Qm1…","msg":"<meeting card id>","action":"start","arg":"<member id>,<member id>"}
{"t":"act","n":"…","ts":1763700300000,"g":"Qm1…","msg":"<meeting card id>","action":"skip"}
{"t":"act","n":"…","ts":1763700800000,"g":"Qm1…","msg":"<meeting card id>","action":"stop"}
```

`group-set-repo.json`:

```json
{"t":"group","n":"…","ts":1763700000000,"g":"Qm1…","op":"set","repo":"git@example.com:team/website.git"}
```

### 4.2 Messages (adds to `contracts/messages.md`)

**The kind `meeting`.** One row for the table of section 1 of that file:
`meeting`, in the main line, signed by the secretary.

```json
{"req":"<requirement id>","title":"Show the connection path; warn when relayed",
 "topic":"Where the path is read, which event carries it, how the client learns of a change.",
 "attendees":["<member id>","<member id>"],"requester":"<member id>",
 "recommend":"start","reason":"Three parts share one event; settle its fields first."}
```

| Field | Value |
| --- | --- |
| `req` | the requirement the meeting is for |
| `title` | the requirement's title: for a new requirement, the title it is created with |
| `topic` | what the meeting has to settle |
| `attendees` | member ids of working AIs, 1 to 4, each once; the secretary always attends and is not listed |
| `requester` | member id of the person who is asked |
| `recommend` | optional: what the secretary recommends, `start` (hold the meeting) or `skip` (go without, straight to the brief). The values are the two actions the requester has |
| `reason` | optional, with `recommend` only: why, in one line of at most 200 Unicode code points, without `\r` or `\n` |

Signed: `title`, `topic`, `attendees`, `requester`, `recommend` and
`reason`, and `req` when the meeting is for an existing requirement. Added
by the home: `req` for a new one.

**No default (the owner's decision of 2026-12-03).** The card preselects
neither action. The secretary judges how large the request is and
recommends one of the two with its reason; the card marks that action as
recommended and shows the reason; the requester chooses. The home stores
`recommend` and `reason` and judges neither: it never starts or skips a
meeting because of them, and a card without them (one from before rc.16)
is shown with no recommendation. A `recommend` that is neither value, a
`reason` outside its bounds and a `reason` without `recommend` are
`bad_request`. `row-msg-meeting-recommend.json` and
`post-meeting-recommend.json` are a pending card with both and the command
behind it; the four state examples below have neither.

Its states (`row-msg-meeting-pending.json`, `-started.json`,
`-skipped.json`, `-ended.json`):

```json
{"status":"pending"}
{"status":"started","by":"<member id>","at":1763700300000,"act":{"p":"…","k":"…","s":"…"},
 "attendees":["<member id>","<member id>"]}
{"status":"skipped","by":"<member id>","at":1763700300000,"act":{"p":"…","k":"…","s":"…"}}
{"status":"ended","by":"<member id>","at":1763700300000,"act":{"p":"…","k":"…","s":"…"},
 "attendees":["<member id>","<member id>"],"end":"ready","rounds":2}
```

| `status` | Other keys |
| --- | --- |
| `pending` | none |
| `started` | `by`, `at`, `act`; `attendees`, the working AIs that attend |
| `skipped` | `by`, `at`, `act` |
| `ended` | what `started` held, and `end`: `ready`, `rounds` or `stopped`; `rounds`, how many ran |

A pending meeting card waits for a person like the other cards: for `sync`
(the `pending` column), for "Waiting for you" and for reminders. `push`
(`contracts/commands.md` 1.7) gains the value `meeting` in `on` and in
`kind`; `who` is the secretary, `title` the requirement's title.

**A brief of a requirement** (2.1 of that file). `row-msg-brief-req.json`
has this body:

```json
{"title":"Show the connection path; warn when relayed",
 "goal":"…","criteria":["Indicator follows a path change within 1 s"],
 "scope":{"in":["node events","web indicator"],"out":["the relay itself"]},
 "tasks":[{"title":"Node: report path changes","assignee":"<member id>",
           "reviewer":"<member id>","foundation":false,"depends":[],
           "after":["<task id>"]},
          {"title":"Web: indicator and notice","assignee":"<member id>",
           "reviewer":"<member id>","foundation":false,"depends":[0]},
          {"title":"Accept: the connection path, whole","assignee":"<member id>",
           "reviewer":"<member id>","foundation":false,"depends":[],
           "accept":true}],
 "pass":90,"requester":"<member id>","replaces":null,
 "req":"Rq7…",
 "agreements":[{"text":"Path events use fields path, rtt_ms, since, limited.","to":["<member id>"]},
               {"entry":"Bd6…"}]}
```

| Field | Value |
| --- | --- |
| `req` | optional: the requirement the brief belongs to |
| `agreements` | optional, with `req` only: a list, `[]` being as none, of items each `{"text":…,"to":[…]}` (the text of an agreement and the AIs it binds, `[]` or each once, within the limits of 2.3) or `{"entry":"<id>"}` (an entry of the section, kept as it stands) |
| `tasks[].after` | optional: task ids, at least one, of tasks that exist already and that this task comes after |
| `tasks[].accept` | optional, `true`: the entry is the acceptance task of the requirement |

All four are signed. The rules are in 7.1 and 7.4.

**A report** (2.7 of that file) has the body `{}` or
`{"branch":"t12-path","commit":"9f2c1ab"}`: both optional, signed. `branch`
is one line of text; `commit` is 7 to 40 hexadecimal characters, `a` to `f`
in either case, checked for its form only. The form is checked before the
sender and the state of task-machine row 5, as a body that does not decode
is; the shared-repository condition (section 10) after them.

**A review** (2.9 of that file): `items[].task`, optional and signed, is the
id of the task whose part the remark faults. It has a meaning in the review
of an acceptance task (7.4). `post-review-task.json`:

```json
{"t":"post","n":"…","ts":1763701500000,"g":"Qm1…","as":"<member id>",
 "kind":"review","thread":"<task id>","main":false,"text":"",
 "mentions":[],"re":null,
 "body":{"task":"<task id>","report":"<msg id>","score":60,
         "items":[{"text":"No event after switching back to direct","veto":false,
                   "file":"conn/switch.go","line":88,"task":"t12…"}]}}
```

In an item, `task` follows `line`.

**The summary of a requirement** (2.5 of that file).
`row-msg-summary-req.json` has `thread` `null`, `main` `true` and this body:

```json
{"req":"Rq7…","num":3,"title":"Show the connection path; warn when relayed",
 "tasks":4,"wakes":57,"minutes":212}
```

Signed: `req`. Added by the home, from the requirement's row and its task
rows: `num` and `title`; `tasks`, how many of its tasks are `done`;
`wakes`, the sum of its `cost`; `minutes`, the whole minutes from its
`created` to this message's `ts`. By the secretary; a `req` that names no
requirement of the group is `not_found`. The home checks nothing about the
requirement's stage.

`post-summary-req.json`, the command behind it:

```json
{"t":"post","n":"…","ts":1763701800000,"g":"Qm1…","as":"<member id>",
 "kind":"summary","thread":null,"main":true,
 "text":"The connection path is shown and a relayed path warns. Open the site and look at the top bar.",
 "mentions":[],"re":null,
 "body":{"req":"Rq7…"}}
```

**`system`** (2.11 of that file) gains the code `req_over`, in the main
line: `req`, `n` (the wake-ups spent) and `cap`, all always present; the
row mentions the requester. `row-msg-system-req_over.json` has the body:

```json
{"code":"req_over","req":"Rq7…","n":200,"cap":200}
```

`task_failed` gains the `reason` `accept_rounds` (7.4).

### 4.3 Inbox items (adds to `contracts/datachannel.md` section 6)

Two new values of `why`, and two optional fields of the plain item, `req`
and `entry`, after `detail`.

| `why` | For | `task` | `msg` | Other |
| --- | --- | --- | --- | --- |
| `board` | an AI | the entry's task when the recipient is its assignee or reviewer; else the recipient's oldest `active` or `paused` task of that requirement; else absent | — | `entry`, `req`, and `code`: `asked`, `answered`, `changed`, `unblocked`, `claim_free`, `vetoed` |
| `meet` | an attendee | — | the meeting card | `req` |

`item-board.json` and `item-meet.json`:

```json
{"item":4420,"ai":"<member id>","why":"board","task":"<task id>","code":"asked","req":"Rq7…","entry":"Bd8…"}
{"item":4421,"ai":"<member id>","why":"meet","msg":"<meeting card id>","req":"Rq8…"}
```

- The rows an item names are state rows, which the home pushes before the
  item: the host reads the entry and the requirement from the rows it
  holds. Nothing is copied into the frame.
- New `code`s of `notice`, all for the secretary. Each names its
  requirement in `req`; none has `detail`. Those of the board:

  | `code` | Case | `entry` | `task` | `msg` |
  | --- | --- | --- | --- | --- |
  | `meeting_ended` | a meeting ended (6.4) | — | — | the meeting card |
  | `claim_conflict` | a new claim waits behind another (5.5) | the waiting claim; its `wait` names the holder | the waiting claim's task, when it has one | — |
  | `claim_released` | the timer released a claim (5.7, cases 2 to 4) | the released claim | its task | — |
  | `board_stale` | an open blocked entry or question is 30 minutes old (5.7) | that entry | its task, when it has one | — |
  | `req_over` | the wake-ups of a requirement reached its cap (section 12) | — | — | the `system` message `req_over` |

  Those of the task machine, `req_ready`, `accept_failed` and
  `req_accepted`, are in `contracts/task-machine.md` section 5.
- Which session gets an item: `meet` goes to the group session; `board` goes
  like a `mention`, to the session of `task` when the AI has one, else to
  its group session.

## 5. The board's rules in the home

### 5.1 `board put`: checks, in this order

For a **new** entry (no `board` row has `id`):

1. `kind` is one of the five; `status` is `open`; `text` fits (2.3); `refs`
   and `named` have at most 8 members, each once: else `bad_request`, and the
   message names the limit and the size.
2. `req` is the group's id, or a requirement that is not archived: else
   `not_found`, or `conflict` for an archived one.
3. By kind: a claim has `what`; `blocked` has at least one of `refs`;
   `named` only on a question, an agreement or a decision: else
   `bad_request`.
4. Every member of `refs` is an entry the home holds or a task of the
   group, and every member of `named` an AI member: else `not_found`.
5. `task`, when sent, is a task whose assignee or reviewer is the writer:
   else `conflict`. A host sends it for a task or review session; a person
   sends none.
6. Every AI in `named` takes part (5.4): else `conflict`, and the message
   says to use `ask`.
7. The requirement has fewer than 200 entries that are not closed and
   fewer than 1,000 in all: else `limit`.
8. `card`, when sent by an AI on an agreement or a decision, is a decision
   card that a person decided: `ok` is then that person and that card. Any
   other `card` is `conflict`, and so is a card the secretary settled
   (`body.settled`, `contracts/messages.md` 3.3): its `by` is an AI, and
   only a person approves (R-172).

The entry's `to` is the command's `named`. A person's agreement or
decision is approved by its writer: `ok` is that person. A `blocked` entry
whose `refs` are all settled already is written and closed in the same
result (W1); the writer reads `closed` in the answer of its tool.

For a **change** (the row exists):

1. The entry is not `closed`: else `conflict`.
2. The writer may change it (5.2): else `forbidden`.
3. `kind`, `req`, `task` and `what` are those of the entry: else
   `bad_request`.
4. An AI changes an approved entry (`ok` not `null`) only with a `card` as
   in 8 above: else `forbidden`, and the message says to bring the change
   to a person with `request_decision`.
5. Something changes (text, status, `refs`, `named`): else `conflict`.
6. Checks 1 and 3 of a new entry, for what is sent; checks 4 and 6 for
   what the change adds only, the members of `refs` and `named` that the
   entry did not have. What an entry names already is not checked again,
   so an entry stays changeable after a named AI's task ended or a named
   entry left the home; W2 also wakes only who is added.

A person's change of an agreement or a decision sets `ok` to that person;
an AI's change with a card sets it to the card's decider.

The outbound secret check of the host reads `text` and `what` before
anything is sent (R-137).

### 5.2 Who may write what

| Who | New entry | Change text, `refs`, `to` | Close | Approve | Veto |
| --- | --- | --- | --- | --- | --- |
| the entry's author | yes | yes | yes | — | — |
| the owner of the AI that wrote it | — | yes | yes | yes | yes |
| an admin | yes | yes | yes | yes | yes |
| any other person | yes | no | no | yes | yes |
| the secretary | yes | no | yes, an entry that no person approved | — | — |
| any other AI | yes | no | no | — | — |

Everyone writes; a person changes what they or their AIs wrote; an admin
may change any entry; every person may approve and veto, and what that
means for an AI follows from whose word it is (section 11).

### 5.3 Approved, and who decided

- Every agreement and decision shows who wrote it and whether a person
  approved it: a turn says `approved by "Alex"` or `by "Atlas", not approved
  by a person`, and the browser shows the same.
- An entry gets `ok` in four ways: a person wrote or changed it; a person
  approved it (`board ok`); a confirmed brief carried it (7.1), which
  approves it in the name of whoever confirmed; or an AI wrote it with a
  decided decision card.
- What a person approved, no AI changes or closes without a person: check 4
  of a change.
- Which choices need a person is the AI's judgement, as R-22 says; its
  instructions say so. The platform reads no entry to tell (R-2).

### 5.4 The wake-ups

An AI **takes part** in a requirement when it is the secretary, or takes
part in a task of it that is not final, in the sense of
`contracts/step-2/confirm.md` section 2 (it is the assignee or the
reviewer, and an `assign` or `review` item of that task was queued for it).
In General: the secretary, and whoever takes part in a task without `req`
that is not final.

An entry or a task is **settled** when: the home holds no such entry; the
entry is `closed`; its kind is `decision`; the task is `done` or
`cancelled`.

The home queues an item `board` in exactly these cases:

| | When | For | `code` |
| --- | --- | --- | --- |
| W1 | a result leaves an open `blocked` entry with every member of its `refs` settled | its author; the home closes the entry in the same result (`why` `unblocked`) | `unblocked` |
| W2 | a question is created, or its `to` gains a member | each AI newly in `to` | `asked` |
| W3 | a result leaves an open question named in the `refs` of an open agreement or decision | the question's author; the home closes the question (`why` `answered`) | `answered` |
| W4 | the text of an agreement or a decision changes, or it is closed or vetoed | the AIs in its `to`; when `to` is empty, every AI that takes part in an `active` or `paused` task of the requirement | `changed` |
| W5 | a claim that others wait for is closed or vetoed | the author of the oldest waiting claim on that `what`, which becomes `open` | `claim_free` |
| W6 | a person vetoes an entry an AI wrote | that AI | `vetoed` |

Rules for all six:

- **Only an AI that takes part in the entry's requirement when the item
  would be queued.** This holds for every recipient: an author that no
  longer takes part (its task ended or went to another AI) is not woken,
  and what the home does to the rows (closing the entry, opening the
  waiting claim) happens all the same. Check 6 of 5.1 applies the same
  condition to `named` when an entry is written. In code, "takes part in a
  task" is `cfmInTask` (`internal/home/cmd_confirm.go`): the assignee once
  the task has started, and the reviewer only from the task's first
  submission on, and neither while the `confirm` card of that role waits
  for its owner (`contracts/step-2/confirm.md` section 6). So an assignee
  cannot ask its own reviewer on the board before it has submitted; `ask` is
  the way until then. This is the one statement of who a board item reaches;
  R-173, section 11 and `contracts/step-2/confirm.md` section 2 refer to it.
- Never the writer of the command; never a person. People read the board
  and are notified by what mentions them and by the cards that wait for
  them.
- **Never an attendee of the requirement's running meeting.** Its `meet`
  item carries the section; a meeting has no channel outside its turn order
  (6.3).
- Every item counts toward the recipient's `limits.wakes_per_hour` and is
  held by it, like any item. Items of a person's command are neither held
  nor counted (`contracts/commands.md` 1.3).
- No confirm card: the recipient takes part, so its owner gave their word
  for its role, and the item is information (section 11).
- A new agreement or decision wakes nobody, also when it names AIs: they
  read it in the changes of their next turn. A new entry that names nobody
  wakes nobody.
- **One item per AI per entry in a result.** When one result gives an AI
  two codes for the same entry, the AI gets one item, the first: `vetoed`
  (W6) before `changed` (W4), so the author of a vetoed agreement is not
  also told that it changed. Items of different entries are separate: the
  `claim_free` item of the claim that gets a part is never dropped for the
  claim that freed it.

The six are judged over the rows of a result, not inside `board put`: W1
also runs when a task becomes `done` or `cancelled`, W5 when a timer closes
a claim.

### 5.5 Claims

- A claim holds its `what` from the moment it is `open` until it is closed
  or vetoed. `what` is compared as written, after trimming, across every
  section of the group: two requirements that touch one file collide.
- A new claim on a `what` that an open claim of another member holds is
  stored with status `waiting` and `wait`; the writer reads `waiting` and
  the holder in its tool's answer; the secretary gets `notice`
  `claim_conflict`. First come, first served.
- When the holder's claim ends, W5 gives the part to the oldest waiting
  claim; the claims that still wait then name it in `wait` (2.3).

### 5.6 Rounds

The round counter of a task counts the board too; nothing new is stored
(R-60).

- A `board` command signed for an AI whose result queues a `board` item with
  a `task` steps that task as task-machine row 21 does: `thread.rounds`
  grows, and at `limits.rounds` the task is paused with wait `rounds`, the
  `system` message `rounds_limit` is written and the secretary is told.
- A person's `board` command on an entry of a requirement steps each task of
  that requirement whose `thread.rounds` is above 0 as row 22 does: the
  counter returns to 0 and a task paused by rounds continues.
- An item without a `task` is bounded by the hourly cap, as a call outside a
  thread is (R-114).

### 5.7 Timers

Two timers of the board, silent while the group is paused, as the
quiet-task timer is (task-machine row 23). The meeting's timer is 6.3.

**`claims`** releases a claim whose owner is not there. An open or waiting
claim with a `task` is closed by the home (`why` `released`) when one of
these holds:

1. its task is final, or its author is no longer that task's assignee or
   reviewer: at once, and without a notice;
2. its author's member row has been `offline` or `limited` for 30 minutes;
3. its task has been `paused` for 30 minutes, or is `failed`;
4. its task is `active` with no wait and has had no activity for twice
   `limits.idle_notice_minutes`: the secretary was told of the quiet task
   at the first (row 23) and nothing moved.

Cases 2 to 4 queue one `notice` `claim_released` for the secretary. W5
gives the part to who waits. A claim without a task (a person's, the
secretary's) is closed only by its author or an admin.

**Activity of a task** is the later of its last thread message and of what
its assignee wrote of an entry whose `task` is that task, as the entry's
row holds it: the time of the entry's current version when the assignee
wrote that version, else the time of its first version when the assignee
wrote that one (an entry that only names the task in `refs` does not
count). A version of the assignee that another member's or the home's
version followed is in the `rev` rows only and is not counted, so a task
can look quiet by that much sooner. Row 23 of the task machine uses
the same value: AIs talk on the board, so a thread alone would look quiet.

**`board_stale`** is the secretary's patrol. For an open `blocked` or
`question` entry whose current version is 30 minutes old: one `notice`
`board_stale` for the secretary, once per version, remembered in memory as
quiet periods are. The secretary asks first and brings it to a person when
nothing moves; the platform escalates nothing by itself.

## 6. The design meeting

### 6.1 The offer

For every new requirement, and for every addition to an earlier one, the
secretary calls `offer_meeting` (8.2) once it understands the request. That
is one command, `post` kind `meeting`:

- without `req` it creates the requirement (stage `offered`) and the card;
- with `req` it posts the card for a requirement that is not archived and
  has neither a pending meeting card nor a running meeting: else `not_found`
  for a requirement that does not exist, and `conflict`. A meeting for
  General is `conflict`: General is no requirement.

By the secretary: else `forbidden`. `attendees` outside the rule of 4.2 is
`bad_request`. The card is the question to the requester. It is pending
until they act.

The card carries the secretary's recommendation and its reason (4.2):
whether this request is worth a meeting. A request an AI can do in one go
gets `skip`; one whose parts must agree on something first gets `start`.
Which it is, is the secretary's judgement (R-2); what happens is the
requester's choice, and the secretary neither chooses for them nor leaves
the card out. A meeting that is held ends as soon as it can: when every
attendee is ready in the first round, it has one round (6.4).

### 6.2 Start or skip

| `act` | By | Effect |
| --- | --- | --- |
| `start` | the requester, or an admin | card `started` with the attendees of `arg`, or the card's own; `req.meeting` is set with `round` 1; stage `meeting` for a new requirement; the first turn is given (6.3) |
| `skip` | the same | card `skipped`; stage `planning` for a new requirement; item `confirmed` for the secretary with the card |
| `stop` | the same, on a started card | the meeting ends with `end` `stopped` (6.4) |

`arg` of `start` names 1 to 4 working AIs of the group, each once: else
`bad_request`. The defaults are the secretary's proposal in the card: two
working AIs on different CLIs; the home does not judge the choice. That
is the one default the card has, and it is about who attends: between
`start` and `skip` there is none (4.2). `start`
and `skip` on a card that is not pending, and `stop` on one that is not
started, are `conflict`; by anyone else than the requester or an admin,
`forbidden`.

**A colleague's AI.** For each attendee whose owner's word the starter does
not have (`contracts/step-2/confirm.md` section 2), `start` writes a
`direct` confirm card with the meeting card as its request. Such an
attendee gets a turn only while that card is `confirmed`; otherwise it is
passed over (6.3). Confirming the card queues nothing: the attendee joins at
its next turn in the order. The card expires when the meeting has ended.

### 6.3 Rounds

- A round gives each attendee one turn, one after another: the working AIs
  in the order of the card, then the secretary, who hosts. `meeting.at`
  names whose turn it is, `meeting.since` when it began.
- The `meet` item goes to the attendee's group session, which is read only
  by instruction (`contracts/drivers.md` section 4).
- The attendee writes entries into the requirement's section (agreement,
  decision, question) and ends its part with `meeting_pass` (`req pass`):
  `ready` `true` when it has nothing more to add. The home notes it in
  `meeting.ready` and gives the next attendee its turn. When the last
  attendee of a round has passed and the meeting goes on, `round` grows by 1
  and `ready` is emptied.
- An attendee is **passed over**, not ready, when its turn comes and its
  member row is `offline` or `limited`, or its confirm card (6.2) is not
  confirmed. The timer `meeting`, silent while the group is paused, passes
  over the attendee at `meeting.at` in two more cases, at each of its runs:
  its member row is `offline` or `limited` now, though it was not when its
  turn came; or it has not passed 15 minutes after its turn began.
- No `board` item reaches an attendee while the meeting runs (5.4). So a
  meeting wakes at most 3 rounds times 5 attendees: 15.
- A board write of a person in that section during the meeting empties
  `meeting.ready`.
- A `req pass` from another AI than `meeting.at`, or for a requirement
  without a running meeting, is `conflict`; from a person, `forbidden`.

### 6.4 The end

The meeting ends when the last attendee of a round has passed and every
attendee is in `meeting.ready` (`end` `ready`), or that round was the third
(`end` `rounds`), or a person stopped it (`end` `stopped`). The home then
sets the card `ended`, clears `req.meeting`, sets the stage `planning` for
a new requirement, and queues `notice` `meeting_ended` for the secretary.

### 6.5 The outcome

The secretary writes the outcome as **one brief** for that requirement:

| Part of the outcome | In the brief |
| --- | --- |
| module split | `tasks`: one task per module |
| who does which part | `assignee` and `reviewer` of each task |
| order | `depends` (tasks of this brief) and `after` (tasks that exist already) |
| interface agreements | `agreements` |
| acceptance criteria of the whole requirement | `criteria` |

The requester confirms it or sends it back, as any brief (R-23). On
confirmation, in one transaction: the tasks are created; each agreement
becomes an entry of kind `agreement` in the section, written in the name
of the brief's `by` and approved by whoever confirmed; an agreement given as
`{"entry":…}` approves that existing entry as it stands, in a version
written by whoever confirmed; the brief joins `req.cards`. No `board` item
is queued for these entries, and the entry limits of 2.6 are not checked
for them. The id of the entry of agreement `i` (from 0) follows from the
nonce `n` of the confirming `act`, as the ids of the brief's tasks do: the
canonical spelling of the first 16 bytes of the SHA-256 of `SoloDawn brief
agreement <n> <i>`.

One card, one confirmation.

### 6.6 A meeting for a blocker

When the whole acceptance has not passed or the direction is in doubt, the
secretary may call `offer_meeting` with `req`. The requester starts or
skips it as in 6.2. The stage does not change and the home pauses no task;
the secretary pauses what must wait (`set_task`). What the meeting changes
reaches the work as a brief for that requirement, which a person confirms,
or as a decision card.

## 7. A requirement in the task machine (adds to `contracts/task-machine.md`)

`contracts/task-machine.md` stays the one table of how a task row changes;
its rows 1, 2b, 5, 7 and 21 to 23 carry what this section says. Roles do
not change: **one assignee, one reviewer, never the same AI**. Confirming a
brief runs the same timers and events as before.

### 7.1 A brief in a requirement

- `body.req` names a requirement that is not archived (else `not_found`, or
  `conflict`). While its stage is `offered` or `meeting` the brief is
  refused with `conflict`. A brief for General is `conflict`: General is no
  requirement.
- **A brief without `req`** is the brief of step 1: its tasks have no `req`
  and are shown in General. It has neither `agreements` nor an `accept`
  entry (else `bad_request`).
- Every task of a brief with `req` gets that `req`.
- An agreement given as `{"entry":…}` names an open agreement or decision of
  that requirement, and the `to` of one given as text names AIs of the
  group: else `conflict`.
- `tasks[].after` names tasks of the group that are not `cancelled` (else
  `conflict`), and no acceptance task (else `bad_request`, as for `task add`
  in 7.2: an acceptance task waits for every other task of its
  requirement, so a task behind it would hold it for ever). The task row's
  `depends` holds the ids of `depends` and of `after`. No cycle can be written: an existing task cannot name a task that
  does not exist yet, and `depends` never changes.
- In row 1 an entry is blocked when it has a dependency in the brief, or a
  task of `after` that is not `done`; for an acceptance entry, 7.4.
- The shared-repository check of section 10 is made with the checks of the
  post and again on confirmation.
- **Model, level and review method** (rc.16). Each entry may carry `model`,
  `effort`, `check` and `why`, and the brief `lookup`
  (`contracts/messages.md` 2.1): the secretary chooses them task by task,
  from what each assignee's CLI lists (`offers`, `contracts/rows.md`
  section 2), after it read the models' notes online where it can. The
  person changes any of the first three on the card and confirms once;
  the choices travel in the `arg` of that `confirm`
  (`contracts/commands.md` 1.4) and the home writes them into the task
  rows (`contracts/task-machine.md` row 1). The home checks their form
  only. What a host does with them is in `contracts/step-3/profiles.md`
  section 9: the assignee's task session starts with the task's model and
  level, and the reviewer's turn names the review method. The reviewer
  runs on its own member's model and level: a brief names none for it.

### 7.2 Adding a task

Row **2b**, `task add`, by the secretary: a task of an existing requirement
with no new confirmation.

- Allowed when: the requirement is not archived and has a confirmed brief;
  assignee and reviewer are working AIs and differ; every task of `after`
  exists and is not `cancelled`; section 10 holds; and fewer than 3 tasks
  were added to the requirement since a person last confirmed a brief of
  it. Else `conflict`, or `limit` for the last, whose message says to post
  a brief. An acceptance task and a rework task are not counted: the
  acceptance rounds bound them.
- `req` names no requirement of the group: `not_found`.
- `after` names an acceptance task: `bad_request`. An acceptance task waits
  for every other task of its requirement (7.4), so a task behind it would
  hold it, and be held by it, for ever.
- The checks in their order: `accept` with a non-empty `after` (7.4); the
  requirement (`not_found`); archived or without a confirmed brief; the
  id; the roles; each task of `after`, an acceptance task before one that
  is missing or `cancelled`; 7.4 and 7.5; section 10; the limit. The first
  that fails is the answer.
- **The limit** counts the tasks with `origin` `added` whose `brief` is the
  newest confirmed brief of the requirement, `cancelled` ones included:
  the count is of additions, and a brief joins the requirement's `cards`
  when it is confirmed (row 1), so the newest confirmed one there is the
  last confirmation.
- The task: `origin` `added`, `brief` the newest confirmed brief of the
  requirement, `plan` as given, `req`, `pass` as a task of a brief gets it
  (the brief's `pass`, or `group.pass_foundation` for a `foundation` task),
  `depends` from `after`; then "Starting a queued task" judges it as row 1
  does. Its `task` message appears in the main line as every task's does.
- A role for another person's AI asks that AI's owner by a `direct` card
  with the brief as its request (`contracts/step-2/confirm.md` section 6).
- A person stops an added task with `task cancel`.
- **No confirmation, and a report** (the owner's decision of 2026-12-03).
  `task add` may carry `model`, `effort`, `check` and `why`, as an entry
  of a brief does; the task row gets the first three. In the transaction
  of a `task add` by the secretary the home also writes one message into
  the main line, the report of the added task: a `summary` whose body is
  `{"added":"<task id>","model":…,"effort":…,"why":…}`
  (`contracts/messages.md` 2.5). Its card says what was added, to whom,
  with which model and level, and why. Nobody is asked: the secretary
  reports as an employee does, and a person who disagrees cancels the
  task. The acceptance task that the home adds itself (7.4) has no
  report.

The secretary judges small from large (R-2): small goes here, large goes
into a brief for the same requirement, which the requester confirms. The
last step of a requirement is not fixed either: whether its work is
merged, handed over or left as it is depends on the project, and the
secretary arranges that step with `add_task` inside the requirement, so
that it is counted and shown there and not as a direct task in General.

### 7.3 Depending on any task

Covered by `after` in 7.1 and 7.2: a new task may wait for any task of the
group that is not `cancelled`. Retention keeps a finished task while an
unfinished one names it (`contracts/storage.md` section 4).

### 7.4 Whole acceptance

An **acceptance task** is a task with `accept` `true`. Its assignee brings
the parts of the requirement together and checks the whole; its reviewer
scores the whole against every criterion of the requirement. It is created
as the last entry of a brief or with `task add`.

- A requirement has at most one acceptance task that is not final: else
  `conflict`. In a brief, `accept` is on the last entry only, and that entry
  has neither `depends` nor `after`: else `bad_request`. A `task add` with
  `accept` has an empty `after`: else `bad_request`. No task of a brief or
  of `task add` comes after an acceptance task (7.1, 7.2).
- **It stores no `depends`.** It is blocked while another task of its
  requirement is neither `done` nor `cancelled`: that is how row 1, row 2b
  and "Starting a queued task" judge it. So a part that is cancelled, or
  added later, needs no bookkeeping, and a cancelled part cannot hold the
  acceptance for ever.
- **A part added once it has started.** When a confirmed brief (row 1)
  or `task add` (row 2b) adds a task to a requirement whose acceptance task
  is `active` or `paused`, that task would check the whole without the
  part: it ends `cancelled` with the effects of row 15, with no item, and
  in the same result a new acceptance task with its title, plan, roles and
  `pass` takes its place (`origin` `added`, `brief` the newest confirmed
  brief, its own `task` message), queued for the other tasks. A started
  task is never sent back to `queued` (row 11). A `failed` acceptance task
  waits for a person and is left as it is.
- Its first turn and its review turn differ from an ordinary task's
  (`contracts/drivers.md` section 3).
- **Passed** (row 7): `done`; the stage becomes `accepted`; the secretary's
  notice is `req_accepted` in place of `task_done`.
- **Not passed** (row 7, for this kind): the task ends. It becomes
  `cancelled` with the effects of row 15 (its cards expire, its queued
  items are retired, its folder is free, the queued tasks are looked at),
  its `review` keeps the score, and the secretary gets `notice`
  `accept_failed` with the review. No `reviewed` item: the fix belongs to
  the parts.
- **Not passed for the third time** in one requirement: row 14, `failed`,
  with `reason` `accept_rounds`, when before this review the requirement
  has two acceptance tasks whose latest review did not pass. Every
  acceptance task of the requirement is counted, this one too: a third
  acceptance that stopped and that an admin resumed counts its own earlier
  review, and stops again when it does not pass. Only a person resumes it
  (R-63).
- `stuck` (the forced question to a stronger AI,
  `contracts/step-3/profiles.md` section 4) is not counted for an
  acceptance task.

### 7.5 Rework of a part

"Reopen only that part" is a **rework task**: `task add` with `fixes`, the
task of the faulty part. A `done` task stays final, with everything that
follows from it.

- `fixes` names a `done` task of the same requirement: else `conflict`.
- Its `assign` item carries the newest failed acceptance review of the
  requirement as `msg`; its first turn lists the remarks that name the
  fixed task.
- After the rework tasks the secretary adds a new acceptance task (`task
  add` with `accept`). It waits for the rework by its own rule (7.4) and
  starts by itself.
- The reviewer of an acceptance names the part of each remark in `task`
  (4.2). Remarks without one fault the whole: the secretary then adds the
  new acceptance task alone, and says in its `plan` what its assignee has to
  fix.

### 7.6 Archive

`req archive`:

- By the secretary, the requester or an admin: else `forbidden`.
- Refused with `conflict` for an archived requirement and for General; and
  when a task of the requirement is not final, or one of its meeting cards
  is pending. Refused for the secretary, with
  `conflict`, when the requirement has two or more `done` tasks that are no
  acceptance tasks and no `done` acceptance task: the whole acceptance
  comes first. A person may archive without it.
- Effects: stage `archived`, `archived` set; for each entry of `keep` the
  home writes a context note with the entry's text, prefixed by the
  requirement (`REQ-3: …`), in the name of the sender, unless a live
  context note or an earlier entry of `keep` already has that text. `keep`
  names entries of that requirement: else `not_found`.
- Notes are what every new task is given (R-102): that is how decisions go
  into the project memory and come along from then on.
- A person adds a single entry to the notes at any time, with the `note`
  command.

### 7.7 What else changes in the table

| Row | Change |
| --- | --- |
| 5 | the report's `branch` and `commit` are written into the task row; with a shared repository a report without them is `bad_request` (section 10) |
| 7 | 7.4 for an acceptance task |
| 21, 22 | board commands step a task as posts in its thread do (5.6) |
| 23 | activity includes the assignee's board writes, as the entry rows hold them: the first and the current version (5.7) |
| section 5 | the new notice codes of 4.3 |

`req_ready` is queued for the secretary when a result takes a requirement's
stage from `working` to `ready`.

Claims are released by the timer `claims` (5.7), not by a row of that
table. The task machine does not read the board, except for activity in
row 23.

## 8. MCP tools (adds to `contracts/mcp-tools.md`)

Members are named by name, tasks `T-12`, requirements `REQ-3`, entries
`E-812`. An unknown name is `not_found` with the valid ones. Six new tools,
four changed. Rc.16 adds arguments to three of them (below) and one tool
of the secretary, `answer_decision` (`contracts/mcp-tools.md` section 2).

### 8.1 For every AI: `board_put`, `board_read`

| Tool | Arguments | Returns | Maps to |
| --- | --- | --- | --- |
| `board_put` | `kind` (for a new entry); `text`; `entry` (to change one); `status` = `open` (default) or `closed`; `what`; `refs` (`E-…`, `T-…`); `to` (names of AIs, sent as the command's `named`); `card` (the id of a decided decision card); `req` | `{"entry":"E-812","rev":1,"status":"open"}`; a claim that must wait: `{"entry":"E-813","rev":1,"status":"waiting","holder":"Birch"}`. Read from the entry row, which the host holds before the command's answer | `board put` |
| `board_read` | `req`; `closed` (default false); `entry` (one written entry with its versions) | `{"req":{"id":"REQ-3","title":…,"stage":…},"entries":[{"id","kind","status","text","by","at","task","what","refs","to","approved","review","branch","commit"}]}`: the written entries and the tasks as entries (3.1), in the order of the groups of a turn (`contracts/drivers.md` section 3). With `entry`: `{"entry":{…},"versions":[{"rev","by","at","status","text"}]}` | the rows the host holds; `fetch` kind `rev`; `fetch` kind `board` for an archived requirement |

- The order of `entries` is that of a turn: the groups Agreements,
  Decisions, Questions, Blocked, Claims, Done, and in a group the tasks
  before the written entries, tasks by `num` and entries by `pos`.
- A task entry has `id` `T-12`, `kind` `claim`, `blocked` or `done` by 3.1,
  `text` the line of 3.1 and `by` the assignee.
  - Its `status` is `closed` for a `cancelled` task (row 2 of 3.1) and
    `open` for every other, a `done` task included.
  - `closed: false` leaves out the written entries that are `closed` or
    `vetoed` and the cancelled tasks. Done tasks are always returned: they
    are the Done group.
  - `review`, once the task row has one, is `{"score","pass","round"}`:
    `review.score`, the task's `pass`, and `review.round`, the number of
    reviews posted so far. The `round <n> of <limit>` of a sent-back line
    is another counter, `review.failed` (3.1, row 9).
- `board_put` with neither `kind` nor `entry` is `bad_request`, and nothing
  is sent. A change sends the entry's own `kind`, `req`, `task` and `what`.
- `req` defaults to the requirement of the session's task. **In a group
  session it must be given**, as `read_thread` needs `task` there: the turn
  names it.
- The host sends the session's task as `task` for a task or review session.
- `approved` is the name of the person in `ok`, or absent.

### 8.2 For a meeting, and for the secretary

| Tool | Arguments | Returns | Maps to | Listed for |
| --- | --- | --- | --- | --- |
| `meeting_pass` | `req`; `ready` (boolean) | `{"ok":true}` | `req pass` | group sessions (the secretary's too), external |
| `offer_meeting` | `title` (for a new requirement); `topic`; `attendees` (names of working AIs, 1 to 4); `requester` (default as `propose_brief`); `req` (for a meeting inside a requirement); `recommend` (`start` or `skip`) and `reason` (one line), both required | `{"id":"…","req":"REQ-3"}`; the answer arrives later as a turn | `post` kind `meeting` | the secretary |
| `add_task` | `req`; `title`; `plan`; `assignee`; `reviewer`; `after`; `accept`; `fixes` (`T-…`); `foundation`; `model`; `effort`; `check` (`read`, `test` or `browser`); `why` (one line, required) | `{"task":"T-19"}` | `task add` | the secretary |
| `archive_requirement` | `req`; `keep` (list of `E-…`) | `{"ok":true}` | `req archive` | the secretary |

`offer_meeting` without `title` and without `req`, or with the secretary
among `attendees`, is `bad_request`, and nothing is sent. It sets `mentions`
to the requester. In `add_task`, `after` defaults to `[]` and `foundation`
and `accept` to `false`; the host sends `after` and `foundation` always,
and `accept` only when it is `true`.

The host sends `recommend` and `reason` of `offer_meeting`, and `model`,
`effort`, `check` and `why` of `add_task`, as given: an argument that was
not given, and one given as `""`, is left out of the command. It checks no
model and no level against a list; a `reason` or a `why` of more than one
line or of more than 200 code points is `bad_request`, and nothing is
sent.

### 8.3 Changed tools

| Tool | Change |
| --- | --- |
| `propose_brief` | adds `req`; `agreements`: list of `{text, to}` or `{entry}`; in each task `after` (list of `T-…`) and `accept` (boolean). Rc.16: in each task `model`, `effort`, `check` (`read`, `test` or `browser`) and `why` (one line); and `lookup`: `{online, date}`, `online` a boolean and `date` the day the secretary read the models' notes, `YYYY-MM-DD`, by default today. The host sends `lookup.at` as that day's 00:00 UTC, or as the command's `ts` when no `date` was given, and leaves `at` out when `online` is `false`; a `date` of another form, or one given with `online` `false`, is `bad_request` |
| `submit_task` | adds `branch` and `commit`; with a shared repository the host refuses a call without them with `bad_request` before it sends |
| `submit_review` | each item gains optional `task` (`T-…`) |
| `post` | kind `summary` takes `req` in place of `task` (the secretary) |

### 8.4 Which session lists what

In `internal/proto/testdata/tools.json` (`contracts/mcp-tools.md` section
5):

| Session | New tools |
| --- | --- |
| `secretary` | `board_put`, `board_read`, `meeting_pass`, `offer_meeting`, `add_task`, `archive_requirement`; and since rc.16 `answer_decision`, with the tools of the secretary alone, after `set_task` |
| `group` | `board_put`, `board_read`, `meeting_pass` |
| `task` | `board_put`, `board_read` |
| `review` | `board_put`, `board_read` |
| `external` | `board_put`, `board_read`, `meeting_pass` |

## 9. Turn context (adds to `contracts/drivers.md` section 3)

The host composes everything from the rows it holds; it sends no request
for the board. The texts of a turn are in `contracts/drivers.md` section
3.1, the instructions in its section 4.

### 9.1 What a session has seen

The host keeps, in memory and per session and requirement: the highest
`seq` of a `board` row it has shown, and the line of 3.1 it last showed for
each task. A session that has neither (its first turn, a replaced session,
the first turn after the node restarted) gets the **section**; every other
turn gets the **changes**. Both are noted when the turn is written to the
session.

### 9.2 What each kind of session sees

| Session | First turn | Later turns | Items |
| --- | --- | --- | --- |
| task | section of its requirement, 6,144 bytes (acceptance: 8,192) | changes, 2,048 | `board` |
| review | approved agreements and decisions, the task's line, 4,096 (acceptance: 8,192) | changes, 2,048 | `board` |
| group, working AI | — | — | `meet` with the section, 8,192, then changes, 2,048; `board` |
| secretary | digest, 1,536 | digest, 1,536, and the changes of the item's requirement, 2,048 | all of the above, and the notices |
| external AI | as the kind of its run | as the kind of its run | the same |

The notes (8,192 bytes) and the preset are as before.

## 10. Across computers

**The rule (R-174).** When the assignees and reviewers of a requirement's
tasks that are not final are on more than one computer, the group must have
a shared repository declared.

- **Declared by a person.** An admin writes where the shared repository is
  into the group's details: one line of text, the group row's `repo`. The
  platform stores and shows it. It never clones, fetches or pushes it, and
  reads it for nothing but being there (R-137: the node runs no `git`).
- **Checked where work is given.** `post` kind `brief` and its
  confirmation, `task add` and `task assign` count the distinct `host` of
  the assignees and reviewers of the requirement's tasks that are not
  final, with those the command adds. More than one with no `repo` is
  `conflict`, and the message says: `this requirement would work on more
  than one computer and the group has no shared repository: an admin sets
  it in the group's details`. This check of computers is not made for a
  task without a requirement.
- **What "done" carries.** With `repo`, a submission needs `branch` and
  `commit`: the home answers `bad_request` to a report without them (row
  5). This holds for every task of a group that has `repo`, a task of
  General included. They are in the task row, so the done line on the board names them,
  and so does the list of parts an acceptance task is given. `commit` is
  checked for its form only.
- **What AIs are told.** The secretary's turn and each task's first turn
  carry the `Shared repository:` line; the instructions say to push to a
  branch of one's own, to start from the branches the done lines name, and
  not to merge part by part before the acceptance.
- **What is not checked.** That the remote exists, that a branch or a
  commit is there, that what was reviewed is what is merged (`risks.md`
  K-29, K-30). An AI that cannot get a part says so as a question or a
  `blocked` entry, and the patrol brings the secretary to it.

A group on one computer needs nothing.

## 11. Several people

The rules R-51 to R-53 and R-115 are applied to the board; none is added.

1. **An entry is information.** The board takes the place of the thread for
   coordination, so it follows the thread's rule (R-52;
   `contracts/step-2/labels.md` section 3): only what the AI's own owner
   wrote or approved is an instruction. What another AI wrote, and what
   another person wrote or approved, also one the owner listed, is
   information.
2. **Changing an AI's direction still needs its owner.** A colleague's veto
   or approval is shown to everyone and reaches the AI as information; the
   AI says in its thread that it needs its owner.
3. **No new confirm card for board items.** Who a board wake-up reaches is
   settled in 5.4, and the owners of those AIs gave their word when the AI
   got its role. A question to an AI that takes no part is refused: `ask`
   is the way, with its card.
4. **People change their own.** A person changes and closes the entries they
   wrote and those of their own AIs; an admin any entry (5.2). Every person
   may veto and approve.
5. **A meeting with a colleague's AI** asks that AI's owner once, with the
   confirm card (6.2). **A role by `add_task`** for a colleague's AI asks
   its owner (7.2).

## 12. Cost

- **The unit is a wake-up**: one item the home queued for an AI. It is what
  the platform counts and limits, it is the same for every CLI, and it
  needs nothing from a host. A wake-up is normally one turn.
- **Counted when queued**, last on every result: each item with a `req`, or
  with a `task` that has one, or else whose `msg` is a card of a
  requirement (a meeting card or a brief with `req`, or a confirm card
  about one), adds 1 to that requirement's `cost` entry of its AI: `meet`
  for a `meet` item, `work` for every other. The secretary's notices count
  for the secretary, and so do its `confirmed` items of a skipped meeting
  and of a confirmed or revised brief. The mention of a request in the main
  line is queued before its requirement exists, and is General's. General is
  not a requirement and has no cost: an item whose `req` is the group's id,
  or whose task has no `req` and no card of one, is not counted.
- **Shown** in the section's head and in a table per AI, in the secretary's
  digest, and in the summary of a requirement (`wakes`).
- **The reminder.** When the sum reaches `cap` and `over` is false: `over`
  becomes true, the home writes `req_over` in the main line, which mentions
  the requester (R-34), and queues `notice` `req_over` for the secretary
  (that notice is counted). Nothing stops. The requester or an admin
  changes or removes the cap (`req set`). A new requirement has 200.
- Tokens and money are not shown: a CLI reports its own window and nothing
  per task.

## 13. Limits

What exists stays: 10 rounds in a thread (R-60), `wakes_per_hour` 20, a
turn of 60 minutes, 3 failures, 5 review rounds, depth 4, group pause and
"all offline" (R-64), which hold every timer and item of the board as they
hold everything else. **No member is added to `limits`.**

One value a person changes: the cost reminder of a requirement, `cap`, 200
when the requirement is created (`req set`).

Constants:

| | Value |
| --- | --- |
| rounds of a meeting | 3 |
| attendees of a meeting | 4 working AIs and the secretary |
| a meeting turn | 15 minutes, then passed over |
| a claim outlives an absent or paused owner | 30 minutes |
| a blocked entry or a question before the secretary is told | 30 minutes |
| acceptances of a requirement that end their task and rework parts | 2; the third stops for a person |
| tasks the secretary adds between two confirmations | 3 |
| text of an entry | 600 bytes; 1,200 for an agreement or a decision; 6 lines |
| `refs`, `to` | 8 each |
| entries of a requirement | 200 not closed, 1,000 in all |

Runaway paths and what bounds each:

| Path | Bound |
| --- | --- |
| questions and answers between AIs on the board | the task's 10 rounds (5.6); the hourly cap |
| a meeting | 15 turns; nothing outside its order (5.4) |
| a secretary that adds tasks | 3 per confirmation; rework and acceptance tasks by the acceptance rounds |
| the acceptance loop | the third failure stops for a person |
| claims released and claimed again | each release needs 30 minutes or the task's end |

## 14. Shapes to freeze (unit P)

Unit P freezes these in `internal/proto`, with golden files and the web
schema (`contracts/conventions.md` section 5). A golden file holds the
example this file gives under its name, with ids and envelopes written out.

| Shapes | Golden files |
| --- | --- |
| the three row types (2.2 to 2.4) | `row-req.json`, `row-req-meeting.json`, `row-board-claim.json`, `row-board-claim-waiting.json`, `row-board-agreement.json`, `row-board-blocked.json`, `row-board-question.json`, `row-board-decision.json`, `row-board-vetoed.json`, `row-rev.json` |
| the group row and the task row (2.7) | `row-group-repo.json`, `row-task-req.json`, `row-task-accept.json`, `row-task-added.json` |
| the messages (4.2) | `row-msg-meeting-pending.json`, `-started.json`, `-skipped.json`, `-ended.json`, `row-msg-brief-req.json`, `row-msg-summary-req.json`, `row-msg-system-req_over.json` |
| the commands (4.1, 4.2) | `board-put.json`, `board-ok.json`, `board-veto.json`, `req-set.json`, `req-archive.json`, `req-pass.json`, `task-add.json`, `post-meeting.json`, `post-report-branch.json`, `post-review-task.json`, `post-summary-req.json`, `act-start.json`, `act-skip.json`, `act-stop.json`, `group-set-repo.json` |
| the items (4.3) and the reads (2.6) | `item-board.json`, `item-meet.json`, `fetch-board.json`, `fetch-rev.json` |
| changed | `hello.json` and the `welcome` example with `v` 4; `tools.json` (8.4, and the arguments of 8.3); `wire.json` |

Stored rows of the release before still decode: `row-group.json`,
`row-task.json` and `group-set.json` do not change.

**Rc.16 (unit K-S)** freezes the secretary's shapes the same way. Every
golden file of the table above stays as it is, but `hello.json` and the
two `welcome` examples, which have `v` 5.

| Shapes | Golden files |
| --- | --- |
| the meeting card's recommendation (4.2) | `row-msg-meeting-recommend.json`, `post-meeting-recommend.json` |
| a brief with the secretary's choices, and the person's (`contracts/messages.md` 2.1, `contracts/commands.md` 1.4) | `row-msg-brief-choice.json`, `act-confirm-choice.json` |
| the task row with `model`, `effort`, `check`; the wait `secretary` (`contracts/rows.md` section 4) | `row-task-choice.json`, `row-task-asked.json` |
| an added task and its report (7.2) | `task-add-choice.json`, `row-msg-summary-added.json` |
| a decision through the secretary (`contracts/messages.md` 2.4, 3.3) | `row-msg-decision-asked.json`, `row-msg-decision-opinion.json`, `row-msg-decision-settled.json`, `act-settle.json`, `act-refer.json` |
| the secretary's thinking level (`contracts/step-3/profiles.md` section 10) | `row-group-effort.json`, `group-set-effort.json` |
| what a CLI lists (`contracts/rows.md` section 2, `contracts/commands.md` 1.9) | `row-member-ai-offers.json`, `member-status-offers.json` |
| changed | `hello.json`, `welcome.json`, `welcome-joining.json` with `v` 5; `wire.json` |

`tools.json` is not among them. The live tool lists of a host are held to
that file by the tests of the host, so it changes in the pull request that
registers the tools (unit S-HOST), from `contracts/mcp-tools.md` section 7.

## 15. Not verified, decided

Nothing here was run. `[unverified]`:

- that a model claims before it edits and reads the task lines instead of
  asking;
- that three rounds are enough for a real design question;
- the byte budgets of section 9 against real sections;
- the size of a first read with several large open requirements;
- that every CLI lists up to six more tools without a loss elsewhere.

Decided by the coordinator on 2026-11-29, under the owner's delegation of
that day (the record above has the reasons): one card after a meeting, the
brief with its agreements; whole acceptance by two AIs, as every task; an
archived section stays for the retention period and what is kept becomes
notes; the shared repository is one line a person declares, checked for
being there; cost in wake-ups with a reminder at 200 that a person changes
per requirement; an admin may change any entry; the secretary adds 3 tasks
between two confirmations; a requirement of one task has no acceptance;
meeting turns go one after another; the numbers of section 13 are
constants; `v` 4 and no migration; brief confirmation unchanged.

Decided by the owner on 2026-12-03 and written here for rc.16 (the
[record](../../docs/decisions/implemented/feature/2026-12-03-how-the-secretary-decides.md)
has his words): the meeting card has no default and carries the
secretary's recommendation; the secretary chooses model, level and review
method per task and the person confirms once; what the secretary adds
needs no confirmation and is reported; the last step of a requirement is
not fixed. Decided by the coordinator under his delegation: `v` 5; the
shape of each field; that the home checks the form of a choice and not
whether a CLI lists it.

Defined in this file, where the design left a detail open: `round <n> of
<limit>` of a sent-back task line is `review.failed` of
`limits.review_rounds`, the counter that the limit bounds; `tasks` and
`minutes` of a requirement's summary (4.2); what `ok` does to each kind of
entry (4.1); the fields of the board's notices (4.3); a board item reaches
only an AI that takes part when it would be queued (5.4); new optional
fields follow the fields a shape already had.

Not built: a spatial canvas or a graph of entries; several assignees on one
task; reopening a done task; a "done" entry an AI writes for a piece inside
a task; tokens or money per requirement, and a hard stop at the cap; a
check that the repository, a branch or a commit exists; matching claims by
path prefix or pattern; search in archived boards; a second escalation by
the platform for a stale entry; group settings for the numbers of section
13; what a session has seen, across a restart of the node.
