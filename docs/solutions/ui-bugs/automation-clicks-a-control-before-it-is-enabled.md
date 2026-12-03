---
title: "Automation that clicks a control right after a page mounts loses the click while the control is disabled"
date: "2026-12-04"
category: "ui-bugs"
module: "web/features/sim"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "Coming from another page, the fix guide does not open the invitation dialog"
  - "No error and no event: the click is silently lost"
root_cause: "async_timing"
resolution_type: "code_fix"
severity: "low"
applies_when:
  - "A script (a guide, a demo step, a test helper) clicks a control just after navigating"
  - "The page disables some controls until it has what they act on"
tags:
  - "automation"
  - "disabled"
  - "click"
  - "fix-guide"
---

# Automation that clicks a control right after a page mounts loses the click while the control is disabled

## Problem

For a moment after the chat page mounts, its "Invite" button is `:disabled` while the group loads.
The fix guide's click (PR #557) landed in that moment, and a click on a disabled control is lost
without a trace, so the invitation dialog did not open (PR #558).

## Symptoms

- Item 22 worked when the chat was already open and failed when the guide came from another page.

## What did not work

- Waiting for the control to exist: it exists, disabled.
- Also waiting until it is not inert: a programmatic click is not blocked by `inert`, and on a
  narrow screen the chat is inert while the side panel covers it, so that wait served no case and
  was removed.

## Solution

`ctx.click` waits for a target that is not `:disabled` before clicking, for every item that clicks
(`web/features/sim/guide.ts:487-495`):

```ts
const usable: Target = (root) => target(root).filter((each) => !each.matches(':disabled'));
const [found] = await wait(usable, ms);
```

## Why this works

The wait ends when the page has enabled the control, which is when a click can act. A control that
stays disabled is never clicked, and the caller learns it from the `false` result.

## Prevention

- Before automation clicks a control, wait until it is not `:disabled`.
- Test both a control that becomes enabled and one that stays disabled (`guide.test.ts:364`).

## Related

- `docs/solutions/ui-bugs/overlay-clip-walks-past-a-fixed-ancestor.md`: the other fault of item 22.

## Evidence

- **Source:** PR #558.
- **Check:** `pnpm exec vitest run features/sim/guide.test.ts`; item 22 walked in the demo from the
  onboarding page and by stepping 21 → 22.
- **Observed outcome:** "waits until a control can take the click" fails without the filter; item
  22 opens the dialog from another page.
- **Limits:** checked in Chromium only.
