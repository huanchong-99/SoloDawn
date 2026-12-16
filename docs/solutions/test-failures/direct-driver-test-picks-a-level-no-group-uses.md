---
title: "A driver test that starts the driver itself picks a launch no group ever makes"
date: "2026-12-16"
category: "test-failures"
module: "host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "dsh: level 3 is not declared"
  - "Every unit test and acceptance scenario of the driver passes, yet a member on that CLI never takes a turn"
root_cause: "missing_validation"
resolution_type: test_fix
severity: high
applies_when:
  - "A new AI CLI driver is added, or a driver's declared capabilities change"
  - "An acceptance scenario calls host.Drivers[...].Start with a hand-written host.Launch"
tags:
  - "acceptance"
  - "driver"
  - "permission-level"
  - "fake-cli"
---

# A driver test that starts the driver itself picks a launch no group ever makes

## Problem

The DSH driver was merged with unit tests at 100 % coverage and six green acceptance scenarios, and could not be used: a group starts every session at level 3 by default, and the driver knew level 1 only.

## Symptoms

- In the product every DSH turn failed with `dsh: level 3 is not declared`.
- All tests passed. Each of them, the acceptance scenarios included, called `host.Drivers["dsh"].Start` with a `host.Launch` that said `Level: 1`.

## What did not work

- The test of the declarations compared DSH's `Levels` with the contract. The contract had the same mistake, so the two agreed.
- A scenario named "a permission request becomes an approval card answered by the owner" never reached the code that makes cards. At level 1 that code refuses without a card.

## Solution

A scenario adds DSH to a group with `agent.set` and `host.join`, gives the member a task through the home, and waits for the task to be done and for the file in the workspace. The fake DSH writes the file only under the permission mode in which the real one does (`dshWrite`, `internal/host/fakecli/dsh.go`). A host test runs the same turn through `Runner.Turn` at the default level, and `assertValidLevels` requires level 3 of every driver.

## Why this works

`host.Launch` is filled in by the host runtime: the level, the instructions, the tool server and the repository setting. A test that writes the `Launch` itself decides those values, so it proves only that the driver accepts what the test's author expected. A turn that starts in the group uses the values of the product.

## Prevention

- A driver counts as usable only after one scenario in which the CLI is a member of a group and finishes a task. Scenarios that start the driver directly add detail to that one and do not replace it.
- A fake CLI that obeys its script whatever flags or variables it was given hides a wrong permission mode. Let it behave according to the mode it receives.
- Nothing at run time compares a declared capability with the launch, so a test has to: here, that every driver declares the default level.
