---
title: "A spy forgets its calls between the steps of a scenario"
date: "2026-12-22"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "A `Then` finds no call of a spy that was called in the `When` before it"
  - "`not.toHaveBeenCalled` in a `Then` passes whatever the `When` did"
root_cause: "test_isolation"
resolution_type: "test_fix"
severity: "medium"
applies_when:
  - "A web feature spec records calls with `vi.fn` or `vi.spyOn` in one step and looks at them in another"
tags:
  - "vitest"
  - "cucumber"
  - "spy"
  - "web"
---

# A spy forgets its calls between the steps of a scenario

## Problem

Each step of a scenario is a test of its own for Vitest, and Vitest 5 clears the calls of all spies before each test (`clearMocks` is `true` by default). The spy goes on working, so what it was given to do still happens; only `mock.calls` is empty. A check for a call fails for no visible reason, and a check that there was none passes for nothing.

## Solution

Keep the calls in a list of the scenario: `mockImplementation` pushes them there and calls the original. It outlives the clearing, as every implementation does (`web/features/correct.spec.ts`, "Where a correction stands in the work").

## Prevention

- Look at the calls of a spy in the step in which they happen, or record them yourself.
- See every new `not.toHaveBeenCalled` fail once.
