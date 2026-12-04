---
title: "lizard misses TypeScript class methods with #private or async members"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: "test_failure"
component: "testing_framework"
symptoms:
  - "Running `lizard -C 6` on a TypeScript class containing `#private` or `async` members reports zero warnings even when methods exceed cyclomatic complexity 6"
root_cause: "missing_tooling"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Checking cyclomatic complexity of TypeScript classes with `#private` fields/methods or `async` methods using `lizard`"
tags:
  - "lizard"
  - "complexity"
  - "crap"
  - "typescript"
---

# lizard misses TypeScript class methods with #private or async members

## Problem

`lizard` (including 1.24.1) fails to parse methods inside TypeScript classes that contain `#private` fields/methods or `async` members. Running `lizard -C 6` on such a file reports zero warnings even when class methods exceed the cyclomatic complexity limit of 6.

## Root Cause

lizard's TypeScript/JavaScript tokenizer loses class-body structure when encountering ES `#private` identifiers or `async` class methods, so those methods are omitted from its function table altogether.

## Solution

When measuring complexity on a TypeScript class file, extract each class method's body into a standalone plain function (stripping `#` from private identifiers and converting method headers to `function name(...)`) and run `lizard 1.24.1 -C 6` on the extracted file. Do not treat a clean whole-file `lizard` run as proof that class methods are within limits.
