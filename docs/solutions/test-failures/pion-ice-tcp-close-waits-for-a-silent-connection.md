---
title: "A pion ICE-TCP mux waits in Close for a silent connection"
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
  - "Something may hold a TCP connection to the ICE-TCP port open without sending"
tags:
  - "pion"
  - "ice-tcp"
  - "shutdown"
  - "sigterm"
  - "flaky-test"
---

# A pion ICE-TCP mux waits in Close for a silent connection

## Problem
`e2e/profiles.spec.ts` sent SIGTERM to a node and polled for 15 s until the process had gone; once, in the Edge job, it had not. Locally the node exits about 50 ms after SIGTERM.

## Symptoms
- `AssertionError: expected false to be true` / `Matcher did not succeed in time` at the poll after `process.kill(-node.pid, 'SIGTERM')`.
- No error from the node: it was shutting down, and waiting.

## What did not work
- Looking at the fake CLIs that the scenario ran just before: goroutine dumps taken during `Close` show no probe or CLI process still waited on.
- Repeating the scenario under load, with random delays and in parallel: 60 of 60 runs exited in 48-58 ms.

## Solution
Wrap the listener given to `webrtc.NewICETCPMux` so that its `Close` also closes every connection it accepted that is still open (`closingListener`, `internal/peer/sockets.go`). The mux calls the listener's `Close` before it waits, so the read of a silent connection fails at once.

## Why this works
`ice.TCPMuxDefault.Close` (pion/ice v4.4.8, `tcp_mux.go:329-352`) closes the connections it has registered and the listener, then waits for all its goroutines. A connection is registered only after its first STUN message; until then `handleConn` (`tcp_mux.go:203`) blocks reading it, with a deadline of `FirstStunBindTimeout`, 30 s by default. Nothing closes that connection, so one open, silent client keeps `Close`, and the node's exit, waiting for up to 30 s. Shortening `FirstStunBindTimeout` would only shorten the wait, and would refuse slow peers while the node runs.

## Prevention
- A library `Close` that "waits for all goroutines" waits for every connection it has accepted, also those it has not handed out; check what ends each of them.
- To find what holds an exit, open a connection that sends nothing to each listening port before the signal.

## Related
- `issues.md`: "A node stopped by SIGTERM waited up to 30 s for a silent connection on its ICE-TCP port" (2026-12-03).

## Evidence
- **Source:** run `47151930184`, job `Edge 137 end-to-end`, `e2e/profiles.spec.ts:285-292`.
- **Check:** `go test -race -count=20 -run TestCloseEndsASilentICETCPConnection ./internal/peer/`; the e2e scenario with a TCP connection to `127.0.0.1:47801` that sends nothing, opened before the SIGTERM.
- **Observed outcome:** before the fix 20 of 20 runs failed after 5 s and the node exited after 29,823 ms; after it 20 of 20 passed and the node exited after 51 ms.
- **Limits:** what opened a silent connection in the CI run is not known; the run kept no node log.
