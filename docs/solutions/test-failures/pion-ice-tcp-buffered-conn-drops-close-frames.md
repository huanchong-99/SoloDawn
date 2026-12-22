---
title: "A pion ICE-TCP Close drops queued SCTP ABORT and DTLS close_notify; use Finish for deliberate closes"
date: "2026-12-04"
category: "test-failures"
module: "internal/node"
problem_type: test_failure
component: "transport"
symptoms:
  - "TestNodeWatchGrantAdmission/false times out after 5s waiting for the watcher's connection to close after the last grant"
  - "Node-side PeerConnection.Close completes in ~1-2 ms while the remote peer stays pc=connected, ice=connected, dtls=connected, sctp=connected, dc=open"
  - "Reproduces under CPU load with GOMAXPROCS=2 and on Windows CI runners when ICE selects a tcp4 pair"
root_cause: "async_timing"
resolution_type: code_fix
severity: high
applies_when:
  - "A node deliberately closes a WebRTC PeerConnection that the peer must notice promptly"
  - "ICE selects a TCP pair (either passive ICE-TCP mux or active ICE-TCP)"
tags:
  - "pion"
  - "ice-tcp"
  - "close"
  - "flaky-test"
  - "windows"
---

# A pion ICE-TCP Close drops queued SCTP ABORT and DTLS close_notify; use Finish for deliberate closes

## Problem
`TestNodeWatchGrantAdmission/false` timed out after 5 s waiting for the watcher's `conn.Done()` after its last watch grant ended (`internal/node/node_test.go:1603`). Diagnostics showed the node had already called `c.Close()` and removed the session, yet the remote peer remained `pc=connected`, `ice=connected`, `dtls=connected`, `sctp=connected`, `dc=open` on a `tcp4` host pair. The failure also reproduced on the parent of PR #574, confirming it was a pre-existing transport/close bug rather than an admission regression.

## Symptoms
- `node_test.go:1603: timed out after 5s waiting for the watcher's connection to close after the last grant; saw 0:`
- Occurs when ICE selects a `tcp4` candidate pair under CPU contention (`GOMAXPROCS=2` or Windows CI runners).

## What did not work
- Inspecting `internal/node/invited.go` (`serveOther`, `attachInvited`) and `knownPeer`: `knownPeer(guest.ID())` was already `false` and the node had already called `c.Close()`.
- Replacing `TCPConn.Close` with `CloseWrite` + drain to avoid TCP RST: the failure still occurred because SCTP `ABORT` and DTLS `close_notify` were dropped in Pion's write queue before reaching the TCP socket.
- Setting `WriteBufferSize: 0` on the passive ICE-TCP mux (`ice.NewTCPMuxDefault`): this is **not** a valid fix for two reasons:
  1. **Synchronous writes block.** Measured when a peer stops reading: with `WriteBufferSize: 0`, `WriteTo` blocks once the kernel TCP send buffer fills (~1.4 MB) for more than 3 s. From Pion's source, a blocked SCTP write holds the DTLS write lock, which can stall `pc.Close()` on `close_notify` (sent without a timeout) and queue ICE consent writes behind it.
  2. **It does not close the class of bug.** Active ICE-TCP (`pion/ice/v4/active_tcp.go:80-133`) also writes asynchronously and drops queued SCTP `ABORT` and DTLS `close_notify` on `Close()` in the same way, so dialed connections (`dialHome`, `peer.Connect`) remain exposed.

