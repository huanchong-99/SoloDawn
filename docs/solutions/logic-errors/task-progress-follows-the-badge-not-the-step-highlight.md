---
title: "Whether a task is advancing follows the task badge's order of checks, not the step bar's highlight"
date: "2026-12-04"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "The chat task line says \"Working\" with a moving sweep while the badge says the turn stalled or the task waits"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A view shows whether a task is moving (words, a live dot, an animation)"
  - "A value made for another purpose, such as a step's highlight, looks close enough to reuse"
tags:
  - "task-status"
  - "step-bar"
  - "badge"
---

# Whether a task is advancing follows the task badge's order of checks, not the step bar's highlight

## Problem

PR #559 gave the chat's task line words and a sweep while a step moves. The first version took
them from `currentMark`, the step bar's highlight value (`web/src/lib/task.ts:109-114`). That value
is `now` for every active task that does not wait on the viewer: a stalled turn, an ask to a
stronger AI, a review that sent the task back, a wait on someone else or for a reviewer, and a
takeover.

## Symptoms

- The line said "Working" and ran its sweep while the badge beside it said the turn had stalled
  or the task was waiting.

## What did not work

- Reusing `currentMark`: it answers another question (which segment to light, and whether the
  step waits on the viewer), so every active state that is neither failed nor waiting on the viewer
  reads as `now`.

## Solution

`taskSteps` gives the track a kind in the order of `taskBadge` (`trackKind` and `activeKind`,
`web/src/lib/task.ts:132-149`): final states, takeover, queued, paused, then stalled, waits, an ask
to a stronger AI, a sent-back review, and only then `now`. Only `now` says what is being done,
shows the live dot and runs the sweep; every other kind shows the badge's words and its own glyph.

## Why this works

The badge's order of checks already decides, for every task, which condition wins. Following it
covers the whole class of states at once, and the line can never disagree with the badge.

## Prevention

- Do not borrow a value made for another view to answer "is this task advancing". Follow the order
  of checks that decides the task's status.
- Pin the order with cases where several conditions hold at once:
  `docs/solutions/best-practices/test-priority-mappings-with-overlapping-conditions.md`.

## Related

- `web/src/lib/task.ts` (`taskBadge`, `activeBadge`).

## Evidence

- **Source:** review of PR #559 (commit "the chat task line says "working" only while the step moves").
- **Check:** `pnpm exec vitest run src/lib/task.test.ts src/components/task/TaskCard.test.ts`.
- **Observed outcome:** the tests pin the kind and glyph of each state; a stalled or waiting task
  shows the badge's words, without sweep.
- **Limits:** checked in unit tests and the demo.
