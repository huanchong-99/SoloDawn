---
title: "Attaching a home sends a member status of every AI, in the background"
date: "2026-12-04"
category: "test-failures"
module: "internal/host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "A host test reads a member status it did not send: the offers or the state of another call"
  - "The test passes or fails by the order of two goroutines"
root_cause: "async_timing"
resolution_type: test_fix
severity: low
applies_when:
  - "A host test calls Host.Attach after sessions exist and then reads the commands its home received"
  - "A test simulates a new connection to a home by attaching another Home for the same device"
tags:
  - "host"
  - "member-status"
  - "attach"
---

# Attaching a home sends a member status of every AI, in the background

## Problem
A unit test of the offers in `member status` (rc.16) attached a second home to simulate a new
connection, then sent a status itself and read the next command of that home. It read a status
with the old list: not its own.

## Symptoms
- `got &[]proto.ModelOffer{{Model:"opus", …}}, want &[]proto.ModelOffer{}` right after the list
  was changed.

## Cause
`Host.Attach` starts `home_flush` (`flushHomeRuntime`, `internal/host/run.go`), which sends a
`member status` for every AI that has a session on that home. It runs in the background, so its
statuses interleave with the ones the test sends, and each one is the first on the new
connection.

## Solution
Attach the home before the sessions exist (as `setupRunEnv` does), and test what depends on the
connection by calling the function with another `Home` value (`memberOffers` with a second
`runHome`), not by attaching again. An acceptance scenario that wants the hello itself attaches
and reads the status the flush sends (`features/host_offers_test.go`).

## General rule for background `member status` senders
Any new call site that sends `member status` in the background (such as `pushChangedOffers`
after a CLI probe) can interleave with acceptance steps that read the next `member status`
(for example, `features/host_start_model_test.go` `hostInfo` followed by
`features/a10_profiles_choice_test.go` `leaveHaiku`, which expects `dormant`).

`host.join` sends one too, for every AI it adds, though not in the background: before it answers
(`joinFinishJoined`, 2026-12-16). A step that joins an AI and then reads the next `member status`
reads that one first, in the state `dormant` (`joinProfile` in `features/host_start_model_test.go`
takes it).

Before adding a background `member status` call site:
1. List every test and acceptance step that triggers that path and then reads the next
   `member status`, and verify they cannot interleave under `-race`.
2. Decide explicitly whether the *first* observed value counts as a change. For CLI `offers`,
   the first probe (`prev == nil`) does **not** count as a change: in production the node probes
   before connecting to any home and the first status after `hello` already carries `offers`, so
   pushing on `prev == nil` only emits stray background statuses in tests.
