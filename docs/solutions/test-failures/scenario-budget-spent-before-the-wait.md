---
title: "\"timed out after 0s\": a scenario's time was spent before the wait began"
date: "2026-12-03"
category: "test-failures"
module: "features"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "timed out after 0s waiting for rendezvous dial; saw 0:"
  - "after scenario hook failed: diagnostics are in …, step error: …"
  - "Only on Windows, in one run; the next commit passes"
root_cause: "async_timing"
resolution_type: test_fix
severity: medium
applies_when:
  - "A scenario starts one context with a deadline in an early step and later steps wait on it"
  - "Steps between run slow processes that do not use that context, such as PowerShell on Windows"
  - "A wait fails after 0s, or after a negative time"
tags:
  - "windows"
  - "deadline"
  - "context"
  - "flaky-test"
  - "acceptance"
---

# "timed out after 0s": a scenario's time was spent before the wait began

## Problem
A8.1 failed once on Windows with `timed out after 0s waiting for rendezvous dial; saw 0: `. A wait of 0 s reads like a wrong limit or a wrong unit; it was a 30 s context, made in the first step, that the steps before the dial had used up.

## Symptoms
- `after scenario hook failed: diagnostics are in D:\a\_temp/diagnostics\scenario-Clean-install-…, step error: timed out after 0s waiting for rendezvous dial; saw 0: ` on `acceptance (windows-latest, 1/2)`, run `47054666175`, scenario time 34.38 s.
- The godog output marks the third step red and the two before it green.
- `nodes.log` of the artifact was empty: nothing in the test process logged during those steps.

## What did not work
- Reading "after scenario hook failed" as a failure of a clean-up. The diagnostics hook (`diagHooks`, `features/diag_test.go`) returns an error on every failed scenario to name its folder; godog then prints its own `after scenario hook failed:` and puts the step's real error after `step error:`.
- Looking for the step's time in the artifact: the harness recorded none, so the slow step could not be named.

## Solution
- Start a scenario's deadline in the step where its waits begin, not before steps that never use it. A8.1's time now starts with the pairing and is 60 s (`m8PairTime`, `features/m8_test.go`).
- A wait that begins after its deadline says so: `timed out after 0s waiting for rendezvous dial: no time was left, its deadline had passed 1.473s before the wait began; saw 0: ` (`noTimeLeft`, `features/diag_test.go`, used by `ctxEnded` for `recvCtx`, `requestWait` and `ctxCallErr`, and by `wait.fail` for `waitUntilCtx` and any `newWait` given a time from `time.Until`). `internal/host`'s `poll` does the same (`pollTimedOut`).
- The harness logs each step's result and time to `nodes.log`: `step passed after 31.472s: the install script rejects …`.

## Why this works
`ctxEnded` reported `time.Since(start)` rounded to 100 ms. A call such as `peer.Dial` given a context already past its deadline returns at once, so the time since the call began is 0 and the message hid that the deadline had passed earlier. Comparing the deadline with the start of the wait separates the two cases: a wait that ran out, and one that had nothing left. A minimum wait would not help a context-bound call, which cannot outlive its context; failing with the reason does.

## Prevention
- A scenario-wide `context.WithTimeout` bounds everything after it, including steps that do not take the context. Make it in the first step that waits on it, and size it for the slowest system (Windows runs PowerShell for install, login registration and process stops).
- A `time.Until(deadline)` passed as a wait's time can be 0 or negative; the helpers above now say so.
- When a wait fails after 0s, read the step lines of `nodes.log` for the step that took the time.

## Related
- `issues.md`: "A8.1 failed on Windows with "timed out after 0s waiting for rendezvous dial"" (2026-12-03).
- `planning/contracts/diagnostics.md`, section 4.
- `docs/solutions/test-failures/zero-round-trip-on-a-stepped-clock.md`: another Windows-only 0 in a measured time, with a different cause.

## Evidence
- **Source:** CI run `47054666175`, job `144074967754`, log lines of A8.1 (`m8.feature:8`); artifact `diagnostics-Windows-1` (`goroutines.txt`, empty `nodes.log`).
- **Check:** A8.1 alone (`go test -tags acceptance -run 'TestFeatures/Clean_install' ./features/`) on macOS with a 31 s sleep added to the install step, on the code before the fix and after it; the unit tests `TestWaitsThatBeganWithNoTimeLeft`, `TestShortCtxWaitIsNotZero`, `TestWaitGivenNoTime` and `TestFailedScenarioLeavesDiagnostics` (`features/diag_unit_test.go`), and `TestPollTimedOutSaysWhenNoTimeWasLeft` (`internal/host/waits_test.go`).
- **Observed outcome:** before the fix the scenario failed at the third step after 32.01 s, with the deadline passed 1.473 s before the dial and `nodes.log` holding `step passed after 31.472s` for the install; after the fix it passed in 33.82 s. Without the sleep it passes in 2.68 s on macOS. The new unit tests failed on the old helpers with the bare `after 0s` and with `after -200ms`.
- **Limits:** which Windows step took the 30 s in run `47054666175` is not known; the artifact recorded no step times. Not run on Windows locally; the pull request's CI is the check there.
