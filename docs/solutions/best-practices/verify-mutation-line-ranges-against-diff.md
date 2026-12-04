---
title: "Check mutation-testing line ranges against the diff before trusting a 100% score"
date: "2026-12-04"
category: "best-practices"
module: "web"
problem_type: "best_practice"
component: "testing_framework"
severity: "high"
applies_when:
  - "Reviewing a PR that reports mutation-testing results scoped to explicit file:start-end line ranges"
  - "Running Stryker with `--mutate file:start-end` on a branch whose line numbers shifted"
tags:
  - "mutation-testing"
  - "stryker"
  - "code-review"
  - "line-ranges"
---

# Check mutation-testing line ranges against the diff before trusting a 100% score

## Context

When mutation testing is scoped by explicit line ranges (such as `stryker run --mutate "src/lib/foo.ts:10-25"`), the tool mutates only the lines named on the command line. If the range was written before a rebase or merge, or points at comments, type declarations, or unchanged lines instead of the changed code, Stryker can still exit 0 and report a 100% score with zero or irrelevant mutants.

## Guidance

1. Before trusting a PR's reported mutation score, compare every `file:start-end` range in the command against the actual changed hunks in `git diff`.
2. Verify both that every changed non-test code hunk is covered by the range and that the killed mutant count is non-zero for logic changes.

## Why this matters

A 100% mutation score over lines that do not include the changed logic proves nothing about the tests for the PR and lets surviving mutants in the actual diff slip through review.

## When to apply

- Whenever running or reviewing line-range mutation commands (Stryker `--mutate file:start-end`).

## Examples

- Re-check `git diff --unified=0 origin/rebuild -- <file>` to confirm the exact line numbers of the changed hunks before running Stryker or accepting a PR's mutation report.

## Related

- `docs/solutions/test-failures/stryker-repeated-mutate-flag-keeps-only-last.md`
- `docs/solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md`

## Evidence

- **Source:** Coordinator review of PR #580 (2026-12-04): a reported Stryker range (`proto.ts:325-333`) was not the changed code; the actual changed line was around line 1263.
- **Check:** Compared the reported `--mutate` range against the PR #580 diff on `web/src/lib/proto.ts`.
- **Observed outcome:** Checking `--mutate` ranges against the diff before trusting a 100% score catches off-target ranges before merge.
- **Limits:** Process and review check; automated diff-based range generation is not built into the Stryker CLI.
