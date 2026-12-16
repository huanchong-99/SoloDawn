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
  - "Stale home syncs, resets, or waiters clobber a group after replaceHome or forget"
  - "ExternalTake and drainOpenWaits can both hand out the same inbox item"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "Code checks in-memory delivery state (d.groups, d.held) under d.mu, releases d.mu, and re-acquires d.mu to mutate or read related state"
  - "A caller decides whether to wait, return settled, or claim work across two separate mutex acquisitions"
  - "Two delivery paths read and remove items from d.held under different locks"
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

Auditing `internal/host` for the same class of race turned up sibling bugs:
- `removeGroupWaiter` dereferenced `d.groups[group]` without checking `gs != nil` after `forget` removed the group.
- `attachHome`/`beginHomeSync` read saved homes outside `d.mu` and added saved-home entries even when `d.groups[g]` already existed for a newer home, clobbering the new home's sync token.
- `planGroupSync` lacked a `gs.home != device` check, so a waiter for an old home waking between `replaceHome` and `ensureGroupSynced` claimed the group for the old home.
- `RecordHome` (`internal/host/join.go`) called `h.Rows.Reset` outside `d.mu` and left `gs.live` and `gs.cursor` intact when `moved` was true.
- `pushReset` checked `groupHomeMatches`, called `h.Rows.Reset` outside `d.mu`, and then took `d.mu` again to zero `gs.cursor` and `gs.live` without re-checking `gs.home == home`.
- `beginSingleGroupSync` did not verify `gs.home == device` under `d.mu`, allowing a stale home to start a sync after `replaceHome`.
- `drainOpenWaits` cloned `d.held[key]` under `d.mu` and left the items in the map while calling `tryOpenWait`, so `ExternalTake` (under `ep.take`) could concurrently read and hand out the same inbox item.

## Symptoms
- `TestHostJoinSyncAndAddAIFailures` intermittently returned `not_found: group not found` when `attachHome`'s background `home_sync` finished in the window between `groupSettled` and `claimOrWaitGroupSync`.
- Adding `Settle` between test steps (PR #502) only shrank the test's exposure; the production window stayed open.

## Solution
Collapse each check-then-act pair onto a single `d.mu` hold and take items out of `d.held` before acting on them:
- Replace `groupSettled` + `claimOrWaitGroupSync` with `planGroupSync`, which under one `d.mu` hold decides wait (`gs != nil && gs.syncing`), settled (`joinCachedGroup(h, group)` or `gs != nil && gs.home != device`), or claim (`gs.cursor = 0` and `startGroupJobLocked`).
- Guard `if gs := d.groups[group]; gs != nil` in `removeGroupWaiter`.
- Move `groupsForHomeLocked` inside `beginHomeSync` under its `d.mu` hold and require `d.groups[string(entry.Group)] == nil` for saved-home entries.
- Reset `h.Rows` and `gs` together under one `d.mu` hold in `replaceHome` (also when `moved` is true), waking waiters and dropping `d.held` only when `gs.home != device` so items already pushed by the current home are not lost.
- In `resetGroup`, re-check `gs != nil && gs.home != home` and run `h.Rows.Reset(group)` alongside zeroing `gs.cursor` and `gs.live` under one `d.mu` hold.
- Reject `gs != nil && gs.home != device` inside `beginSingleGroupSync`.
- In `drainOpenWaits`, take `d.held[key]` out under `d.mu` (`delete(d.held, key)`) before calling `tryOpenWait` and return unhanded items with `prependHeld`. Avoid locking `ep.take` in `stepAI`, because `ExternalTake` holds `ep.take` across network status reporting and would stall other AIs in the sweep.

## Why this works
`Rows.mu` (`internal/host/host.go`) is a strict leaf lock: every method on `Rows` only touches its in-memory map and never invokes callbacks or acquires another lock. Holding `d.mu` while calling `h.Rows.Get` or `h.Rows.Reset` establishes a single lock order (`d.mu -> Rows.mu`) with no cycle, so the state check on `d.groups` and the row read/reset are atomic with respect to `finishGroupSync`, `replaceHome`, and `forget`. Taking `d.held[key]` out under `d.mu` in `drainOpenWaits` gives ownership of those items to the open-wait pass without introducing a cross-mutex dependency on `ep.take`.

## Prevention
- Whenever a function acquires `d.mu`, releases it, and acquires `d.mu` again to act on what it just saw, merge both steps under one `d.mu` hold or re-validate the precondition under the second hold.
- Verify lock order before pulling a second lock inside `d.mu`: leaf locks like `Rows.mu` are safe; store, session, and hold calls must stay outside `d.mu`.
- Never serialize a delivery sweep on a lock held across an unbounded network round trip (such as `ep.take` during `member_status`); take items out of the shared queue under the short in-memory lock instead.
- Reproduce mutex-window races deterministically by holding the lock (or an existing seam such as `Host.Await`'s `check` callback or `fakeDeliverHome.onCmd`) until the racing goroutine blocks, rather than looping or sleeping.

## Related
- `issues/pending/2026-12-16-host-group-sync-split-lock-race.md`
- `internal/host/README.md` (Lock order, goroutines and channels)
- PR #502 (earlier test-side `Settle` workaround)

## Evidence
- **Source:** `internal/host/deliver.go`, `internal/host/join.go`.
- **Check:** Deterministic regression tests in `internal/host/sync_race_test.go` (`-race -count=50`), full `go test -race -cover ./internal/host/`, `lizard -C 6`, `go vet` (linux/windows/darwin), and `gremlins unleash` on the diff.
- **Observed outcome:** Each regression test passed 50/50 with `-race`, `internal/host` passed at 100.0% statement coverage, and `gremlins` killed all mutants on the diff with 0 lived.
