---
title: "Make check-and-act decisions on delivery state under one d.mu hold"
date: "2026-12-16"
category: "logic-errors"
module: "internal/host"
problem_type: logic_error
component: "delivery"
symptoms:
  - "TestHostJoinSyncAndAddAIFailures intermittently fails with not_found: group not found instead of conflict"
  - "syncGroupState starts a cold sync (Since: 0) that resets rows a background home_sync just settled"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "Code checks in-memory delivery state (d.groups, d.busy, d.held, d.pre) under d.mu, releases d.mu, and re-acquires d.mu to mutate or read related state"
  - "A caller decides whether to wait, return settled, or claim work across two separate mutex acquisitions"
tags:
  - "host"
  - "deliver"
  - "race"
  - "mutex"
  - "toctou"
---

# Make check-and-act decisions on delivery state under one `d.mu` hold

## Problem
`syncGroupState` in `internal/host/deliver.go` checked `d.groupSettled(h, group)` (reading `h.Rows` outside `d.mu`, then taking `d.mu` to check `gs.syncing`) and then took `d.mu` a second time in `d.claimOrWaitGroupSync(device, group)`. When a background `home_sync` finished between the two lock acquisitions, `claimOrWaitGroupSync` saw `!gs.syncing`, zeroed `gs.cursor`, and launched a cold sync (`Since: 0`) that emptied the already-settled rows.

Auditing `internal/host/deliver.go` for the same split-lock pattern turned up four sibling bugs:
- `attachHome` read `d.groups` in `groupsForHome` under one `d.mu` hold and started jobs in `beginHomeSync` under a second hold.
- `sweepKeys` read `d.busy` under one `d.mu` hold and `d.held`/`d.pre` via `heldKeys` under a second hold, allowing an AI moving from `held` to `busy` between the two locks to be missed.
- `pushReset` checked `groupHomeMatches`, called `h.Rows.Reset` outside `d.mu`, and then took `d.mu` again to zero `gs.cursor` and `gs.live` without re-checking `gs.home == home`.
- `beginSingleGroupSync` did not verify `gs.home == device` under `d.mu`, allowing a stale home whose group moved via `replaceHome` after `groupHomeMatches` or `announcedGroups` to start a sync.

## Symptoms
- `TestHostJoinSyncAndAddAIFailures` intermittently returned `not_found: group not found` when `attachHome`'s background `home_sync` finished in the window between `groupSettled` and `claimOrWaitGroupSync`.
- Adding `Settle` between test steps (PR #502) only shrank the test's exposure; the production window stayed open.

## Solution
Collapse each check-then-act pair onto a single `d.mu` hold:
- Replace `groupSettled` + `claimOrWaitGroupSync` with `planGroupSync`, which under one `d.mu` hold decides wait (`gs != nil && gs.syncing`), settled (`joinCachedGroup(h, group)`), or claim (`gs.cursor = 0` and `startGroupJobLocked`).
- Move `groupsForHomeLocked` inside `beginHomeSync` under its `d.mu` hold.
- Read `d.busy`, `d.held`, and `d.pre` together under one `d.mu` hold in `sweepKeys`.
- In `resetGroup`, re-check `gs != nil && gs.home != home` and run `h.Rows.Reset(group)` alongside zeroing `gs.cursor` and `gs.live` under one `d.mu` hold.
- Reject `gs != nil && gs.home != device` inside `beginSingleGroupSync`.

## Why this works
`Rows.mu` (`internal/host/host.go`) is a strict leaf lock: every method on `Rows` only touches its in-memory map and never invokes callbacks or acquires another lock. Holding `d.mu` while calling `h.Rows.Get` or `h.Rows.Reset` establishes a single lock order (`d.mu -> Rows.mu`) with no cycle, so the state check on `d.groups` and the row read/reset are atomic with respect to `finishGroupSync`, `replaceHome`, and `forget`.

## Prevention
- Whenever a function acquires `d.mu`, releases it, and acquires `d.mu` again to act on what it just saw, merge both steps under one `d.mu` hold or re-validate the precondition under the second hold.
- Verify lock order before pulling a second lock inside `d.mu`: leaf locks like `Rows.mu` are safe; store, session, and hold calls must stay outside `d.mu`.
- Reproduce mutex-window races deterministically by holding the lock across the wake-up until the racing goroutine blocks on it, rather than looping or sleeping.

## Related
- `issues/pending/2026-12-16-host-group-sync-split-lock-race.md`
- PR #502 (earlier test-side `Settle` workaround)

## Evidence
- **Source:** `internal/host/deliver.go` (`planGroupSync`, `beginHomeSync`, `groupsForHomeLocked`, `beginSingleGroupSync`, `resetGroup`, `sweepKeys`).
- **Check:** `go test -race -count=5 -run TestSyncGroupStateSettledBeforeLockDoesNotColdSync ./internal/host/` before the fix; `-race -count=50` and full `go test -race -cover ./internal/host/` after it.
- **Observed outcome:** 5 of 5 failed with `not_found: group not found` before the fix; 50 of 50 passed after it, with 100.0% statement coverage in `internal/host`.
