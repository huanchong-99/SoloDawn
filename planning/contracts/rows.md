# Contract: rows

Rows are what a home pushes in `rows` and returns from `fetch`
(`contracts/datachannel.md`). The web client renders rows and nothing else.
Every row has:

| Field | Meaning |
| --- | --- |
| `r` | row type: `group`, `member`, `device`, `task`, `msg`, `note`; and the three of the board, `req`, `board`, `rev` (section 7) |
| `id` | unique within its type and group |
| `seq` | group sequence number at the row's last change |
| `gone` | optional: `true` on the marker of a row that was removed on purpose. A marker has `r`, `id`, `seq`, `gone` and nothing else. A client keeps it and shows nothing for it (`flows/sync.md` G) |

**Presence** follows `contracts/conventions.md` section 2.

Ids of members, tasks and messages are random ids unless stated.

## 1. `group`

```json
{"r":"group","id":"Qm1…","seq":812,"name":"Website",
 "home":"<device id>","secretary":"<member id>",
 "pass":90,"pass_foundation":70,
 "limits":{"rounds":10,"wakes_per_hour":20,"turn_minutes":60,"failures":3,
           "review_rounds":5,"ask_depth":4,"ask_wait_s":45,"approval_wait_s":600,
           "idle_notice_minutes":30},
 "paused":null,"created":1763500000000}
```

| Field | Values |
| --- | --- |
| `paused` | `{"by":"<member id>","at":<time>}` after an emergency stop, or `null` |

Optional:

| Field | Present |
| --- | --- |
| `secretary` | while the group has one |
| `reqs` | once a requirement was created: the last requirement number given out (`contracts/board.md` 2.7) |
| `repo` | while the group has a shared repository declared: one line of text, at most 300 characters, which the platform stores and never uses (R-174, `contracts/board.md` section 10) |
| `secretary_effort` | while the group has one set: the thinking level the secretary coordinates the group with, as its CLI names it, within the bounds of a member's `effort`. Without it the secretary uses its own member row's `effort` for everything (`contracts/step-3/profiles.md` section 10) |

`reqs`, `repo` and `secretary_effort` follow `created` on the wire, in this
order. `row-group-effort.json` is a group row with all three.

There is one kind of group (R-10): the row names no kind, no branch, no
forge and no check command. A group with people and no AI is an ordinary
group.

## 2. `member`

Person:

```json
{"r":"member","id":"m1…","seq":3,"g":"Qm1…","kind":"human","user":"<user id>",
 "name":"owner","role":"owner","online":true,"last_seen":1763600000000}
```

AI:

```json
{"r":"member","id":"m7…","seq":790,"g":"Qm1…","kind":"ai","user":"<owner's user id>",
 "name":"Claude Code","cli":"claude","host":"<device id>","host_name":"workstation",
 "workspace":"/home/dev/website",
 "secretary":false,"account":"personal","allow":[],"approvers":["<user id>"],
 "state":"working","task":"<task id>","since":1763599000000,"path":"direct",
 "usage":{"window_pct":62,"window_resets":1763611200000,"day_cap_pct":80,
          "turns_today":14},
 "last_seen":1763600000000}
```

| Field | Values |
| --- | --- |
| `role` | `owner`, `admin`, `member` (people) |
| `cli` | `claude`, `codex`; more in step 3, among them `external`: an agent the node does not start, whose row may also have `tool` (`contracts/step-3/external.md` section 1) |
| `workspace` | the folder on `host` that every session of this AI in this group runs in (R-11): an absolute path, as the host resolved it when the AI was added, symbolic links resolved. Set by `member add_ai` and never changed afterwards: to move an AI to another folder its owner removes it and adds it again. Every member of the group reads it. One AI member has one workspace; two members may have the same one (`contracts/local.md` section 7) |
| `account` | `personal`, `team`, `api_key` (R-50) |
| `allow` | user ids that may direct an `api_key` AI without confirmation (step 2, R-53); kept with no effect on `personal` and `team` |
| `approvers` | user ids that may decide its approvals: the owner, plus delegates |
| `state` | `working`, `waiting`, `dormant`, `takeover`, `paused`, `limited`, `offline` |
| `path` | path between the AI's host and the home: `local` (same node), `direct`, `relay`, or `""` before a pair is selected (`flows/connect.md` step 8) |
| `usage` | what the CLI reports; for an external AI, what the agent itself reported. Always an object; `{}` when nothing was reported |

