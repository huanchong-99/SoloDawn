---
title: "Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening"
date: "2026-12-03"
category: "test-failures"
module: "internal/host"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "Gathering coverage finishes in about 0.5 s from Go's test result cache and every mutant reports TIMED OUT"
  - "A local gremlins -i run on one file of internal/host (161 mutants, 2 workers) takes about 4 hours, and whole internal/home would take 40+ hours"
root_cause: "config_error"
resolution_type: workflow_improvement
severity: medium
applies_when:
  - "Running gremlins to check Go mutation survival on internal/* packages"
  - "Choosing between a package-only gremlins run and gremlins -i"
  - "Diagnosing a gremlins run in which every mutant ends as TIMED OUT"
tags:
  - "mutation-testing"
  - "gremlins"
  - "go-test-cache"
  - "timeout"
---

# Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening

## Problem

Running `gremlins unleash -i` directly for every Go mutation check either fails every mutant with `TIMED OUT` when Go's test result cache answers the coverage baseline, or takes hours per file because `-i` runs the whole module's unit tests for every mutant.

## Symptoms

- When Go's test result cache answers the `"Gathering coverage"` step, that step finishes in about 0.5 s and every mutant reports `TIMED OUT`.
- With `-i` and an uncached baseline, each mutant runs `go test -failfast ./...` (about 100 s in this repository): one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours, and whole `internal/home` would take 40+ hours.

## What did not work

- Running `gremlins unleash` without `GOFLAGS=-count=1`: Go serves `"Gathering coverage"` from its test cache in about 0.5 s, leaving each mutant a timeout of ~0.5 s times `--timeout-coefficient`, so every mutant times out during build and test execution.
- Running `gremlins unleash -i` upfront across a whole file or package when package-local unit tests already kill the mutants.

## Solution

1. Pass `GOFLAGS=-count=1` on every `gremlins` invocation so `"Gathering coverage"` executes the tests instead of reading Go's test result cache:

   ```sh
   GOFLAGS=-count=1 gremlins unleash --workers 2 ./internal/host
   ```

2. Screen library packages (`internal/*`) without `-i` first. If the package-only run reports zero `LIVED` mutants (and zero `NOT COVERED` after the declaration, `case`, and equivalent-mutant filter), stop there; run `-i` only for `LIVED` mutants that remain.

## Why this works

- `gremlins` sets each mutant's timeout to the `"Gathering coverage"` duration multiplied by `--timeout-coefficient`. `GOFLAGS=-count=1` bypasses Go's test result cache so that baseline reflects a real test run rather than a ~0.5 s cache hit.
- Without `-i`, `gremlins` runs the mutated package's own tests (`go test <pkg>`), which are a subset of the module-wide tests (`go test -failfast ./...`) that `-i` runs. Any mutant `KILLED` by a subset of tests is also `KILLED` by the full set, so zero `LIVED` without `-i` settles the question; only `LIVED` mutants need `-i` to check whether callers in other packages kill them.

## Prevention

- Always set `GOFLAGS=-count=1` when invoking `gremlins`.
- Run `gremlins` without `-i` first on `internal/*` packages and reserve `-i` for mutants that survive the package's own tests.

## Related

- [Go mutation verdict read from the gremlins output](../../decisions/implemented/process/2026-11-20-rules-go-mutation.md): documents `gremlins` v0.6.0's `package main` directory-matching fallback without `-i` (`cmd/solodawn` resolves to the module root) and the `GOFLAGS=-count=1` gate flag.
- [Mutation gate exclusions, zero-context diff, and pnpm Stryker](../../decisions/implemented/process/2026-11-20-rules-gremlins-exclusions.md): foreign-platform and test-path exclusions and `diff.context=0`.
- [Mutation gate declarations, case lines, and equivalent mutants](../../decisions/implemented/process/2026-11-23-rules-gremlins-declarations.md): `.project-standard` verdict filter for `NOT COVERED` declarations/`case` lines and equivalent mutants.

## Evidence

- **Source:** Verified `gremlins` runs on this repository on 2026-12-03 (`internal/host` and `internal/home`) and `gremlins` v0.6.0's executor/coverage behaviour documented in `2026-11-20-rules-go-mutation.md`.
- **Check:** Measured `go test -failfast ./...` duration, `-i` runtime on one file of `internal/host` (161 mutants, 2 workers) and whole `internal/home`, `"Gathering coverage"` duration with Go's test cache warm versus `GOFLAGS=-count=1`, and compared the test set of `go test <pkg>` against `go test -failfast ./...`.
- **Observed outcome:** `go test -failfast ./...` takes about 100 s per mutant, so one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours under `-i` and whole `internal/home` would take 40+ hours; a cached `"Gathering coverage"` step finishes in about 0.5 s and causes every mutant to report `TIMED OUT`, which `GOFLAGS=-count=1` prevents; every mutant killed without `-i` is killed with `-i`, leaving zero `LIVED` settled without an `-i` pass.
- **Limits:** Without `-i`, `gremlins` v0.6.0 matches the Go package name to a directory name (`2026-11-20-rules-go-mutation.md`), so `cmd/solodawn` (`package main`) resolves to the module root instead of `./cmd/solodawn` and still needs `-i`. A mutant that reports `LIVED` without `-i` requires `-i` before concluding that it survives the module's tests.
