---
title: "Match lizard 1.24.1 when checking TypeScript cyclomatic complexity: ?? counts as 2, not 1"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "A TypeScript function passes local `lizard` (1.26.1) with CC 4, but fails the CI CRAP 6 gate with CC 7"
root_cause: "tool_version_mismatch"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Measuring TypeScript cyclomatic complexity locally to reproduce or fix a CRAP gate failure"
tags:
  - "lizard"
  - "crap"
  - "cyclomatic-complexity"
  - "typescript"
---

# Match lizard 1.24.1 when checking TypeScript cyclomatic complexity: ?? counts as 2, not 1

## Problem

The project's CRAP gate uses `lizard` **1.24.1**, which counts each TypeScript nullish-coalescing operator (`??`) as **2** toward cyclomatic complexity. Newer `lizard` (**1.26.1**) counts each `??` as **1**. Running `pip install lizard` locally installs 1.26.1, which under-reports complexity on functions using `??` and disagrees with the gate.

## Symptoms

- `choiceOf` in `web/src/lib/secretary.ts` (which used three `??` operators) measured CC 4 under `lizard` 1.26.1, but failed the CRAP 6 gate with CC 7 under `lizard` 1.24.1 (PR #567).

## What did not work

- Installing unpinned `lizard` (1.26.1) locally and trusting its CC numbers against the gate's threshold of 6.

## Solution

Install the exact version used by the gate when reproducing CRAP numbers locally:

```sh
pip install lizard==1.24.1
```

In `web/src/lib/secretary.ts`, extracting `orEmpty = (text) => text ?? ''` lowered `choiceOf` from CC 7 to CC 1 (with `orEmpty` at CC 3) under `lizard` 1.24.1.

## Why this works

`lizard` 1.24.1 tokenises `??` as two `?` branches in TypeScript, adding 2 to cyclomatic complexity per operator; 1.26.1 changed that tokenisation to add 1. Pinning 1.24.1 locally matches the gate's exact parser.

## Prevention

- Always pin `lizard==1.24.1` (matching `docs/decisions/implemented/process/2026-11-20-rules-initial-gates.md`) when checking TypeScript complexity locally.

## Related

- `docs/decisions/implemented/process/2026-11-20-rules-initial-gates.md`
- PR #567 (`web/src/lib/secretary.ts`, `web/src/lib/task.ts`).

## Evidence

- **Source:** PR #567 (`choiceOf` and `trackKind` CRAP 6 refactor).
- **Check:** Ran both `lizard` 1.24.1 and `lizard` 1.26.1 on `web/src/lib/secretary.ts` before and after extracting `orEmpty`.
- **Observed outcome:** `choiceOf` measured CC 7 on 1.24.1 vs CC 4 on 1.26.1 before the split, and CC 1 on both after (`orEmpty` CC 3 on 1.24.1, CC 2 on 1.26.1).
- **Limits:** Applies whenever the gate pins `lizard==1.24.1`.
