---
category: test-failures
module: web/account
---

# Account-client tests must follow real startup order, contract rules, and final-head mutation checks

## Problem

1. **Inverted startup order**: Unit tests for the account client previously fired `/rv` `ready` before calling `service.start()`, and the fake server awaited its incoming WebSocket frame queue before handling every HTTP request. In production (`boot.ts`), `service.start()` runs before `wire.own()` and before `App` mounts and acquires the single-tab lock to open `/rv`.
2. **Fake server contradicting the real server**: A subsequent fix added a "wait for the server's `devlog` echo of uploaded entries" mechanism and made the fake server echo uploaded entries back to the uploader. In reality, both `internal/rendezvous/devlog.go` (`if c != from`) and `planning/contracts/account.md` section 5 ("to every connection of P but the sender's") forbid echoing uploaded entries back to the sender. That made the echo wait always hit its full timeout in production and left startup returning a false forked-log conflict before `/rv` was ready.
3. **Late guards skipped by mutation testing**: Guards added in a late edit (such as `#leaving` during sign-out) survived mutation testing when Stryker was not re-run on the final head before reporting zero survivors.

## Solution

- Start tests in the real order: call `service.start()` first, and deliver `/rv` `ready` afterwards.
- Check every fake server rule by rule against both the contract and the real server implementation (never serialize WS frames ahead of HTTP requests, and never echo uploaded `devlog` entries back to the sender).
- Never report a forked-log conflict before this browser has uploaded its log on a live `/rv` path; after sending the upload, retry `acct.me` with a short bounded backoff.
- Always run Stryker on the final head (covering all changed files) before reporting zero survivors.