## Solution
Keep the default buffered ICE-TCP mux (`webrtc.NewICETCPMux`), fix deliberate peer-noticeable closes at the close layer using `Finish()` (`internal/peer/ctl.go:75`), and cap `Finish()` with an absolute 900 ms upper bound (`finishMax`, keeping the 50 ms tick loop strictly within A9.4's 1 s) so idle resets cannot extend the window indefinitely. Keep device revocation on immediate `Close()`.

Sites updated:
- `internal/node/node.go:616` (`closeUnknownDevice`, watch grant ended) -> `Finish()`
- `internal/node/admit.go:370` (`dropPeer`, pairing code ended or window expired) -> `Finish()`
- `internal/node/invited.go:46` (`takeInvited`, person invitation withdrawn or expired) -> `Finish()`
- `internal/node/pair.go:554` (`closeJoining`, pairing attempt finished) -> `Finish()`
- `internal/node/client.go:51` (`cliLeave`, outgoing host client leaving a home or failed hello) -> `Finish()`
- `internal/home/run_conn.go:95-97` (`Conn.watch`, loop gave up a backlogged/broken connection) -> `Finish()`
- `internal/node/session.go:636` (`sendGroups`, member removed) already used `Finish()` and now inherits the 900 ms absolute bound.
- `internal/node/devlog.go:439` (`sesLogChanged`, device revoked or no longer allowed) stays on immediate `Close()`.

## Why this works
Both passive ICE-TCP (`pion/ice/v4/tcp_packet_conn.go:20-78`) and active ICE-TCP (`pion/ice/v4/active_tcp.go:80-133`) enqueue writes for a background writer goroutine and discard the queue immediately in `Close()`. When `PeerConnection.Close()` runs, `sctpTransport.Stop()` (SCTP `ABORT`), `dtlsTransport.Stop()` (DTLS `close_notify`), and `iceTransport.Stop()` (`Close()`) execute back-to-back on the same goroutine. From the Pion source and the failure diagnosis logs, we infer that under CPU contention the background writer goroutine can be cancelled before flushing either teardown frame (though with real Pion without contention, `Close()` did not drop frames in 60 consecutive runs on the reviewer's machine). When those frames are dropped, the remote `tcpPacketConn` sees TCP EOF and stops reading without notifying DTLS or SCTP, leaving the peer open until ICE's 5-30 s disconnect/fail timers fire.

`Finish()` closes the `ctl` data channel first (`c.dc.Close()`), which sends an SCTP stream reset that SCTP retransmits until acknowledged. Both the Go peer (`internal/peer/ctl.go:114`, `dc.OnClose(func() { go c.close("ctl_closed") })`) and the web peer (`web/src/lib/peer.ts:261`, `this.#ctl.onclose = this.close`) end their connection as soon as `ctl` closes. Because `Finish()` speed depends on the peer answering the stream reset (and a malicious peer could withhold the reset or slow-ack to reset the idle timer), `endIdle` enforces an absolute 900 ms upper bound (`finishMax`) from the `Finish()` call (staying strictly within A9.4's 1 s), while security revocations (`sesLogChanged`) call `Close()` immediately.

## Prevention
- Never rely on `PeerConnection.Close()` teardown frames (`ABORT` / `close_notify`) for a close that the peer must notice promptly; use `Finish()`.
- The stop of a node is the exception: it must not wait for answers, so `Peer.Close` uses `Close` and returns once pion has sent the teardown frames; only then are the sockets closed. In the other order the frames of a UDP pair never leave (`issues/pending/2026-12-22-host-misses-the-stop-of-its-home.md`). With the sockets still open, 0 of 1200 closes over real ICE-TCP on loopback were missed, on 12, 2 and 1 cores and on 2 cores beside 4 busy goroutines.
- Never disable ICE-TCP write buffering (`WriteBufferSize: 0`) to force synchronous writes: `WriteTo` blocks once the kernel send buffer fills (~1.4 MB) when a peer stops reading.
- `Finish` speed depends on the peer answering the SCTP stream reset; a close with security meaning needs an absolute bound (`finishMax = 900 ms`, strictly within 1 s) or an immediate `Close()`.

## Evidence
- **Source:** CI run `47281351961`, job `unit (windows-latest)` at `c0fc5c62a`, `TestNodeWatchGrantAdmission/false`.
- **Check:** `TestFinishEndsPeerWhenCloseDropsQueuedWrites` (uses a simulated `dropOnCloseConn` wrapper that discards queued writes on `Close()`, not real Pion), `TestFinishWaitsWhileThePeerAcknowledges`, `TestFinishEndsWithoutThePeersClose`, and `TestFinishReturnsWhenPeerStopsReading` in `internal/peer/ctl_test.go`; `TestDeliberateClosesUseFinish` in `internal/node/session_test.go`; and repeated `TestNodeWatchGrantAdmission` under CPU load with `GOMAXPROCS=2` and `-race`.
- **Observed outcome:** Before the fix, `TestNodeWatchGrantAdmission/false` failed on both `rebuild` and the parent of PR #574 under CPU load with `GOMAXPROCS=2` (always on `tcp4`), and `TestFinishEndsPeerWhenCloseDropsQueuedWrites` fails 5/5 with `s.Close()` while passing 20/20 with `s.Finish()`. After the fix, repeated `TestNodeWatchGrantAdmission` runs pass under CPU load with `GOMAXPROCS=2` and `-race`.
