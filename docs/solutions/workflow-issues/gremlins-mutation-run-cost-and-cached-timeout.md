---
title: "Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening"
date: "2026-12-03"
category: "workflow-issues"
module: "internal"
problem_type: workflow_issue
component: "testing_framework"
symptoms:
  - "Gathering coverage finishes in ~0.5 s from Go's test cache and every mutant reports TIMED OUT"
  - "A local gremlins -i run takes hours on one file (161 mutants in internal/host took ~4 hours with 2 workers)"
root_cause: "config_error"
resolution_type: workflow_improvement
severity: medium
applies_when:
  - "Running gremlins locally or on a narrow diff to check Go mutation survival"
  - "Choosing between package-only gremlins and gremlins -i on internal/* packages"
  - "Diagnosing a gremlins run where every mutant ends as TIMED OUT with 0.00% efficacy"
tags:
  - "mutation-testing"
  - "gremlins"
  - "go-test-cache"
  - "timeout"
  - "workflow"
---

# Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening

## Context

SoloDawn's Go mutation gate runs `gremlins unleash` with integration mode (`-i`), because `-i` ensures callers in other packages and `package main` (`cmd/solodawn`) are exercised against each mutant. Running `-i` on a single developer machine, however, is orders of magnitude more expensive than package-local runs, and omitting `GOFLAGS=-count=1` turns an entire run into false timeouts. Both behaviours were measured directly on 2026-12-03.

## Guidance

1. **Always pass `GOFLAGS=-count=1` when running `gremlins unleash`.**
   - `gremlins` computes each mutant's timeout as the duration of its initial `Gathering coverage` run (`go test -cover ./...`) multiplied by `--timeout-coefficient`.
   - When Go's test result cache answers `Gathering coverage`, that baseline completes in roughly 0.5 s instead of running the suite. Even with `--timeout-coefficient 10`, every mutant gets only ~5 s to recompile the mutated package and run tests, so every mutant finishes as `TIMED OUT` with `Test efficacy: 0.00%`.
   - Setting `GOFLAGS=-count=1` forces an uncached coverage run so the timeout baseline reflects the real test time.

2. **Screen `internal/*` packages without `-i` first; run `-i` only on `LIVED` mutants.**
   - With `-i`, each mutant runs the entire module's unit tests (`go test -failfast ./...`, about 100 s in this repository). With 2 workers on one machine, a single file of `internal/host` (161 mutants) takes about 4 hours, and a whole-package `-i` run on `internal/home` would take 40+ hours.
   - Without `-i`, `gremlins` runs only the mutated package's own tests (`go test <pkg>`), which are a subset of the tests run by `-i`.
   - Because `<pkg>`'s tests are a subset of `./...`, **every mutant `KILLED` without `-i` is also `KILLED` with `-i`**. If a fast run without `-i` produces zero `LIVED` mutants (and zero `NOT COVERED` after the declaration/case/equivalent filter), the mutation check is already settled and `-i` adds no information.
   - Only mutants that remain `LIVED` after the package-only run need `-i` to check whether tests in another package kill them.
   - For whole-module `-i` runs, use the sharded CI workflow (`.github/workflows/mutation.yml`) rather than running `-i` across whole packages on one machine.

## Why this matters

- Running `-i` unnecessarily on a single machine ties up a host for hours (or days for large packages like `internal/home`) without changing the verdict for any mutant already killed by its own package's unit tests.
- Running `gremlins` with a warm Go test cache and without `GOFLAGS=-count=1` wastes minutes only to report 100% `TIMED OUT` and 0% efficacy, masking real `KILLED` and `LIVED` results.
- Package-first screening gives the same logical guarantee for `KILLED` mutants in minutes while keeping `-i` focused on the few survivors (if any) that rely on cross-package tests.

## When to apply

- Any local `gremlins` check on a changed file or package under `internal/*`.
- Any manual re-verification of a diff after fixing `LIVED` or `NOT COVERED` mutants.
- Whenever a `gremlins` log prints `Gathering coverage... done in <under 1s>` followed by universal `TIMED OUT` lines.

## Examples

Fast local screening on a single package (uncached coverage baseline, package tests only):

```sh
GOFLAGS=-count=1 gremlins unleash --timeout-coefficient 10 --workers 2 ./internal/home
```

Targeted `-i` follow-up only when the package-only run leaves a `LIVED` mutant (for example, scoped to a diff against `rebuild`):

```sh
GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=diff.context GIT_CONFIG_VALUE_0=0 \
  GOFLAGS=-count=1 gremlins unleash -i --timeout-coefficient 10 --workers 2 --diff "$base" .
```

If the package-only run prints `Lived: 0` (and no remaining `NOT COVERED` mutants after filtering), skip the `-i` rerun.

## Related

- [Go mutation verdict read from the gremlins output](../../decisions/implemented/process/2026-11-20-rules-go-mutation.md) — explains `gremlins` v0.6.0's `package main` path-matching quirk under non-`-i` (`cmd/solodawn` falls back to the module root) and why the gate sets `GOFLAGS=-count=1`.
- [Mutation gate exclusions, zero-context diff, and pnpm Stryker](../../decisions/implemented/process/2026-11-20-rules-gremlins-exclusions.md) — foreign-platform and test exclusions and `diff.context=0`.
- [Mutation gate declarations, case lines, and equivalent mutants](../../decisions/implemented/process/2026-11-23-rules-gremlins-declarations.md) — `mutants.py` filter for `NOT COVERED` declarations/`case` lines and equivalent mutants.
- `.github/workflows/mutation.yml` — sharded CI workflow for full-module `-i` runs.

## Evidence

- **Source:** Local `gremlins` v0.6.0 runs on this repository on 2026-12-03 across `internal/home` and `internal/host`.
- **Check:**
  1. Ran `gremlins unleash -i --timeout-coefficient 10` on a 50-mutant `internal/home` diff (`run_group.go`, `run_push.go`) first without `GOFLAGS=-count=1` (warm Go test cache) and then with `GOFLAGS=-count=1`.
  2. Measured single-file `internal/host` (161 mutants, `--workers 2`) and extrapolated whole-package `internal/home` runtime under `-i` (`go test -failfast ./...` ~100 s per mutant).
  3. Verified subset relationship between `go test <pkg>` (non-`-i`) and `go test -failfast ./...` (`-i`).
- **Observed outcome:**
  1. Without `GOFLAGS=-count=1`: `Gathering coverage... done in 502.961167ms`; `50` of `50` mutants reported `TIMED OUT` in `4m11s` (`Killed: 0, Lived: 0`, `Test efficacy: 0.00%`).
  2. With `GOFLAGS=-count=1` on the same 50 mutants: `Gathering coverage... done in 1m46.428939625s`; completed in `1h04m` with `Killed: 48, Lived: 0, Timed out: 2`, `Test efficacy: 100.00%`.
  3. One file of `internal/host` (161 mutants, 2 workers) under `-i` takes ~4 hours; whole `internal/home` under `-i` on one machine would take 40+ hours.
- **Limits:** Package-only screening applies to library packages whose Go package name matches their directory name (`internal/*`). For `cmd/solodawn` (`package main`), `gremlins` v0.6.0 without `-i` resolves the test target to the module root rather than `./cmd/solodawn` (see `2026-11-20-rules-go-mutation.md`), so `cmd/solodawn` still requires `-i`. A mutant that reports `LIVED` without `-i` is not proven surviving until checked with `-i`.
