# Contract: message kinds, bodies and card states

A message is a `msg` row (`contracts/rows.md` section 5). Its `kind` selects
the shape of `body`, which never changes after creation, and of `state`,
which changes. Two other things change, both written by the home: the
secretary's word is added to the body of a `decision` (2.4), and the row of a
correction says in `fix` how far the AI is (2.12). Nothing that was signed
changes. Presence follows
`contracts/conventions.md` section 2: every field below is always present
unless marked optional. Section 5 of that file says which task freezes
these shapes.

## 1. Kinds

| `kind` | Where | Signed by | `body` | `state` |
| --- | --- | --- | --- | --- |
| `text` | main, thread; a correction: main, or thread + main | a person, or an AI | 2.12 | `null` |
| `progress` | thread | an AI | `{}` | `null` |
| `question` | main, thread | an AI | `{}` | `null` |
| `reply` | where its call is: thread, or main | an AI (`re` is the call) | `{}` | `null` |
| `brief` | main | the secretary | 2.1 | 3.1 |
| `meeting` | main | the secretary | `contracts/board.md` 4.2 | 3.5 |
| `task` | main | nobody: the home writes it | 2.2 | `null` |
| `approval` | main, or thread + main | an AI | 2.3 | 3.2 |
| `decision` | main, or thread + main | an AI | 2.4 | 3.3 |
| `summary` | thread + main; main alone for the summary of a requirement and for the report of an added task | the secretary; nobody for the report of an added task, which the home writes | 2.5 | `null` |
| `call` | thread, or main when the caller has no task | an AI | 2.6 | 3.4 |
| `report` | thread | an AI, the assignee | 2.7 | `null` |
| `handback` | thread, or main for a session without a task | an AI | 2.10 | `null` |
| `system` | main, thread | nobody: the home writes it | 2.11 | `null` |

A signed message reaches the home as a `post` command
(`contracts/commands.md` 1.3). "An AI" signs through its host
(`contracts/envelope.md` section 5): whatever the model gave to a tool, the
host completes the body before it signs. For each kind, section 2 says:

- **signed**: the fields that `body` holds in the `post`. An optional
  field may be missing there as in the row; the home answers `bad_request`
  to a `post` that lacks any other;
- **added by the home**: the fields the home adds when it writes the row. A
  `post` does not carry them, and the home does not read them if it does.

The home builds the row's `body` from the signed fields it has checked and
the fields it adds. The author's own bytes stay in `env`. A message the
home writes itself has no `post` behind it: its `by` is `"system"` and it
has no `env`.

An `approval` is posted by the AI's host on its own, when the CLI asks for
permission; no AI turn is spent on it. It is presented in the main line
under the secretary's name, and the host sets its `mentions` to the member
ids of the people in `body.approvers` (R-42).

## 2. Bodies

### 2.1 `brief`

```json
{"title":"Show the connection path; warn when relayed",
 "reason":"Two independent parts on different modules.",
 "goal":"…","criteria":["Indicator follows a path change within 1 s"],
 "scope":{"in":["node events","web indicator"],"out":["the relay itself"]},
 "tasks":[{"title":"Node: report path changes","assignee":"<member id>","depends":[]},
          {"title":"Web: indicator and notice","assignee":"<member id>","depends":[0]}],
 "requester":"<member id>","replaces":null,"req":"<req id>"}
```

