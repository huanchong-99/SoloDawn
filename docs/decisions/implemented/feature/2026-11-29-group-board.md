# Agent Note: One board per group, with tasks on it

Status: implemented

## Problem

Until 2026-11-29 the AIs of a group coordinated in two places only: the brief, written once before
work starts, and the thread of each task. Nothing between them was shared.

- A request went from the secretary's brief straight to separate tasks. No step let the AIs that
  would do the work settle a design together before it was split, and an interface that two tasks
  shared was written nowhere that both sessions were given.
- While tasks ran, one AI could not see what another had taken, what it waited for or what it had
  agreed with a third. Each task session knew its own brief, its own thread and the notes
  ([rules](../../../../planning/product-rules.md), R-12 as it stood).
- A request with several tasks ended task by task. Nothing checked the parts together against the
  request.
- A group whose AIs worked on several computers had only an instruction to rely on: the secretary
  was told to choose a reviewer on the assignee's computer when the project had no shared remote
  ([risks](../../../../planning/risks.md), K-29).
- A person saw tasks as cards in the chat and a strip above it, but no one place said how far each
  request was, who worked on what, what was stuck and who had to decide.

## Decision

**The owner's decisions (2026-11-29).** The owner originated the board and settled its direction in
conversation with the coordinator that day. The owner's words below are translated from the
Chinese of the coordinator's decision log, which is not in the repository. "…" stands where the
log itself leaves words out; this record cuts none. Words in square brackets replace product
names, which this repository does not carry. Times are of that day.

1. **One board per group** (13:03). "This board: one per group… do not make several boards in a
   group, and do not let several groups share one board; one board belongs to one group."
2. **A design meeting before work, asked for every time** (13:03). "The design meeting before
   work starts… write it into the secretary as mandatory… whenever a new requirement appears, it
   has to ask the user whether this design meeting is needed… if it is, let the user decide who
   comes, or who comes by default… if the user says it is not needed, skip it."
3. **The working board as well** (13:03). "Besides this design… the whiteboard at the gate of the
   building site has to be done well too." The log sums this board up as what is claimed, agreed,
   done and stuck while the work runs.
4. **Now, not after the release** (13:03). "I think we do it now. But do not start yet; let us
   finish talking first, then you hand it to [another AI] to tackle ([the strongest model] writes
   the plan)."
5. **Six additions the coordinator listed, accepted whole** (13:07). "Add all of them as
   suggested, but I think it is still not enough; add some more." They are: the board wakes an AI
   for what concerns it, inside the wake-up cap; a whole acceptance per requirement; a shared
   repository for a group that works across computers, with branch and commit on what is done; a
   changed agreement notifies who it affects, and a change of direction or a trade-off goes to a
   person; sections per requirement with the outcome of the meeting on top, archived when done,
   with important decisions kept in the project memory; people see, write, change and veto, an
   AI's decision shows who made it, and a decision of direction counts only with a person's nod.
   With them the defaults of a meeting:
   the secretary and two working AIs on different CLIs, at most 2 to 3 rounds, reading only, and
   the split into tasks after the person has confirmed.
6. **Twelve more, accepted whole** (13:09: "Add them all"): tasks added while work runs, which
   may depend on any unfinished task; claims that collide and are released; a newcomer reads the board first;
   writing rules in each role's instructions, with the platform checking the form; the secretary
   keeps the board; the outcome of a meeting has a fixed shape and starts the work; a meeting for a
   large blocker; a failed acceptance reworks only the faulty part and stops after some rounds; a
   colleague's AI writes information, and people change their own entries; the board is the
   dashboard of the group, on a phone too; cost per requirement and per AI with a reminder; every
   change keeps a version.
7. **Tasks are part of the board, not a second view** (13:52). "Originally, isn't it just handing
   out work, then waiting… and then that original review and the like: blend these natively into
   the board, do not split it into two pieces. Rather, since we are building this board feature,
   apply it natively: when it is used, it is the board that takes it on. You cannot call it a
   replacement either… anyway, it is a fusion." The coordinator read this as: the task machine keeps deciding every change of a task, and people and
   AIs see and act on tasks on the board, with no task view beside it.

