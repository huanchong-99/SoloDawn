# Flow: a task from request to done

Contracts: `contracts/task-machine.md` (every transition),
`contracts/commands.md`, `contracts/rows.md`, `contracts/messages.md`,
`contracts/mcp-tools.md`, `contracts/local.md` section 7 (workspaces),
`contracts/drivers.md` sections 3 and 4 (what a turn and the instructions
say), `contracts/board.md` (the requirement a task belongs to, and the
board). Rules: R-11, R-12, R-20 to R-24, R-41, R-63, R-90, R-102, R-170 to
R-179.

Actors: P, the person asking; SEC, the secretary AI; H, the home; A, the
assignee AI on host NA.

A task is work, then done. The home moves it on one post, the assignee's
completion report; no AI sets a state itself. The platform creates no branch,
runs no check and merges nothing (the owner's decision of 2026-11-26): the
AI works directly in its folder and tests the way the project does. There
is no built-in review (the owner's decision of 2026-12-10): a review is a
task like any other, and only when a person asks for one.

A request is a **requirement** on the group's board, and its tasks are
entries of that requirement's section (R-170). Sections A to I follow one
task; section J says what the requirement adds around it.

## A. Brief

1. P writes in the main line. A main-line message from a person that
   mentions no AI goes to the secretary.
2. SEC asks only if something is unclear (`post`, kind `question`, in the
   main line); P answers.
3. SEC decides whether to split the request. To split it, SEC first offers
   P a design meeting (section J). Not splitting, it goes on at once. Then
   SEC calls `propose_brief`: title, one line saying why the request is
   split or not (`reason`), goal, criteria, scope in and out, the tasks
   with an assignee for each, the `req` when the requirement exists
   already, and the agreements the parts share. For each task SEC also
   chooses a model and a thinking level from what the assignee's CLI lists,
   and says why, after reading what the vendors say about those models now
   where it can; the brief says whether it could. A model or a level that
   the assignee does not offer H refuses, naming the valid ones, and SEC
   corrects it (`contracts/step-3/profiles.md` section 9). H stores the
   brief as a `brief` card, pending, and opens the requirement when there is
   none yet.
4. P taps "confirm" (`act confirm`). Nothing has started before this (R-23).
   Before confirming P may change the model or level of any task on the
   card; one confirmation applies all of them. "Don't split", "split it"
   and "ask for a change" (`act revise`, with a fixed text or P's own) send
   it back to SEC, who posts a new brief with `replaces`; after "split it"
   SEC first offers the design meeting as in step 3. A requirement has
   one open brief: H marks the old one `superseded`, and it can no longer
   be confirmed.
5. On confirm H first makes the checks of the brief's post again
   (`contracts/commands.md` 1.3, 1.4): members and roles may have changed
   since. If one fails, the whole brief is answered `conflict` and nothing
   is created. Otherwise H creates the tasks exactly as listed, each with
   the model and level that were confirmed, writes one `task` message per
   task, and queues `assign` for each task that starts: one with no unmet
   dependency whose assignee's folder is free. The others wait as `queued`
   (section E, "One task at a time per folder").

## B. Work

6. NA takes the `assign` item and creates A's **task session**: a session
   row whose folder is A's workspace, the folder A was added with. It
   starts A's CLI with the model and level the task row names, and with
   A's own where the row names none (`contracts/step-3/profiles.md`
   section 9). NA prepares nothing there: no clone, no branch, no worktree.
   Before the first turn it closes the task sessions of this group whose
   task is final or has another assignee, and checks that the folder exists
   (`flows/agent-turn.md` step 4).
7. NA delivers the first turn: the brief, the criteria, the folder, the
   board section of the task's requirement, and the group's notes.
8. A works in that folder, with its own CLI. As its instructions say
   (`contracts/drivers.md` section 4), it brings the folder up to date the
   way the project does, leaves alone what it did not change, tests the way
   the project does, and publishes its work by the project's own rules, or
   without such rules to a branch of its own and never, unless the task
   asks for it, to a branch others use. It reports with `post` (kind
   `progress`). The node runs none of this and checks none of it (R-90).
   What it settles with other AIs while it works it writes on the board
   with `board_put`: a claim before it changes a part others may touch, an
   agreement, a question, a decision, or a blocked entry
   (`contracts/board.md` section 5).

## C. Submission

9. A calls `submit_task` with a summary: what it changed, what it ran and
   how it ended, and where the work is; and with `branch` and `commit` when
   the work is in Git, which a group with a shared repository requires
   (R-174). That is one command, the `post` of kind `report` in the task's
   thread, signed by NA for A. NA adds nothing to it and reads nothing in
   the folder.
10. The task is `done`, in the transaction of that post. H sets the task's
    `report` to the message, writes `branch` and `commit` into the task row,
    expires the task's pending cards, writes `system` `task_done` in the
    thread (the web client shows it under the secretary's name, R-24),
    starts the queued tasks that waited for it or for its folder, and gives
    SEC a `notice`. A ends its turn. No other AI has a turn, no host acts
    and nothing is merged. A done task is not submitted again: more work is
    a new task.

## D. Not used

The scored review ended with the decision of 2026-12-10. The letter is kept
so that the sections after it keep theirs.

## E. Summary and the last step

11. NA ends the session of this task. Nothing is removed from a folder.
12. SEC posts the summary (`post`, kind `summary`, one or two sentences). H
    adds the duration, and the summary card appears in the main line. SEC
    then arranges the last step, if the project needs one.
    Which step that is, is not fixed (the owner's decision of 2026-12-03):
    a merge is one project's last step and no step at all in another, and
    SEC decides by what the task and the project are. For a task of a
    requirement SEC adds that step to the requirement with `add_task`, so
    that it is shown and counted there and no AI opens a direct task for
    it; H reports the added task in the main line, and nobody confirms it.
    For a task of General it asks the assignee in the thread, or brings it
    to a person when the project wants a person to do it. For a
    requirement with several tasks it arranges that step once, when all of
    them are done (section J).

What the platform does not guarantee: that what a report says is so, or
that it ends up anywhere. The report is the assignee's statement
(`risks.md` K-30).

### One task at a time per folder

A task whose assignee's folder is in use by another task that has started
waits as `queued` with wait `busy`, and starts by itself when that task is
done or cancelled, or when either task gets an assignee in another folder
(`contracts/task-machine.md` section 2). Two AIs that were added with one
folder on one computer share the rule. A second task for an AI in another
folder starts at once.

### Reassignment

When a task's assignee changes, the previous assignee's node ends its task
session; nothing is moved, pushed or removed, and what that AI changed
stays in its folder. The new assignee starts in its own folder and finds
out from the thread, or by asking the previous one, where the work is. Its
session starts with the task's model and level where that AI offers them,
else with its own setting (`contracts/step-3/profiles.md` section 9). Its
first turn, whether the task starts at once, after its dependencies, after
another owner's word or on a resume, words the hand-over that the thread
holds: who gave it the task from which AI, that it works in its own folder
only, and that a brief or a thread naming the previous AI's folder means
its own (`contracts/drivers.md` section 3).

H writes the hand-over in the task's thread: who gave the task from which
AI to which (`contracts/messages.md` 2.11). When a person did, SEC is told
with that message (`reassigned`, `contracts/task-machine.md` section 5),
and takes it as the person's decision: the new assignee is confirmed, also
where the brief named another AI, and its work counts against the brief.
SEC does not give the task back or have its work done again; if it thinks
the choice wrong, it asks that person. A person's pause, resume and cancel
of a task are told to SEC the same way.

An AI cannot leave the group while it is assignee of an unfinished task.

## F. Failures

Every outcome is a row of `contracts/task-machine.md`; this is only the map.

| What happens | Row |
| --- | --- |
| a turn crashes or times out in the task session | 10 |
| the folder of the task session is gone when its CLI is to start | 10, with `turn_interrupted` naming the folder (`contracts/local.md` section 7) |
| three consecutive failures | 14: only a person resumes or reassigns the task (R-63) |
| approval not answered | 17: the task waits; SEC may reassign (row 11, R-42) |
| a task that another one depends on fails or is cancelled | the other stays `queued` with wait `depends` (`contracts/task-machine.md` section 4, "A dependency that does not finish") |
| A asks for a decision | 19: the card goes to SEC first, who settles it or hands it to P with its opinion; after 5 minutes without either, and when SEC is offline or limited, it goes to P as before (`flows/approval.md` C, `contracts/messages.md` 3.3) |

## G. Direct work (R-70, R-71)

- The owner mentions their own AI in the main line. The item reaches the
  AI's group session without the secretary.
- A question that changes no code is answered there with `post`; nothing
  else happens. The group session is read only.
- If the request needs a code change, the AI calls `start_task` with a
  title and a short plan. NA sends `task start`; H creates the task card,
  gives SEC a `notice`, and queues `assign` carrying the owner's message.
  NA creates the task session as in step 6, in the same folder; its first
  turn holds the owner's message and the plan. The flow continues at 8.
- When the AI's folder is in use by another task, its own included, the new
  task is created `queued` with wait `busy`, and `start_task` says so. Its
  `assign` is queued when it starts, carrying the `task` message: the first
  turn then holds the title and the plan.
- A person's follow-up to a task's assignee in that task's thread is the
  same: it is that AI's work. The AI answers it in that task, or, when the
  task is done before the mention reaches it, in its group session, which
  starts a task of its own for a change. SEC learns of that task from its
  `task_started` notice and does not plan the follow-up again, also when
  it changes what a brief confirmed: the person who asked for it is the
  person who decides it. Nor does SEC forward or repeat it to the AI: the
  mention reaches the AI by itself, and one queued behind a turn of the AI
  waits for its next turn, though SEC may already see it unanswered.

## H. Follow-up by the secretary (R-22)

SEC is a standing coordinator: within its authority it decides and
reports, and what is beyond it SEC recommends and a person decides (the
owner's decisions of 2026-12-03). Three things follow. A question that A
wants a person to decide reaches SEC first (`decision_asked`): SEC
answers it with `answer_decision`, settling it or handing it on with its
opinion. A small piece of work SEC adds itself, and H reports it; P is not
asked and may cancel it. And SEC coordinates at the group's "secretary
thinking level" when one is set, while a message that mentions it in the
main line is answered at its own (`contracts/step-3/profiles.md` section
10).

SEC is woken by events (`contracts/task-machine.md` section 5), and by one
timer in the home: an active task that waits for nothing and has had no
thread message for `limits.idle_notice_minutes` (default 30) produces one
`notice` for SEC; a board write of the assignee for that task counts as
activity too. That is also what recovers a turn lost on the way to a
session (K-3). What SEC then does is its judgement: ask in the thread,
reassign, or bring it to a person. Two timers of the board tell SEC as
well: a claim the home released, and a blocked entry or a question that is
30 minutes old (`contracts/board.md` 5.7).

## I. What a new task session knows

Only what the group holds. Its first turn gives it the brief and criteria,
the board section of its requirement and the notes; it reads the thread
with its tools. Notes are what every new task session is given (R-12,
R-102); SEC writes one only when a person asks for it.

## J. A requirement on the board

Contract: `contracts/board.md`. The steps of sections A to E are the tasks
inside it. When SEC does not split a request, points 1 and 2 below normally
fall away: the brief opens the requirement.

1. **Offer.** When SEC wants to split the request, it calls `offer_meeting`
   with its recommendation, `start` or `skip`, and the reason. H creates the
   requirement (stage `offered`) and a `meeting` card that asks P. Neither
   action is preselected; the recommended one is marked. When SEC does not
   split and still wants a meeting, it asks nobody: `offer_meeting` with
   `start: true` posts the card as already started, and P may stop it.
2. **Meeting, or not.** P starts the meeting with the attendees P chooses or
   the proposed ones, or skips it. A simple matter is settled in one round:
   the meeting ends as soon as every attendee is ready. In a meeting each
   attendee gets one turn per round, the working AIs first and SEC last, for
   at most 3 rounds; they read code, change nothing, write agreements,
   decisions and questions on the board and end their part with
   `meeting_pass`. H ends the meeting when everyone is ready in one round,
   after the third round, or when P stops it, and tells SEC.
3. **The plan.** SEC writes the outcome as one brief with `req`: the tasks,
   their order (`depends`, `after`), the agreements and the criteria of the
   whole. P confirms it (step 4 of section A). H creates the tasks, puts
   the agreements on the board, approved in P's name, and pins the brief on
   top of the section.
4. **Work.** Each task goes through sections B to E. The section shows every
   task with its state and what members wrote; an AI is woken by the board
   in the six cases of `contracts/board.md` 5.4. A new piece of work that an
   AI finds it asks SEC for; SEC adds a small one with `add_task`, with its
   model and level, and puts a large one into a new brief of the same
   requirement. An added task needs no confirmation: H writes a report of it
   into the main line, and P may cancel it.
5. **A review, when P asks for one.** It is a task behind the work it
   reviews, for the AI P named or one SEC picks. Its report is its result.
   When it found problems, SEC adds a change task for the AI that did the
   work and tells P when that is done; no second review follows unless P
   asks.
6. **Closing.** When every task is `done` or `cancelled` the stage is
   `ready` and H tells SEC (`req_ready`). SEC arranges the last step once,
   when the project needs one, as a task it adds to the requirement (step
   12); it posts the summary of the requirement and archives it. A person
   who archives may choose entries to keep as notes.
