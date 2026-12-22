---
title: "A new entry in Listeners or Attached runs in every test that has a host"
date: "2026-12-22"
category: "test-failures"
module: "internal/host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "panic: interface conversion: interface {} is proto.LivePut, not proto.Cmd, in the fake home of another unit's test"
  - "deadlock: main bubble goroutine has exited but blocked goroutines remain, in a scenario of another unit"
root_cause: "async_timing"
resolution_type: test_fix
severity: low
applies_when:
  - "A unit registers an entry in Listeners, Attached or Settled of internal/host that sends a request or starts a goroutine"
  - "A test makes a host in a synctest bubble"
tags:
  - "host"
  - "synctest"
  - "fake-home"
---

# A new entry in Listeners or Attached runs in every test that has a host

## Problem
The tables of `internal/host/host.go` are filled by `init`, so a new entry is there in every test of
the package and in every acceptance scenario, not only in its own. The listener of live work sends a
`live.put` half a second after a turn, from a goroutine of its own. Tests of other units failed.

## Symptoms
- A fake home that took every request for a `proto.Cmd` panicked, in a test about turn limits.
- Two scenarios of `features/host_run.feature` ended their `synctest` bubble while the new goroutine
  waited, and `synctest` reports that as a deadlock.

## Solution
- The fake homes answer a frame they do not know (`runHome` in `internal/host/run_test.go`, `hrHome`
  and `hlHome` in `features/`).
- A bubble that makes a host settles it before it ends: `defer h.Settle()` right after `host.New`.
  `Settle` ends the work of every unit, also of one that is added later.

## Prevention
Before adding an entry that does background work, search both test trees for `.(proto.Cmd)` without
`ok`, and for `synctest.Test` with a `host.New` and no `Settle`. The scenarios of other features show
the second only when they run: run those of `host_run`, `host_limits` and `host_external`.
