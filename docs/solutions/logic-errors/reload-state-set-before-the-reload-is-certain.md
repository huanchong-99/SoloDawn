---
title: "A \"will reload\" state set before the reload is certain leaves the screen waiting for nothing"
date: "2026-12-04"
category: "logic-errors"
module: "web/features/sim"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "The fix guide says the page reloads, and nothing happens"
  - "The guide's three-reloads guard had no test that made it stop"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "low"
applies_when:
  - "A screen shows a state that promises an action (reload, redirect, sending) before calling it"
  - "A guard against a loop or a limit is added"
tags:
  - "fix-guide"
  - "reload"
  - "guards"
  - "demo"
---

# A "will reload" state set before the reload is certain leaves the screen waiting for nothing

## Problem

The fix guide's rejoin step (PR #557) set its status to `reload` and then called the demo panel's
`recover()`. `recover()` reloads only when a computer is online to print the pairing link;
otherwise it only says so and returns.

## Symptoms

- With no computer online, the guide said "the page reloads…" and stayed there.
- The guard that stops after three reloads within 20 s on one item had no test that triggered it.

## What did not work

- Setting the state first and trusting the action to follow: the action has its own conditions.

## Solution

`recover()` returns whether it reloads, and the guide sets `reload` only after a `true`; otherwise
it shows why, with "Try again" (a new `blocked` state, `web/features/sim/guide.ts:523-526`).
Tests now trigger the three-reloads guard and its 20 s window (`guide.test.ts:410,427`) and the
rejoin both online and offline (`guide.test.ts:448,465`).

## Why this works

The state follows what was done, not what was meant. A guard proven by a test that reaches it
cannot be dead or off by one unnoticed.

## Prevention

- Show a "will reload", "redirecting" or "sent" state only after the call that does it says it
  will happen.
- Every new limit or loop guard comes with a test that crosses the limit and one just inside it.

## Related

- `web/features/sim/panel.ts` (`recover`).

## Evidence

- **Source:** review round of PR #557 ("honest reload state", "tests for the guards").
- **Check:** `pnpm exec vitest run features/sim/guide.test.ts`.
- **Observed outcome:** with `recover` returning `false` the guide is `blocked`, not `reload`;
  after three reloads within 20 s on one item the guide stops (`stuck`).
- **Limits:** demo-only code; under the 2026-12-03 decision it gets no further robustness work.
