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
  - "A stopped gremlins run prints Shutting down gracefully... and reports the in-flight mutant as LIVED even though an unstopped run kills it"
  - "With --diff and a package path, every mutant is SKIPPED and the run ends Killed: 0, Lived: 0 with exit 0"
root_cause: "config_error"
resolution_type: workflow_improvement
severity: medium
applies_when:
  - "Running gremlins to check Go mutation survival on internal/* packages"
  - "Choosing between a package-only gremlins run and gremlins -i"
  - "Diagnosing a gremlins run in which every mutant ends as TIMED OUT"
  - "Reconciling a KILLED verdict without -i against a LIVED verdict with -i, or reading output from an interrupted gremlins run"
  - "Limiting a gremlins run to the changed lines with --diff"
tags:
  - "mutation-testing"
  - "gremlins"
  - "go-test-cache"
  - "timeout"
  - "signal-handling"
  - "diff"
---

# Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening

## Problem

Running `gremlins unleash -i` directly for every Go mutation check either fails every mutant with `TIMED OUT` when Go's test result cache answers the coverage baseline, or takes hours per file because `-i` runs the whole module's unit tests for every mutant. In addition, stopping a `gremlins` v0.6.0 run mid-mutant terminates its `go test` child by signal (exit code `-1`), which `gremlins` misrecords as `LIVED`.

## Symptoms

