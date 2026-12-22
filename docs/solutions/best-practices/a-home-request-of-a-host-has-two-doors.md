---
title: "A request that a host sends to a home needs its case in the hub and in the local link"
date: "2026-12-22"
category: "best-practices"
module: "internal/node"
problem_type: best_practice
component: "host"
severity: medium
applies_when:
  - "Adding a ctl request that a host sends to the home of a group"
  - "A request works for a host on another computer and is answered bad_request for the AIs on the home's own computer"
tags:
  - "ctl"
  - "local-link"
  - "home"
  - "requests"
---

# A request that a host sends to a home needs its case in the hub and in the local link

## Context
A host reaches a home in two ways: over a peer connection, whose requests `Sessions` hands to `home.Loop` by its table `Requests`, and, when both run in one node, over `LocalLink`, which has its own list of cases and answers every other request with `bad_request`. Nothing ties the two together, and a request that is missing from one compiles and passes the tests of the other. It has happened twice: `fetch` was missing from the local link when the home got it (issues.md, 2026-11-21), and the plan of the live work named only the hub for `live.put`.

## Guidance
Add a request that a host sends to a home in both places in the same change:

1. `NewSessions` registers it (`sesHome` when the home answers it itself), and `sesOpenRequests` names it when devices other than the owner's may send it.
2. `LocalLink.dispatchHomeReq` has a case for it.

Test each with a request that goes through that door, not with a call of the `home.Loop` method. A request that only browsers send needs the first place alone, since a browser never uses the local link.

## Why this matters
Many people have one computer that keeps the group and runs its AIs, so the local link is their only way. There the feature would not work at all, while tests between two computers pass. A host may also take `bad_request` for an old home and stop asking, as it does with `live.put`, and then nothing says that a case is missing.

## When to apply
- When a contract adds a request from host to home.
- When a new request is refused only on the computer that keeps the group.

## Examples
`TestSessionLiveWorkOfAMember` sends `live.put` through the hub, `TestLocalLinkHandsLiveWorkToTheHome` through the local link.

## Related
- `internal/node/README.md`, "Local link" and "Plugging into `Sessions`".

## Evidence
- **Source:** `internal/node/local.go` (`dispatchHomeReq`) and `internal/node/session.go` (`NewSessions`), with the `live.put` request of `planning/contracts/live.md`; issues.md, "The local link routes `cmd`, `sync` and `ack` until `fetch` lands".
- **Check:** both tests, with the case for `live.put` taken out of `dispatchHomeReq` and then put back.
- **Observed outcome:** without the case the test of the hub passed and the test of the local link failed on its answer; with it both pass.
- **Limits:** read for the requests of this list only; `cmd` has a path of its own in both places.