**Delegation** (13:24). The owner left the rest to the coordinator: "I am off to do other
things. Once your plan is out, just direct the guys to do the work yourself… changing the plan,
then running the tests, all fine. When your [click-through] test finds no problem either, deliver
it to me; this is still the same routine as before." The planning lead wrote the design, an
independent review required 13 changes, all of which were applied, and the coordinator settled the
open points at 13:58 under that delegation:

| Question | Decided |
| --- | --- |
| one card or two after a meeting | one: the brief carries the agreements |
| whole acceptance by one AI or two | two, as every task: one brings the parts together, one scores |
| how long an archived section stays | the retention period of three months; what is kept becomes notes |
| the shared repository | one line a person declares, checked only for being there |
| cost | in wake-ups, with a reminder at 200 that a person changes per requirement |
| may an admin change anyone's entry | yes |
| may the secretary add tasks without a person | yes, 3 between two confirmations |
| a requirement of one task | no acceptance task |
| meeting turns | one after another, and nothing reaches an attendee outside that order |
| the other numbers | constants, not group settings |
| protocol and stored data | protocol `v` 4; no migration |
| brief confirmation | unchanged |

**What shipped.** The contract is [the group board](../../../../planning/contracts/board.md); the
rules are R-170 to R-179.

- A group has one board, in a section per requirement and a standing section, General. Three row
  types hold it: `req`, `board` and `rev`. `req` and `board` are state rows, as `task` is.
- A task is an entry of its requirement's section, shown from its task row by one mapping that the
  host and the browser share. Nothing is stored twice and the task machine is not replaced.
- Five kinds of entry are written: claim, agreement, blocked, question, decision. A finished task
  is the done entry. The home checks an entry's form and wakes an AI in six cases, judged from
  rows alone.
- A design meeting is held when the requester agrees to one; its outcome is one brief with the
  agreements. Whole acceptance, with its acceptance task, rework tasks and the closing step after
  it, was built from this record and ended again by the decision of 2026-12-10 (see below).
- A task or meeting turn carries the board, the section on a session's first turn and the
  changes afterwards; every turn of the secretary carries a digest.

**What this reverses or changes.** Each line names the rule or contract as it stood.

| # | Until 2026-11-29 | With the board | By |
| --- | --- | --- | --- |
| 1 | `depends` of a brief names only earlier entries of the same brief | kept for `depends`; a task may also come `after` any task of the group that is not cancelled, and the secretary may add a task | the owner, point 6 |
| 2 | R-30: the main line carries requests, briefs, task cards, decision requests, approval cards, summaries and confirm cards | it also carries meeting cards, the summary of a requirement and the cost reminder; a task is one line there, not a card | the owner, point 7 |
| 3 | R-161: task cards in the main line, a task strip above it, threads at the foot of a task card | task cards and their threads are on the board; the strip is gone | the owner, point 7 |
| 4 | R-23: nothing starts before the brief is confirmed | holds for the first work of a requirement and for every brief; inside a confirmed requirement the secretary may add up to 3 tasks, each visible and cancellable | the owner, point 6; the number by the coordinator |
| 5 | R-22, the workflow | adds the offer of a design meeting, the outcome as a brief with agreements, the whole acceptance and the archive | the owner, points 2, 5 and 6 |
| 6 | R-31: progress and discussion between AIs go in the task's thread | what AIs settle while they work goes on the board; the thread keeps short progress, the report, the reviews and calls | the owner, point 3 |
| 7 | R-10: no repository is registered with a group | a group may name its shared repository as one line of text; the platform checks only that it is there when a requirement's work spans computers | the owner, point 5; the form by the coordinator |
| 8 | K-29: the secretary is told to pick a reviewer on the assignee's computer | the home refuses the work until a shared repository is declared, and a submission then names its branch and commit (R-174) | the owner, point 5 |
| 9 | [the closing step](2026-11-27-secretary-closing-step.md), task by task | for a requirement with several tasks, once, after the whole acceptance; a requirement with one task is as before | follows from point 5; the planning lead |
| 10 | R-60 and rows 21 and 22 of the task machine count posts in a thread | a board command of an AI that wakes an AI on a task counts a round of that task; a person's board command on the requirement is a person's word in its tasks | the owner, point 5: wake-ups of the board count in the cap |
| 11 | R-12: what carries over between tasks is the ledger and the notes | the notes, and while a requirement is open its board section | the owner, point 6 |
| 12 | R-135 and R-102: only the ledger and the notes are exempt from retention | the board of a requirement that is not archived is exempt too; what is kept at the archive becomes notes | the owner, point 5; the period by the coordinator |
| 13 | protocol `v` 3 ([record](2026-11-26-groups-workspaces.md)) | `v` 4; no migration, and exports of the release before are accepted | the coordinator |
| 14 | row 23: a task is quiet when its thread is | activity includes the assignee's board writes | the planning lead: AIs talk on the board now |
| 15 | row 5: a submission is its text | it carries `branch` and `commit`, required with a shared repository | the owner, point 5 |
| 16 | row 7: a failed review sends the work back | for an acceptance task it ends the task | the owner, point 6: only the faulty part is reworked |
| 17 | a confirm card's request is a message, a call or a task's request | also a meeting card, for a colleague's AI that is to attend | the owner, point 6, with R-51 |

