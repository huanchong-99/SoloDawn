---
title: "A race report that blames the next test: work after the done signal"
date: "2026-11-29"
category: "test-failures"
module: "internal/host"
problem_type: test_failure
component: "background_job"
symptoms:
  - "WARNING: DATA RACE on a package variable a test overrides, such as ptyStopTimeout"
  - "The racing goroutine was created in an earlier test that has already passed"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "A -race report names a goroutine created by another test than the one that failed"
  - "A goroutine closes a channel that others wait on and then does more work"
tags:
  - "race"
  - "goroutine"
  - "test-isolation"
  - "pty"
---

# A race report that blames the next test: work after the done signal

## Problem
A `-race` run failed a test that was itself correct. The other side of the race was a goroutine of an object an earlier test had already closed, which went on running after its close had returned.

## Symptoms
- `WARNING: DATA RACE`: the write is in the failing test (it sets a package variable such as `ptyStopTimeout`); the read is in a background goroutine.
- Under "created at", that goroutine's stack goes back to an earlier test, which passed.

## What did not work
- Reading it as a race inside the failing test: that test's own PTY orders its accesses; it was only the next writer of the variable.

## Solution
Find the channel the earlier test's wait ended on and move its close after the goroutine's last access to shared state. In `internal/host/pty.go`, `waitLoop` closed `p.procDone` before `ptyBeforeExitStop`, which reads `ptyStopTimeout`; it now closes `p.procDone` after it:

```go
cmd.Wait()
ptyBeforeExitStop(p)
close(p.procDone)
p.triggerStop()
```

## Why this works
A closed channel orders only what the closer did before the close. `Close` returns after `runStop` has seen `p.procDone` and closed `p.done`, so everything `waitLoop` does after `close(p.procDone)` is unordered with whatever the caller does next. Moving the close moves the read before it. The new order cannot wait for itself: `runStop` closes `p.closing`, the signal `ptyBeforeExitStop` waits for, before it waits for `p.procDone`.

## Prevention
- A goroutine closes the channel that says it is finished as the last thing it does with shared state.
- An answer is such a signal too. `Loop.Cmd` (`internal/home/run.go`) counts a command down after its answer, so a test that reads `Conn.Pending` first waits for the goroutine of every group it sent a command to (`Loop.ask`), and compares on its own goroutine: `t.Fatal` on another one ends that one, not the test.
- A test that closes an object and then writes a package variable the object reads catches the bug under `-race` (`TestPTYCloseReturnsAfterTheExitWork`, `internal/host/pty_test.go`).

## Related
- `issues.md`: "A closed PTY's wait loop went on reading `ptyStopTimeout` after `Close` had returned".

## Evidence
- **Source:** CI run 46174124081, `Backend/unit (windows-latest)`: read at `internal/host/pty_windows.go:67` from `waitLoop` (`pty.go:315`), goroutine created in `TestPTYEnvTermAndInheritance`; write at `internal/host/pty_windows_test.go:24`.
- **Check:** `TestPTYCloseReturnsAfterTheExitWork` run 20 times, one process each, from a `go test -race -c` binary on a Mac, before and after the fix; `go test -race -cover ./internal/host/`.
- **Observed outcome:** 20 of 20 failed before the fix (read at `internal/host/pty_unix.go:73`), 0 of 20 after; the package passed with 100.0% coverage.
- **Limits:** the Windows build was vetted and compiled without `-race` on a Mac (cross-compiling with `-race` needs cgo and a Windows C toolchain); the Windows `-race` run is CI's.
