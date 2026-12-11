---
title: "A reply that arrived before the close is lost when the close wins the select"
date: "2026-12-11"
category: "logic-errors"
module: "internal/peer"
problem_type: logic_error
component: "signalling"
symptoms:
  - "peer.Connection.Request returns io.EOF although the peer sent its answer before it closed, for example a welcome followed at once by Finish"
  - "The group deletion acceptance scenario intermittently got EOF instead of the welcome for a former member"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "A request waits in one select on its reply channel and on the connection's done channel, and returns EOF on done"
  - "Replies reach the reply channel through an ordered reader (Read) that may hand them over only after done is closed"
tags:
  - "peer"
  - "ctl"
  - "race"
  - "select"
---

# A reply that arrived before the close is lost when the close wins the select

## Problem
`peer.Connection.Request` waited on `select { reply channel; Done; ctx }` and returned `io.EOF` on `Done`. Responses keep channel order behind pushes, so only `Read` hands a queued response to its request, and `Read` keeps handing queued frames over after `Done`. A peer that answers and closes at once (a home ending a former member's connection after its welcome) closes `Done` while the answer is still queued: `Request` wakes on `Done` and the answer is lost.

## Symptoms
- `Request` returns `io.EOF`; the answer is read later by `Read` and handed to nobody.
- When both are ready (the answer already in the reply channel and `Done` closed), Go's `select` picks one at random, so the same code also fails intermittently where the reply is delivered directly, as in `node.LocalLink.Request`.

## What did not work
- Waiting, after `Done`, until `Read` reports the end of the queue. It returns the answer, but a request whose connection lost its reader (the node's read loop ends on its context, then `Finish` closes the connection) would then wait for its own context instead of returning `io.EOF`, and the node's `Close` waits for host commands.

## Solution
On `Done`, ask whether the reply exists before returning `io.EOF`: `queue` marks a response as arrived before it enters `incoming` (`Connection.arrived`), `response` clears the mark when `Read` hands it over, and `replyDue` is true when the mark is set or the reply channel holds the answer. Only then does `Request` keep waiting, on the reply channel and its context. A response that finds the connection ended before it could be queued goes to its request at once. `LocalLink.Request` takes an answer already in its channel before it returns `io.EOF`.

## Why this works
The mark is set before the frame is in `incoming` and cleared under the same lock that puts the answer into the reply channel, so at any moment an arrived answer is either marked or in the channel. The data channel delivers a message before its close (pion's read loop calls `OnMessage` and only then `OnClose`), so an answer sent before the peer's close is marked before `Done` is closed.

## Prevention
- A wait that returns "closed" must first check for a result that is already there; never rely on `select` to prefer the data case.
- A reproducing test forces the order instead of looping: queue the answer, end the connection, start the reader only after the end (`TestAnswerQueuedBeforeTheEnd`), or make both cases ready before the wait (`TestLocalLinkAnswerBeforeClose`, through a frame whose `MarshalJSON` delivers the answer and closes the link).

## Related
- `issues.md`: "`Connection.Request` can end with EOF although the reply is queued" (2026-12-11).
- `internal/peer/README.md`, invariant **Responses**.

## Evidence
- **Source:** `internal/peer/ctl.go` (`queue`, `response`, `Request`, `await`, `replyDue`), `internal/node/local.go` (`Request`, `arrived`).
- **Check:** `go test -race -count=20 -run TestAnswerQueuedBeforeTheEnd ./internal/peer` before the fix; `go test -race -count=5 -run TestLocalLinkAnswerBeforeClose ./internal/node` before the fix; both with `-count=200` or more after it.
- **Observed outcome:** 20 of 20 and 5 of 5 failed with `EOF` before the fix; none failed after it.
- **Limits:** an answer the home loop is still handing to a local link while the link closes is not covered; the loop drops what it has not sent at `Detach`.
