---
title: "Every new connect() must sit inside the tablock single-tab lock"
date: "2026-12-04"
category: "logic-errors"
module: "web/net"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "Opening a second tab with the same device key opened a second `/rv` connection and knocked the first tab off with close code `4000`"
  - "During a 'use here' takeover, the displaced tab's `detach()` reopened an own connection and knocked off the new active tab"
root_cause: "concurrency"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Opening or reopening a `/rv` WebSocket connection in the web client"
tags:
  - "tablock"
  - "websocket"
  - "rendezvous"
  - "web"
---

# Every new `connect()` must sit inside the `tablock` single-tab lock

## Problem

When `boot.ts` registered an account-only `/rv` connection via `wire.own()`, it bypassed the `tablock.ts` single-tab lock that guards `net.svelte.ts`. Opening a second tab with the same device key therefore opened a second `/rv` connection without holding the lock. The rendezvous server closed the first tab's connection with close code `4000`, and `Retry.after` caused both tabs to knock each other off every 60 seconds. During a "use here" takeover, the displaced tab's `detach()` also reopened an own connection and immediately knocked off the new active tab.

## Solution

- Gate `wire.own()` behind a lock claim (`wire.claim()`) acquired only inside `activeTab` in `net.svelte.ts`, after `runTab` obtains the Web Locks lease.
- Release that claim before detaching the net session on abort so a displaced tab closes its connection and never reopens one on `detach()`.
- Test two tabs in both orders, including a "use here" takeover, to ensure the non-lock-holding tab opens no `/rv` connection.
