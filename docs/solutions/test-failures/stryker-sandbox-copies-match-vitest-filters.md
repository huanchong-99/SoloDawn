---
title: "A leftover .stryker-tmp makes a vitest file filter run stale copies of the tests"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "pnpm exec vitest run src/main.test.ts reports failures in .stryker-tmp/sandbox-*/src/main.test.ts"
  - "A test that passes after a fix still fails, with the code from before the fix in its stack"
  - "Stryker's initial test run fails on a test that passes on its own"
root_cause: "config_error"
resolution_type: workflow_improvement
severity: low
applies_when:
  - "Running Stryker in web/ and then vitest with a file filter"
  - "A Stryker run was stopped, timed out or failed before it cleaned up"
tags:
  - "mutation-testing"
  - "stryker"
  - "vitest"
---

# A leftover .stryker-tmp makes a vitest file filter run stale copies of the tests

## Problem

A Stryker run that fails (for example on a failing initial test run) leaves its sandboxes in
`web/.stryker-tmp/sandbox-*`, each a full copy of `src/`. A vitest file filter is a substring
match on the path, so `vitest run src/main.test.ts` also runs every
`.stryker-tmp/sandbox-*/src/main.test.ts`. Those copies hold the code as it was when the sandbox
was made, so a fixed test keeps failing there, and the next Stryker run copies the stale
sandboxes into its own and fails its initial run again.

## Fix

Delete `web/.stryker-tmp` after every Stryker run, also a failed one, and before running vitest
with a filter or starting Stryker again:

```sh
rm -rf .stryker-tmp
```

## Check

`pnpm exec vitest run <file>` lists only paths under `src/`.