- When Go's test result cache answers the `"Gathering coverage"` step, that step finishes in about 0.5 s and every mutant reports `TIMED OUT`.
- With `-i` and an uncached baseline, each mutant runs `go test -failfast ./...` (about 100 s in this repository): one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours, and whole `internal/home` would take 40+ hours.
- `gremlins unleash --diff <ref> ./internal/<package>` reports every mutant of the package `SKIPPED`, also those of a file the change adds, and ends `Killed: 0, Lived: 0` with exit 0: a pass that tested nothing.
- Stopping a `gremlins` run prints `Shutting down gracefully...` on the line before a `LIVED` line (and a second signal can end with `panic: send on closed channel` in `os/signal`), making a mutant that was `KILLED` without `-i` appear `LIVED` in a stopped `-i` run (seen on `internal/host/deliver.go:872:16` in pull request #533, line 860 on `rebuild`, and `internal/home/run_group.go:83:16` in pull request #523).

## What did not work

- Running `gremlins unleash` without `GOFLAGS=-count=1`: Go serves `"Gathering coverage"` from its test cache in about 0.5 s, leaving each mutant a timeout of ~0.5 s times `--timeout-coefficient`, so every mutant times out during build and test execution.
- Running `gremlins unleash -i` upfront across a whole file or package when package-local unit tests already kill the mutants.
- Running `gremlins unleash --diff <ref>` with a package path to save the coverage run of the whole module: no changed line is matched, so no mutant runs.
- Treating lines printed after `Shutting down gracefully...` in a stopped `gremlins` v0.6.0 run as valid verdicts, or assuming a disagreement between a package-only pass (`KILLED`) and an `-i` pass (`LIVED`) indicates a time- or load-sensitive test before checking whether either run was stopped.

## Solution

1. Pass `GOFLAGS=-count=1` on every `gremlins` invocation so `"Gathering coverage"` executes the tests instead of reading Go's test result cache:

   ```sh
   GOFLAGS=-count=1 gremlins unleash --workers 2 ./internal/host
   ```

2. Screen library packages (`internal/*`) without `-i` first. If the package-only run reports zero `LIVED` mutants (and zero `NOT COVERED` after the declaration, `case`, and equivalent-mutant filter), stop there; run `-i` only for `LIVED` mutants that remain.
3. Use `--diff` only from the module root on `.`, as the harden gate does, and narrow the run with `--exclude-files`; with a package path, drop `--diff` and exclude the files of the package that did not change. Read the summary of every run: a change with code in it has `Killed` above 0.

   ```sh
   GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=diff.context GIT_CONFIG_VALUE_0=0 GOFLAGS=-count=1 \
     gremlins unleash --diff "$(git merge-base HEAD origin/rebuild)" --workers 2 \
     --exclude-files '^(features/|internal/host/fakecli/|(.*/)?testdata/)' .
   ```

4. Discard every mutant result printed after `Shutting down gracefully...` in a stopped `gremlins` run and rerun that mutant. Whenever a package-only run (`KILLED`) and an `-i` run (`LIVED`) disagree, check both logs for `Shutting down gracefully...` before investigating test stability.

## Why this works

- `gremlins` sets each mutant's timeout to the `"Gathering coverage"` duration multiplied by `--timeout-coefficient`. `GOFLAGS=-count=1` bypasses Go's test result cache so that baseline reflects a real test run rather than a ~0.5 s cache hit.
- Without `-i`, `gremlins` runs the mutated package's own tests (`go test <pkg>`), which are a subset of the module-wide tests (`go test -failfast ./...`) that `-i` runs. Any mutant `KILLED` by a subset of tests is also `KILLED` by the full set, so zero `LIVED` without `-i` settles the question; only `LIVED` mutants need `-i` to check whether callers in other packages kill them. This subset argument requires tests whose verdict is stable; if the two passes contradict each other (`KILLED` without `-i`, `LIVED` with `-i`), check first whether the `LIVED` run was stopped.
- `gremlins` v0.6.0 keys the changed lines by the file names `git diff --merge-base <ref>` prints, which are relative to the repository root (`internal/diff/parse.go:33`, `internal/diff/diff.go:50`), and looks a mutant up by its file name relative to the path argument: the engine walks `os.DirFS(filepath.Join(mod.Root, mod.CallingDir))` from `.` (`internal/engine/engine.go:72,104`) and `IsChanged` reads `d[FileName(pos.Filename)]` (`internal/diff/diff.go:60`). With `./internal/rendezvous` a mutant is in `account.go` and the diff has `internal/rendezvous/account.go`, so nothing matches and `mutationStatus` returns `SKIPPED` (`internal/engine/engine.go:195`). From the module root the two names are the same. The run from the root gathers coverage of the whole module once (about 105 s here) and then runs only the mutants on changed lines against their own package's tests.
- In `gremlins` v0.6.0 (`internal/engine/executor.go:209-217, 258-266` at tag `v0.6.0`), `mutantExecutor` checks `context.DeadlineExceeded` (`TIMED OUT`), then unwraps `*exec.ExitError` and passes `exitErr.ExitCode()` to `getTestFailedStatus`: `case 1` returns `mutator.Killed`, `case 2` returns `mutator.NotViable`, and `default` returns `mutator.Lived`. In Go's `os/exec`, a `go test` process killed by a signal has `ExitCode() == -1`, hitting `default` and reporting the in-flight mutant as `LIVED`.

## Prevention

- Always set `GOFLAGS=-count=1` when invoking `gremlins`.
- Run `gremlins` without `-i` first on `internal/*` packages and reserve `-i` for mutants that survive the package's own tests.
- Never trust a `gremlins` verdict printed after `Shutting down gracefully...`; rerun that mutant, and check for a stopped run first whenever two passes disagree.
- Never take `Lived: 0` alone for a pass: a run whose `Skipped` is its whole count tested nothing. `--diff` goes with `.` from the module root, never with a package path.

## Related

- [Weigh cost before heavy checks; mutation runs cover the changed files, the package's own tests first](../../decisions/implemented/process/2026-12-03-weigh-cost-before-heavy-checks-and-focused-mutation-runs.md): working rule for scoping heavy checks, package-first mutation runs, and timeout coefficients.
- [Issues](../../../issues.md): open accepted limitation `gremlins reports a mutant LIVED when its go test is stopped by a signal` (added in pull request #545).
- [Go mutation verdict read from the gremlins output](../../decisions/implemented/process/2026-11-20-rules-go-mutation.md): documents `gremlins` v0.6.0's `package main` directory-matching fallback without `-i` (`cmd/solodawn` resolves to the module root) and the `GOFLAGS=-count=1` gate flag.
- [Mutation gate exclusions, zero-context diff, and pnpm Stryker](../../decisions/implemented/process/2026-11-20-rules-gremlins-exclusions.md): foreign-platform and test-path exclusions and `diff.context=0`.
- [Mutation gate declarations, case lines, and equivalent mutants](../../decisions/implemented/process/2026-11-23-rules-gremlins-declarations.md): `.project-standard` verdict filter for `NOT COVERED` declarations/`case` lines and equivalent mutants.

## Evidence

- **Source:** Verified `gremlins` runs on this repository on 2026-12-03 (`internal/host` and `internal/home`), `gremlins` v0.6.0 source (`internal/engine/executor.go:209-217, 258-266` at tag `v0.6.0`, read via `gh api`), pull request #545 (`b9172c9df`), the `issues.md` entry added by #545, and `2026-11-20-rules-go-mutation.md`.
- **Check:** Measured `go test -failfast ./...` duration, `-i` runtime on one file of `internal/host` (161 mutants, 2 workers) and whole `internal/home`, and `"Gathering coverage"` duration with Go's test cache warm versus `GOFLAGS=-count=1`; inspected `internal/engine/executor.go:209-217, 258-266` at tag `v0.6.0`; in #545, wrote the `deliver.go:872:16` (`v.item.Why == "decided"` in `routeSessionItem`, line 860 on `rebuild`) and `internal/home/run_group.go:83:16` mutants by hand and ran repeated package tests idle and under load, plus reproduced the signal exit path on a one-test module by sending `SIGTERM` to `gremlins` and its `go test` child mid-mutant.
- **Observed outcome:** `go test -failfast ./...` takes about 100 s per mutant, so one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours under `-i` and whole `internal/home` would take 40+ hours; a cached `"Gathering coverage"` step finishes in about 0.5 s and causes every mutant to report `TIMED OUT`, which `GOFLAGS=-count=1` prevents. In #545, with the `deliver.go:872:16` mutant, `TestRoutingHoldsJumpAndBatchSelection` (`internal/host/deliver_test.go:1160`, failing at `:1204`) and `TestRouteThreadReplyAndNonThreadItems` (`:1544`, failing at `:1566`) each failed 30/30 idle, 10/10 `-race` idle, 20/20 under load avg 9–16 with `-cpu 1,4`, and 20/20 with `-race` under load avg 9–16 with `-cpu 1,4` (`TestDecidedItemGoesToALiveSessionOfItsTask` at `internal/host/turn_board_test.go:858` failed 10/10 in all four configurations, and whole `./internal/host` exited 1 in 3/3 runs under load avg up to 16); the `run_group.go:83:16` mutant failed `TestRunReaderChecksGroupAndAccess` (`internal/home/run_internal_test.go:148`) 10/10 times and 41 tests in `internal/home`; on the one-test module, `SIGTERM` mid-mutant printed `Shutting down gracefully...` then `LIVED`, while the unstopped run printed `KILLED`.
- **Check (`--diff`):** On 2026-12-04, on a branch that adds three files to `internal/rendezvous` and changes three, ran `gremlins unleash --diff <merge-base> --timeout-coefficient 3 --workers 2 ./internal/rendezvous` and then the same with `.` and the gate's `--exclude-files`, both with `GOFLAGS=-count=1` and `diff.context=0`; read `internal/engine/engine.go`, `internal/diff/diff.go` and `internal/diff/parse.go` at tag `v0.6.0` via `gh api`.
- **Observed outcome (`--diff`):** With the package path: `Killed: 0, Lived: 0, Not covered: 0, Skipped: 306` in 0.3 s, exit 0, every mutant of the three new files `SKIPPED`. From the module root: `Killed: 129, Lived: 0, Not covered: 6, Skipped: 4353`, coverage gathered in 1 m 45 s and the mutants run in 1 m 46 s.
- **Limits:** Without `-i`, `gremlins` v0.6.0 matches the Go package name to a directory name (`2026-11-20-rules-go-mutation.md`), so `cmd/solodawn` (`package main`) resolves to the module root instead of `./cmd/solodawn` and still needs `-i`. A mutant that reports `LIVED` without `-i` requires `-i` (or direct inspection) before concluding that it survives the module's tests, and the subset argument assumes deterministic tests rather than flaky tests whose verdict flips across runs.
