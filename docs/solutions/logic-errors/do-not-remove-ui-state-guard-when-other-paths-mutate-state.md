---
title: Do not remove a UI-state guard when another event path can change that state
category: logic-errors
tags: [guards, state-machine, onboarding, stryker, web]
module: web
---

# Do not remove a UI-state guard when another event path can change that state

## Problem

When a whole-file Stryker run reported `if (this.stage !== 'confirm' || !log) return;` in `PairingSession.trustComputer()` as surviving (`false || !log` and `&&`), removing `this.stage !== 'confirm'` as "redundant with `#pendingLog`" introduced a real bug: `#onDevlog` sets both `#pendingLog` and `this.stage = 'confirm'`, but a `host.info` push via `#onPush` → `#applyHostInfo` → `#syncStage` can move `stage` to `'accounts'` or `'ready'` while `#pendingLog` is still set. Without the stage check, calling `trustComputer()` in that state writes `#addrs`, moves `stage` back to `'linking'`, and adopts an unconfirmed log.

## Solution

- Before deleting a surviving guard to satisfy mutation testing, trace every event or push handler that mutates the guarded state independently (`#onPush`, `#applyHostInfo`, `#syncStage`).
- Keep the guard (`if (this.stage !== 'confirm' || !log) return;`) and kill the Stryker mutant by testing the real state transition: set `#pendingLog` (reach `'confirm'`), push `host.info` to move `stage` away from `'confirm'`, then call `trustComputer()` and assert it does nothing.
