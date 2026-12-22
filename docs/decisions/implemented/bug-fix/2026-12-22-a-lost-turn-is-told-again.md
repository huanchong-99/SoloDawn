# Agent Note: What a turn told in vain is told again

Status: implemented

## Problem

`planning/flows/agent-turn.md` said that a turn is never delivered a second time: once its items were
recorded and acknowledged, a turn that did not reach the model was lost, and only the notice about a
quiet task could find it (risk K-3). On 2026-12-22 the real DSH lost the first prompt of a task that
was interrupted 7 ms after it, and the AI then did the task without its plan
([issue](../../../../issues/pending/2026-12-22-task-never-told-what-it-is-for.md)).

## Decision

What a turn told counts as known to the model only when something came back for it: words, an action,
a call of one of the node's tools, a permission request, or a completed end. Until then the session
keeps the text in its row, and its next turn begins with it, whole.

The agent that coordinated the work set this rule on 2026-12-22, after it had read the session file of
DSH. It reverses the sentence "A turn is never delivered a second time"; the owner was not asked before
the change. Items are still recorded and acknowledged once, and the home sends none of them again. K-3
stays for a node that stops between the record and the note of the text.

## Alternatives considered

**Wait before an interruption until the CLI has asked its model.** No CLI says when that is, a person's
correction would come later, and a crash has the same gap.

**Repeat only the first turn of a task.** The messages of any other turn, a correction or an assignment
included, were lost in the same way.

**Have the home send the items again.** The turns that carry no items would stay lost, and the home
would need to know what a model has heard.

**Decide in each driver.** DSH and Qwen Code each kept a flag for the instructions, in the memory of the
process, and both cleared it too early. A new CLI without a place of its own for the instructions now
only declares so (`InstructionsAsText`), and the host puts them into the text that it keeps.

## Consequences

- A model can read a text twice: when its CLI had kept the prompt, and with OpenCode and Qwen Code
  after any interrupted turn in which it called no tool of the node, since their drivers report
  neither words nor actions.
- The text of a turn stays in the node's database until something came back for it, and goes with the
  session's row.
- The text has to survive a restart of the node, so it is in the database: migration 6 adds a column.
  A database of `v3.0.0-rc.17` (version 4) opens and keeps its sessions; after that the earlier version
  refuses it, and a group exported by one version is not imported by the other, as with every migration.
- A text that no model takes would be told in every later turn; the limit of 128 KiB ends that.

## Verification

Unit tests for each way a turn ends (`internal/host/told_test.go`), one with a fake DSH that forgets
as the real one did, and a scenario with two nodes in `features/e2e_live.feature`.

On 2026-12-22, 19:52 to 19:55, it was run with the real DSH and its real model, with the program of
#656. A task was interrupted 2 ms after its CLI had started: the session kept the 8403 characters that
it had been told and told them again whole in the next turn, and the AI then did the task as asked. The
kept text was empty once an answer had come.
