# Contract, step 3: AI profiles, assignment and escalation

Which model an AI member runs, what its owner says about it, how the
secretary is given that, and when a stuck assignee must ask a stronger
AI. Rule: R-165. Decided by
the coordinator on 2026-11-22; lane PROFILES of
`steps/parallel-plan-step-2-3.md` section 4.1 builds it.

This file adds to the step 1 contracts and changes one sentence of them:
a model is now passed at each start (section 7).

Rc.16 (the owner's decisions of 2026-12-03) adds two things on top of a
member's own setting, which stays: a task may name its own model and level
(section 9), and the secretary may coordinate at a level of its own
(section 10). A member's `model` and `effort` are what it runs with when
it is spoken to, and where a task or the group names nothing.

A **working AI** is an AI member whose row has `secretary` `false`, as in
step 1. The product decides nothing here that needs judgement (R-2):
it lists what a CLI offers, suggests, stores four fields, prints two of
them, counts failures and refuses one command.

Not in it: cost or usage caps (postponed with `settings.set`), switching
models inside a running CLI process (a changed model restarts the idle
process, section 2), permission levels, audit rows, and any check
against a peer that lies.

## 1. The member (adds to `contracts/rows.md` section 2)

An AI member is a CLI on a computer under an account, with a chosen model
and thinking level, and its profile. Four fields on the member row of an
AI, always present. A person's row has none of them.

| Field | Values | When never set |
| --- | --- | --- |
| `model` | the model's id as the CLI names it, at most 100 code points, no control characters; `""`: the CLI's own default | `""` |
| `effort` | the thinking level as the CLI names it, not the permission level of `sessions.md`, which it does not change; at most 32 code points, no control characters; `""`: the CLI's own default | `""` |
| `tier` | `strong`, `standard`, `light` | `standard` |
| `skills` | what the AI is good at: one line of at most 200 Unicode code points, without `\r` or `\n` | `""` |

```json
{"r":"member", …, "kind":"ai", "cli":"claude", "model":"opus",
 "effort":"high", "tier":"strong",
 "skills":"Go backend, protocol design, hard debugging", …}
```

- `tier` and `skills` are the **profile**. The tier says how much work
  the owner wants the AI given: `strong` more, `standard` a normal share,
  `light` fewer (2026-11-27, the owner: it is the share of work, not a
  thinking level). Who gets the hard and special tasks comes from
  `skills`, and by the higher tier when skills say nothing (2026-11-27,
  R-165 updated). For escalation (section 4), the order is
  `light` < `standard` < `strong`; an AI is **stronger** than another when
  its tier is higher (`issues.md`, open limitation). Nothing in the product
  reads a tier but section 4, and nothing reads `skills` but the turn text
  of section 3.
- **A task's own model and level come first**, for that task's session of
  its assignee alone (section 9). Every other session of the member, its
  group session and its review sessions among them, starts with the
  member's.
- The home stores `model` and `effort` and checks only the bounds of the
  table: it knows no CLI and no model. The host passes them to the CLI at
  each start and checks nothing either: a value the CLI refuses is handled
  as a crash, not as a lost session (`contracts/step-3/drivers.md` 10.4).
- **Several members from one CLI.** A host may add the same CLI to a
  group more than once, each with its own name, model and level. They
  share the CLI's account. Each is `limited` only when its own CLI
  reports it.
- **An external AI** (`contracts/step-3/external.md`) has the four fields
  too. Its `model` and `effort` are text for people to read: no listing
  offers them and nothing passes them to the agent. Its `tier` and
  `skills` count like any other.
- A member with all four defaults behaves as in step 1, with one
  difference: the secretary's turns carry the member list of section 3
  whatever the values. A group whose AIs
  all keep the default tier has no stronger AI, so section 4 never asks
  for anything.
- The web client shows the four on the AI member panel and card, and lets
  the AI's owner edit them there (section 2a), except the model and level
  of an external AI, which are text set when it joins
  (`contracts/step-3/external.md` section 11).

## 1a. Defaults

Decided by the owner on 2026-11-27: each CLI on a computer has defaults, set once, and a group
may change them for its own member.

- **What has defaults.** Each agent of `contracts/step-3/drivers.md` on each node: the entry of
  that agent in `host.info` (`contracts/datachannel.md` section 7). They are the four fields of
  section 1. Every member of that CLI that the node hosts, in any group, may follow them. An
  external AI has no defaults: its four fields are always its own.
- **Never set.** Until the owner sets them, the defaults are model `""`, effort `""`, tier
  `standard` and skills `""`, and `host.info` shows none.
- **Where they live.** The node's setting `defaults` (`contracts/storage.md` section 2), written
  only by `agent.defaults` (`contracts/commands.md` section 2).
- **Following.** The member row of an AI that follows the defaults has `follow: true`
  (`contracts/rows.md` section 2); a row without `follow` has its own profile. The four fields of
  a row always hold the values in force, followed or not: the secretary's turn, the card and the
  start of a CLI read the row, never the defaults.
- **The host keeps following rows current.** After `agent.defaults`, after each sync of a group
  with its home, and after each `rows` push of a group, the host compares each member row of its
  own managed AIs in that group that has `follow` with the defaults of that AI's agent, and for
  each row that differs sends `member set` with `follow` and the four fields. It sends nothing for
  a row without `follow`. A home it cannot reach gets the `member set` after the next sync.
- **Its own profile.** A `member set` by the AI's owner with any of the four and without
  `follow` removes `follow` from the row: the fields sent change, the others keep their values.
- **Restoring the defaults.** A `member set` by the AI's owner with `follow` sets `follow` on the
  row; the host then sends the defaults as above.
- **Adding.** `host.join` with `follow` adds an AI that follows: the node sends `member add_ai`
  with `follow` and the four fields of the defaults, and reads none of the four from `host.join`.
  Without `follow` the AI has its own profile from the start, from the four in `host.join`.
- **The secretary** follows like any member. No view shows its tier (section 2a).
- **Rows from before 2026-11-27** have no `follow`: they keep their own profile until their owner
  restores the defaults.
- Not built: following some of the four fields and not others; defaults for an external AI; a
  history of defaults; copying a member's profile into the defaults.

## 2. Setting it (adds to `contracts/commands.md` 1.2 and section 2)

| Command | Addition |
| --- | --- |
| `host.join` | optional `model`, `effort`, `tier`, `skills`, passed on in `member add_ai`; optional `follow` (`true`), which takes the four from the defaults instead (section 1a). Joining with an `agent` that already has a member in `g` adds another member |
| `member add_ai` | the same four, optional; what is absent gets the default of section 1. Optional `follow` (`true`) |
| `member set` | the same four, and `follow` (`true`), in its "any of" |
| `host.leave` | optional `member`, a member id: required when the `agent` has more than one member in `g`, else `bad_request` |

- `member set` with any of the four, or with `follow`, is by the AI's owner, with one exception:
  the AI's host may send `follow` together with the four, and no other field, for a row that has
  `follow` (section 1a). From the AI's host, any of the four without `follow`, or `follow` with
  any field but the four, is `forbidden`; `follow` for a row without `follow` is `conflict`.
- `follow` is `true` or absent; any other value is `bad_request`.
- A `tier` that is not one of the three values, and a text that breaks a
  bound of section 1, are `bad_request`.
- A new `tier` or `skills` takes effect for what happens next: the next
  turn of the secretary, the next failure of a task. A task that is
  already waiting for an answer (section 4) keeps waiting.
- A new `model` or `effort` takes effect at the member's next turn
  (2026-11-29). A session whose CLI process is open and idle gets that
  process closed and started again with the new choice before the turn, a
  resume; a turn that is running keeps the choice it started with
  (`contracts/step-3/drivers.md` 10.4).

## 2a. What the owner sees

The node lists and suggests; the owner chooses; rows change only by
`member set` — the owner's, or the host's for a following member (section 2).

- **Adding.** In the dialog of `host.join` and for each AI ticked in the create-group dialog, a
  managed AI follows the defaults of its CLI on its computer: a switch, on, with the defaults in
  one line under it, and the dialog sends `follow`. In the add-AI dialog the switch starts off
  when the group already has a member of that CLI on that computer. With the switch off, the
  dialog offers the models of that CLI from `host.info` (`contracts/step-3/drivers.md` section
  10), for the chosen model its levels, and "the CLI's default" for both, filled from the
  defaults; choosing a model fills the tier with that model's suggestion; what is chosen goes in
  that AI's `host.join`. An external AI has no switch.
- **Defaults.** The Computers page shows, under each CLI whose account type is declared, its
  defaults in one line, or "not set" while `host.info` has none. The owner edits the four in one
  editor, the fields of the member editor (the tier with the suggestion of the chosen model), and
  saves them with `agent.defaults`. Under each group the CLI is in, the page says whether that
  member follows the defaults or has its own setting.
- **Following, on the card.** The card of an AI that follows says so, naming the computer; one
  with its own setting says so and offers its owner "Restore defaults" (`member set` with
  `follow`). An external AI's card says neither. On a member that follows, the profile editor says
  before saving that saving gives the group its own setting.
- **Editing.** The AI member panel shows model, level, tier and skills,
  the tier in one block with the usage line of section 3 (`window_pct`
  and when it resets, or the turns of today for a CLI that reports no
  window). The owner changes any of the four in one editor
  with `member set`; its level is a choice of its own, offered from the
  chosen model's `efforts` and "the CLI's default". Beside the tier it
  shows the suggestion for the chosen model when the two differ; taking
  it is the owner's click.
- **The secretary.** No view shows or offers the secretary's tier (its
  card, its editor, the add-AI and create-group dialogs once it is chosen
  as secretary), because it takes no tasks; its stored tier stays as set,
  and only orders it among the candidates of section 4. Its card shows the
  usage line alone, headed "Quota".
