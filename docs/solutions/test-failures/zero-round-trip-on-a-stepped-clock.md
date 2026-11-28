---
title: "A round trip of 0 on a stepped clock reads as no measure"
date: "2026-11-29"
category: "test-failures"
module: "features"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "timed out after 15s waiting for the browser to select its TURN allocation; saw 0"
  - "Only on Windows, in one run of many; the node's log has no second ice.pair line"
  - "A request and its answer carry the same timestamp in the log"
root_cause: "async_timing"
resolution_type: test_fix
severity: medium
applies_when:
  - "A test on one machine waits for pion's automatic renomination, or for any choice made from measured round trips"
  - "Code treats a measured duration of 0 as not measured"
  - "A fix for a timing fixture is made in one of several fixtures that share the mechanism"
tags:
  - "windows"
  - "clock"
  - "ice"
  - "renomination"
  - "flaky-test"
---

# A round trip of 0 on a stepped clock reads as no measure

## Problem
A7.9 failed once on Windows: after direct UDP was cut, the fixture's pion browser never nominated its TURN relay, although the relayed pair answered every check. The same cause had been found and fixed three days earlier for A9.21, in that fixture only.

## Symptoms
- `timed out after 15s waiting for the browser to select its TURN allocation; saw 0` at `features/m7.feature:52`, on `windows-latest` only.
- In `nodes.log` the TURN server gets a check of the relayed pair and its answer every 2 s, each pair of lines with one timestamp; the node goes `disconnected` 5 to 6 s after the cut and logs no second `ice.pair`.
- The log's timestamps move in steps of about 0.5 ms (315 lines, 55 timestamps).

## What did not work
- The fix of 2026-11-23, which cut direct UDP so that the direct pair loses pion's 20 for recent answers: the relayed pair then wins only when the dead direct pair's last round trip also read 0.
- The fix of A9.21 on 2026-11-26 (5 ms for the packets to the TURN server), made in `moveToRelay` only. A7.9 has its own step, `whenCutDirectToRelay`, and kept the fault.
- The node's `ice.pair` and `ice.state` lines: the node is the controlled end and only follows, so they show that nothing was nominated, not why.

## Solution
Give the measured path a delay well above the clock's step, so the reading cannot be 0. In `features/m7_test.go`, `whenCutDirectToRelay` now sets the delay that `moveToRelay` already set:

```go
w.browser.ctrl.relayNs.Store(int64(5 * time.Millisecond))
w.browser.ctrl.relayOnly.Store(true)
```

The fixture's browser also logs its ICE agent to `nodes.log` (`webrtc.SettingEngine{LoggerFactory: pionLog}` in `buildPeerConnection`), so each of its checks is a line with the round trips it compared.

## Why this works
Go's clock on the Windows runner moves in steps of about 0.5 ms, so a round trip on one machine that starts and ends inside a step reads exactly 0. Pion v4.4.8 stores that 0 (`CandidatePair.UpdateRoundTripTime`) and `evaluateCandidatePairQuality` (`agent.go:2365-2378`) then takes 30 from the pair, as for one never measured. The relayed pair of A7.9 scores (10 + 100) / 2 − 30 + 20 = 45. A dead direct `srflx` pair keeps its last round trip: 20 when that read 0, and the relay is nominated; 50 when it read above 0, and `findBestCandidatePair` (`agent.go:2443`) returns the dead pair at every check, so nothing is nominated. With 5 ms the relayed pair reads a few ms and scores about 68, above 1.15 × 50 whatever the direct pair read.

## Prevention
- A fixture that depends on a measured duration gives that duration a floor well above 1 ms. On one machine a duration can read 0 on Windows.
- When a fixture's fault is fixed, search for the other users of the same mechanism (`relayOnly` has two: `moveToRelay` and `whenCutDirectToRelay`) and fix them in the same change.
- Log the end that decides. In a pion fixture that is the controlling agent; its `Evaluating automatic renomination` lines name the selected pair, the best pair and both round trips.
- To reproduce a Windows clock fault on another system, step the clock of the code under test (here a copy of pion whose check timestamps are truncated to a step), not the test's own timing.

## Related
- `issues.md`: "A7.9 timed out on Windows: the relayed pair's round trip read 0 and a dead direct pair stayed the best" (2026-11-29) and "A9.21 timed out on Windows: the relay's round trip read 0" (2026-11-26).
- `features/s2_watch.md`, "A9.21 selected-pair change".
- `planning/contracts/diagnostics.md`, section 4.

## Evidence
- **Source:** CI run 46180604276, `test (windows-latest)`, artifact `diagnostics-Windows`, `nodes.log`: the cut at 19:34:02.848; `Received ChannelData from 127.0.0.1:61434` and `Relay socket 10.1.0.103:61437 received 64 bytes from 10.1.0.103:61430` with one timestamp at 19:34:04.848763, 06.849312, 08.849457, 10.849606, 12.850152, 14.850320 and 16.850688; `ice.state … state=disconnected` at 19:34:08.410907.
- **Check:** A7.9 alone, one `go test -tags acceptance` process per run, on a Mac, against a copy of pion ice v4.4.8 whose checks from a relay candidate are timed on a clock of 4 ms steps, before and after the fix; then the fixed fixture on the unchanged pion.
- **Observed outcome:** before the fix 6 of 12 runs failed with the CI message, and in each the browser's trace has `best=` the dead `srflx` pair (`RTT=0.26ms`) at every check after the cut; after the fix 24 of 24 passed (`best=… relay … <-> … host … (RTT=8.00ms)`, `Should renominate: quality score improved from 50.00 to 65.97`). With every check on 0.5 ms steps the fixture before the fix passed 36 of 36: the direct pair read 0 as well.
- **Limits:** the artifact of the CI run has no line of the browser's ICE agent, so that the relayed pair read 0 and a direct pair above 0 in that run follows from pion's code and the timestamps, not from a logged reading. Not run on Windows locally; CI is the check there.
