# Agent Note: Simpler task flow, secretary-chosen splitting, manual notes, and group deletion

Status: implemented

## Problem

In real use the built-in review took more time than the work: in one run, of about 307 minutes of AI running time, 116 were first work, 128 were reviews and 54 were work done again after a review. Every request also went through a meeting offer, however small it was; a task brief did not say at a glance whether and why the request was split; the secretary wrote a note after each task although the board already holds what was agreed; two briefs of one requirement could both be confirmed; and a group could not be deleted, so the folder bound to it could not be used by another group.

## Decision

Decided by the project owner on 2026-12-10, after reading a list of all the product's features. The points marked "detail" were settled by the coordinating agent under the owner's delegation. The contracts own the exact behaviour; this record keeps the choice. It shipped in the pull requests listed under Verification.

1. **No built-in review** (R-22, R-24, R-101, R-176; [task machine](../../../../planning/contracts/task-machine.md)). A task is `done` when its assignee submits its completion report. Reviewer, score, pass mark, veto, review method, send-back, review session, whole-requirement acceptance, the scored ledger and the escalation to a stronger AI after failed reviews all go. The AI still tests its work the way the project does.
   - A review happens only when a person asks for one: an ordinary task behind the work. Detail: when it finds problems the secretary adds a change task, and no second review follows unless a person asks.
   - The smallest working group is the secretary and one working AI. The secretary still never does the work itself (R-21).
   - No migration: stored rows with the old fields stay readable, and the old ledger stays on disk unread.
2. **The secretary decides whether to split** (R-22, R-23; [board](../../../../planning/contracts/board.md) section 7.1). No rule defines a simple request. The brief says in its first line, which the client computes, whether the request was split and who works on it, and in its second line the secretary's reason. Details: the buttons "don't split" and "split it" send the brief back with a fixed text; a requirement has one open brief, and a newer one supersedes it.
3. **Meetings** (R-175; [board](../../../../planning/contracts/board.md) section 6). When the secretary wants to split, it asks the requester about a meeting, as before. When it does not, it decides alone. Details: a meeting it starts itself is shown as started and can be stopped; a brief without a requirement opens one.
4. **Notes** (R-102, R-179). The secretary writes a note only when a person asks, and keeps none when it archives. People still write notes and choose what to keep. The knowledge base is unchanged.
5. **A group can be deleted** (R-15; [commands](../../../../planning/contracts/commands.md) section 1.1). One confirmation, also while AIs work; everything of the group is deleted for good, the files in the AIs' folders are not touched, and the folders are free at once. Details: only the group's owner may do it, and the home must be online. The home remembers the group's id with the people who were in it, so that a computer or browser that was away learns of the deletion when it next connects and cleans up.

The changed wire shapes are protocol `v` 6 (`wireVersion` in `internal/node/version.go`), one step shared by the code packages that implement this record.

The code matches each numbered point above. Where the record said "goes" or "stay readable", the code has no reviewer, score, review method, review session, acceptance task or escalation, and `internal/home/legacy_test.go` opens a data directory from before the change. Two leftovers are not behaviour: some feature files and step definitions under `features/` still say "reviewed by", "acceptance task" or "fixing" in a scenario or step; the step code drops those arguments (see `homeTaddWorld.add` in `features/home_req_test.go`).

## Alternatives considered

**Keep the built-in review, switched off by default.** This was the first direction in the notes of the real run. The owner chose to remove it: what a user wants beyond the core they ask the secretary for, so a review needs no machinery of its own.

**Remove more than the review.** An earlier list cut more of the platform. The owner rejected it: the board, the secretary and the rest of the cooperation stay. The records of the run agree: the time went into reviews and the work repeated after them, and very little into the board.

**Keep the question about a meeting for every request.** Not chosen for a request that is not split: whether to meet about it is the secretary's decision.

**Let a computer conclude a deletion from a group missing in its list.** Not chosen: a group that moved to another home, or a person who was removed, looks the same. The home names deleted groups explicitly.

## Consequences

- With the secretary and one working AI, a request goes from brief to done without a second AI, and a task is done when its report is submitted. "One AI does it, another reviews it" is two tasks in order (`depends` in a brief, `after` with `add_task`); no review runs that nobody asked for.
- The brief's first line says whether the request was split and who works on it, and its second line carries the secretary's reason; of two briefs of one requirement only the newer can be confirmed.
- An owner deletes a group while an AI works: the AI stops, the folder is free for another group at once, its files are unchanged, and a computer or browser that was offline learns of the deletion when it connects.
- A database from before the change opens, and its old `review` messages and legacy requirement stages are readable without a migration.
- Nothing but the AI's own tests and a person's request for a review stands between a wrong report and "done" (`risks.md` K-30).
- New tasks no longer carry lessons of earlier ones unless a person had them noted.
- Deletion cannot be undone; one confirmation is the only step before it, and a group whose home is offline cannot be deleted.
- Nodes and browsers of a group must be updated together (`risks.md` K-46).

## Verification

Checked on 2026-12-16 against `main` at `11eb54609`, by reading the code and the scenario files; the scenarios were not run for this record.

- Contracts and rules: pull request 601 (task machine, board, commands, product rules R-15, R-22, R-24, R-101, R-102, R-175, R-176, R-179).
- Group deletion: pull request 603. `grpDelete` in `internal/home/cmd_group.go` refuses anyone but the owner and records the people of the group; `features/group_delete.feature` has the scenarios for an AI working at the time, the free folder and untouched files, a computer and a person's computer that were offline, a refused non-owner, and a stranger. `wireVersion` is 6.
- No built-in review: pull request 606. No reviewer, score, review method or acceptance task is left in non-test Go code; `internal/home/legacy_test.go` covers a data directory from before the change; `internal/host/instructions/secretary.md` says a review happens only when a person asks.
- Split line, meetings, one pending brief, notes: pull request 609. `web/src/messages/brief.en.json` and `web/src/components/brief/brief.test.ts` hold the first-line summary, "Don't split" and "Split it"; `briefSupersedePending` in `internal/home/cmd_brief.go` supersedes an older brief; `features/home_brief.feature` has the scenario of a newer brief and "Don't split"; `features/home_meeting.feature` the meeting the secretary starts itself; `planning/product-rules.md` (R-102, R-179) states notes only on request.
- Pull request 602 (four faults from a hands-on test) did not carry part of this decision.
- Not shown: that no wrong report passes for want of a review (K-30), which is a product risk and not a check.

## Related

Parts of these records ended with this one; the rest of each stays:

- [One kind of group, connected AIs and workspaces](2026-11-26-groups-workspaces.md): the scored review and its session
- [Assignment by skills](2026-11-27-r165-assignment-by-skills.md): choosing a reviewer, and escalation after failed reviews
- [The secretary arranges each task's closing step](2026-11-27-secretary-closing-step.md): the step follows the report, not a passed review
- [The group board](2026-11-29-group-board.md): whole acceptance, the meeting offer for every request, entries the secretary keeps when archiving
- [How the secretary decides](2026-12-03-how-the-secretary-decides.md): the review method, the meeting offer for every request