- **Refresh.** A button on the panel sends `host.info` with `refresh`.
  A discovery changes `host.info` only. It never changes a member row,
  so what the owner set stays, whatever is found later.
- **No list.** When `models` is empty, model and level are text fields.
  A listed model whose `efforts` is empty, and no model chosen, give a level choice that holds only "the CLI's default", disabled, with the reason (the model has no levels; choose a model first). A stored model that the list no longer holds is shown as "not
  listed" and kept.

## 3. Turn text (adds to `contracts/drivers.md` sections 3 and 4)

**Every turn of the secretary session** carries, between the session
header and the first item, the AI members of the group, the secretary
included, in the order of their names:

```
[SoloDawn] group "Website" · you are "Secretary" · secretary session
AI members (CLI on computer · folder · tier · state · skills):
- "Opus" · claude on workstation · /home/dev/website · strong · working on T-12 · window 40% used, resets in 3 h · Go backend, protocol design
- "Haiku" · claude on workstation · /home/dev/website · light · dormant · window 40% used, resets in 3 h · small edits, documentation
- "Codex" · codex on laptop · /srv/work/website · standard · limited · window 100% used
- "Secretary" · claude on workstation · /home/dev/website · standard · working
== 1 of 1 · mention · from "owner" (person) in main · instruction
…
```

