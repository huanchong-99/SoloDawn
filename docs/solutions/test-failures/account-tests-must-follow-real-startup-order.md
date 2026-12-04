---
category: test-failures
module: web/account
---

# Account-client tests must follow the real startup order

## Problem

Unit tests for the account client previously fired the signalling `ready` frame before calling `service.start()`, and the fake account service awaited its incoming WebSocket frame queue before handling every HTTP request. That inverted the real browser startup order: in `boot.ts`, `service.start()` runs before `wire.own()` and before `App` mounts and acquires the single-tab lock to open `/rv`. It also hid the real race where a WebSocket `devlog` frame and a subsequent HTTP `POST /api/me` have no guaranteed arrival order at the server.

Because of that test setup, sending `devlog` while no `/rv` path was open was silently dropped in production, causing a valid device to send a premature second `/api/me` and land on a false forked-log conflict.

## Solution

- Start tests in the real order: call `service.start()` first, and deliver `/rv` `ready` afterwards.
- Never make a fake server serialize WebSocket frames ahead of HTTP requests on behalf of the code under test.
- In production, wait for both `/rv` readiness and the server's `devlog` echo of uploaded entries (with a bounded wait) before sending the follow-up `acct.me`, and re-settle when a later `ready` or copy update arrives.
