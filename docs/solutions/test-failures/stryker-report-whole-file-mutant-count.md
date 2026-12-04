---
title: "Report Stryker results with the whole-file gate mutant count"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "Line-range Stryker `--mutate` runs reported 0 survivors while the whole-file CI mutation gate still found surviving mutants in the same files"
root_cause: "config_error"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Running Stryker locally to match the whole-file mutation gate on changed `web/src/lib` files"
tags:
  - "stryker"
  - "mutation-testing"
  - "web"
---

# Report Stryker results with the whole-file gate mutant count

## Problem

Running Stryker with line-range `--mutate` filters (e.g. `file.ts:100-200`) produces a smaller mutant count and can miss surviving mutants on pre-existing lines inside changed files that the CI gate mutates as whole files.

## Root Cause

The mutation gate mutates every changed `web/src/lib` file in full using a single comma-separated `--mutate` list. A partial range run reports 0 survivors on the selected lines while the whole-file gate run still has survivors.

## Solution

Run Stryker with ONE comma-separated `--mutate` value listing all changed `web/src/lib` files as whole files (no line ranges), kill every survivor until the whole-file run has 0 survivors, delete `.stryker-tmp`, and report the total mutant count from that whole-file run.