Optional, AI only: `task` (absent when its state names no task); every key
of `usage`: `window`, `window_pct`, `window_resets`, `day_cap_pct`,
`spend_today`, `spend_cap`, `turns_today`. `window` is `"5h"` or `"week"`
when known, omitted otherwise. A person's row has one optional field,
`acct`, below. `follow`,
`true` while the four profile fields follow the defaults of the AI's CLI on
its host, absent when the group has its own (`contracts/step-3/profiles.md`
section 1a).

Optional, person only: `acct`, what that person shows of their account
(`contracts/account.md`), there once the person's own device sent it
(`contracts/step-2/people.md` 2.8):

```json
"acct":{"provider":"github","handle":"kai-dev","avatar":"data:image/jpeg;base64,…"}
```

| Field | Values |
| --- | --- |
| `acct.provider` | `google` or `github` |
| `acct.handle` | optional: the login at GitHub, without `@`. A Google account has none here: its address is not shown to a group |
| `acct.avatar` | optional: a 64 by 64 image as a data URI, `data:image/png;base64,…` or `data:image/jpeg;base64,…`, at most 4,096 characters, so that the row stays well within its size. A client shows an image only in this form, and never loads one from an address in a row |

The home stores `acct` as the person's device signed it and verifies no
account. The name a person has in a group is still `name`, chosen per
group; `acct` adds a mark beside it. A row without `acct` is drawn with the
initial of `name`.

`state` and `task` describe the AI in this group as a whole, derived by the
host as `sessions.md` section 3 says. `since` is the home time at which the
AI entered its current `state`: set when the AI joins, when `member status`
changes `state`, and when a closed host connection sets `state = offline`
and clears `task`. `last_seen` on an AI member row is set when the AI joins
and on each accepted `member status`.

Optional, AI only: `offers`, what the AI's CLI lists on its host, there
once the host reported it (`contracts/commands.md` 1.9) and while that list
is not empty. It follows `follow` on the wire. `row-member-ai-offers.json`:

```json
"offers":[{"model":"gpt-5.4","name":"GPT-5.4","efforts":["low","medium","high"]},
          {"model":"gpt-5.4-mini","name":"GPT-5.4 mini","efforts":[]}]
```

| Field | Values |
| --- | --- |
| `offers` | at most 24 entries, in the CLI's order; every field of an entry is always present |
| `offers[].model` | the model's id as the CLI names it: what `model` of a member, of a brief's task and of a task row holds |
| `offers[].name` | the name the CLI shows for it, at most 100 Unicode code points |
| `offers[].efforts` | the thinking levels that model takes, at most 8, `[]` when it has none |

It is the `models` of that CLI in its host's `host.info`
(`contracts/step-3/drivers.md` section 10) without `fast` and `tier`. The
host cuts it to the three limits of the table before it sends it, the
first 24 models, the first 8 levels of each and 100 code points of a name
(`contracts/commands.md` 1.9), so that no status is refused for a long
list. Only the owner's browser reads `host.info`; the row is how the
secretary and the other members' browsers learn what can be chosen for
that AI. The home stores it as the host sent it and compares nothing with
it. An external AI has none.

`[unverified]` Which usage figures each CLI exposes in structured mode.
Spikes S-2 and S-3 record them; the card shows what exists: the host sends
`window`, `window_pct` and `window_resets` from the CLI's latest rate-limit
event and `turns_today` from the local day's `usage` row (`{}` before either
is known). `day_cap_pct`, `spend_today` and `spend_cap` go with caps (the card shows spend only against its cap), which are
postponed after 1.0 with `settings.set`.

