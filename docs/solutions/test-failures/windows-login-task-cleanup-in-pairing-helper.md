---
title: "Put Windows login-task cleanup in the single acceptance pairing helper, not in each scenario"
date: "2026-12-04"
category: "test-failures"
module: "features"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "On Windows CI, `Register the node at login` and `Remove an installed login service` fail with `got true, want false` in `features/node_service_test.go:59`"
  - "A new acceptance feature that pairs a real node leaves the machine-wide `SoloDawn-<SID>` scheduled task behind for later scenarios in the same shard"
root_cause: "missing_shared_cleanup"
resolution_type: "test_fix"
severity: "medium"
applies_when:
  - "Adding an acceptance scenario that pairs a real `solodawn` node binary"
  - "Debugging a Windows-only acceptance failure in `node_service.feature`"
tags:
  - "windows"
  - "scheduled-task"
  - "acceptance-tests"
  - "cleanup"
---

# Put Windows login-task cleanup in the single acceptance pairing helper, not in each scenario

## Problem

When a real `solodawn` node is adopted during pairing, its `onAdopt` hook runs `installService`. On Windows, that registers a single machine-wide scheduled task named `SoloDawn-<SID>`. Because `features/node_acct.feature` paired a real node through `pairRunningNode` without registering cleanup for that task, it left `SoloDawn-<SID>` installed on the Windows runner. Later in the same CI shard, `features/node_service.feature` ("Register the node at login" and "Remove an installed login service") asserted that the task was absent before starting and failed (`got true, want false`).

## Symptoms

- Windows acceptance shard 2/2 fails in `features/node_service_test.go:59` (`got true, want false`) after `features/node_acct.feature` runs earlier in the same shard.
- Linux and macOS CI shards pass because their test setups isolate per-test home/config directories, whereas Windows Task Scheduler is machine-wide for the user SID.

## What did not work

- Registering `cleanWindowsLoginTaskIfAbsent` inside individual scenario setup helpers (such as `startTwoNodesWithRendezvous`): any new scenario that calls `pairRunningNode` directly forgets it.

## Solution

Place `cleanWindowsLoginTaskIfAbsent(w.f.t, w.cleanup)` directly inside the single pairing entry point `pairRunningNode` in `features/node_test.go` (PR #572), and remove the redundant call from `startTwoNodesWithRendezvous`.

```go
func (w *nodeScenarioWorld) pairRunningNode(np *runningNodeProc, label string) (*peer.Connection, error) {
	cleanWindowsLoginTaskIfAbsent(w.f.t, w.cleanup)
	secret := identity.NewSecret()
	...
```

## Why this works

Making cleanup structural in the one helper that pairs a real node ensures every current and future scenario that triggers `onAdopt` automatically restores the Windows scheduled task state when the scenario ends.

## Prevention

- Whenever an acceptance test touches machine-wide OS state (such as Windows Task Scheduler), attach the cleanup to the lowest-level shared helper that triggers the side effect rather than to individual scenarios.

## Related

- `features/node_test.go` (`pairRunningNode`)
- `features/node_service_test.go`
- `features/node_acct.feature`
- PR #572.

## Evidence

- **Source:** PR #572 (fixing Windows acceptance shard 2/2 failure caused by PR #563's `features/node_acct.feature`).
- **Check:** Audited every acceptance helper that starts a real node and triggers `onAdopt` (`pairRunningNode` and `startS2Cast`); ran `go test -v -race -tags acceptance -count=1 ./features/` on `node_acct`, `node_service`, and `node` (8 scenarios, 26 steps passed) and `GOOS=windows go vet -tags acceptance ./...`.
- **Observed outcome:** Every real-node pairing path now registers Windows login-task cleanup automatically.
- **Limits:** Verified locally on Linux plus `GOOS=windows go vet`; actual Windows Task Scheduler execution is verified on the Windows CI shard.