| Field | Value |
| --- | --- |
| `reason` | one line of 1 to 200 Unicode code points, without `\r` or `\n`, saying why the request is split or not. Required on `post`; optional when decoding stored pre-upgrade rows (`contracts/storage.md` section 7) |
| `criteria` | list of strings, at least one |
| `scope` | `in` and `out`, both lists |
| `tasks` | at least one entry; every field of an entry is always present, except `after`, `model`, `effort` and `why` |
| `tasks[].depends` | list of **indexes** into `tasks`, each lower than the entry's own, so a cycle cannot be written |
| `tasks[].after` | optional: ids of tasks that exist already and that this task comes after |
| `tasks[].model`, `tasks[].effort` | optional: the model and the thinking level the secretary chose for this task, which the task's session of its assignee starts with in place of the member's own (`contracts/step-3/profiles.md` section 9). Text within the bounds of the member's `model` and `effort` (section 1 of that file), never `""` |
| `tasks[].why` | optional: the secretary's reason for the model and level, one line of at most 200 Unicode code points, without `\r` or `\n` |
| `lookup` | optional: `{"online":true,"at":<time>}` when the secretary read the models' notes online before it chose, `at` being the day it read them, as `contracts/board.md` 8.3 has the host send it (00:00 UTC of that day, or the post's `ts` when the secretary named no day); `{"online":false}` when it could not. `at` is there exactly when `online` is `true` |
| `req` | optional on `post`: the requirement the brief belongs to. When absent on `post`, the home finds or opens it (`contracts/board.md` 7.1) and writes its id into `body.req` |
| `agreements` | optional: the interface agreements of the requirement, each `{"text":…,"to":[…]}` or (when `req` was passed on `post`) `{"entry":"<id>"}` |
| `replaces` | id of the brief this one replaces, or `null` |

Each assignee is a working AI, not the secretary. Confirming the brief
creates exactly these tasks; the task rows then carry `depends` as task ids
(`contracts/rows.md` section 4), those of `after` among them. The example,
the limits and the rules of `req`, `agreements` and `after` are in
`contracts/board.md` 4.2, 6.5 and 7.1; the optional `preset` is in
`contracts/step-3/knowledge.md` section 4.

**The brief card** (R-23):

- The first line is computed by the client from `tasks`, never written by an
  AI: for one task, `Not split: goes straight to <AI>` (没拆，直接交给 <AI>);
  for several tasks assigned to one AI (`M = 1`), `Split into N tasks, 1 AI
  works on it` (拆成 N 个任务，1 个 AI 干); for several AIs (`M > 1`),
  `Split into N tasks, M AIs work on it` (拆成 N 个任务，M 个 AI 一起干),
  where M counts the distinct assignees.
