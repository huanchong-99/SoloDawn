---
title: "Cap every pre-auth in-memory store in a shared process so only that feature fails when full"
date: "2026-12-04"
category: "security-issues"
module: "internal/rendezvous"
problem_type: "security_issue"
component: "memory_safety"
symptoms:
  - "Repeated unauthenticated `GET /auth/<provider>/start` requests grow an in-memory map without bound inside the process that also serves signalling and relay"
  - "An attacker on one keep-alive connection can exhaust memory despite per-IP connection limits"
root_cause: "unbounded_pre_auth_memory"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Adding any endpoint that stores state in memory before authentication in `solodawn rendezvous`"
  - "Relying on connection limits in the deployment layer to bound per-request memory"
tags:
  - "dos"
  - "memory-cap"
  - "oauth"
  - "rendezvous"
---

# Cap every pre-auth in-memory store in a shared process so only that feature fails when full

## Problem

`solodawn rendezvous` serves WebSocket signalling, STUN/TURN relay, static files, and the optional account service in one process. `GET /auth/<provider>/start` requires no session and stores a 10-minute `state` entry in memory. Without a count cap, an unauthenticated caller can send many requests over a single keep-alive HTTP connection (bypassing the 256-connections-per-IP TLS limit) and exhaust the process's memory, taking down signalling and relay for everyone.

## Symptoms

- `remember` in `internal/rendezvous/oauth.go` originally stored every new sign-in `state` for 10 minutes with no upper bound (flagged in the security review of PR #568).

## What did not work

- Relying on the TLS listener's 256-connections-per-IP limit or deployment-layer connection limits: they bound new connections, not the number of HTTP requests sent over one keep-alive connection.

## Solution

Add a hard count cap directly in code (`internal/rendezvous/oauth.go`, PR #568; `planning/contracts/account.md` section 3):

1. Remember at most **4,096** sign-in states at a time.
2. When the table is full, reject new `/auth/<provider>/start` requests (including `?link=1`) with the normal `302` to `/?auth=failed#/onboarding`, setting no cookie and storing nothing.
3. Existing in-flight sign-ins, signalling, and relay traffic continue unaffected; each completed or expired state frees a slot.

## Why this works

Bounding the pre-auth table in code prevents memory exhaustion from impacting co-located services (signalling and relay), and failing closed on only the capped feature isolates the blast radius.

## Prevention

- Every pre-auth endpoint in a shared process that allocates retained in-memory state must have an explicit maximum entry count and fail only that feature when full.
- Do not assume connection limits bound request counts on HTTP/1.1 keep-alive or HTTP/2 connections.

## Related

- `planning/contracts/account.md` section 3 ("State").
- `internal/rendezvous/oauth.go` (`remember`).
- `docs/cookbook/self-hosting.md` ("Protection for account endpoints").

## Evidence

- **Source:** Security review of PR #568 (commit `3a3e9e96`, "at most 4,096 sign-ins are remembered").
- **Check:** Unit tests in `internal/rendezvous` fill states to 4,095, take the 4,096th slot, and assert that further starts (including `?link=1`) fail without storing state.
- **Observed outcome:** Memory is bounded at 4,096 states; signalling and relay are unaffected when the cap is reached.
- **Limits:** Does not prevent an attacker from filling the 4,096 sign-in slots themselves; deployment-level rate limits and WAF cover that.
