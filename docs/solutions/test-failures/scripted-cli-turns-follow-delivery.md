---
title: "A scripted CLI spends its turns on what the host delivers, not on what the test sends"
date: "2026-12-16"
category: "test-failures"
module: "features"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "A step times out after the scenario's three minutes with \"waiting for a push on ctl\", in one run of many"
  - "The node's log ends with a turn.end of the scripted AI, and no command of the person follows"
  - "inbox.take shows two items taken at once, such as took=2,3"
root_cause: "async_timing"
resolution_type: test_fix
severity: medium
applies_when:
  - "A scenario replaces the script of a fake CLI after that AI has had a turn"
  - "A script has several turns and a step relies on the number of the turn"
  - "A step waits for dormant or waiting to know that an AI has finished something"
tags:
  - "flaky-test"
  - "fake-cli"
  - "acceptance"
  - "race"
  - "secretary"
---

# A scripted CLI spends its turns on what the host delivers, not on what the test sends

## Problem
A9.13 cancels a task and then has the secretary propose another. It failed once on macOS: the step waited three minutes for the secretary to become dormant. It had passed until then only because the test was faster than a notice it did not know of.

## Symptoms
- `timed out after 2m59.2s waiting for a push on ctl; saw 29: …` in `When the secretary proposes another personal task "New path"`.
- The secretary's node logged `inbox.recv … kind=notice`, `proc.start … resume=true`, a second `propose_brief` and `turn.end … completed`, then nothing.

## What did not work
- Waiting for the state `dormant` before writing the new script. The step read the `dormant` of before the cancel, or waited for one that never came.
- Repeating the scenario: 22 of 22 runs of the old step passed on a Mac, 12 of them at a load of 17.

## Solution
Wait for the turn, then for the state after it: `awaitTurnDone(ai, pattern, state)` (`features/s2_confirm_observe_test.go`) waits until the log of the fake CLI has the text of the turn, and then for the state. Give every delivered item a turn in the script, also the notices that the scenario does not mention: `personalTask` leaves a script with one quiet turn, which the notice of the cancel takes.

## Why this works
Three facts make the count of turns differ from the count of steps:
- A fake CLI reads its script once, when it starts (`internal/host/fakecli/replay.go`), and an item starts the CLI of a dormant AI. The home sends items that no step asks for, such as `req_ready` when the last task of a requirement is done or cancelled.
- Items held while a turn runs come together in the next turn. Two messages are one turn or two, by how long the turn before took.
- A state is the same before and after a turn. The host reports `working` to the home and waits for the answer before it writes the turn to the CLI (`startFromDormant` and `writeTurnToWaiting`, `internal/host/run.go`), so once the CLI has the text, a `dormant` or `waiting` is the one after the turn.

## Prevention
- Before a step replaces a script, name the turn that ended the last one and wait for it. Before a step sends what a later turn of a script answers, wait for the turn before.
- To find such a race, do not only repeat the scenario; change the order. Make the step wait for the suspected item first, or delay the line `"type":"result"` of the fake Claude Code, and run the scenarios that use a script. The second showed the same fault in the `Secretary` row of A9.43.
- A scenario can pass for a wrong reason: check in the log which turn made the row a step waits for.
- A change that gives the secretary a new notice adds a turn to every scripted secretary of a scenario that sends that command. On 2026-12-17 the notices of a person's pause and resume shifted the turns of the secretary in A9.27 and A9.49 (`features/s2_export_test.go`): its turn on the pause changed rows while the group was exported, and its turn on the resume spent the brief meant for the next mention. After the move the secretary's host still sent its state to the old home (`member/status` answered `moved`), so a wait for its `waiting` on the new home never ended; the fixture waits until the new home's inbox holds no notice for it. A wait for `working` then `waiting` can match the pair of an earlier turn still in the buffer of pushes: count only a pair after a row the cause of the turn wrote (the task row the pause made `paused`), as a home sends the frames of a connection in order (`internal/home/README.md`). Run the whole acceptance suite after such a change.
- A scripted CLI calls a tool once. While the home is away, `submit_task` answers `home_unreachable`: a real AI tries again, the script takes it for a step that does not hold, exits, and the turn ends `failed`. A scenario that restarts the home while the CLI works holds the CLI with the script steps `wait` and `write` (`internal/host/README.md`) until something it said meanwhile has reached the home (`patOn` in `features/e2e_live_test.go`); that the home is up, or that a browser is connected to it, does not mean that the AI's host is.

## Related
- `issues/pending/2026-12-16-scripted-secretary-woken-by-a-cancel.md`.
- [Attaching a home sends a member status of every AI, in the background](attach-flushes-member-statuses.md): another sender that a test did not expect.

## Evidence
- **Source:** CI run 49776368248, job `acceptance (macos-latest)`, artifact `diagnostics-macOS`, `P1-0/logs/node.log`.