## 3. `device`

One row per accepted device-log entry of a person in the group.

```json
{"r":"device","id":"<user id>:3","seq":41,"user":"<user id>","ver":3,
 "op":"add","dev":"<device id>","kind":"node","name":"workstation",
 "env":{"p":"…","k":"…","s":"…"}}
```

Optional: `kind` and `name`, which an `add` entry has and a `revoke` entry
does not.

## 4. `task`

```json
{"r":"task","id":"t12…","seq":805,"g":"Qm1…","num":12,
 "title":"Node: report connection path changes",
 "origin":"brief","brief":"<msg id>",
 "state":"active","step":"review","report":"<msg id>",
 "assignee":"<member id>","reviewer":"<member id>",
 "foundation":false,"pass":90,"depends":[],
 "review":{"round":1,"failed":1,"score":86,"ok":false,"by":"<member id>","report":"<msg id>","at":1763598900000},
 "wait":null,"failures":0,
 "thread":{"count":7,"rounds":3,
           "last":{"by":"<member id>","kind":"progress","text":"Adding the event after switch-back","ts":1763599000000}},
 "stats":{"started":1763595000000,"ended":null},
 "created":1763595000000}
```

| Field | Values |
| --- | --- |
| `num` | per-group counter, shown as `T-12` |
| `origin` | `brief` (from a confirmed brief), `direct` (R-71), `added` (by the secretary, to a requirement: `contracts/task-machine.md` row 2b) |
| `state` | `queued`, `active`, `paused`, `failed`, `done`, `cancelled`. The last two are final |
| `step` | `work`, `review`. The card draws three positions: work, review, done (`contracts/task-machine.md` section 1) |
| `depends` | list of **task ids**: the tasks that must be done before this one starts. (In a brief the same relation is written as indexes, `depends`, and as ids of tasks that exist already, `after`; the home puts both here as ids when it creates the tasks.) An acceptance task stores none (`contracts/board.md` 7.4) |
| `wait` | `{"kind":…,"msg":"<msg id>","who":["<user id>"],"since":<time>}`, the latest reason the task is not moving, or `null` |
| `wait.kind` | while `queued`: `depends`, `busy` (the assignee's folder is in use by another task); while `active`: `approval`, `decision`, `secretary` (a decision card of the task is `asked`: the secretary has it first, `contracts/messages.md` 3.3), `reviewer`, and `confirm` (the role of an AI waits for its owner's card: `contracts/step-2/confirm.md` section 6); while `paused`: `manual`, `rounds`, `preempted` |
| `failures` | consecutive failures (R-63) |
| `review.failed` | failed reviews since the task was created or a person last resumed or reassigned it from `failed`; the stop of R-63 counts it (`contracts/task-machine.md` row 7) |
| `thread.rounds` | AI-to-AI exchanges since the last human message in the thread (R-60) |
| `thread.last.text` | a preview: at most the first 200 characters of that message's text. A long message is cut here, never refused because of it |
| `stats.started` | the time the task became active: when it was created, or, for a task created `queued`, when it was started (`contracts/task-machine.md` section 2, "Starting a queued task") |
| `stats.ended` | the time the task finished, or `null` |

Optional:

