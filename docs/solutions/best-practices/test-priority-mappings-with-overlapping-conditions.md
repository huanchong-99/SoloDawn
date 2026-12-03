---
title: "Test a first-match-by-priority mapping with cases where several conditions hold at once"
date: "2026-12-04"
category: "best-practices"
module: "web"
problem_type: "best_practice"
component: "testing_framework"
severity: "medium"
applies_when:
  - "A function returns the first of an ordered list of checks that holds (a badge, a status, a kind)"
  - "Its tests set one condition per case"
tags:
  - "testing"
  - "priority-order"
  - "mutation"
  - "task-status"
---

# Test a first-match-by-priority mapping with cases where several conditions hold at once

## Context

`trackKind` and `activeKind` (`web/src/lib/task.ts:132-149`) return the first kind whose check
holds. In the review of PR #559, moving queued or paused before takeover, stuck before a wait, or
a stalled turn after a wait left every test green: each test set one condition, so any order
returned the same answer.

## Guidance

- Write cases in which two or more conditions hold at once, one for each adjacent pair of checks,
  and assert the winner.
- Confirm the table by swapping each adjacent pair of checks by hand: every swap must make a test
  fail. Revert the swap afterwards.
- Where two functions must agree (here the badge and the track), assert both in the same case.

## Why this matters

With one condition per case the order of the checks is untested, and a reorder, which is exactly
how such a function regresses, passes review and mutation testing that only negates conditions.

## When to apply

- Any status, badge or classification function written as a chain of `if … return`.

## Examples

`web/src/lib/task.test.ts:393-551`, "where conditions overlap, the track takes the kind of the
badge": a table of 22 cases (takeover with queued, a paused group, a paused task, a stalled turn or
a wait; a final state over takeover, a stalled turn or a paused group; queued over a paused group;
a paused group over a stalled turn and a wait; a stalled turn over waits and asks; a wait over an
ask; an ask over a sent-back review), each asserting the badge's words and the track's kind.

## Related

- `docs/solutions/logic-errors/task-progress-follows-the-badge-not-the-step-highlight.md`: why the
  track follows the badge's order.

## Evidence

- **Source:** review of PR #559 (commit "pin the order of the chat track's kinds where task
  conditions overlap").
- **Check:** `pnpm exec vitest run src/lib/task.test.ts`, with each of four reordered versions of
  the checks.
- **Observed outcome:** each of the four reordered versions fails the table; the committed order
  passes.
- **Limits:** the four reordered versions are those the review named; other swaps of adjacent
  checks were not recorded.
