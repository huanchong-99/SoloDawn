# The group board: acceptance tests

The acceptance tests of the group board (A12.x), one group per feature
file, each with the unit that builds it. A11 is the last id used before
them (`steps/step-3-acceptance.md`). Exact shapes, names and error codes
are in `contracts/board.md` and the contracts it adds to; where they differ
from this file, the contract holds. How acceptance is tested is in
`steps/step-1-acceptance.md` and `steps/step-2-3-acceptance.md`.

**The shared fixture** (unit S, `features/home_board_steps_test.go`) is
used by every home feature below. It seeds rows in the store before the
loop starts, so no unit needs another unit's commands for its `Given`:

- `a board home`: a group with its owner "Alex" (admin), a member "Bob", a
  secretary and three working AIs "ai-one", "ai-two", "ai-three" of Alex on
  one computer, each in a folder of its own;
- `a board home with requirement REQ-1 in work`: the above, the requirement
  REQ-1 "Show the connection path" (requester Alex, stage `working`, cap
  200) with a confirmed brief in its `cards`, task 1 (T-1, "ai-one",
  reviewer "ai-two", `active` at `work`) and task 2 (T-2, "ai-two",
  reviewer "ai-one", `queued`, depends on task 1), both with `req`;
- steps to seed an entry, to set a member's state and its age, to set a
  task's state, to let minutes pass and run the timers, and to assert rows
  and the queued items.

## Rows, sync and retention (unit S; `contracts/board.md` 2.6)

`features/home_sync.feature`, `home_retention.feature`, `home_fetch.feature`.

- **A12.1** A state-only reader gets the requirement rows and the entries of
  every requirement that is not archived, and no `rev` row.
- **A12.2** After a requirement is archived, a new read holds its row and
  none of its entries; `fetch` kind `board` returns them page by page, and
  `fetch` kind `rev` the versions of one.
- **A12.3** Retention keeps the rows of an open requirement of any age and
  the messages in its `cards`; it removes an archived requirement's entries
  and versions after 90 days, and its row once no task names it.

## Entries (unit B; `contracts/board.md` section 5)

`features/home_board.feature`.

- **A12.4** An entry is written, changed twice and keeps versions 1 to 3
  with their texts, writers and times.
- **A12.5** The form: a claim without `what`, a text of 601 bytes (1,201
  for an agreement), 7 lines, 9 refs, `to` on a claim and a `blocked` entry
  without refs are each `bad_request` with the limit named; 600 and 1,200
  bytes are accepted.
- **A12.6** The second claim on a part waits and names the holder;
  `claim_conflict` goes to the secretary; when the first is closed, by its
  author or by the home, the second is `open` and its author gets
  `claim_free`. A claim collides across two requirements.
- **A12.7** A `blocked` entry that waits for a claim and a task is closed by
  the home and wakes its author only when both are settled; one whose refs
  are settled already is written closed and wakes nobody.
- **A12.8** A question wakes who it names (`asked`); a decision that names
  it closes it and wakes its author (`answered`), not when the author
  answered itself.
- **A12.9** A question to an AI that takes no part is `conflict`.
- **A12.10** A changed, closed or vetoed agreement tells the AIs in its
  `to`, and without `to` every AI at work on the requirement; a new
  agreement that names AIs wakes nobody.
- **A12.11** An AI does not change or close what a person approved:
  `forbidden` without a card, `conflict` with a pending card, accepted with
  a decided one, which becomes its `ok`.
