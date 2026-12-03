---
title: "happy-dom does not support :modal: make the modal check injectable to test it"
date: "2026-12-04"
category: "test-failures"
module: "web/features/sim"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "`dialog.matches(':modal')` returns false in a unit test, even after `showModal()`"
  - "The branch for an open modal dialog cannot be reached in happy-dom"
root_cause: "missing_tooling"
resolution_type: "test_fix"
severity: "low"
applies_when:
  - "Code asks whether a dialog is modal with `:modal`"
  - "That code is unit-tested in happy-dom (`web/vite.config.ts`)"
tags:
  - "happy-dom"
  - "dialog"
  - "modal"
  - "fix-guide"
---

# happy-dom does not support :modal: make the modal check injectable to test it

## Problem

While a modal dialog is open, everything outside it is inert, so the fix guide of PR #557 moves its
panel into the dialog. It asks the browser with `dialog.matches(':modal')`. happy-dom, the unit
test environment of `web/`, does not support the `:modal` pseudo-class, so the move could not be
tested.

## Symptoms

- In a unit test a dialog opened with `showModal()` is never seen as modal, and the panel never moves.

## What did not work

- Testing the move through the real check: happy-dom answers `false`, so that branch stays unreached.

## Solution

The product keeps the browser's check, guarded (`modal`, `web/features/sim/guide.ts:181-188`), and
the guide takes an optional `modal` function that a test supplies
(`guide.ts:265-269`; `guide.test.ts:479-480`, `make({ modal: (dialog) => dialog.hasAttribute('open') })`).

## Why this works

The test replaces only the one question happy-dom cannot answer, and the rest of the panel's
behaviour (moving in, moving back, keeping focus) runs as in the browser.

## Prevention

- When a unit test needs a selector or API the test DOM lacks (`:modal`, layout, the top layer),
  inject that one check rather than leaving the branch untested.

## Related

- `docs/solutions/workflow-issues/dom-unit-tests-cannot-see-grid-layout.md`: what DOM unit tests
  cannot see in layout.

## Evidence

- **Source:** review round of PR #557 (tests for the panel moving into a modal dialog and back).
- **Check:** `pnpm exec vitest run features/sim/guide.test.ts`.
- **Observed outcome:** "moves its panel into an open modal dialog and back, keeping the focus"
  passes with the injected check.
- **Observed outcome (happy-dom):** in `web/`'s test environment, `dialog.matches(':modal')` returned
  `false` for a dialog opened with `showModal()` (checked on 2026-12-04 with a throwaway test).
- **Limits:** the browser's own `:modal` path is checked by walking the demo in Chromium only.
