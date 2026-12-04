---
title: "One-shot WebSocket frames sent before a client subscribes must be queued until subscribe"
date: "2026-12-04"
category: "logic-errors"
module: "internal/rendezvous"
problem_type: "logic_error"
component: "signalling"
symptoms:
  - "A second browser waiting for sign-in confirmation occasionally stays on 'Waiting for confirmation' until timeout after an existing device refuses the login"
  - "Firefox e2e refusal scenario intermittently times out waiting for 'This login was refused'"
root_cause: "race_condition"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Sending a one-shot server push frame over `/rv` (such as `login.done`) whose state cannot be re-derived by polling HTTP on reconnect"
tags:
  - "rendezvous"
  - "websocket"
  - "race-condition"
  - "accounts"
  - "login-refusal"
---

# One-shot WebSocket frames sent before a client subscribes must be queued until subscribe

## Problem

During sign-in confirmation, the asking browser opens its login request via HTTP (`POST /api/login`) inside `service.start()` (`web/src/lib/boot.ts`) **before** opening its `/rv` WebSocket and sending `acct`. The rendezvous immediately forwards the `login` frame to already-signed-in devices.

If an existing device refuses (`POST /api/login/deny`) before the asking browser connects `/rv` and sends `acct` (or while the asking browser is reconnecting), `accounts.done` (`internal/rendezvous/login.go`) saw `c == nil || !c.acct` and dropped `login.done{OK: false}`.

Approval can recover on reconnect because the browser re-polls `POST /api/me` and sees `kind: "in"`. Refusal cannot: after `acct.deny`, `POST /api/me` still answers `kind: "pending"`, so a dropped refusal leaves the asking browser stuck until the 10-minute deadline.

## Solution

- Any one-shot frame (like `login.done{OK: false}`) sent to a device that may not have subscribed yet must be held in memory until that device subscribes (`acct`), up to the request's deadline, and then delivered once.
- Clear any queued refusal when the same device opens a new login request, and skip delivery if the device is already valid in the person's device log.
- Document the delivery guarantee in both the contract (`planning/contracts/account.md` §5 and §6) and the module README (`internal/rendezvous/README.md`), and cover the pre-`acct` refusal path with a unit test (`internal/rendezvous/login_test.go`).
- When a one-time `sessionStorage` marker is used to tell "this load came back from sign-in", audit every entry in the client that navigates to `/auth/*/start` (`authorize`, `link`, and any later entry) and verify each one writes the marker with the right return page (or has a documented reason not to).