- The second line is `reason`; a brief from before `reason` has none.
- Goal, criteria, scope and the task list are collapsed at first.
- Buttons of a pending card: confirm (`act confirm`); "Don't split" (不用拆)
  on a brief with several tasks or "Split it" (拆开做) on one with a single
  task; and ask for a change (`act revise` with the person's text). The
  second is an `act revise` with a fixed text in the client's language,
  "Don't split; make it one task." or "Split this into separate tasks.":
  no new command.
- A `superseded` card has no buttons and says that a newer brief replaced
  it.

**The secretary's choice.** `model`, `effort` and `why` of an entry, and
`lookup`, are what the secretary chose and how it came to it. Inside the
expanded task list the card shows them, and the person may change `model`
and `effort` of any task before confirming (`contracts/commands.md` 1.4).
The home checks their form, and a value outside the table is `bad_request`.
When the secretary posts the brief, a model or a level that is not among
the assignee's `offers` is `conflict`; what the person then chooses is not
compared (`contracts/step-3/profiles.md` section 9). A brief from before
these fields, and an entry the secretary chose nothing for, has none of
them.
`row-msg-brief-choice.json` is a confirmed brief with them; its entries read:

```json
{"title":"Report path changes","assignee":"<member id>","depends":[],
 "model":"gpt-5.4","effort":"high",
 "why":"Protocol work: the strong model fits."}
{"title":"Show the path","assignee":"<member id>","depends":[0],
 "model":"gpt-5.4-mini",
 "why":"A small view."}
```

and the body ends with `"lookup":{"online":true,"at":1763513600000}`. In an
entry the three follow `after`; `lookup` follows `agreements`.

Signed: every field; `req` when the `post` has it. Added by the home: `req`
when the `post` has none.

### 2.2 `task`

`{"task":"<task id>"}`. Written by the home when it creates the task. The
card is drawn from the task row.

### 2.3 `approval`

```json
{"task":"<task id>","ai":"<member id>","tool":"Bash",
 "command":"pnpm add -D @playwright/test\npnpm exec playwright install chromium",
 "why":"Criteria 1 and 3 must be timed in a real browser.",
 "category":"command","approvers":["<user id>"]}
```

| Field | Value |
| --- | --- |
| `task` | the task it is about, or `""` for a card in the main line (`thread` is then `null`) |
| `tool` | what the CLI names: Claude Code's tool (`Bash`, `Write`, …), or the type of Codex's item (`commandExecution`, `fileChange`) |
| `command` | the request as the CLI presented it (table below), or its beginning: at most 3 KiB as JSON text in the payload, cut at a character |
| `full` | optional: the size in bytes of the whole request, there when `command` holds only its beginning. The card then says that it shows a part, how long the whole is, and what `risks.md` K-21 recommends |
| `why` | optional: the justification the CLI attached; at most 256 bytes as JSON text, cut like `command` |
| `category` | `command`, `file`, `network`, `other`: the kind of request the CLI made, taken from the type of the request and never from the text of a command (C-10, `risks.md` Q-18). A display hint; it decides nothing |
| `approvers` | user ids, at least one |

The card's label is `category` plus `why`. The host fills the body from the
CLI's request (`contracts/drivers.md` 1.1 and 1.2); the first, second and
last two rows were seen in spikes S-2 and S-3:

| Request | `tool` | `category` | `command` | `why` |
| --- | --- | --- | --- | --- |
| Claude Code `approve`, `tool_name` `Bash` | `Bash` | `command` | `input.command` | `input.description` |
| the same with `Write`, `Edit`, `NotebookEdit`, `Read` | the tool name | `file` | `input` as JSON text | — |
| the same with `WebFetch`, `WebSearch` | the tool name | `network` | `input` as JSON text | — |
| the same with any other tool | the tool name | `other` | `input` as JSON text | — |
| Codex `item/commandExecution/requestApproval` | `commandExecution` | `command` | `command` | `reason` |
| Codex `item/fileChange/requestApproval` | `fileChange` | `file` | for each change of the item: `kind`, `path`, then its `diff` | `reason`, when it is not `null` |

Signed: every field. Added by the home: nothing.

A long request is shown in part and not refused: with these two limits the
card fits the row of a card (`contracts/conventions.md` section 4).
The owner's decision still covers the whole request, whose digest the host
recorded (`flows/approval.md` step 5). In the first version nobody can
read the rest of it (`risks.md` K-21).

### 2.4 `decision`

```json
{"task":"<task id>","question":"Where does the relay notice go?",
 "context":"Both are about the same work.",
 "options":[{"id":"A","label":"A line under the top bar","effect":"Most visible."},
            {"id":"B","label":"Only on the indicator","effect":"Quiet; easy to miss."}],
 "recommended":"B","to":["<user id>"]}
```

| Field | Value |
| --- | --- |
| `task` | optional: the task it is about |
| `context` | optional |
| `options` | list, empty when only free text is asked; every field of an option is always present |
| `recommended` | optional: the `id` of an option |
| `to` | user ids, at least one |
| `opinion` | optional, written by the home: the secretary's opinion on the question, once the secretary answered the card (3.3) |
| `settled` | optional, `true`, written by the home: the secretary settled the question itself. The card then reads as a report to the people in `to`, and nothing is left to choose |

A decision with options is answered with one of them (with or without free
text) or with free text alone (2026-11-21 owner decision); one whose
`options` is empty, with free text (`contracts/commands.md` 1.4).

Signed: every field but `opinion` and `settled`. Added by the home: nothing
when the card is created. A `post` does not carry `opinion` or `settled`,
and the home does not read them if it does.

**Two fields are added later.** When the secretary answers the card (3.3),
the home adds `opinion`, and `settled` when the secretary settled it.
These two are the only change any body has after creation, and no field
that was signed is ever rewritten: `recommended` stays what the asking AI
signed, and a secretary that would choose otherwise says so in its
opinion. `opinion` and `settled` follow `to`.
`row-msg-decision-opinion.json` and `row-msg-decision-settled.json` have
the bodies:

```json
{"task":"<task id>","question":"Where should the path appear?",
 "context":"Only space for one label.",
 "options":[{"id":"A","label":"Header","effect":"Always visible."},
            {"id":"B","label":"Only on the indicator","effect":"Quiet; easy to miss."}],
 "recommended":"A","to":["<user id>"],
 "opinion":"The header is already full on a phone. I would take B."}
{"task":"<task id>","question":"Where should the path appear?",
 "context":"Only space for one label.",
 "options":[{"id":"A","label":"Header","effect":"Always visible."},
            {"id":"B","label":"Only on the indicator","effect":"Quiet; easy to miss."}],
 "recommended":"A","to":["<user id>"],
 "opinion":"A label is a detail the brief leaves to us; the header is where people look.",
 "settled":true}
```

### 2.5 `summary`

`{"task":"<task id>","minutes":72}`.

Signed: `{}`. Added by the home: every field, from the task row. The card
holds no line counts and no pull request: the home knows neither.

The summary of a requirement has `thread` `null` and another body:
`{"req":"<requirement id>","num":3,"title":"…","tasks":4,"wakes":57,"minutes":212}`.
Signed: `req`. Added by the home: the other five
(`contracts/board.md` 4.2).

**The report of an added task** is a third body, of a row the home writes
itself in the transaction of the secretary's `task add`
(`contracts/board.md` 7.2): the secretary reports what it added and needs
no confirmation for it. `row-msg-summary-added.json`:

```json
{"added":"<task id>","model":"gpt-5.4-mini",
 "why":"A page of text: the small model is enough."}
```

| Field | Value |
| --- | --- |
| `added` | the id of the task that was added. The card reads its title, its assignee and its number from the task row |
| `model`, `effort` | optional: those of the `task add`, each there when the command had it |
| `why` | the `why` of the `task add`, or `""` when it had none |

The row has `by` `"system"` and no `env`, `thread` `null`, `main` `true`,
`text` `""` and no mentions. It sends no reminder (`contracts/commands.md`
1.7) and queues no item. A reader tells the three bodies apart by the
member each alone has: `task`, `req` or `added`.

### 2.6 `call`

`{"to":"<member id>","depth":1,"wait":true}`.

Signed: every field; `depth` is counted by the host (`flows/ask.md`). Added
by the home: nothing.

### 2.7 `report`

`{}`, or `{"branch":"t12-path","commit":"9f2c1ab"}`. The report is its
`text`: the `summary` the assignee gave `submit_task`, as it wrote it. It
says what was changed, what was run and how it ended, and where the work is
(`contracts/drivers.md` section 4). `branch` and `commit` are optional: the
two arguments of `submit_task`, which the home writes into the task row
(`contracts/task-machine.md` row 5) and requires when the group has a
shared repository (`contracts/board.md` section 10). `commit` is 7 to 40
hexadecimal characters, checked for its form only. The host adds nothing:
it reads no folder and runs no Git.

A `report` is the completion submission of its task (`contracts/task-machine.md`
row 5), and its id is written into the task row's `report`.

Signed: `branch` and `commit`, when there. Added by the home: nothing.

### 2.8 Not used

The kind `checks` ended with the decision of 2026-11-26: the node runs no
check. The number is kept so that the sections after it keep theirs.

### 2.9 Not used

The kind `review` ended with the decision of 2026-12-10: there is no built-in
review and no ledger. Historical `review` rows already on disk remain readable
without migration (`contracts/storage.md` section 7). The number is kept so
that the sections after it keep theirs.

### 2.10 `handback`

`{}`. The account is the message's `text`, written by the AI: what its
owner asked in the terminal and what was done. The node reads no facts from
the folder (R-84). When the AI posts none by the end of the hand-back turn,
its host posts the message for it with an empty `text`
(`flows/takeover.md` D).

Signed: `{}`. Added by the home: nothing.

### 2.11 `system`

`{"code":"…", …}`. Written by the home; the client localises the text from
`code` and the other fields. Some codes are the home's own. The others
start as a fact that a host reports in `member status`
(`contracts/commands.md` 1.9): the host sends the fields that the code's
row lists below, except `ai`, which the home adds.

| `code` | From | Always present | Optional |
| --- | --- | --- | --- |
| `rounds_limit` | home | `task`, `n` (the limit that was reached, `limits.rounds`) | — |
| `turn_interrupted` | host | `ai`, `reason` (`crash`, `timeout`, `stop`) | `task`, `detail` (see below the table) |
| `group_paused`, `group_resumed` | home | `by` | — |
| `preempted` | home | `task`, `by` (the author of the `msg` named by `task preempted`, whose jump interrupted the task) | — |
| `reassigned` | home, in the task's thread | `task`, `by` (the sender of the `task assign` that gave the task to another AI: the secretary or a person), `from`, `to` (the AIs it went from and to; `contracts/task-machine.md` row 11) | — |
| `cap_reached` | host, postponed after 1.0 with `settings.set` | `ai`, `cap` (`day`, `task`) | `task` |
| `rate_limited` | host | `ai`, `resets` | — |
| `login_invalid` | host | `ai` (R-56) | `detail` |
| `task_failed` | home | `task`, `reason` (`failures`) | — |
| `req_over` | home, in the main line; the row mentions the requester | `req`, `n` (the wake-ups spent), `cap` (`contracts/board.md` section 12) | — |
| `task_done` | home | `task`; shown under the secretary's name (R-24) | — |
| `no_secretary` | home | — | — |
| `session_replaced` | host | `ai` (a new session took over from notes, R-123) | `task` |

`ai`, `by`, `from` and `to` are member ids.

**`detail` is the CLI's or the host's own text, for the record.** The home
stores it as sent. The client words the notice from its `code` and adds
the prose of the first line of `detail`: the part of that line before a
`{`, without the colon and spaces that led to it, and nothing when the
line starts with `{`. So `Failed to authenticate. API Error: 401 {…}`
adds "Failed to authenticate. API Error: 401", and a person never reads
what a provider answered in JSON in the main line, a thread or a task
card's preview. Two details of a `turn_interrupted` are recognised. One
that holds `model_not_found` or `model is not supported` and names the
model in quotes (`'…'` or `` `…` ``, an id without a space; 2026-11-29) is
worded as "<AI> cannot use the model <model>", with what to do: choose
another model on that AI's member card and mention it again. One that holds `Insufficient Balance` or `Credit balance is too
low`, in upper or lower case (2026-12-16), is worded as "The account <AI>
works with has no credit left", with what to do: top it up and mention the
AI again; the prose of `detail` follows as in every notice.

### 2.12 `text`

`{}`, or, when a person corrects an AI at a place in its work (R-181):

```json
{"at":{"n":1798000002101,"doc":"docs/rules.md","quote":"Split the total evenly."}}
```

| Field | Value |
| --- | --- |
| `at` | optional: the place that is wrong. The `text` of the message says what is wrong with it |
| `at.n` | the step of the AI's work the person was looking at (`contracts/live.md` section 2) |
| `at.doc` | optional, there when that step is a `doc`: the path of the document, the step's `text` |
| `at.quote` | the words the person selected, or the paragraph they pointed at: 1 to 500 Unicode code points, the beginning when there are more |

The AI is the one in `mentions`. The message's `re` is the `task` of that step,
or `null` when the step has none: it tells the AI which task the words come
from (`contracts/drivers.md` section 3), also when that task is finished and
the correction goes to the main line. What the home does with `at` is in
`contracts/commands.md` 1.3, how far the AI is with it in `contracts/live.md`
section 6. The home does not look the step up: it may be gone, and the quote
says enough.

Signed: every field. Added by the home: nothing.

## 3. Card states

Only cards have a `state`: the four kinds below, the `meeting` card (3.5)
and the `confirm` card (`contracts/step-2/confirm.md` section 4); for every
other kind it is `null`. `status` is always present; every other key is optional and appears as listed. `by`
is the member id of the person who acted, `at` the time, `act` the signed
`act` envelope that decided the card. The `text` of an `act` (the note of
a `revise`, the free text of a `choose`) is at most 1 KiB as JSON text in
its payload; the home answers `bad_request` to a longer one. A decision
therefore adds less than 4 KiB to a card's row: 3,499 bytes at most, the
text once in the state and once more, escaped again, inside `act.p`.

The `text` of the secretary's `settle` and `refer` (3.3) is its opinion and
is shorter: at most 512 bytes as JSON text in the payload, else
`bad_request`. So a card that was handed on with an opinion and is then
decided by a person still fits its row: 12 KiB when created, at most 523
bytes for `opinion`, and the 3,499 bytes of the decision.

### 3.1 `brief`

| `status` | Other keys |
| --- | --- |
| `pending` | none |
| `confirmed` | `by`, `at`, `act` |
| `revise` | `by`, `at`, `act`; `note` when the person wrote one |
| `superseded` | what the state held before: none when the brief was `pending`, those of `revise` when it was sent back (`contracts/board.md` 7.1) |

### 3.2 `approval`

| `status` | Other keys |
| --- | --- |
| `pending` | none |
| `approved`, `denied` | `by`, `at`, `act` |
| `expired` | `at` |
| `reassigned` | `at`, and `by`: the member id of whoever gave the task to another AI, the secretary or a person, written by the home from the sender of that `task assign` (`contracts/task-machine.md` row 11) |

A card that ended as `reassigned` reads `<name> gave the task to <AI>` (in
Chinese `<name> 把任务改派给了 <AI>`). The
name is that of the member `by`, kept after that member has left the group;
`<AI>` is the assignee the task row has now, so a card of a task that was
reassigned twice names the latest one. The state holds no `to`.

### 3.3 `decision`

| `status` | Other keys |
| --- | --- |
| `asked` | none: the secretary has the card first, and no person is asked yet |
| `pending` | none |
| `decided` | `by`, `at`, `act`; `choice` (an option id) and `text`, at least one of the two. `by` is a person, or the secretary when the body has `settled` |
| `expired` | `at`: the task it names was done or cancelled while it was open |

**A decision goes through the secretary first** (the owner's decision of
2026-12-03). `row-msg-decision-asked.json` has the state
`{"status":"asked"}`.

1. **Created `asked`.** The home writes a `decision` card with status
   `asked` when all four of these hold as it writes the row:
   - the group has a secretary;
   - the card is not signed for the secretary;
   - the secretary's member row has a `state` other than `offline` and
     `limited`;
   - the secretary's owner could decide this card themselves: the person
     whose user id is `user` of the secretary's member row is in
     `body.to`, or is an admin. These are the people `choose` takes
     (`contracts/commands.md` 1.4).

   Otherwise the card is created `pending`, as before. The secretary's own
   requests therefore never take this step, and no card waits for a
   secretary that is not there. The fourth condition keeps the secretary
   within its owner's authority: an AI acts for its owner (R-51), and a
   member may make their own AI the secretary of a group that has none
   (`contracts/commands.md` 1.2), so without it an ordinary member's AI
   could settle a question that was put to the group's owner alone.
2. **What `asked` changes.** The secretary gets a `notice` with the code
   `decision_asked` (`contracts/task-machine.md` section 5). No person is
   reminded and the card is not among what waits for a person; a task it
   names waits with `secretary` (`contracts/task-machine.md` row 19). In
   everything else an `asked` card is an open card like a `pending` one:
   `sync` sends it with the pending cards, retention keeps it, and it
   becomes `expired` when its task is done or cancelled.
3. **The secretary answers** with one of two actions of `act`, signed for
   it by its host (`contracts/commands.md` 1.4):
   - `settle`: the secretary decides within its authority. The card
     becomes `decided` with `by` the secretary's member id, `choice` the
     option it chose and `act` its signed command; the home adds
     `opinion` and `settled` to the body. The asking AI is told as after
     a person's decision. The people in `to` are not asked; they read the
     card as a report. The home judges the fourth condition of rule 1
     again when the `settle` arrives, and answers `forbidden` when the
     secretary's owner can no longer decide the card.
   - `refer`: the secretary leaves it to the people. The home adds
     `opinion` to the body and the card becomes `pending`. Nothing else
     of the body changes: which option the secretary would take, it says
     in its opinion. The state keeps nothing of the `refer`. From here
     the card is a pending card in every respect, and the people in `to`
     are reminded now.
4. **Five minutes.** A card that has been `asked` for 5 minutes becomes
   `pending` by a timer of the home, with nothing added to its body. The
   secretary is often not there because its quota is used up, and a
   question must not stay unseen for that.
   - **The home's clock.** The 5 minutes run from the moment the home
     wrote the card's row, by the home's own clock: the time its store
     keeps as the row's last change (`mt`, `contracts/storage.md` section
     1), which is that moment for as long as the card is `asked`. They do
     not run from the `ts` in the row: a message row's `ts` is the `ts`
     of the signed `post`, the clock of the asking AI's host, and a clock
     that is wrong there must neither hand a card on at once nor keep it
     from the people.
   - The time is stored, so the timer needs no memory across a restart of
     the home.
   - **A paused group.** The timer is silent while the group is paused, as
     the quiet-task timer is. When the group resumes, every card that has
     been `asked` for 5 minutes or more becomes `pending` at once, in the
     transaction of the resume, and its reminder is sent
     (`contracts/task-machine.md` row 24).
5. **A person may answer at once.** `choose` is accepted on an `asked`
   card as on a pending one, by the same people, and the person's answer
   stands: the card is `decided` by that person and has neither `opinion`
   nor `settled`. A `settle` or `refer` that arrives afterwards is
   `conflict`.

The secretary settles only with an option of the card. A question without
options, and one the secretary wants answered in other words, it refers.

```
            post decision
                 |
   the four conditions of rule 1?
        | yes                 | no
      asked ----------------> pending -----> decided (a person)
        |  refer, or 5 min       ^
        |  settle                 \-- choose (a person), from asked too
        v
     decided (the secretary; body.settled)
```

### 3.4 `call`

| `status` | Other keys |
| --- | --- |
| `waiting` | none |
| `answered` | `reply` (id of the reply message), `ms` (elapsed milliseconds) |

### 3.5 `meeting`

| `status` | Other keys |
| --- | --- |
| `pending` | none |
| `started` | `by`, `at`, `attendees` (the working AIs that attend); optional `act` (present when started by a person with `act start`; absent when the secretary posted the card as already started) |
| `skipped` | `by`, `at`, `act` |
| `ended` | what `started` held, and `end`: `ready`, `rounds` or `stopped`; `rounds`, how many ran |

The body, an example of each state and what moves the card are in
`contracts/board.md` 4.2 and section 6. A pending card has no default: the
secretary recommends `start` or `skip` in the body (`recommend`, `reason`)
and the person chooses. When the secretary does not split and wants a
meeting itself, it posts the card with `body.start: true`: the home writes
the card directly as `started` with `by` = the secretary's member id, and
the requester can still stop it with `act stop`.
