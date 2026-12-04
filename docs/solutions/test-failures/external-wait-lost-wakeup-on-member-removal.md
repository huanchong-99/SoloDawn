---
title: "ExternalWait misses a member removal wakeup before registering its waker"
date: "2026-12-04"
category: "test-failures"
module: "host"
problem_type: test_failure
component: "backend"
symptoms:
  - "TestExternalWait hangs until the test timeout, with ExternalWait blocked in extSlept at internal/host/external.go:136 and the test blocked on <-waited at internal/host/tools_external_test.go:230"
  - "Reproduces under CPU load with GOMAXPROCS=2 and go test -race -count=300 -run '^TestExternalWait$' ./internal/host/"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "A waiter checks a stop condition before registering a one-shot wake channel, then sleeps on that channel without rechecking the condition"
  - "A test waits on a reusable wake-channel map entry being non-nil when an earlier call already left an entry in the map"
  - "A test polls QueuedCount == before+1 while a concurrent waiter is racing to take the newly pushed item"
tags:
  - "external-ai"
  - "lost-wakeup"
  - "race"
  - "flaky-test"
---

# ExternalWait misses a member removal wakeup before registering its waker

## Problem
`TestExternalWait` in `internal/host/tools_external_test.go` hung until the test timeout under CPU load. The goroutine dump showed the test blocked on `<-waited` (`tools_external_test.go:230`) while the background `ExternalWait` goroutine was blocked forever in `select { case <-woken: ... }` inside `extSlept` (`internal/host/external.go:136`), after `leaveGoneMember` had already removed the member and called `extWake`.

## Symptoms
- `TestExternalWait` hangs until `-timeout` fires; the stack trace shows `extSlept` (`internal/host/external.go:136`) called from `ExternalWait` (`internal/host/external.go:120`).
- Reproduces reliably within seconds under `GOMAXPROCS=2` with CPU hogs on all cores (`go test -race -count=300 -timeout 60s -run '^TestExternalWait$' ./internal/host/`).

## Root Cause
Two issues combined, one in product code and two synchronisation bugs in the test:

1. **Product lost wakeup (`internal/host/external.go`):** `ExternalWait` checked `h.ExternalMember(member)` once at entry (line 109) before entering the loop and registering `woken := extWaker(h, key)` (line 116). Inside the loop it only called `h.ExternalTake`, which returns `(_, false, nil)` for a removed member, and `extSlept` only checked `h.ExternalMember` *after* `<-woken` fired. If `leaveGoneMember` -> `joinCommitLeft` ended the member's sessions and called `extWake` in the window between `ExternalMember` and `extWaker` (either on entry or between loop iterations), `extWaker` created a fresh channel that would never be closed, hanging `ExternalWait` forever when `timeout == nil` (for example `solodawn wait` with no timeout).
2. **Test synchronisation (`internal/host/tools_external_test.go`):**
   - Earlier calls (`ExternalWaitLines` at line 219) left `ep.wake[key] != nil`. The test's `r.waitUntil("waiting", ... ep.wake[key] != nil)` therefore returned immediately before `go wait()` reached `extWaker`, exposing the product window between lines 109 and 116.
   - At line 207, `r.pushExternalItem` polled `QueuedCount == before+1` while a concurrent `go wait()` goroutine was racing to take item 5 and drop `QueuedCount` back to `0`.

## Solution
1. Check `h.ExternalMember(member)` *after* `woken := extWaker(...)` on every iteration of `ExternalWait` (via `extTakeMember` in `internal/host/external.go`), matching `untilRemoved` in `internal/host/mcp.go`. Simplify `extSlept` to only wait on `woken`, `expired`, and `ctx.Done()`.
2. In `TestExternalWait`, clear any stale waker with `extWake(h, key)` before launching `go wait()`, wait until `ep.open[key] > 0 && ep.wake[key] != nil`, and push item 5 directly with `r.pushItem` instead of `r.pushExternalItem` while `wait()` is concurrently consuming it.

## Why this works
Both `extWaker` and `extWake` lock `ep.mu`, establishing a total order between registering a waker and closing it:
- If `joinCommitLeft` ends the member's sessions and calls `extWake` before `extWaker`, then `h.ExternalMember(member)` in `extTakeMember` is guaranteed to observe the removal and return `errNotExternal` without sleeping.
- If `extWaker` runs before `extWake`, then `extWake` is guaranteed to close the returned `woken` channel, waking `extSlept` so the next iteration's `extTakeMember` observes the removal and returns `errNotExternal`.

## Prevention
- Whenever a wait loop sleeps on a channel replaced on wake (`extWaker`/`extWake`), check every exit condition (both work availability and member existence) *after* registering the waker and *before* sleeping.
- Do not use `ep.wake[key] != nil` alone to prove a newly spawned waiter is sleeping unless any stale waker from earlier calls was cleared first.
- Do not poll `QueuedCount == before+1` while a concurrent consumer is already waiting to take the item.