| Field | Present |
| --- | --- |
| `brief` | when `origin` is `brief`; when it is `added`: the newest confirmed brief of the task's requirement |
| `plan` | when `origin` is `direct` and the `plan` of `task start` is not empty: that plan; when it is `added`: the `plan` of `task add` |
| `report` | from the first submission: the id of the `report` message that is under review (`contracts/task-machine.md` row 5) |
| `reviewer` | once one is named |
| `asked` | while it names any: those of the assignee and the reviewer whose role in this task needs their owner's `confirm` card (`contracts/step-2/confirm.md` section 6) |
| `review` | after the first review; `review.failed` counts from 0 before it. `review.report` is the report that review was about |
| `thread.last` | when the thread has a message |
| `wait.msg`, `wait.who` | when the wait is about a card, and about people. A `secretary` wait has `msg` and no `who`: no person is asked yet (`row-task-asked.json`) |
| `wait.kept` | on a wait of a paused task (`manual`, `rounds`, `preempted`) that replaced a `reviewer` wait: that `kind`, restored when the pause ends (`contracts/task-machine.md` section 2) |
| `wait.by` | exactly on a wait of kind `manual`: the member id of whoever paused the task, the secretary or a person, written by the home from the sender of `task pause` (`contracts/task-machine.md` row 12). A wait that replaces it takes it away. The waits `rounds` and `preempted` have none: nobody chose them |
| `req` | when the task belongs to a requirement: its id. Absent for a task of General |
| `accept` | `true` on an acceptance task |
| `fixes` | on a rework task: the id of the task it reworks |
| `branch`, `commit` | once a report gave them: those of the task's latest report (`contracts/task-machine.md` row 5) |
| `model`, `effort` | when the task was given one: what the task's session of its assignee starts with in place of the member's own `model` and `effort` (`contracts/step-3/profiles.md` section 9). Never `""` |
| `check` | when the task was given one: how its reviewer checks the work, `read`, `test` or `browser` (`contracts/messages.md` 2.1) |

The last eight follow `created` on the wire, in this order; the examples
and rules of the first five are in `contracts/board.md` 2.7 and section 7.
The last three are written when the task is created and never change: from
its entry of the brief or, when the person changed them, from the `arg` of
the `confirm` (`contracts/commands.md` 1.4); for an added task, from its
`task add`. A direct task has none. `row-task-choice.json` is an added task
with `model` and `check`.

What the mock-up badges map to. A task shows one badge: the first row,
from the top, whose condition holds. This is the badge of the task card; on
the board a task is one entry of its requirement's section, in the group and
with the words of `contracts/board.md` 3.1.

| Badge | Condition |
| --- | --- |
| done | `state = done` |
| cancelled | `state = cancelled` |
| stopped after failures | `state = failed` |
| owner is operating directly | the assignee's member row has `state = takeover` and `task` = this task |
| paused | `state = paused`; for `wait.kind = manual` the card says who paused it: `<name> paused the task` (in Chinese `<name> 暂停了任务`), the name being that of the member `wait.by`, kept after that member has left |
| queued | `state = queued`; `wait.kind` says for what: another task (`depends`), or the folder (`busy`) |
| stuck after an AI's failed turn, naming the AI | `state = active`; the assignee or the reviewer is idle (member `state` `waiting` or `dormant`), and the last message of the task's thread that is by that AI, about it (a notice with that `ai`) or mentions it is `turn_interrupted` with `reason` `crash` or `timeout` (2026-11-29) |
| waiting for your approval / for someone's approval | `wait.kind = approval`, viewer in `wait.who` or not |
| waiting for your decision / for someone's decision | `wait.kind = decision`, viewer in `wait.who` or not |
| the secretary is looking at a question | `wait.kind = secretary` |
| waiting for a reviewer | `wait.kind = reviewer` |
| sent back by review | `state = active`, `review.ok = false` |
| in progress | `state = active` |

The "stuck" badge exists because no failed turn is tried again
(`flows/agent-turn.md` E) and a turn that fails while the CLI stays open
sends no `task fail`, so nothing else tells a person. The card of that AI
in the member list says the same in its state line, with the task's number
and what to do: mention the AI in the task's thread. Both end when a
message in the thread mentions that AI (it asks for the turn again, and a
turn that fails again writes a new notice) or is by that AI, and neither
shows while that AI's state is not `waiting` or `dormant`. The state is one
per group: while the AI works on another task the mark is gone, and it
comes back when the AI is idle. They read message rows, so the client
fetches the newest page of a thread whose last message is a notice when it
reads the group (`flows/sync.md` A); a mark whose notice has a later
message after it is missing after a reload until the thread is opened. A
failed turn in the main line has its notice there and no badge.

## 5. `msg`