- **What can be chosen** (rc.16). Under each working AI whose member row
  has `offers` (`contracts/rows.md` section 2) comes one more line,
  indented by two spaces: the models its CLI lists, each with its levels
  in brackets, joined by ` · `, in the order of the row. A model without
  levels has no brackets:

  ```
  - "Codex" · codex on laptop · /srv/work/website · standard · waiting · window 20% used, resets in 2 h
    models: gpt-5.4 (low, medium, high) · gpt-5.4-mini
  ```

  The ids are what `model` of a task takes, and the words in brackets what
  `effort` takes. An AI without `offers`, the secretary itself and an
  external AI have no such line: for them the secretary names no model.
  The line is how "only from what is available" is kept: the platform
  compares nothing (section 9).
- The folder is the member row's `workspace`, in full
  (`contracts/rows.md` section 2). The secretary reads from it and the
  computer which AIs share a folder, which takes one task at a time, and
  which reviewer can read an assignee's work without a push
  (`contracts/drivers.md` section 4).
- `state` is the member row's `state`, with `on T-<num>` when the row has
  `task`. `limited` covers a vendor rate limit and a sign-in
  that is not valid; the `notice` that came when it happened says which
  (`contracts/task-machine.md` section 5). No new fact is collected.
- Empty `skills` leaves out the last part.
- An external AI has `external` where the CLI stands, with its `tool` in
  brackets when the row has one, and one of the states of
  `contracts/step-3/external.md` section 6:
  `- "Scout" · external (ZCode) on workstation · /home/dev/website · standard · offline · Rust, reviews`
