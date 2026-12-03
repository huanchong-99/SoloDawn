---
title: "An overlay clipped to its scrolled ancestors must stop at a fixed ancestor"
date: "2026-12-04"
category: "ui-bugs"
module: "web/features/sim"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "The fix guide says a fix was found, but shows no frame"
  - "Only for a dialog whose markup stands inside a scrolled column elsewhere on the page"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "An overlay (frame, highlight, tooltip) is clipped to the scroll containers among its target's ancestors"
  - "The target can sit inside a modal dialog, a popover or a sheet"
tags:
  - "overlay"
  - "clipping"
  - "dialog"
  - "fix-guide"
---

# An overlay clipped to its scrolled ancestors must stop at a fixed ancestor

## Problem

The fix guide clips its frame to the parts of the page that scroll around the target, so that a
frame does not spill out of a scrolled list (`scrollers`, `web/features/sim/guide.ts:191-202`).
The walk went on past a modal dialog. The invitation dialog is written inside the side column
(`aside.side`, which scrolls, at x 1100–1440) but is drawn in the middle of the window
(x 504–936). The intersection was empty, so `draw()` hid the layer, while the panel reported the
fix as found (item 22, PR #558).

## Symptoms

- Item 22 ("Invite by account") never showed its frame.
- The create-group and login-request dialogs worked only because the parents around them happened
  to cover them.

## What did not work

- Assuming that an element is drawn where its markup sits.

## Solution

Stop the walk at an ancestor with `position: fixed` (a modal dialog, a popover, a sheet), which
nothing outside it clips:

```ts
for (let at = element.parentElement; at && at !== document.body; at = at.parentElement) {
  const { overflowX, overflowY, position } = getComputedStyle(at);
  if (/auto|scroll/.test(overflowX + overflowY)) found.push(at);
  if (position === 'fixed') break;
}
```

## Why this works

A fixed element, and anything in the top layer, is positioned against the viewport. Scrolling
ancestors in the document do not clip it, so only the scroll containers inside it, and itself,
count.

## Prevention

- Where a modal's markup sits has nothing to do with where it is drawn. Clip, position and
  hit-test against the box the browser draws, and stop ancestor walks at fixed ancestors.
- Test a target inside a fixed dialog whose markup stands in a scrolled column elsewhere, and a
  frame still cut by the dialog's own scrolled body (`guide.test.ts:314,343`).

## Related

- `docs/solutions/ui-bugs/automation-clicks-a-control-before-it-is-enabled.md`: the other fault of
  the same item.

## Evidence

- **Source:** PR #558.
- **Check:** `pnpm exec vitest run features/sim/guide.test.ts`; item 22 walked in the demo at
  1440 × 900.
- **Observed outcome:** both new tests fail without the `fixed` stop and pass with it; item 22
  shows its frame.
- **Limits:** checked in Chromium only.
