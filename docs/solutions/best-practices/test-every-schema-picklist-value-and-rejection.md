---
title: "Test every value of a new schema picklist and an unknown value to kill Stryker literal mutants"
date: "2026-12-04"
category: "best-practices"
module: "web"
problem_type: "best_practice"
component: "testing_framework"
symptoms:
  - "Stryker reports surviving string-literal or array-element mutants inside `v.picklist([...])` schemas in `web/src/lib/proto.ts`"
root_cause: "missing_test_cases"
resolution_type: "test_fix"
severity: "medium"
applies_when:
  - "Adding a new `v.picklist([...])` enum schema in `web/src/lib/proto.ts`"
  - "Running Stryker mutation testing on schema files"
tags:
  - "stryker"
  - "valibot"
  - "picklist"
  - "mutation-testing"
---

# Test every value of a new schema picklist and an unknown value to kill Stryker literal mutants

## Problem

When a new enum (`v.picklist([...])`) is added to `web/src/lib/proto.ts` with only a golden example for one value, Stryker mutates the other string literals in the picklist (or removes elements) and the mutant survives because no test exercises those variants or verifies that an unknown value is rejected.

## Symptoms

- Stryker mutation runs on `web/src/lib/proto.ts` report surviving mutants on `v.picklist([...])` entries (seen on `recommend` and `AcctState.kind` in rc.16 contract PRs #561 and #565).

## What did not work

- Relying only on golden JSON files that cover a single variant of the enum.

## Solution

For every new `v.picklist([...])` schema, add unit tests in `web/src/lib/proto.test.ts` that:

1. Assert that **every** allowed value in the picklist is accepted.
2. Assert that an unknown value (outside the picklist) is rejected.

## Why this works

Testing every allowed literal kills mutants that change or delete any element of the picklist, and testing an unknown value kills mutants that replace the picklist with an unrestricted string check.

## Prevention

- Whenever adding a `v.picklist([...])` to `web/src/lib/proto.ts`, add a loop over all allowed values plus one invalid value in `web/src/lib/proto.test.ts` before running Stryker.

## Related

- `web/src/lib/proto.ts`
- `web/src/lib/proto.test.ts`

## Evidence

- **Source:** PR #561 (commit `a01ad499`, "the account state is read for each of its five kinds, and refused for any other") and PR #565 (`recommend` picklist in `web/src/lib/proto.ts`, 24 killed, 0 survived).
- **Check:** Stryker runs reported in PR #565.
- **Observed outcome:** All 24 mutants on the changed ranges of `web/src/lib/proto.ts` were killed.
- **Limits:** Specific to Valibot `v.picklist` schemas mutated by Stryker.