- An AI whose member row's `usage` has `window_pct` gets
  `window <pct>% used, resets in <n> h` after its state, `n` being the
  hours until `window_resets`, rounded up; without `window_resets` the
  "resets" part is left out. When `window_resets` is present and not in
  the future (`<= now`), the whole `usage` part is left out because the
  window has ended. There is no clock time and no date. A
  managed AI's `usage` comes from its CLI's events, an external AI's from
  `report_usage`. No caps.
- The host reads the rows it holds when it composes the turn.

**The secretary's instructions** gain the five rules of assignment,
applied task by task (not by the request the task came from). When
choosing assignee and reviewer, in order:

1. never choose an AI that is `limited` or `offline`;
2. the window first: give an AI with little of its window left for the
   hours until the reset only the tasks that need that AI, and the
   others to AIs with room; do not use up one subscription while another
   has room (members with the same CLI on the same computer share one
   subscription, not two external AIs);
3. the tier is the share of tasks its owner wants each AI given
   (`strong` more, `standard` a normal share, `light` fewer);
4. `skills` say which tasks: the hard and the special ones go to the AIs
   whose skills name them, and when skills say nothing, to the higher
   tier;
5. spread independent tasks over different AIs, so several subscriptions
   work at the same time.

The secretary decides; `propose_brief` and `set_task` accept any working
AI, as before.

**The secretary's instructions also gain** (rc.16; the wording is unit
S-TXT's, in `internal/host/instructions/secretary.md`), each a decision of
the owner of 2026-12-03:

1. For a new request, judge its size and recommend with `offer_meeting`
   to hold the design meeting or to go without, with a reason in one line.
   Never choose for the requester and never leave the card out. In a
   meeting, settle a simple matter in one round.
2. For each task choose a model and a thinking level from the `models:`
   line of its assignee, and how its reviewer is to check it (`read`,
   `test` or `browser`), in proportion to the task: a small task is read,
   not run in a browser. What the person named in the request, a model, a
   level or a way to check, comes first. Say why in one line.
3. Before choosing, read what the vendors say about those models now,
   with the web search of its own CLI, from official pages only; keep
   what it read as a note with the date and use the note again. When it
   cannot look online it says so (`lookup` with `online` `false`) and
   chooses from what it knows.
4. Add a small piece of work with `add_task` and go on: the platform
   reports it. Put a large one into a brief.
5. On `decision_asked`, call `answer_decision`: settle what is within its
   authority and say why; hand on, with its opinion, a question of
   direction, trade-off, money, permission or safety (R-22).
6. The last step of a requirement is not fixed: decide by the project
   whether there is one and what it is, and arrange it with `add_task`
   inside the requirement.
7. A reviewer that cannot check the way its turn names asks the
   secretary, not a person; the secretary names another way.

**A `reviewed` item** of a task whose row has `stuck.ask`
`true` (section 4) ends with one more line, the candidates being the AI
members of the group that are stronger than the assignee, the secretary
among them, by name:

```
This is failure 2 in a row of the same kind (review). Before you submit again, call ask to one of: "Claude Code" (strong). Then continue with the answer.
```

**The task session's instructions** gain one sentence: when a turn says to
ask a stronger AI, do it with `ask` before `submit_task`.

**A review turn names the review method** (rc.16). When the task row has
`check`, one line follows `Pass score:` in the review turn of
`contracts/drivers.md` section 3, on a line of its own:

| `check` | The line |
| --- | --- |
| `read` | `Review method: read the code. Do not run it, and ask no person.` |
| `test` | `Review method: run the project's tests, and read what they do not cover.` |
| `browser` | `Review method: try it in a browser, as the requester agreed when confirming the brief.` |

A task row without `check` has no such line, and the reviewer checks as
its instructions say. The review instructions gain one sentence: check
the way the turn names; if that way cannot be taken here, `ask` the
secretary before scoring, and ask no person.

**The `decision_asked` notice** (rc.16) reaches the secretary as a notice
like the others: its headline, then the card under a line of its own, as
a `decision` that is not decided is given (`contracts/drivers.md` section
3), then two lines that only this notice has:

```
== 1 of 1 · notice · information
Notice (decision_asked) on task T-12 "Node: report connection path changes"
-- from "Codex" (AI) in T-12 · information
Decision (id Zk3…): Where should the path appear?
- A (Header): Always visible.
- B (Only on the indicator): Quiet; easy to miss.
Its author recommends A.
You have this question first: no person is asked yet. Answer with answer_decision, decision "Zk3…": with choice to settle it yourself, without choice to hand it to the people with your opinion, which then says the option you would take. After 5 minutes it goes to them as it is.
```

`Its author recommends <id>.` is left out when the card has no
`recommended`. For a card that names no task the headline is `Notice
(decision_asked)` and the place `in main`. A `decided` item of a
card the secretary settled reads as every decided card does, its actor
being the secretary: `decided by "Secretary" (AI)`, and under it the
opinion, `Opinion: <opinion>`. Its authority is that of a `decided` item
(`contracts/drivers.md` section 3): the workflow item of its task, and
`information` in the main line, since the secretary is no person.

## 4. Escalation (adds to `contracts/task-machine.md`)

A new optional field of the task row, `stuck` (adds to `contracts/rows.md`
section 4), present from a task's first counted failure until it is reset:

```json
"stuck":{"kind":"review","n":2,"ask":true}
```

| Field | Values |
| --- | --- |
| `kind` | the kind of the last counted failure. One value since the decision of 2026-11-26: `review` (a review did not pass, row 7) |
| `n` | how many failures of that kind came in a row |
| `ask` | `true` while the home refuses a submission of this task |

What the rows of `contracts/task-machine.md` section 3 do beside what they
do today. Nothing else touches `stuck`: not a crash or a timeout (row 10).

| Row | When | `stuck` becomes |
| --- | --- | --- |
| 7, not passed | — | `kind` `review`; `n` + 1 if the row had `stuck`, else 1; `ask` as below |
| 7, passed | — | removed |
| 11 | the assignee changed, or the task was `failed` | removed |
| 13 | the task was `failed` | removed |
| `post` kind `reply` | `ask` is `true`; the call is in the task's thread and by its assignee; the replier is an AI stronger than the assignee | `ask` `false` |
| 5 | `ask` is `true` | unchanged: the command is refused with `conflict`, and `msg` says to ask a stronger AI first |

- **`ask` after a failure** is `true` when `n` is 2 or more and the group
  has an AI stronger than the assignee, whatever its state; else `false`. The
  threshold 2 is fixed: it is no field of `limits`. Each further failure
  of the same kind asks again.
- **The secretary is a candidate** when its tier is higher: R-21 keeps
  it from writing code, not from answering.
- **Without a stronger AI nothing changes**: `ask` stays `false`, no line
  is added to the turn and no submission is refused.
- **Row 14 comes first.** A failure that stops the task (R-63) still
  counts in `stuck`, and the task is `failed` as today.
- **The answer may be to a call made before the failure**: what counts is
  that it arrives while `ask` is `true`. A reply to another member's
  call, or to the assignee's call in another thread, changes nothing. A call that is never answered, or
  is denied (step 2), leaves the task waiting; the quiet-task notice
  (row 23) brings the secretary, who reassigns (row 11).
- **`submit_task`** (adds to `contracts/mcp-tools.md` section 1) reads
  `stuck.ask` from the task row before it sends anything and fails with
  `conflict`, its text naming the candidates. So a refused submission
  leaves no `report`. The home's refusal of row 5 is the rule; this is its
  order on the host.
- The web client adds one badge to the table of `contracts/rows.md`
  section 4, above "sent back by review": "must ask a stronger AI", when
  `state` is `active` and `stuck.ask` is `true`.

## 5. What is not built

- No assignment algorithm, no score, no automatic reassignment.
- No `tier` or `skills` in `list_members`: the turn text carries them to
  the two readers that need them. No model or level of a member in any
  turn text; since rc.16 the secretary's turn lists what each working AI's
  CLI offers (section 3).
- No check of a model or level against the list, no automatic change of
  any member field. Since rc.16 a member row stores what its host
  reported of the list (`offers`), for people and the secretary to choose
  from; nothing is checked against it.
- No new inbox item, message kind, card, command, error code, limit or
  storage table. `stuck` is part of the task row. (Rc.16 adds the card
  state `asked`, two actions of `act` and one notice code:
  `contracts/messages.md` 3.3.)
- No check that the answer helped, or that the stronger AI is reachable.
- No list of models or levels kept by the host.
- No `follow` in any turn text, in `list_members` or in any MCP tool: the roster shows the values
  in force.