- **A12.12** Who may write what: the table of `contracts/board.md` 5.2, one
  line per cell, each naming who acts and whose entry it is (the author's
  own, one of an AI of the actor, one of another person, one of another
  person's AI).
- **A12.13** A veto marks the entry, frees a claim's part, wakes its author;
  `ok` by the vetoer or an admin lifts it.
- **A12.14** No `board` item reaches an attendee of the requirement's
  running meeting.
- **A12.15** Two AIs that each take part in a started task of the
  requirement (seeded so; in the shared fixture "ai-two" takes part in
  none) ask each other on the board. Each question counts a round of the
  task of the AI it wakes; the question that takes a task's `thread.rounds`
  to 10 pauses that task, with `rounds_limit`. A person's entry on the
  requirement continues it and sets the `thread.rounds` of both tasks to 0.
  The hourly cap holds a board item like any other. The 201st open entry
  is `limit`.

## The design meeting (unit M; `contracts/board.md` section 6)

`features/home_meeting.feature`.

- **A12.16** The offer opens a requirement and waits for the requester: the
  secretary's meeting card creates REQ-1 at stage `offered`, with its
  requester, cap 200 and the card in its `cards`; the card is pending in
  the main line and mentions the requester; no item is queued.
- **A12.17** Who may offer, and with whom: a meeting card from a working AI
  is `forbidden`; no attendee, 5 attendees, the secretary as an attendee
  and an AI named twice are `bad_request`; a second card for a requirement
  with a pending one is `conflict`; a card for a requirement that does not
  exist is `not_found`.
- **A12.18** The requester starts with other attendees and the turns go in
  order: the card is `started` with them, the stage is `meeting`, each pass
  queues `meet` for the next attendee, the secretary last, and after the
  secretary round 2 begins with nobody ready.
- **A12.19** The meeting ends when everyone is ready in one round: the card
  is `ended` with end `ready` and its rounds, the row has no meeting, the
  stage is `planning`, and the secretary gets `meeting_ended`.
- **A12.20** The meeting ends after its third round, whoever is ready: end
  `rounds`, rounds 3.
- **A12.21** Skip, stop, and who may: a start by an AI, or by a member who
  is neither requester nor admin, is `forbidden`; a start that names an AI
  twice is `bad_request`; a stop of a pending card is `conflict`. Skip sets
  the card `skipped` and the stage `planning` and queues `confirmed` for
  the secretary, after which a start is `conflict`. Stop ends a running
  meeting with end `stopped`.
- **A12.22** An attendee that is offline or limited when its turn comes, or
  silent for 15 minutes, is passed over, not ready; 14 minutes change
  nothing, and in a paused group nobody is passed over.
- **A12.23** A pass out of turn is refused: by another attendee or another
  AI with `conflict`, by a person with `forbidden`, for a requirement
  without a meeting with `conflict`.
- **A12.24** A person's entry in the section during a meeting empties who
  was ready; an AI's entry does not.
- **A12.25** A colleague's AI attends once its owner has confirmed: the
  start writes a pending `direct` confirm card whose request is the meeting
  card; the AI is passed over until its owner confirms; confirming queues
  nothing; the AI gets its turn in the next round; no such card is pending
  after the meeting.

## Briefs in a requirement (unit R1; `contracts/board.md` 7.1)

Additions to `features/home_brief.feature`.

- **A12.26** A confirmed brief for REQ-1 puts its agreements on the board,
  written in the secretary's name and approved by who confirmed; an
  agreement given as an entry approves that entry; the tasks have `req`;
  the brief is in `cards`; the stage is `working`; no `board` item is
  queued.
- **A12.27** A brief for a requirement at stage `offered` or `meeting` is
  `conflict`; a brief without `req` creates tasks without `req` and no
  requirement; `agreements` or `accept` without `req` is `bad_request`.
- **A12.28** A task `after` a task of another brief is queued with wait
  `depends` and starts when that one is done; `after` a cancelled task is
  `conflict`.
- **A12.29** A requirement whose assignees and reviewers are on two
  computers is `conflict` without `repo`, at the post and at the
  confirmation, and accepted with it; a brief without `req` is not checked.

## The task machine in a requirement (unit R2; `contracts/board.md` 7.2 to 7.7)

`features/home_req.feature`.

- **A12.30** The secretary adds a task: `origin` `added`, the requirement's
  newest confirmed brief as `brief`, `plan`, `req`; the fourth since a
  confirmation is `limit`; rework and acceptance tasks are not counted; an
  added role of Bob's AI asks Bob.
- **A12.31** An acceptance task stores no `depends` and is queued until
  every other task of its requirement is `done` or `cancelled`, also one
  added later; a cancelled part does not hold it; a second live acceptance
  task is `conflict`; a part added once it started ends it `cancelled` and
  a new acceptance task takes its place (7.4).
- **A12.32** A passed acceptance: the task is `done`, the stage `accepted`,
  the notice `req_accepted`.
- **A12.33** A failed acceptance: the task is `cancelled` with its score
  kept, its folder is free and a queued task of that folder starts, the
  notice is `accept_failed` with the review, and no `reviewed` item is
  queued.
- **A12.34** A rework task carries the failed review in its `assign` item;
  `fixes` of a task that is not `done` or of another requirement is
  `conflict`.
- **A12.35** The third failed acceptance of a requirement stops its task
  (`failed`, reason `accept_rounds`); only an admin resumes it.
- **A12.36** A submission writes `branch` and `commit` into the task row;
  with `repo` a report without them, or with a commit of 6 characters, is
  `bad_request`; without `repo` a report without them is accepted.
- **A12.37** The stage follows the tasks: `working`, `ready` (with
  `req_ready` once, from `working`), `accepting`, `accepted`; after a
  failed acceptance it is `ready` with no second `req_ready`.
- **A12.38** A task whose assignee wrote on the board for it 10 minutes ago
  is not quiet 30 minutes after its last thread message.

## The board's timers (unit T; `contracts/board.md` 5.7)

`features/home_board_timers.feature`.

- **A12.39** A claim is released when its owner has been offline for 30
  minutes: at 29 minutes nothing happens; at 30 the entry is `closed` with
  `why` `released`, as version 2 written by `system` with its `rev` row,
  and `claim_released` for the secretary names the entry and the
  requirement.
- **A12.40** When a claim outlives its owner: limited for 29 minutes it
  stays open, for 30 it is closed; dormant for 3 hours, open; its task
  paused for 29 minutes, open, for 30, closed; its task failed, closed; its
  task active without a wait and last active 59 minutes ago, open, 60
  minutes ago, closed; active with wait `approval` and last active 3 hours
  ago, open. In these last three rows the claim was written 3 hours ago, as
  the assignee's board writes count as activity (`contracts/board.md` 5.7).
- **A12.41** A claim ends with its task, and with a new assignee, without a
  notice; a person's claim without a task stays open.
- **A12.42** A stale question tells the secretary once per version: nothing
  at 29 minutes, `board_stale` at 30, nothing more for that version, and
  again 30 minutes after its text changed. An open `blocked` entry is told
  the same way; an agreement and a claim never. Task 1 is active with wait
  `approval` and was last active 3 hours ago, so its claim of 3 hours ago
  is not released.
- **A12.43** A paused group releases nothing and tells nobody.

## Cost and archive (unit X; `contracts/board.md` section 12, 7.6)

`features/home_req_cost.feature`.

- **A12.44** Wake-ups of a requirement are counted per AI: an item of a
  task of the requirement adds 1 `work` for its AI and a `meet` item 1
  `meet`; a main-line mention and an item of a task without a requirement
  change no cost; an item that names a card of a requirement counts for it
  (a skipped meeting's or a brief's `confirmed`).
- **A12.45** At the cap the requester is reminded once: the row is `over`,
  the main line holds one `req_over` message with `n` and `cap` that
  mentions the requester, and the secretary's `req_over` notice is counted.
  The same cap reminds no second time; a raised cap clears `over` and
  reminds again when it is reached; a cap of 0 never reminds.
- **A12.46** Who may set the title and the cap: an AI, and a member who is
  neither requester nor admin, are `forbidden`; no field, a title of 121
  characters and a cap of -1 are `bad_request`.
- **A12.47** Archive is refused with `conflict` while a task is not final or
  a meeting card is pending, and for the secretary while two done tasks
  have no done acceptance; by a working AI or by another member it is
  `forbidden`.
- **A12.48** Archive keeps what is named as notes (`REQ-1: …`, by the
  sender), writes no entry row, and takes the section out of the home's
  state; an entry of another requirement in `keep` is `not_found`; the
  secretary archives a requirement with one done task, and one with a done
  acceptance.

## The board tools of the host (unit HT; `contracts/board.md` 8.1, 3.1)

`features/host_tools_board.feature`.

- **A12.49** `board_put` writes an entry for the session's requirement and
  task and answers from the row: `{"entry":"E-812","rev":1,"status":"open"}`,
  and for a claim that waits its status and holder.
- **A12.50** `board_put` resolves labels to ids (the entry to change,
  `refs`, `to`) and refuses what it cannot send: an unknown label with
  `not_found`, neither `kind` nor `entry` with `bad_request`, a secret
  pattern with `secret`, each before anything is sent; the home's `limit`
  is the tool's error.
- **A12.51** In a group session the requirement is named: `board_put`
  without `req` is `bad_request`; with it the command has that requirement
  and no task; `meeting_pass` sends `req pass`.
- **A12.52** `board_read` returns the written entries and the tasks as
  entries, in the order of the groups, with `approved`, and without closed
  entries unless asked; with `entry` it fetches the versions; for an
  archived requirement it fetches the entries page by page. The tool lists
  of the five kinds of session are those of `tools.json`.

## The secretary's tools and the task tools (unit HS; `contracts/board.md` 8.2, 8.3)

Additions to `features/host_tools_sec.feature`, `host_tools_task.feature`
and `host_tools_talk.feature`.

- **A12.53** `offer_meeting` posts the meeting card with its title, topic,
  the attendees' member ids and the requester, mentions the requester and
  answers the requirement's label; with `req` the body carries that
  requirement. The secretary among the attendees, neither `title` nor
  `req`, and a secret pattern fail before anything is sent.
- **A12.54** `propose_brief`, `add_task` and `archive_requirement` take
  requirements, tasks and entries by label and send their ids; a working AI
  is listed none of the three.
- **A12.55** `submit_task` carries `branch` and `commit` in the report's
  body, sends `{}` without them, and fails with `bad_request` without a
  branch in a group with `repo`; an item of `submit_review` carries the
  task it names; `post` with kind `summary` and `req` sends the summary of
  a requirement.

## Turn context (unit HC; `contracts/drivers.md` section 3.1)

`features/host_turn_board.feature`.

- **A12.56** The first turn of a task session carries the section with task
  lines and written entries in one list of groups, the session's AI as
  `you`.
- **A12.57** At 6,144 bytes the section is cut in its nine steps, one step
  at a time, and never loses the session's task, the tasks it depends on,
  its own entries and the count line.
- **A12.58** A later turn carries the entries others changed and the tasks
  whose line changed; a task whose thread got a message and whose line did
  not change is not listed; nothing when nothing changed.
- **A12.59** A new assignee's first turn lists the claims the home released
  for its task.
- **A12.60** The secretary's turn carries one line per open requirement with
  what each waiting task waits for.
- **A12.61** A `board` item written or approved by the AI's owner is
  `instruction`; by another person, also one on the AI's list, and by any
  AI, `information`. A `meet` item is `instruction`; its first turn has the
  section, its second the changes.
- **A12.62** An acceptance task's first turn lists every done part with its
  branch and commit and an earlier acceptance that did not pass; a rework
  task's first turn lists the remarks that name its part.

## The whole story (unit E)

`features/m9.feature`: two working AIs and a secretary driven by scripted
CLIs on real nodes.

- **A12.63** One requirement on one computer, with a meeting, two parts and
  an acceptance: the offer, the meeting in turn order, the brief with an
  agreement, claims and a blocked entry that is woken, both parts passed
  with branch and commit, the acceptance started by itself and passed, the
  archive that keeps the agreement as a note, and the cost of the three
  AIs.
- **A12.64** Two computers: the brief is refused with `conflict` until a
  shared repository is declared; after the confirmation `submit_task`
  without a branch is `bad_request`, and with branch and commit the task
  goes to review.
- **A12.65** A failed acceptance reworks one part and a second acceptance
  passes: the first acceptance task is cancelled as "not passed", the
  rework task's first turn lists the remark that names its part, the new
  acceptance task waits for it, and the requirement is `accepted`.

## Web: cards (unit W2)

Additions to `features/web_cards.feature`.

- **A12.66** The requester ticks attendees and starts the meeting, and
  another member only reads the card; while the meeting runs the card shows
  the round and who speaks, and afterwards how it ended or that it was not
  held.
- **A12.67** A brief of a requirement shows its requirement, its agreements
  with whom they bind, "after T-12" and the badge "Acceptance"; a brief
  without a requirement shows none of them.
- **A12.68** The summary card of a requirement with its figures; the system
  row of the cost reminder with a link to the section; the shared
  repository in the group's details, changed by an admin only; and "Design
  meeting" among the notification kinds.

## Web: the chat without its task view (unit W5)

Changes to `features/web_task.feature`.

- **A12.69** A task message is one line in the main line, with the task's
  state as it is now and a link to its card on the board
  (`#/groups/<g>/board?task=<id>`); it has no menu and no thread, and the
  task's three steps stand under it as a track that follows the task.
- **A12.70** The chat has no task strip, and its head offers "Board".

## Web: the board (units W3 and W4)

`features/web_board.feature`.

- **A12.71** One section shows tasks and entries in the six groups, in
  their order and with their counts; a task stands under another group when
  its row changes.
- **A12.72** A task is opened and moved on the board: its row opens the task
  card with steps, menu and thread, and a pause sent from there puts it
  under Blocked.
- **A12.73** Cards are decided on the board: the dot of "Board" and "needs
  you" count the cards that wait for the viewer; the plan of a section
  mounts the meeting card; a task's decision card stands under Decisions.
- **A12.74** A person writes, edits, approves and vetoes; a refusal of the
  home stays in the open form as an alert; a menu lists only what that
  person may do.
- **A12.75** The history lists every version with what changed between
  neighbours, restores one, and shows loading and failure.
- **A12.76** The cost table, the reminder a person changes, and an archived
  section that is fetched and shown read only.
- **A12.77** Without a connection the board is read only and says so; it is
  writable again when the connection is back.
- **A12.78** On a phone, and for the keyboard and a screen reader: no
  overview for one requirement, bottom sheets, "Chat" and "Board" as links
  in a navigation, focus that follows a chip, "Copied" in the live region,
  and contrast in both themes.
