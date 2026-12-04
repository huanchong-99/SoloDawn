---
title: "lizard 1.24.1 counts each TypeScript ?? as 2 for cyclomatic complexity"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "A TypeScript function using three `??` operators (`a ?? b ?? c ?? ''`) measures CCN 7 under lizard 1.24.1 and exceeds the threshold of 6"
root_cause: "config_error"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Measuring TypeScript cyclomatic complexity locally to reproduce or fix a local CRAP gate failure"
tags:
  - "lizard"
  - "crap"
  - "cyclomatic-complexity"
  - "typescript"
---

# lizard 1.24.1 counts each TypeScript ?? as 2 for cyclomatic complexity

## Problem

lizard **1.24.1** counts each TypeScript nullish-coalescing operator (`??`) as **2** toward cyclomatic complexity, so an expression with three `??` operators (`a ?? b ?? c ?? ''`) gives CCN 7. The local gate here runs lizard 1.24.1 (checkable with `lizard --version`). Measuring locally with a different lizard installation can report different CCN numbers than the local gate.

## Symptoms

- `choiceOf` in `web/src/lib/secretary.ts` (which used three `??` operators) measured CCN 7 under the local gate's lizard 1.24.1 and exceeded the threshold of 6 (PR #567).

## What did not work

- Measuring cyclomatic complexity with a different lizard installation than the one the local gate actually calls.

## Solution

Measure cyclomatic complexity with the exact `lizard` binary that the local gate calls (check with `lizard --version`), and do not install another version for it.

In `web/src/lib/secretary.ts` (PR #567), extracting `orEmpty = (text) => text ?? ''` lowered `choiceOf` from CCN 7 to CCN 1 (with `orEmpty` at CCN 3) under lizard 1.24.1.

## Why this works

lizard 1.24.1 counts each `??` in TypeScript as two branches rather than one. Running the same `lizard` binary as the local gate ensures local measurements match the gate's numbers.

## Prevention

- Measure TypeScript cyclomatic complexity with the same `lizard` that the local gate actually calls (`lizard --version`), and do not install another version for it.

## Related

- PR #567 (`web/src/lib/secretary.ts`, `web/src/lib/task.ts`).

## Evidence

- **Source:** PR #567 (`choiceOf` and `trackKind` CRAP 6 refactor).
- **Check:** Ran lizard 1.24.1 on `web/src/lib/secretary.ts` before and after extracting `orEmpty`.
- **Observed outcome:** `choiceOf` measured CCN 7 before the split and CCN 1 after (`orEmpty` CCN 3) on lizard 1.24.1.
- **Limits:** The reported lizard 1.26.1 count (1 per `??`) was not re-checked locally.
