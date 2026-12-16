---
title: "Retry and backoff tests in the web client must use fake timers and synchronize on scheduled timers"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "Retry, backoff, and countdown tests in `web/` fail intermittently under CI load"
  - "An end-to-end test of a product time limit fails with a measured time just above its bound, such as `expected 32181 to be less than 32000`"
root_cause: "async_timing"
resolution_type: "test_fix"
severity: "medium"
applies_when:
  - "Testing retry/backoff schedules, bounded timeouts, or intervals in `web/`"
  - "An end-to-end test waits for a product timer to end in a real browser or process"
tags:
  - "vitest"
  - "fake-timers"
  - "backoff"
  - "retry"
  - "flake"
  - "web"
  - "e2e"
---

# Retry and backoff tests in the web client must use fake timers and synchronize on scheduled timers

## Problem

Tests that exercise retry/backoff schedules or bounded waits (such as `AccountService`'s 200/600/1200 ms `acct.me` backoff or countdown intervals) fail intermittently under CI load in two ways:

1. Waiting on wall-clock `setTimeout` delays causes assertions to race the timer under CPU load.
2. Even with `vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })`, waiting only on an early side effect (like `fake.calls.length === 2` before async crypto verification finishes) lets the test mutate server state while the first retry is still in flight, so retry #1 observes the new state and skips retry #2.

An end-to-end test cannot fake the timer. One that checks the length of a wait from outside, with a bound just above the product's limit (32 s for a limit of 30 s), counts every delay of the runner against that small difference, and fails although the product kept its limit.

## Solution

- Always use `vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })` (and `vi.advanceTimersByTimeAsync`) for any retry, backoff, timeout, or interval test in `web/`, asserting exact boundaries (e.g. `199 ms` vs `+1 ms`) without wall-clock waiting.
- When the code under test runs async WebCrypto or IndexedDB work between retries, wait until the next timer is actually scheduled (`vi.getTimerCount() === 1`, yielding with `setImmediate` which is not faked) before mutating fake-server state and advancing the next backoff step.
- Check the exact length of a limit once, in a unit test on a fake clock and with the default value. The end-to-end test then shows only that the wait ends by itself with the right result: give it a wait with room (50 s for a limit of 30 s, below the 60 s of the test), and do not measure the time. A lower bound may stay, since a slow runner cannot break it.
- This does not apply to a promise about speed, such as "appears within 1 second" in an acceptance test. There the measured time is the requirement itself.

## Evidence

- **Source:** CI run 49837894960, `web/e2e/accounts-invite.spec.ts`; `issues/pending/2026-12-16-accept-wait-measured-with-two-seconds-room.md`.
- **Check:** the scenario in Chromium with the page blocked for 4 s shortly before its 30 s end, with the old step and with the new one.
- **Observed outcome:** the old step failed at 32 s; the new one passed after 33.0 s, and after 30.4 s without the block.
