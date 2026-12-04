---
title: Retry and backoff tests in the web client must use fake timers and synchronize on scheduled timers
category: test-failures
tags: [vitest, fake-timers, backoff, retry, flake, web]
module: web
---

# Retry and backoff tests in the web client must use fake timers and synchronize on scheduled timers

## Problem

Tests that exercise retry/backoff schedules or bounded waits (such as `AccountService`'s 200/600/1200 ms `acct.me` backoff or countdown intervals) fail intermittently under CI load in two ways:

1. Waiting on wall-clock `setTimeout` delays causes assertions to race the timer under CPU load.
2. Even with `vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })`, waiting only on an early side effect (like `fake.calls.length === 2` before async crypto verification finishes) lets the test mutate server state while the first retry is still in flight, so retry #1 observes the new state and skips retry #2.

## Solution

- Always use `vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })` (and `vi.advanceTimersByTimeAsync`) for any retry, backoff, timeout, or interval test in `web/`, asserting exact boundaries (e.g. `199 ms` vs `+1 ms`) without wall-clock waiting.
- When the code under test runs async WebCrypto or IndexedDB work between retries, wait until the next timer is actually scheduled (`vi.getTimerCount() === 1`, yielding with `setImmediate` which is not faked) before mutating fake-server state and advancing the next backoff step.