## 6. Shapes to freeze (unit P-6)

Changed golden examples, with the schema in `web/src/lib/proto.ts` and
`internal/proto/testdata/wire.json`:

- `row-member-ai.json`: `model`, `effort`, `tier` and `skills`, always
  present.
- `member-set.json` and `member-add_ai.json` stay; new
  `member-set-profile.json` and `member-add_ai-profile.json` with the
  four fields.
- `host.join` with the four fields, `host.leave` with `member`, and
  `host.info` with `refresh` and `models`
  (`contracts/step-3/drivers.md` section 10).
- `row-task.json` stays, without `stuck`; new `row-task-stuck.json` with
  `stuck` and `ask` `true`.

Added on 2026-11-27 (section 1a): `row-member-ai-follow.json`, `member-add_ai-follow.json`,
`member-set-follow.json` (the owner restores: `id` and `follow`), `member-set-follow-host.json`
(the host: `follow` and the four), `host-join-follow.json`, `agent-defaults.json`, and `defaults`
on the `claude` entry of `host-info-answer.json`.

`tools.json` does not change.

## 7. What grows in the step 1 files

| File | Addition |
| --- | --- |
| `contracts/rows.md` section 2 | `model`, `effort`, `tier`, `skills` on an AI's row |
| `contracts/rows.md` section 4 | the optional `stuck`; one badge |
| `contracts/commands.md` 1.2 | the four fields in `member add_ai` and `member set` |
| `contracts/commands.md` section 2 | the four fields in `host.join`; `member` in `host.leave` |
| `contracts/datachannel.md` section 7 | `refresh`, `models` in `host.info`; more than one entry of `groups` may name one `g` |
| `contracts/drivers.md` section 1 | a model and a level are passed at each start (it said: no model) |
| `contracts/task-machine.md` section 3 | the effects of section 4 on rows 5, 7, 11, 13 and on a `reply` |
| `contracts/drivers.md` sections 3, 4 | the member list, the escalation line, the instruction sentences |
| `contracts/mcp-tools.md` section 1 | one more reason for `submit_task` to fail with `conflict` |
| `contracts/rows.md` section 2 | the optional `follow` on an AI's row |
| `contracts/commands.md` 1.2 | `follow` in `member add_ai` and `member set`, and who may send it |
| `contracts/commands.md` section 2 | `follow` in `host.join`; the command `agent.defaults` |
| `contracts/datachannel.md` section 7 | `defaults` in an `agents` entry of `host.info` |
| `contracts/storage.md` section 2 | the setting `defaults` |
| `contracts/rows.md` sections 1, 2, 4 | rc.16: `secretary_effort` on the group row; `offers` on an AI's row; `model`, `effort`, `check` on the task row |
| `contracts/commands.md` 1.1, 1.4, 1.5, 1.9 | rc.16: `secretary_effort` in `group set`; `arg` of a brief's `confirm`; the four fields of `task add`; `offers` in `member status` |
| `contracts/drivers.md` sections 3, 4 | rc.16: the `models:` line, the review-method line, the `decision_asked` notice, the instruction rules of section 3 |

## 8. Decided, and not verified

Decided by the coordinator on 2026-11-22; the choices made in writing
this file and their answers are in `steps/parallel-plan-step-2-3.md`
section 5, and only there.

`[unverified]` That a model follows the added line and the rules of assignment,
the boundary and the announcements; the
home's refusal holds whether it does or not. What was run of the CLIs is
marked in `contracts/step-3/drivers.md` section 10.

## 9. The model and level of a task (rc.16)

Decided by the owner on 2026-12-03: the secretary chooses a model and a
thinking level for each task, only from what is available and after
reading what is known about the models now; what the person names comes
first; the person confirms once on the brief; a member's own setting stays
for when it is spoken to.

- **Where they are.** `model` and `effort` of an entry of a brief
  (`contracts/messages.md` 2.1), of the `arg` of its `confirm`
  (`contracts/commands.md` 1.4), of `task add` (1.5 there), and of the
  task row (`contracts/rows.md` section 4), which is what a host reads.
  They are text within the bounds of section 1, absent when nothing was
  chosen. `check` and `why` travel beside them.
