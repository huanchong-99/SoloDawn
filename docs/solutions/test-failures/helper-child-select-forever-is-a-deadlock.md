---
title: "A helper child that should hang exits at once: select {} with no timer is a runtime deadlock"
date: "2026-12-11"
category: "test-failures"
module: "features"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "child exited before listening (exit status 2); child output: ... goroutine N [select (no cases)]"
  - "A test that expects a child to time out fails after about 50 ms instead"
  - "Passes on the Linux race job, fails on macOS"
root_cause: "async_timing"
resolution_type: test_fix
severity: low
applies_when:
  - "A test re-runs its own binary as a child process that must stay alive until it is killed"
  - "The child blocks forever with select {} or an empty channel receive"
  - "A wait for a child process uses a fixed short budget instead of the child's exit and output"
tags:
  - "acceptance"
  - "child-process"
  - "deadlock"
  - "flaky-test"
  - "macos"
---

# A helper child that should hang exits at once: select {} with no timer is a runtime deadlock

## Problem

`TestManagedProcTimeoutIncludesOutputAndTee` (`features/managed_proc_unit_test.go`) starts the test binary in the mode `hang-output`, which printed a line and then blocked in `select {}`. The test expects `waitReady` to time out with the child's output. On macOS the child died within 50 ms with exit status 2, so the wait reported an early exit and the test failed; the Linux race job passed.

## Symptoms

- `child exited before listening (exit status 2); child output: ...goroutine 52 [select (no cases)]: ... TestManagedProcHelper`.
- Five runs out of five failed locally with `-race -tags acceptance` on macOS (Go 1.27.4).

## What did not work

- Nothing else was tried; the stack in the child output names the cause.

## Solution

Block on a timer instead: `<-time.After(time.Hour)`, as the `grandchild-hold` mode already did. The parent kills the child, so the hour never runs out.

In the same change, a wait for a grandchild's pid file used a bare `waitUntil(5*time.Second, ...)`. It now uses `proc.waitReady(25*time.Millisecond, childListenTimeout, ...)`, which ends at once with the exit status and output when the child exits, and otherwise allows the 30 s that a cold start of a race-built binary can take on a loaded Windows runner.

## Why this works

When every goroutine is blocked and no timer is pending, the Go runtime ends the process with `fatal error: all goroutines are asleep - deadlock!` (exit status 2). A child started with only `-test.run` has no `-test.timeout` timer, so `select {}` in its only test goroutine is such a deadlock. A pending timer is a way to wake up, so the runtime keeps the process alive. The Linux race job did not report the deadlock (not investigated; a cgo-linked race binary is the likely difference), so only the macOS run showed it.

## Prevention

- A helper child that must wait to be killed blocks on a timer (`<-time.After(time.Hour)`), never on `select {}` or a channel nobody closes.
- Every wait on a child process goes through `managedProc.waitReady` with `childListenTimeout`, so an early exit fails at once with its output and a slow start has the full budget.
