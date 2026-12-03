---
title: "Pass multiple Stryker --mutate targets as one comma-separated value, not repeated flags"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "Passing `--mutate fileA --mutate fileB` mutates only `fileB` and silently skips `fileA`"
root_cause: "cli_flag_override"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Running Stryker mutation testing on more than one file or line range in `web/`"
tags:
  - "stryker"
  - "mutate"
  - "mutation-testing"
---

# Pass multiple Stryker --mutate targets as one comma-separated value, not repeated flags

## Problem

When `--mutate` is passed more than once on the Stryker command line (for example `--mutate src/lib/task.ts:132-144 --mutate src/lib/secretary.ts:30-36`), Stryker keeps only the last `--mutate` value and ignores every earlier target. The run still exits 0 with a 100% score on the single file it mutated, hiding untested survivors in the skipped files.

## Symptoms

- Stryker output lists mutants for only the final `--mutate` argument.
- Earlier files or line ranges do not appear in the mutation report at all.

## What did not work

- Repeating `--mutate` once per file or line range.

## Solution

Pass all files and line ranges in a **single** comma-separated `--mutate` value:

```sh
pnpm exec stryker run --mutate "src/lib/task.ts:132-144,src/lib/secretary.ts:30-36"
```

## Why this works

Stryker parses `--mutate` as a single comma-separated list rather than accumulating repeated occurrences of the flag.

## Prevention

- Always combine multiple Stryker targets with commas inside one `--mutate "..."` argument.
- Check the Stryker summary table to verify that every intended file appears in the report.

## Related

- PR #567 (`pnpm exec stryker run --mutate "src/lib/task.ts:132-144,src/lib/secretary.ts:30-36"`).

## Evidence

- **Source:** PR #567 and rc.16 Stryker runs on `web/src/lib/`.
- **Check:** Observed Stryker mutating both `src/lib/task.ts:132-144` and `src/lib/secretary.ts:30-36` (50 mutants, 50 killed) when passed as one comma-separated value.
- **Observed outcome:** All targets in the comma-separated string were mutated in one run.
- **Limits:** Verified with the Stryker version pinned in `web/package.json`.