- **What a host does.** The task session of the task's **assignee** starts
  its CLI with:

  | The task row has | Model | Level |
  | --- | --- | --- |
  | neither | the member row's `model` | the member row's `effort` |
  | `model` and `effort` | the task's | the task's |
  | `model` alone | the task's | the CLI's own default, `""`: a level belongs to its model, so the member's level is not carried over to another model |
  | `effort` alone | the member row's `model` | the task's |

  The host reads the task row it holds when it starts the process, the
  same moment it reads the member row today (section 2,
  `contracts/step-3/drivers.md` 10.4). The values never change on a task
  row, so a resume starts with the same ones. A value the CLI refuses
  fails the turn like a member's own that it refuses (10.4 there): the
  task counts a failure (row 10), the notice names the model, and the
  secretary or a person reassigns or adds the task again with another.
- **What it does not touch.** The member's group session, where it is
  mentioned and asked, runs with the member row's setting. So does every
  review session: the brief names one model per task, for its assignee,
  and the reviewer checks with its own (`issues.md`, known deviation of
  rc.16: no model for the reviewer). A takeover of a task session starts
  the interactive CLI with the same model and level as its structured
  session, the task's.
- **Only from what is available.** The secretary reads the `models:` line
  of each working AI in its turn (section 3), the brief card offers a
  person the models of the assignee's CLI (from `host.info` for the
  person's own computer, from the member row's `offers` for a
  colleague's), and the CLI itself refuses what it does not have. The
  home compares nothing: it knows no CLI and no model (section 1), and an
  empty or stale list must not stop a brief.
- **Looked up online.** The platform does nothing for it. The secretary
  uses the web search of its own CLI, as its instructions say (section
  3), and states in `lookup` whether it could
  (`contracts/messages.md` 2.1). `[unverified]` that each CLI's
  structured session can search the web; where it cannot, the brief says
  that it was not looked up, and nothing else changes.
- **The review method** is `check` on the task row. The reviewer's turn
  names it (section 3). `browser` may use the person's own browser or
  screen: the brief card marks such a task, and confirming the brief is
  the consent (`contracts/commands.md` 1.4).

## 10. The secretary's thinking level (rc.16)

Decided by the owner on 2026-12-03: every AI keeps its own setting, which
it answers with when it is mentioned, and the group has one more setting,
the secretary's thinking level, for its coordination.

- **Where it is.** `secretary_effort` on the group row
  (`contracts/rows.md` section 1), set and removed with `group set`
  (`contracts/commands.md` 1.1) by an admin, as every field of `group
  set`. It is a level as the secretary's CLI names it, within the bounds
  of `effort` (section 1). It belongs to the group, not to a member: when
  another AI becomes the secretary it applies to that one, and a level
  that AI's CLI does not have fails its coordination turn like any level
  a CLI refuses, until an admin changes it.
- **Which turns use it.** The host of the secretary judges each turn of
  the secretary's group session from its items alone, reading no text
  (R-2):

  | The turn | Level |
  | --- | --- |
  | every item is a `mention` whose message is in the main line (its `thread` is `null`); and a turn without items, such as the hand-back turn | the member row's `effort`: the secretary is spoken to |
  | any other: at least one item that is a `confirmed`, a `notice`, a `board`, a `meet`, a `decided`, a `reply`, or a `mention` from a thread | `secretary_effort` |

  While the group row has no `secretary_effort`, every turn uses the
  member row's. The model is always the member row's.
- **A new request is a mention.** A main-line message that mentions nobody
  reaches the secretary as a `mention` and so runs at its own level; what
  follows from it (the answer to its meeting card, the confirmed brief,
  every notice) runs at `secretary_effort`. The host cannot tell a
  question from a request without reading it, and does not try.
- **Changing level.** A level is passed when the CLI process starts. When
  the turn to deliver needs another level than the idle process was
  started with, the host closes that process and starts it again with the
  new one before the turn, a resume: the mechanism of a changed `effort`
  (section 2, `contracts/step-3/drivers.md` 10.4). A turn that is running
  keeps the level it started with. A new `secretary_effort` takes effect
  at the secretary's next coordination turn.
- **An external secretary** has no level the node passes: the field is
  stored and not used.
- The web client shows it in the group's details, with the levels of the
  secretary's CLI and "the secretary's own default", and lets an admin
  change it.
