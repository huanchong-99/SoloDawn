---
title: "A TestMain that makes a resource leaks it once for every helper re-execution of the test binary"
date: "2026-12-17"
category: "test-failures"
module: "host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "Thousands of empty host-test folders in the system temp folder, thousands in one day"
root_cause: "logic_error"
resolution_type: test_fix
severity: medium
applies_when:
  - "A Go TestMain makes a folder or another resource before m.Run()"
  - "Tests start the test binary again as a helper process (-test.run=... or a special argument)"
tags:
  - "go-test"
  - "testmain"
  - "tmpdir"
---

# A TestMain that makes a resource leaks it once for every helper re-execution of the test binary

## Problem

`internal/host/mcp_test.go` made a temporary folder in `TestMain` and removed it after `m.Run()`. 12,869 empty `host-test*` folders piled up in the system temp folder.

## What did not work

Removing the folder after `m.Run()` is correct for the run itself. It does not cover a helper: a test that starts `os.Args[0]` again (`-test.run=^TestHelper$`, or `mcp ...`) enters the same `TestMain`, which makes the folder, and the helper leaves through `os.Exit` inside its test or the shim before `TestMain` reaches the removal.

## Solution

Make the resource at its first use (`runFolder` with a `sync.Once`) and remove it in `TestMain` only if it was made. A helper that never asks for it never makes it. A path that must exist only as a name (`dshAppCLI`) is a constant that nothing creates.

A resource built once per process behind a `sync.Once` (the fake DSH of `features/`) must not live in `t.TempDir()`: that folder goes with the first top-level test, the `Once` never rebuilds it, and `-count=2` or a second test then gets a deleted path. Make it with `os.MkdirTemp` inside the `Once` and remove it in `TestMain` after `m.Run()`.

## Prevention

- Put nothing before `m.Run()` in `TestMain` that needs a removal; make it lazily.
- After a package test run, count the folders of its prefix in the system temp folder; it must be 0.
