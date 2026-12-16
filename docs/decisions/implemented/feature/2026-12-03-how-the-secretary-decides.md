# Agent Note: How the secretary decides: it recommends, chooses per task, reports, and takes questions first

Status: implemented

## Problem

The rc.15 test on two computers, on 2026-12-03, showed five places where the secretary either asked
a person for too much or decided too little.

- A one-page to-do list got a design meeting, which took minutes to reach its second round. The
  contract said that every new requirement gets a meeting card, and the card proposed the meeting
  ([board](../../../../planning/contracts/board.md), 6.1).
- Every AI ran every task with the one model and thinking level its owner had set on its member
  card, whatever the task was ([profiles](../../../../planning/contracts/step-3/profiles.md),
  section 1).
- A working AI that wanted a person to decide something went straight to the person. In the test a
  reviewer waited for a person to say how to review a small task.
- When the secretary added a task to a requirement, nobody could see what it had chosen for it.
- After a passed review the secretary was told to arrange "the closing step, such as a merge"
  ([the earlier record](./2026-11-27-secretary-closing-step.md)), and a
  test finding proposed to count the merge as the fixed last step of a requirement.

## Decision

The owner decided the following on 2026-12-03, during the rc.15 test and in the discussion that
closed it. His words are translated from the Chinese of the coordinator's decision log, which is
not in the repository. This record continues
[the secretary arranges each task's closing step](./2026-11-27-secretary-closing-step.md):
that record stays as it is, and point 6 below changes one thing in it.

1. **The meeting card has no default.** The secretary judges how large the request is, recommends
   holding the meeting or going without, and gives a reason in one sentence. The recommended
   option is highlighted. The person decides: "the secretary judges which option is recommended;
   whether to hold the meeting is still decided by a person". The secretary does not choose for
   the person and does not skip the card. A meeting that is held settles a simple matter in one
   round. The owner first said the card should default to no meeting and then corrected himself:
   "do not have a default at all, let the secretary judge".
2. **The secretary chooses the model and the thinking level for each task.** It may choose only
   from the models that are available, and it uses a web search to learn about them, "and does not
   judge only from the knowledge the secretary's own AI has". What the person names comes first: in
   the request, or by changing the choice on the brief. The brief shows who does each task, with
   which model and level, and why, and the person confirms once, which applies all of it.
3. **The setting of each AI stays, and the group gets one more.** An AI that is mentioned with a
   question answers with its own setting: "this default cannot be deleted yet". Added is a
   "thinking level of the secretary".
4. **The secretary decides how a review is done.** It tells the reviewer which way to check, by
   the size of the task, "as far as possible without disturbing a person". A small task is read,
   and only when something is really stuck is a person asked. Nothing is fixed in code: "what can
   be handled in a small circle is handled there".
5. **What the secretary adds itself needs no confirmation, only a report.** "He is like an
   employee. The secretary is my employee; what he did, he reports to me, he sends a message, and
   I do not have to press confirm each time." The report says what was added, who does it, and
   with which model and level.
6. **The last step of a task is not fixed.** A merge is not a fixed last step, because sometimes
   no merge is wanted; the secretary decides by the task what the last step is. "You do not fix
   any decision." This replaces the test finding that proposed the merge as the last step of a
   requirement. The earlier record's rule that the secretary arranges the step, and that the
   platform merges nothing, stands.
7. **The secretary is a standing coordinator.** "The secretary should coordinate over the long
   run. When a new task turns up along the way, the secretary should handle it itself, deciding
   and recommending by best practice, and so move things forward." The coordinator recorded three
   gaps on that day, the first being that a working or reviewing AI that wants a person's decision
   did not pass the secretary first; the principle is that the secretary decides within its
   authority and reports, and recommends to a person what is beyond it.

How it is carried was chosen by the coordinator under the owner's delegation, on 2026-12-04, and is
in the contracts:

- The meeting card carries `recommend` and `reason`
  ([board](../../../../planning/contracts/board.md), 4.2 and 6.1).
- A brief's task, `task add` and the task row carry `model`, `effort` and `check`; the brief also
  carries `why` and whether the secretary could look online; the person's changes travel in the
  one `confirm` ([messages](../../../../planning/contracts/messages.md), 2.1;
  [commands](../../../../planning/contracts/commands.md), 1.4;
  [profiles](../../../../planning/contracts/step-3/profiles.md), section 9).
- Each AI's host reports what its CLI lists, and the secretary's turn shows it. The home compares
  no choice of a person with that list ([rows](../../../../planning/contracts/rows.md), section 2).
  Until 2026-12-16 it compared none of the secretary's either; since then it
  [refuses one that the AI does not offer](../bug-fix/2026-12-16-the-secretary-names-only-offered-models.md).
- The group row carries `secretary_effort`, which an admin sets
  ([profiles](../../../../planning/contracts/step-3/profiles.md), section 10).
- The home writes the report of an added task in the transaction of `task add`
  ([messages](../../../../planning/contracts/messages.md), 2.5).
- A decision card of a working AI is first `asked`: the secretary settles it or hands it to the
  people with its opinion, the home hands it on after 5 minutes, a person may answer at any time,
  and no card waits for a secretary that is offline or limited. A card goes to the secretary only
  when the secretary's owner could decide it themselves, being among the people it was put to or
  an admin: an AI acts for its owner, and a member may make their own AI the secretary of a group
  that has none. The secretary's answer adds its opinion to the card and rewrites nothing the
  asking AI signed
  ([messages](../../../../planning/contracts/messages.md), 3.3;
  [task machine](../../../../planning/contracts/task-machine.md), rows 19 to 20).
- The protocol version becomes 5 ([board](../../../../planning/contracts/board.md), 2.8).

The coordinator also added details the owner did not decide one by one: the secretary keeps what
it read about the models as a note and uses it again, uses official pages only, and says on the
brief when it could not look online.

## Alternatives considered

**The meeting card defaults to no meeting.** This was the owner's first wording on 2026-12-03, and
he withdrew it in the same conversation for no default at all (point 1).

**The secretary skips the meeting by itself for a small request.** Rejected by the owner: the
secretary recommends, and a person decides (point 1).

**The secretary chooses a model from what it knows.** Rejected by the owner: it must look the
models up and may choose only from those available (point 2).

**Remove each AI's own setting once the secretary chooses per task.** Rejected by the owner: the
setting is what an AI answers with when it is mentioned (point 3).

**A confirmation for every task the secretary adds.** Rejected by the owner: a report is enough
(point 5).

**The merge as the fixed last step of a requirement.** Proposed by a finding of the rc.15 test and
replaced by the owner's decision that no last step is fixed (point 6).

## Consequences

- **A question reaches a person later.** With a secretary that is running and does not answer, a
  decision waits up to 5 minutes before a person is asked. The coordinator accepted this; a person
  can answer the card before that.
- **No model is chosen for the reviewer.** The owner spoke of the secretary choosing "for each task
  and review". The brief card he approved has one model and level per task, for its assignee; a
  reviewer runs with its own setting. This is recorded as a known deviation of rc.16.
- **Whether each CLI's session can search the web is not verified.** Where it cannot, the brief
  says that the models were not looked up, and the choice is the secretary's own judgement.
- **A level that changes between turns restarts the secretary's CLI process.** The secretary's own
  level and the group's may differ, and a level is passed when the process starts.
- **Everything here rests on instructions.** What the secretary recommends, chooses, settles or
  hands on is its judgement; the platform stores and shows it and checks its form only.
- **Older nodes cannot connect.** With protocol version 5, a node of rc.15 must be updated before
  it works with a web client and a home of rc.16.

## Verification

- Implemented across PR #565 (secretary contracts and golden files), PR #569 (web `asked` decision card state and brief fallback label), PR #570 (secretary closing-step instructions), PR #573 (host tools, per-task model/effort/check, offers, and turn texts), PR #579 (home `asked` cards, `settle`/`refer`, 5-minute hand-on timer, and board approval guard), PR #583 (wire protocol version 5), and PR #584 (host turn-text header-forging protection).
- A meeting card has no preselected action, marks the secretary's recommended option with its reason, and shows none when no recommendation is set (PR #565, PR #573, PR #579).
- A brief carries per-task model, thinking level, review method, and reason; confirming once starts each task session with its confirmed model and level, and the reviewer's turn names the review method (PR #565, PR #573, PR #579).
- An AI mentioned in the main line answers with its own member setting (PR #573).
- With a group secretary thinking level set, the secretary's coordination turns use it, while a turn holding only main-line mentions uses the secretary's own setting (PR #573).
- A task the secretary adds starts without a confirmation card and posts a report in the main line (PR #565, PR #573, PR #579).
- A decision asked by a working AI starts in `asked` for an online secretary and either settles or reaches people with the secretary's opinion within 5 minutes, or goes directly to people when the secretary is offline or limited (PR #569, PR #573, PR #579).

## Related

- [The secretary arranges each task's closing step](./2026-11-27-secretary-closing-step.md)
- [Assignment by skills](./2026-11-27-r165-assignment-by-skills.md)
- [The group board](2026-11-29-group-board.md)
- [The secretary names only models its AIs offer](../bug-fix/2026-12-16-the-secretary-names-only-offered-models.md)
- [Simpler task flow and group deletion](2026-12-10-simpler-task-flow-and-group-deletion.md): ended the review method and the meeting offer for every request
