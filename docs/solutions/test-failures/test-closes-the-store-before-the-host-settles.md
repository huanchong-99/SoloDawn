---
title: "A test closes the store while its host still syncs a home"
date: "2026-11-30"
category: "test-failures"
module: "internal/host"
problem_type: test_failure
component: "background_job"
symptoms:
  - "WARNING: DATA RACE between store.(*Store).onWriter and store.(*Store).Close, then panic: send on closed channel"
  - "The writing goroutine is a host background job (home_sync, group_left, group_state) started by a join or an Attach"
root_cause: "concurrency"
resolution_type: test_fix
severity: medium
applies_when:
  - "A test rig makes a host with host.New and closes its store in a cleanup"
  - "The rig attaches homes, or sets Host.Connect so that a join attaches one"
tags:
  - "race"
  - "goroutine"
  - "test-isolation"
  - "store"
  - "settle"
---

# A test closes the store while its host still syncs a home

## Problem
A host test failed under `-race` with a race on the store's job channel and then `panic: send on closed channel`. The test's cleanup had closed the store while a home sync the test had started was still writing to it.

## Symptoms
- The write side is `store.(*Store).Close` in the rig's cleanup; the read side is `store.(*Store).onWriter`, reached from a host background job (`attachHome.func1`, `syncOneGroup`, `settleRefusedSync`, `leaveGroup`, `Sessions.Write`).
- The job was created by `Host.Attach`, from a fake `Connect` that a join called.
- It shows only when that job runs late, here on a slow CI runner.

## What did not work
- Looking for a wrong order in the product: a node calls `Host.Settle`, which waits for every background job, before it closes the store (`closeCore`, `internal/node/node.go`).

## Solution
A rig closes the store the way a node does: it settles the host first. Register `t.Cleanup(h.Settle)` after the cleanup that closes the store; cleanups run last in, first out, so the host settles before the store closes (`newJoinRig`, `internal/host/join_test.go`; `initHostOnDisk`, `features/host_join_test.go`).

A test whose steps each start a home sync and then change what the fake home answers also settles after each step (`checkSyncFailureModes`, `internal/host/join_test.go`). Without that, a sync refused in one step left the group in the background and emptied the rows the next step had put there (`got not_found, want conflict`).

## Why this works
`Settle` cancels the home connections' contexts and waits for each unit's wait group (`settleDelivery`, `internal/host/deliver.go`), so the store has no writer left when it closes.

## Prevention
- Every rig that makes a host with `host.New` and closes its store also settles the host, unless the host never runs background work.
- To show such a race, delay the background job itself: a sleep in the fake home's answer to the background sync did not reproduce it (3 of 3 passed), a sleep in the background `leaveGroup` did every time.

## Related
- `issues.md`: "A join test closed the store while a refused home sync was still leaving the group".
- [A race report that blames the next test](race-report-blames-the-next-test.md): another case of work that outlives the end of its owner.

## Evidence
- **Source:** CI run 46309147988, job 141491433311, `Backend / test (macos-latest)`, PR #500: `TestHostJoinSyncAndAddAIFailures`, read at `internal/store/store.go:99`, write at `internal/store/store.go:77` from `internal/host/join_test.go:191`.
- **Check:** a temporary 500 ms sleep in `leaveGroup` on the background path only, 3 runs; `TestHostJoinSyncAndAddAIFailures` `-race -count=20`; the same stress before and after the fix (10 processes × 50 runs with `-test.cpu=1` beside 10 busy loops); `go test -race -cover ./internal/host/`.
- **Observed outcome:** with the sleep, 3 of 3 runs raced and panicked before the fix and 0 of 3 after. Under stress before the fix, 1 of 740 runs (6 × 40 with `-test.cpu=2` and 8 busy loops, then 10 × 50) failed with `got not_found, want conflict` and none raced; after the fix 500 of 500 passed. 20 of 20 passed; the package passed with 100.0% coverage.
- **Limits:** the panic itself was not seen on this Mac without the sleep.
