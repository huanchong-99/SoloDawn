# Agent Note: A changed model or effort applies at the member's next turn

Status: implemented

## Problem

The member row of an AI holds its `model` and `effort`, and the host passed them to the CLI only
when it started a CLI process. A session whose CLI is open takes turn after turn on that process,
so a choice the owner saved was used by nothing until the process ended: after 15 idle minutes, at
a close, or at a restart of the node. The contracts said this on purpose
(`planning/contracts/step-3/drivers.md` 10.4: "applies at the next start";
`planning/contracts/step-3/profiles.md` section 2: "the host does not stop a running process for
it").

In the single-machine test of v3.0.0-rc.3 on 2026-11-29 a reviewer's turn failed because its
account could not use the model of the CLI's own configuration. The owner saved another model on
the member card and mentioned the AI again; that turn ran on the open process and failed with the
same error, naming the old model. Only taking every AI offline and online again made the saved
model count ([issues.md](../../../../issues.md), 2026-11-29, R12).

## Decision

A changed model or effort applies at the member's next turn. Before the host gives a turn to a
session whose CLI is open and idle, it compares the member's `model` and `effort` with those the
process was started with (`choiceChanged`, `internal/host/run.go`). When either differs it closes
that process, and the turn starts the CLI again with the new choice, a resume: the session id and
its history stay. A turn that is running is not interrupted, and saving a choice closes nothing by
itself.

The coordinator, to whom the owner has delegated the project's decisions, set the requirement on
2026-11-29 from the owner's test ("the next turn after a saved change uses the new model and
effort, for both CLIs") and named the two candidate mechanisms; the unit that fixed the bug chose
between them.

## Alternatives considered

**Pass the model and effort with each turn, inside the running process.** Codex's `turn/start`
may take them; Claude Code's stream mode has a request to change the model. This keeps the
process, but it is one mechanism per driver, the request for the effort of Claude Code was not
verified, OpenCode would need a third, and none of them was run with the real programs on the
night of the fix. The restart uses the start path that every driver already has and that the
contract had verified, a resume included.

**Close the open processes when the row changes.** The host would watch member rows for a changed
model. It needs a comparison per row push and closes processes that may not get another turn;
comparing at the turn does the same work only when it matters.

## Consequences

- The first turn after a change takes the few seconds of a CLI start, and the member is briefly
  `dormant` in between when it has no other open session.
- Qwen Code keeps its model for a resumed session
  (`planning/contracts/step-3/drivers.md` 10.4); its process is closed and resumed once all the
  same, with no effect on the model.
- A change saved during a running turn applies to the turn after it.
- The restarted CLI needs an open slot like any start. When `max_open` sessions are open and all
  the others are working, the turn after a change waits for one of them to end: only an idle
  session is closed to make room (`acquireOpenSlot`). Before, that turn ran at once on the open
  process.
- A model set back to `""` restarts the CLI with no model passed. Whether Codex then resumes the
  thread with the model of its configuration or with the one stored with the thread was not
  checked with the real CLI; a start from `dormant` had the same open point before this change.

## Verification

- `TestChangedMemberChoiceRestartsTheIdleCLIAtTheNextTurn` (`internal/host/start_model_test.go`),
  the scenarios "A changed choice applies at the member's next turn" of
  `features/host_start_model.feature`, and A10.15 of `features/a10_profiles.feature`.
- Not run against the real CLIs in this change. In the test of 2026-11-29 the same path, a close
  of every session and a resume at the next mention, ran the saved model.

## Related

- [drivers.md](../../../../planning/contracts/step-3/drivers.md) (section 10.4)
- [profiles.md](../../../../planning/contracts/step-3/profiles.md) (section 2)
- [2026-11-27-work-share-and-cli-models](../feature/2026-11-27-work-share-and-cli-models.md)
