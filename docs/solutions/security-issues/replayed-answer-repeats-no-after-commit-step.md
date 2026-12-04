---
title: "An answer replayed from a receipt must not repeat after-commit steps such as Admit"
date: "2026-12-04"
category: "security-issues"
module: "internal/home"
problem_type: security_issue
component: "service_layer"
symptoms:
  - "A join resent with its old nonce on a new joining connection, without a devlog, panicked the home's group goroutine with a nil pointer"
  - "With a devlog, the same resend made the connection a member's although no member row was written"
root_cause: "logic_error"
resolution_type: code_fix
severity: high
applies_when:
  - "A command's success triggers a step after the commit, such as admitting a connection"
  - "A command can be answered again from a receipt by signer and nonce"
tags:
  - "receipt"
  - "replay"
  - "joining"
  - "admit"
---

# An answer replayed from a receipt must not repeat after-commit steps such as Admit

## Problem

A home answers a command it has a receipt for from that receipt, by signer and nonce, without
running it again. The after-commit step of a joining connection, `Joining.Admit`, looked only at
`Answer.OK` (`seamAdmit`, `internal/home/people_seam.go`), so a replayed `ok` admitted the
connection again. A device that had joined within the 24 hours of a receipt, then left or was
removed, and had a new joining connection (link, code, or now an invitation by person, open for
7 days), could resend its old `join`.

## Symptoms

- Without a devlog: `Logs.dvlKeep(nil)` panicked on the group goroutine
  (`internal/node/admit.go` → `internal/node/devlog.go`), with no recover.
- With a devlog: `ok`, no member row, but the node knew the device and the connection became a
  member's.

## What did not work

- Guarding the node's `Admit` against a nil log: it hides the panic and still admits a
  connection the home never let in.

## Solution

`seamAfterOpen` marks an answer that came from a receipt (`seamDeferred.again`), and `seamAdmit`
runs `Admit` only for an answer the command itself produced. One change at the root covers link,
code and person alike. A retry after a lost answer needs no `Admit`: the first answer admitted the
connection, so the device is already a member's.

## Why this works

A receipt says what the command answered, not that it ran now: nothing it changed is changed
again, so nothing that follows a change may follow a replay.

## Prevention

- Every after-commit side effect checks that the result was produced, not replayed.
- Every new kind of joining connection gets a test that resends an old nonce, with and without a
  log, and checks no panic, no `Admit`, and that the connection stays a joining one.

## Related

- `docs/solutions/security-issues/entry-credential-ends-on-membership-not-on-its-own-join.md`
- `planning/contracts/commands.md`, "Once only"

## Evidence

- **Source:** PR #574 security review; `internal/home/people_seam.go` (`seamAfterOpen`, `seamAdmit`).
- **Check:** `TestLoopReplayedJoinAdmitsNothing` (`internal/home`) and
  `TestInvitedReplayedJoinAdmitsNothing` (`internal/node`, link, code and person, with and
  without a log); with the check removed the home test sees `Admit` twice and the node test
  panics with a nil pointer.
- **Observed outcome:** with the fix, the replay answers `ok`, `Admit` is not called, `sync` on
  the connection is still `forbidden` and the node does not know the device.
- **Limits:** other after-commit steps (`Forget`, `CodeChanged`, `GroupsChanged`) are not set on a
  replayed result, which carries only the receipt's outcome.
