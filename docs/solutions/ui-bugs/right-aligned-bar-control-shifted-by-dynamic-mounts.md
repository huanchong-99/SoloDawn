---
title: "A persistent control placed left of dynamic mounts in a right-aligned bar jumps under the pointer"
date: "2026-12-05"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "Clicking the account avatar right after entering the app misses the button and the menu popover never opens"
  - "Playwright WebKit click() on .account-menu succeeds without opening the popover, then clicking 'Log out' times out"
root_cause: "async_timing"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A persistent control is mounted inside a right-aligned flex container"
  - "Controls that mount, unmount, or resize asynchronously (connection status, stop button) sit to its right"
tags:
  - "webkit"
  - "layout-shift"
  - "popover"
  - "top-bar"
---

# A persistent control placed left of dynamic mounts in a right-aligned bar jumps under the pointer

## Problem

In `web/src/App.svelte:101-115`, the top bar's `.global` container is right-aligned. `AccountMenu` was mounted at `order: 5` (`web/src/components/account/mounts.ts:11`), to the left of `Indicator` (`order: 10`) and `StopButton` (`order: 20`). Right after a newly confirmed browser clicks "Go to groups", its WebRTC connection to the node is still completing. While the user (or Playwright in WebKit) moves to click `.account-menu`, `Indicator` and `StopButton` mount to its right and shove `.account-menu` ~203 px left (`x: 1320 -> 1117`). The click lands where the avatar used to be, so the popover never opens (and a real user can accidentally click the newly mounted connection pill or "Pause all" button).

## Fix

Mount `AccountMenu` at `order: 30` in `web/src/components/account/mounts.ts` — after `Indicator` (`10`) and `StopButton` (`20`), immediately left of the fixed-width theme and language buttons. Dynamic connection controls then mount and resize to the left of `.account-menu`, leaving its horizontal position constant.

## Prevention

- In any right-aligned toolbar, keep persistent controls on the far right (highest `order`) and place conditionally mounted or variable-width status controls to their left.
- Add a unit test asserting the relative `order` of persistent controls against dynamic mounts in the same slot (`web/src/components/account/account.test.ts`).
