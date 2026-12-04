---
title: "Judge 'every one must satisfy X' rules against the configured list, not only currently connected peers"
date: "2026-12-04"
category: "logic-errors"
module: "internal/node"
problem_type: "logic_error"
component: "background_job"
symptoms:
  - "Disconnecting from a rendezvous that forbids relayed terminals silently enables relayed terminals through another rendezvous"
  - "A test models removing a rendezvous by disconnecting it instead of removing it from configuration"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Enforcing an 'all rendezvous / all peers must allow X' policy"
  - "Writing acceptance tests for removing a configured service versus temporarily losing a connection"
tags:
  - "relay-terminal"
  - "rendezvous"
  - "policy"
  - "disconnect"
---

# Judge 'every one must satisfy X' rules against the configured list, not only currently connected peers

## Problem

Under `planning/contracts/rendezvous.md` section 3, a node allows terminal takeover over a relay only when **every** rendezvous it uses advertises `pty`. If the check iterates only over currently connected rendezvous paths (`live`), then a temporary disconnect from a non-`pty` rendezvous (such as the official service) leaves only a self-hosted `pty` rendezvous in the map and silently lifts the restriction.

## Symptoms

- While a configured non-`pty` rendezvous is reconnecting or still starting up, the node allows `takeover.start` over a relay even though it is still configured to use that rendezvous.
- A test that models "no longer using rendezvous B" by disconnecting B passes a buggy live-only check while masking the disconnect bypass.

## What did not work

- Checking `for _, path := range live { if !path.PTY() { return false } }` without comparing against the configured rendezvous list.
- Modelling "stop using a rendezvous" in tests by dropping its connection instead of updating the configured list.

## Solution

In `internal/node` (`RelayTerminal(configured []string, live map[string]*peer.Path) bool`):

1. Require at least one configured rendezvous.
2. Iterate over every URL in `configured` (from `ReadRendezvous(db)`), look up its live path, and return `false` if any configured rendezvous is not connected or did not say `pty`.
3. In acceptance tests (`features/m7.feature`), test both cases separately:
   - Removing the non-`pty` rendezvous from configuration allows relayed takeover.
   - Merely disconnecting the non-`pty` rendezvous keeps relayed takeover refused.

## Why this works

A universal requirement ("every one must satisfy X") is fail-closed only when evaluated over the authoritative configured set; missing or disconnected members fail the check instead of vacuous-passing it.

## Prevention

- Never evaluate an "all must allow X" rule over a map of currently active connections alone; always iterate over the configured set and treat absent entries as false.
- In tests, distinguish "removed from configuration" from "disconnected" with separate scenarios.

## Related

- `planning/contracts/rendezvous.md` section 3 ("Terminal bytes").
- `planning/flows/takeover.md` section H.
- `internal/node/` (`RelayTerminal`) and `features/m7.feature` (A7.5).

## Evidence

- **Source:** PR #563 (commit `28631a4d`, "Judge the relay terminal by every configured rendezvous, and send no entry back to its service").
- **Check:** Acceptance scenarios A7.5 in `features/m7.feature` and unit tests in `internal/node`.
- **Observed outcome:** Disconnecting a non-`pty` configured rendezvous keeps `takeover.start` refused with `relay`; removing it from configuration allows the relayed terminal.
- **Limits:** Applies to `takeover.start` and path-change checks; an already-open relayed terminal is not re-checked on rendezvous disconnect until its path changes (`issues.md`).
