---
title: "What a one-shot WebSocket frame says must be kept and said again after each subscribe"
date: "2026-12-23"
category: "logic-errors"
module: "internal/rendezvous"
problem_type: "logic_error"
component: "signalling"
symptoms:
  - "A second browser waiting for sign-in confirmation occasionally stays on 'Waiting for confirmation' until timeout after an existing device refuses the login"
  - "The same after an existing device confirms it, when the waiting browser was just reloaded"
  - "Firefox e2e scenarios of the login confirmation intermittently time out"
root_cause: "race_condition"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Sending a one-shot server push frame over `/rv` (such as `login.done`) to a client that may not have subscribed, or whose page may have left the connection"
  - "Relying on a state request over HTTP to make up for a push frame that was missed"
tags:
  - "rendezvous"
  - "websocket"
  - "race-condition"
  - "accounts"
  - "login-refusal"
  - "login-approval"
---

# What a one-shot WebSocket frame says must be kept and said again after each subscribe

## Problem

A browser that waits to be confirmed learns the end of its request from one frame, `login.done`, on its `/rv` connection, and only after it has sent `acct` there. The end can come at any time: before the first `acct` (the request is opened over HTTP before `/rv` is), while the page reloads, or while the connection is being replaced. A frame sent then is read by nobody.

The first fix (PR #592) kept a refusal until the next `acct`, sent it once and deleted it, and left approvals alone, because the browser asks `POST /api/me` whenever its connection comes back and an approval shows there. Both halves were wrong:

- **A state request beside the subscribe does not close the gap.** The page sends `acct` on the WebSocket and `POST /api/me` over HTTP at the same moment. They are handled in any order. Answered `pending`, then approved, then `acct` handled: the answer was too early, the frame had no subscriber, and nothing more came.
- **Sent is not read.** A connection stays in the service's list until its end is noticed, so a frame goes to a page that has been reloaded. And a page of the onboarding opens a connection and replaces it milliseconds later: what was deleted after it was sent on the first was missing on the second.

## Solution

- Keep the outcome as state for as long as it matters (here: until the request's deadline or the device's next request), whatever it is, and send it after **every** subscribe. Do not delete it because it was sent.
- Make a repeat harmless at the receiver by an id: the client takes `login.done` only for the request it is waiting on.
- Alternatively a client may ask for the state after the server has confirmed the subscribe. `acct` has no answer, so this would have needed a new frame, and pages of earlier versions would have kept the gap.
- When a one-time `sessionStorage` marker is used to tell "this load came back from sign-in", audit every entry in the client that navigates to `/auth/*/start` (`authorize`, `link`, and any later entry) and verify each one writes the marker with the right return page (or has a documented reason not to).

## Finding it

The end has to fall into the short time between the handling of two messages of one page, so it showed once in a CI run. Holding the `acct` frame back in the browser until the other side has answered shows it every time. The unit tests in `internal/rendezvous/login_test.go` do the same without a browser: ask `acct.me`, end the request, then send `acct`.

The guarantee is in `planning/contracts/account.md` section 6, the mechanism in `internal/rendezvous/README.md`.
