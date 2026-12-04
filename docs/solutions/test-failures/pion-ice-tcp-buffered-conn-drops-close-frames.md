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
  1. **Synchronous writes block.** When a peer stops reading (e.g. a sleeping browser during heavy pty output), `WriteTo` blocks once the kernel TCP send buffer fills (~1.4 MB). A blocked SCTP write holds the DTLS write lock, causing `pc.Close()` to hang on `close_notify` (which uses a context without timeout) and stalling ICE consent writes behind it.
  2. **It does not close the class of bug.** Active ICE-TCP (`pion/ice/v4/active_tcp.go:80-133`) also writes asynchronously and drops queued SCTP `ABORT` and DTLS `close_notify` on `Close()` in the same way, so dialed connections (`dialHome`, `peer.Connect`) remain exposed.

## Solution
Keep the default buffered ICE-TCP mux (`webrtc.NewICETCPMux`), and fix the bug at the close layer: every deliberate close that the peer must notice promptly calls `Finish()` (`internal/peer/ctl.go:74`) instead of `Close()`.

Sites updated:
- `internal/node/node.go:616` (`closeUnknownDevice`, watch grant ended)
- `internal/node/devlog.go:439` (`sesLogChanged`, revoked or no-longer-allowed device)
- `internal/node/admit.go:370` (`dropPeer`, pairing code ended or window expired)
- `internal/node/invited.go:46` (`takeInvited`, person invitation withdrawn or expired)
- `internal/node/pair.go:554` (`closeJoining`, pairing attempt finished)
- `internal/home/run_conn.go:95-97` (`Conn.watch`, loop gave up a backlogged/broken connection)
- `internal/node/session.go:635` (`sendGroups`, member removed) already used `Finish()`.

## Why this works
Both passive ICE-TCP (`pion/ice/v4/tcp_packet_conn.go:20-78`) and active ICE-TCP (`pion/ice/v4/active_tcp.go:80-133`) enqueue writes for a background writer goroutine and discard the queue immediately in `Close()`. When `PeerConnection.Close()` runs, `sctpTransport.Stop()` (SCTP `ABORT`), `dtlsTransport.Stop()` (DTLS `close_notify`), and `iceTransport.Stop()` (`Close()`) execute back-to-back on the same goroutine, so under CPU contention the writer goroutine is cancelled before flushing either teardown frame. The remote `tcpPacketConn` sees TCP EOF and stops reading without notifying DTLS or SCTP, leaving the peer open until ICE's 5-30 s disconnect/fail timers fire.

`Finish()` closes the `ctl` data channel first (`c.dc.Close()`), which sends an SCTP stream reset that SCTP retransmits until acknowledged. Both the Go peer (`internal/peer/ctl.go:112`, `dc.OnClose(func() { go c.close("ctl_closed") })`) and the web peer (`web/src/lib/peer.ts:261`, `this.#ctl.onclose = this.close`) end their connection as soon as `ctl` closes. Meanwhile `Finish()` returns immediately without blocking and `endIdle` closes `pc` after at most `finishWait` (500 ms) of no progress if the peer stopped reading.

## Prevention
- Never rely on `PeerConnection.Close()` teardown frames (`ABORT` / `close_notify`) for a close that the peer must notice promptly; always use `Finish()`.
- Never disable ICE-TCP write buffering (`WriteBufferSize: 0`) to force synchronous writes: a stalled peer will block DTLS/SCTP writes and hang `pc.Close()`.

## Evidence
- **Source:** CI run `47281351961`, job `unit (windows-latest)` at `c0fc5c62a`, `TestNodeWatchGrantAdmission/false`.
- **Check:** `TestFinishEndsPeerOverBufferedICETCP` and `TestFinishReturnsWhenPeerStopsReading` in `internal/peer/ctl_test.go`, `TestDeliberateClosesUseFinish` in `internal/node/session_test.go`, and 300 repetitions of `TestNodeWatchGrantAdmission` under CPU load with `GOMAXPROCS=2` and `-race`.
- **Observed outcome:** Before the fix, `TestNodeWatchGrantAdmission/false` failed on both `rebuild` and the parent of PR #574 under CPU load with `GOMAXPROCS=2` (always on `tcp4`). After switching deliberate closes to `Finish()`, 300/300 repetitions passed under load.
