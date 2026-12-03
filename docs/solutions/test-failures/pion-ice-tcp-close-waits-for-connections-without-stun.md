---
title: "A pion ICE-TCP mux waits in Close for a connection without its first STUN message"
date: "2026-12-03"
category: "test-failures"
module: "internal/peer"
problem_type: test_failure
component: "background_job"
symptoms:
  - "A node stopped by SIGTERM is still alive 15 s later"
  - "Matcher did not succeed in time, in a poll for the node process to end"
  - "One browser job only, once; the same scenario passes elsewhere"
root_cause: "async_timing"
resolution_type: code_fix
severity: medium
applies_when:
  - "A process closes a pion ICE-TCP mux (webrtc.NewICETCPMux) on its way out"
  - "Something may hold a TCP connection to the ICE-TCP port open without sending, or send its first STUN message as the process stops"
tags:
  - "pion"
  - "ice-tcp"
  - "shutdown"
  - "sigterm"
  - "flaky-test"
---

# A pion ICE-TCP mux waits in Close for a connection without its first STUN message

## Problem
`e2e/profiles.spec.ts` sent SIGTERM to a node and polled for 15 s until the process had gone; once, in the Edge job, it had not. Locally the node exits about 50 ms after SIGTERM. The cause below is real and matches; that it is what held the CI run is inferred, since that run kept no node log.

## Symptoms
- `AssertionError: expected false to be true` / `Matcher did not succeed in time` at the poll after `process.kill(-node.pid, 'SIGTERM')`.
- No error from the node: it was shutting down, and waiting.

## What did not work
- Looking at the fake CLIs that the scenario ran just before: goroutine dumps taken during `Close` show no probe or CLI process still waited on.
- Repeating the scenario under load, with random delays and in parallel: 60 of 60 runs exited in 48-58 ms.

## Solution
Wrap the listener given to `webrtc.NewICETCPMux` so that its `Close` also closes every connection it accepted that is still open (`closingListener`, `internal/peer/sockets.go`). The mux calls the listener's `Close` before it waits, so the read of a silent connection fails at once. Once closed, the listener's `Addr` is nil, so the mux makes no packet connection after its `Close` has cleared its table.

A failed browser e2e test prints the last 16 KB of its nodes' `logs/node.log` and of each process's output (`web/e2e/failures.ts`), so the next recurrence shows how far the shutdown got.

## Why this works
`ice.TCPMuxDefault.Close` (pion/ice v4.4.8, `tcp_mux.go:329-352`) closes the connections it has registered and the listener, then waits for all its goroutines. A connection is registered only after its first STUN message; until then `handleConn` (`tcp_mux.go:203`) blocks reading it, with a deadline of `FirstStunBindTimeout`, 30 s by default. Nothing closes that connection, so one open, silent client keeps `Close`, and the node's exit, waiting for up to 30 s. Shortening `FirstStunBindTimeout` would only shorten the wait, and would refuse slow peers while the node runs.

The same `Close` has a second path. A connection whose first STUN message is read just as `Close` runs takes the mux lock after `Close` has cleared the table (`tcp_mux.go:296-300`). `createConn` does not check `m.closed`: it makes a packet connection with a 30 s alive timer and a goroutine in the wait group that waits for it to close (`:189`), and `Close` waits for it. `createConn` first reads the listener's address under that lock (`:149`) and gives up without a `*net.TCPAddr`; `Close` closes the listener under the same lock, so a listener whose `Addr` is nil once closed ends this path without a race.

## Prevention
- A library `Close` that "waits for all goroutines" waits for every connection it has accepted, also those it has not handed out; check what ends each of them.
- A library `Close` that closes its table and then waits must also handle objects created after the table was cleared: look for a create path that does not check the closed flag.
- To find what holds an exit, open a connection that sends nothing to each listening port before the signal.

## Related
- `issues.md`: "A node stopped by SIGTERM waited up to 30 s for a connection on its ICE-TCP port that had not finished its first STUN message" (2026-12-03).

## Evidence
- **Source:** run `47151930184`, job `Edge 137 end-to-end`, `e2e/profiles.spec.ts:285-292`.
- **Check:** `go test -race -count=20 -run 'TestCloseEndsASilentICETCPConnection|TestCloseEndsAConnectionWhoseSTUNComesDuringClose' ./internal/peer/`; the e2e scenario with a TCP connection to `127.0.0.1:47801` that sends nothing, opened before the SIGTERM.
- **Observed outcome:** before the fix each test failed 20 of 20 runs after 5 s and the node exited after 29,823 ms; after it each passed 20 of 20 and the node exited after 51 ms.
- **Limits:** the CI trigger is inferred, not observed: the run kept no node log, so what opened such a connection there is not known.
