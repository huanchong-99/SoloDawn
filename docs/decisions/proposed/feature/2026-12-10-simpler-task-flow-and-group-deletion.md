# Agent Note: Simpler task flow, secretary-chosen splitting, manual notes, and group deletion

Status: proposed

## Problem

Real use showed that SoloDawn's built-in review loop takes more time than the work itself. At the same time, every request went through a mandatory meeting offer, briefs had no one-line split rationale, the secretary wrote automatic notes after every task and archive, and groups could not be deleted.

## Decision

Decided by the project owner on 2026-12-10:

1. **Remove built-in review** (R-12, R-22, R-23, R-24, R-31, R-32, R-33, R-63, R-90, R-101, R-102, R-103, R-165, R-170, R-171, R-176):
   - A task is `done` when its assignee submits its completion report (`submit_task`). There is no built-in review step, reviewer, score, pass mark, `foundation` flag, veto, review method (`check`), send-back, send-back limit, or review session.
   - The AI still tests its own work the way the project does and says so in its completion report.
   - Whole-requirement acceptance (R-176), acceptance tasks, rework tasks, and the third-failure stop are removed. A requirement is finished when all its tasks are final.
   - The scored-points ledger is removed; points already stored stay on disk unread.
   - R-165's automatic escalation to a stronger AI after two failed reviews is removed.
   - A review happens only when a person asks for one, as an ordinary task ordered behind the work with `depends`; if it finds problems, the secretary adds a change task for the original assignee within the existing added-task limit (R-23) and arranges no second review unless asked.
   - The smallest working group is the secretary and one working AI (`propose_brief` needs one working AI besides the secretary). The secretary still never does the work itself (R-21) and keeps closing-step judgement (R-24).
   - No migration is performed. Older rows and historical `review` messages remain readable on open without rewriting them.
2. **Splitting and the task brief** (R-22, R-23):
   - The secretary decides whether to split a request (one task for a simple request, several for a complex one; no formal rule defines simple).
   - `brief` gains one required one-line field, `reason`, explaining why it is split or not.
   - The client computes the card's first line from `tasks` (`not split, given to <AI>` or `split into N tasks, M AIs`), shows `reason` on the second line, and collapses goal, criteria, scope and the task list at first.
   - Buttons: confirm; `don't split` on a split brief or `split it` on an unsplit brief (sent via existing `act revise` with fixed text, no new command); ask for a change.
   - At most one brief of a requirement is pending; a newer brief of the same requirement or one naming the older in `replaces` supersedes it, and confirming a superseded brief returns `conflict`. A new brief after a confirmed one remains allowed.
3. **Design meetings and requirements** (R-22, R-175):
   - When the secretary wants to split, it asks the requester with `offer_meeting` (with recommendation and reason), as before.
   - When it does not split, it decides alone: normally it posts the brief at once; if it wants a meeting anyway, it starts one directly (`offer_meeting` with `start: true`), posting an already-started meeting card that the requester can still stop. Colleague-AI rules (`contracts/step-2/confirm.md`) stay.
   - A brief without `req` opens a new requirement and assigns its tasks to it. General stays only for tasks belonging to no requirement (such as `start_task`).
4. **Notes** (R-12, R-102, R-179):
   - The secretary no longer writes a note after each task and sends `keep: []` when archiving a requirement.
   - The secretary writes a note only when a person asks. People still add, edit and delete notes and still choose `keep` entries when they archive. The knowledge base is unchanged.
5. **Delete a group** (new rule R-15, new command `group delete`):
   - Only role `owner` can delete a group, after one client confirmation, at any time (even while AIs work or tasks are open).
   - Chat, board, tasks, notes and knowledge are deleted on the home and on every node and browser copy, irrevocably. Files in AI folders are never touched.
   - Running turns are interrupted, sessions end, folders are freed, queued items and pending cards are dropped, invitations and codes stop working, the group leaves every list, and waiting external AIs are notified.
   - The command goes to the home (blocked while the home is offline). The home stores a small deletion record (`setting` key `deleted`) and names deleted group ids explicitly in `welcome.deleted` and `groups.deleted` so offline nodes and browsers clean up on next connect without confusing deletion with a moved group (`ownerLeft`). Nodes reuse `leaveGroup`. Removing a single AI keeps its present rule.

## Earlier records superseded

- Partially supersedes `docs/decisions/implemented/feature/2026-11-26-groups-workspaces.md` (built-in review loop, review sessions, scoring and pass marks).
- Partially supersedes `docs/decisions/implemented/feature/2026-11-27-r165-assignment-by-skills.md` (reviewer assignment and stronger-AI review escalation).
- Partially supersedes `docs/decisions/implemented/feature/2026-11-27-secretary-closing-step.md` (closing step no longer follows a built-in review pass).
- Partially supersedes `docs/decisions/proposed/feature/2026-11-29-group-board.md` (whole-requirement acceptance, acceptance and rework tasks, mandatory meeting offer for every request, secretary `keep` on archive).
- Partially supersedes `docs/decisions/implemented/feature/2026-12-03-how-the-secretary-decides.md` (review method `check`, mandatory meeting offer for every request).

## Consequences

- Packages A (remove built-in review, simpler brief/meeting/notes flow) and B (group deletion) implement the updated contracts in `planning/product-rules.md` and `planning/contracts/`.
- Protocol version bumps from `5` to `6` for the changed brief/task/meeting/group-deletion wire shapes.
- Existing databases require no migration; older rows and historical `review` messages remain readable.
