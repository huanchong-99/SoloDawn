---
title: "A pion ICE-TCP mux write buffer drops SCTP ABORT and DTLS close_notify on Close"
date: "2026-12-04"
category: "test-failures"
module: "internal/peer"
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
  - "A node closes a WebRTC PeerConnection whose selected ICE pair uses the passive ICE-TCP mux"
  - "webrtc.NewICETCPMux is used, which hard-codes WriteBufferSize to 4 MiB"
tags:
  - "pion"
  - "ice-tcp"
  - "close"
  - "flaky-test"
  - "windows"
---

# A pion ICE-TCP mux write buffer drops SCTP ABORT and DTLS close_notify on Close

## Problem
`TestNodeWatchGrantAdmission/false` timed out after 5 s waiting for the watcher's `conn.Done()` after its last watch grant ended (`internal/node/node_test.go:1603`). Diagnostics showed the node had already called `c.Close()` and removed the session, yet the remote peer remained `pc=connected`, `ice=connected`, `dtls=connected`, `sctp=connected`, `dc=open` on a `tcp4` host pair. The failure also reproduced on the parent of PR #574, confirming it was a pre-existing transport bug rather than an admission regression.

## Symptoms
- `node_test.go:1603: timed out after 5s waiting for the watcher's connection to close after the last grant; saw 0:`
- Only occurs when ICE selects a passive `tcp4` candidate pair under CPU contention (`GOMAXPROCS=2` or Windows CI runners).

## What did not work
- Inspecting `internal/node/invited.go` (`serveOther`, `attachInvited`) and `knownPeer`: `knownPeer(guest.ID())` was already `false` and the node had already called `c.Close()`.
- Replacing `TCPConn.Close` with `CloseWrite` + drain to avoid TCP RST: the failure still occurred because SCTP `ABORT` and DTLS `close_notify` were never written to the TCP socket in the first place.

## Solution
Build the passive ICE-TCP mux in `internal/peer/sockets.go` with `ice.NewTCPMuxDefault(ice.TCPMuxParams{Listener: steady, ReadBufferSize: 8192})` instead of `webrtc.NewICETCPMux(nil, steady, 8192)`. Leaving `WriteBufferSize` at `0` disables `pion/ice`'s user-space `bufferedConn` wrapper so writes go synchronously to the TCP socket (matching active ICE-TCP connections, which never use `bufferedConn`).

## Why this works
`webrtc.NewICETCPMux` (`pion/webrtc/v4/icemux.go:15-21`) hard-codes `WriteBufferSize: 4 * 1024 * 1024`. When `WriteBuffer > 0`, `pion/ice` (`tcp_packet_conn.go:163-165`) wraps every accepted TCP connection in `bufferedConn` (`tcp_packet_conn.go:20-78`). `bufferedConn.Write` only appends to an in-memory `packetio.Buffer`, and a separate `writeProcess` goroutine drains it to the socket.

When `PeerConnection.Close()` runs, Pion executes `sctpTransport.Stop()` (queues SCTP `ABORT`), `dtlsTransport.Stop()` (queues DTLS `close_notify`), and `iceTransport.Stop()` (`tcpPacketConn.Close()` -> `bufferedConn.Close()`) synchronously on the same goroutine. `bufferedConn.Close()` immediately sets `bc.closed = 1`, closes `bc.buf`, and closes the underlying TCP socket without waiting for `writeProcess` to flush. Under CPU contention, `writeProcess` is not scheduled before `Close()`, so both teardown frames are discarded in memory. The remote `tcpPacketConn` sees TCP EOF and stops reading without notifying DTLS or SCTP, leaving the peer's data channel open until ICE's 5-30 s disconnect/fail timers fire.

With `WriteBufferSize: 0`, `sctpTransport.Stop()` and `dtlsTransport.Stop()` write `ABORT` and `close_notify` directly into the kernel TCP send buffer before `iceTransport.Stop()` closes the socket, so the peer receives them promptly and closes `ctl`.

## Prevention
- When constructing a `pion/ice` TCP mux for connections whose immediate `Close()` must deliver SCTP `ABORT` and DTLS `close_notify`, use `ice.NewTCPMuxDefault` with `WriteBufferSize: 0` rather than `webrtc.NewICETCPMux`.
- When a WebRTC close test times out on only one side, log `PeerConnection`, `ICE`, `DTLS`, `SCTP`, `DataChannel`, and selected candidate pair states on both sides before assuming an application-level leak.

## Evidence
- **Source:** CI run `47281351961`, job `unit (windows-latest)` at `c0fc5c62a`, `TestNodeWatchGrantAdmission/false`.
- **Check:** `TestICETCPMuxFlushesWriteBeforeClose` in `internal/peer/accept_test.go`, and 300 repetitions of `TestNodeWatchGrantAdmission` under CPU load with `GOMAXPROCS=2` and `-race`.
- **Observed outcome:** Before the fix, `TestNodeWatchGrantAdmission/false` failed on both `rebuild` and the parent of PR #574 under CPU load with `GOMAXPROCS=2` (always on `tcp4`). After the fix, 300/300 repetitions passed under load.