**Changed since by the decision of 2026-12-10** ([simpler task flow](2026-12-10-simpler-task-flow-and-group-deletion.md), which owns what replaced it). These parts of this decision were built and are gone from the code, and the contracts no longer describe them:

- Whole acceptance of a requirement with several tasks: the acceptance task, rework tasks after a failed one, the `accepting` and `accepted` stages, the notices `req_accepted` and `accept_failed`, and the stop after three failed rounds (rows 5, 9 and 16 of the table above, and the unit scenarios A12.31 to A12.35, A12.62 and A12.65, which no scenario file carries any more).
- The offer of a design meeting for every new request (owner's point 2): the secretary offers one when it wants to split the request, and otherwise decides alone, or starts one itself as already started. The card has no preselected action and carries the secretary's recommendation (decision of 2026-12-03, [how the secretary decides](2026-12-03-how-the-secretary-decides.md)).
- What the secretary keeps when it archives a requirement (rows 11 and 12: "what is kept becomes notes"): nothing, unless a person asks for a note.
- The protocol `v` 4 of row 13: it is `v` 6 now (5 with rc.16, 6 with the decision of 2026-12-10).

Everything else in the table and the list above is as shipped. Brief confirmation is unchanged, and so is the rest of **Kept** below.

**Four places where a rule and the code disagreed** were found while the board was designed. All
four are settled by correcting the rule's text; none needed code.

| Rule | It said | The code does | The rule now says |
| --- | --- | --- | --- |
| R-12 | the ledger carries over to new tasks | only notes are put into a first turn | what carries over is the notes and the board section; the ledger is the record of scored reviews for people |
| R-33 | a woken AI "reads context first" | the platform reads nothing for it | it is given the message and the board changes since its last turn, and reads what else it needs with its tools |
| R-30 | the main line carries only cards and requests | an AI may post a plain message, a question or a call there, and the secretary's instructions rely on it | the rule lists them |
| R-114 | calls count toward the 10-round limit | a call outside a thread counts nothing | calls in a task's thread count; outside a thread the nesting depth and the hourly cap bound them |

**Kept.** One assignee per task (a reviewer too, until the decision of 2026-12-10). "Done at the report (at the review, until 2026-12-10); final means gone": rework is a
new task. A started task is never sent back to `queued`. The home reads no entry's text to decide
anything (R-2), the secretary writes no code (R-21), and the node runs no `git` (R-137). R-3, R-52,
R-64 and R-111 are unchanged.

## Alternatives considered

**An entry as a message of a new kind in a task's thread.** This was the proposal of the study
that preceded the design, for a board per brief that wakes nobody. It lost when the board gained
rules: the home judges a collision of claims, a settled blocker and a stale claim from rows it
holds in memory, and messages are on disk only; every host shows the board in the turns of its sessions and
holds state rows already; tasks are state rows, and the owner's point 7 puts tasks and entries in one
view.

**A task view beside the board.** The first version of the design kept the task strip and the task
cards in the chat and added the board next to them. The owner's point 7 ended it.

**A "done" entry written for a finished task.** The independent review proposed that the home
write a board row when a task passes. It lost to showing the task row itself: the row carries the
branch and the commit from its submission, so one source says what state a task is in.

**Several assignees on one task.** "Two AIs do one thing together" is several tasks of one
requirement on one board, with one acceptance of the whole. One assignee per task keeps every rule
of the task machine.

**Reopening a done task after a failed acceptance.** It would undo "final means gone" and
everything that follows a done task. A rework task fixes the part; the first version's exception
that sent a started task back to the queue was cut as well.

**Two cards after a meeting**, one for the plan and one for the agreements. One brief carries
both, so a person confirms once.

**New group settings and a migration.** The first version added seven members to `limits` and a
migration for them. The review's cuts made them constants: every new field of a row is optional,
and one value, the cost reminder, can be changed per requirement.

**A second escalation by the platform for a stale entry.** Cut: the secretary is told once per
version and escalates by its own judgement.

**Matching claims by path prefix or pattern.** Not built: a wrong match would block work. Claims
are compared as written.

**Tokens or money per requirement, and a hard stop at the cap.** No CLI reports cost per task, and
the owner asked for a reminder.

**A check that the repository, a branch or a commit exists.** It would need the node to run `git`
(R-137).

**A spatial canvas or a graph of entries.** Grouped lists show the kinds and their links on a
phone too (R-3).

## Consequences

- Turns are longer (the budgets are in the host's `turn_board.go`: 6144 bytes of section on a first turn and 2048 of changes later): up to 6 KiB of board on a first turn, 2 KiB later, and a meeting adds up
  to 15 turns before any work starts (K-43). Cost is counted in wake-ups, which are not tokens.
- The discipline of the board rests on instructions: the platform checks the form of an entry and
  never its sense (K-41). A claim is free text, and two spellings of one part do not collide
  (K-42).
- The shared repository is a person's statement (K-45); K-29 and K-30 stay.
- Every node and browser of a group is updated together (K-46).
- The mapping from a task row to its entry is written twice, in the host and in the browser, and
  held together by one table of cases (K-48).
- Still not shown by any test: that a model claims before it edits and reads the task lines instead of
  asking; that three rounds are enough for a real design question; the byte budgets of a turn
  against real sections; the size of a first read with several large open requirements.
- The owner asked that another AI build the board (point 4). The unit plan departed from that:
  seven of its twenty units stayed with the planning side, namely the five seams that every other
  unit leans on, the text every AI reads each turn, and the look of the panel.

## Verification

Checked on 2026-12-16 against `main` at `11eb54609`, by reading the code, the contracts and the scenario files; the scenarios were not run for this record, and the acceptance suites run in CI.

- Built by the units of the plan, in pull requests 470 to 500 (contracts, wire shapes, requirement and board rows, entries and wake-ups, briefs and tasks in a requirement, board tools and turn context, the board page, the chat task line and the removal of the strip). `internal/proto/board.go`, `internal/home/board_rows.go`, `board_wake.go` (the six wake-ups W1 to W6), `board_timers.go`, `cmd_board.go`, `cmd_meeting.go`, `cmd_req.go`, `cmd_taskadd.go` (`taddLimit = 3`), `req.go` (`reqCap = 200`, the shared-repository check `repoOK`), `cmd_report.go` (branch and commit of a report), `retention.go` (90 days), and `internal/host/turn_board.go` (the section budgets and the secretary's digest) are the code.
- Acceptance: of the 78 scenarios A12.1 to A12.78 of [the acceptance list](../../../../planning/steps/board-acceptance.md), every one except A12.31 to A12.35, A12.62 and A12.65 is named in a feature file or test under `features/` or `web/src`; those seven are the whole-acceptance scenarios, removed with it. A pass was not observed here.
- Shapes: the golden files of `internal/proto/testdata` (`row-board-*.json`, `fetch-rev.json`, `wire.json`) are read by the Go tests, and the web tests read `wire.json` (`web/src/lib/proto.test.ts`).
- A data directory from before the board opens without migration: `internal/home/legacy_test.go` covers the pre-2026-12-10 shape.
- The task strip is gone from `web/src` and `internal`; the board page is `web/src/components/board/`.

## Related

- [The group board](../../../../planning/contracts/board.md), the contract
- [Product rules](../../../../planning/product-rules.md), "The board", R-170 to R-179
- [Risks](../../../../planning/risks.md), K-41 to K-48
- [One kind of group, connected AIs and workspaces](2026-11-26-groups-workspaces.md)
- [The secretary arranges each task's closing step](2026-11-27-secretary-closing-step.md)
- [Simpler task flow and group deletion](2026-12-10-simpler-task-flow-and-group-deletion.md): ended whole acceptance and the meeting offer for every request