```json
{"r":"msg","id":"Zk3…","seq":814,"pos":790,"g":"Qm1…","thread":"t12…","main":false,
 "by":"<member id>","kind":"progress","ts":1763599000000,
 "text":"Plan: add the event, emit on switch-back, write tests.",
 "mentions":[],"re":null,"body":{},"state":null,
 "env":{"p":"…","k":"…","s":"…"}}
```

| Field | Meaning |
| --- | --- |
| `pos` | the group sequence number when the message was created. It never changes. Messages are shown and paged in `pos` order; `seq` moves when a card's `state` changes and is only for sync |
| `thread` | task id, or `null` for a main-line message |
| `main` | `true` if it also appears in the main line (cards raised from a thread) |
| `by` | member id, or `"system"` for rows written by the home |
| `text` | plain text with Markdown code spans; `""` when the message is only a card. How long it can be is below |
| `mentions` | member ids |
| `re` | the message this one answers, or `null` |
| `body` | always an object, fixed after creation; its shape depends on `kind`, and it is `{}` for kinds without one. One exception: the home writes the secretary's word into a `decision` (`contracts/messages.md` 2.4) |
| `state` | the only mutable part, changed by `act` commands and by the home; `null` for a message that is not a card. A decided card keeps the signed `act` that decided it in `state.act` |
| `env` | the author's envelope |

Optional: `env`, absent on rows written by the home.

The kinds, the body of each, and the states of cards are in
`contracts/messages.md`.

**How long a message can be.** The limit is that of the row
(`contracts/conventions.md` section 4), and the row holds the text twice:
as `text`, and inside `env.p`, where it is escaped once more. Counted in
the row, an ASCII character costs 2 bytes, a line break 5, a quote or a
backslash 6, a Chinese character 6; the rest of the row takes about 0.8
KiB. That is about 7,700 characters of plain English, about 2,500 Chinese
characters, and 5.5 to 7 KiB of source code, less the more quotes it has
(2.5 KiB if it were nothing but quotes). A client estimates the row by
this rule and tells the writer before sending. Go's `encoding/json`
always writes U+2028 and U+2029 as six-byte escapes, also with HTML
escaping off, and a browser writes them as they are: an estimate made in
a browser undercounts those two characters, and the size the node
measures decides. This limit is `risks.md` K-22.

## 6. `note`

```json
{"r":"note","id":"n4…","seq":640,"pos":640,"g":"Qm1…","task":null,
 "text":"Path events use fields path, rtt_ms, since, limited.",
 "by":"<member id>","ts":1763590000000}
```

`task` is a task id or `null`. `pos` is the group sequence number when the
note was created, as on a message: notes are listed and paged in `pos`
order (`fetch` with `kind: note`). A context note has no optional field; style
presets and knowledge-base documents add optional `type` and `name`
(`contracts/step-3/knowledge.md` section 1).

Notes are the group's long-term memory (R-102). They are not part of
`sync`; a client reads them with `fetch`, and changes are pushed like any
row. The ledger of scored points is the set of `review` messages; it needs
no separate row. Notes and `review` messages are exempt from retention and
stay until a person deletes them (`forget` in `contracts/commands.md`).

## 7. `req`, `board`, `rev`

The rows of the group board. Their examples, field tables and rules are in
`contracts/board.md` section 2.

| `r` | One row is | State row | Optional fields |
| --- | --- | --- | --- |
| `req` | a requirement, the section of the board that holds everything done for one request; also the standing section General | yes | none |
| `board` | a written entry as it stands: a claim, an agreement, a blocked entry, a question or a decision | yes, while its requirement is not archived | `task`, `what`, `wait`, `veto`, `why`; inside `ok`, `card`; inside `veto`, `text` |
| `rev` | one stored version of an entry; its `id` is the entry's id, `:` and the version number | no: read with `fetch` | `what`, `wait`, `veto`, `why`; inside `ok`, `card`; inside `veto`, `text` |

All three have `g` and `pos`, the group sequence number when the row was
created. An entry is named `E-<pos>` and a requirement `REQ-<num>`.
