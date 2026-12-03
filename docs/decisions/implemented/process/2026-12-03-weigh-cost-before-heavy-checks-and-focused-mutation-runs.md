# Agent Note: Weigh cost before heavy checks; mutation runs cover the changed files, the package's own tests first

Status: implemented

## Problem

Running heavy verification commands without weighing their cost first wastes hours on checks whose answer is already available in minutes. On 2026-12-03, invoking `gremlins unleash -i` across a whole Go package or file ran `go test -failfast ./...` (~100 s per mutant in this repository): one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours, and whole `internal/home` would take 40+ hours. Running `gremlins` without `GOFLAGS=-count=1` also lets Go's test cache answer `"Gathering coverage"` in about 0.5 s so every mutant ends as `TIMED OUT`, while an unscaled `--timeout-coefficient` times out live runs whenever a mutant's test execution time exceeds the coverage baseline.

## Decision

Decided on 2026-12-03 by the coordinator (the main session), acting under the owner's written authorization delegating decisions that need the owner's assent, prompted by the owner asking why the slow `-i` mutation run came first instead of a fast focused check.

The working rule for heavy local checks and targeted Go mutation runs is:

1. **Weigh cost before starting any heavy run.** Before starting any long-running check, state what question the run answers and its expected duration.
2. **Scope mutation runs to the changed files.** Exclude every other file of the package with `--exclude-files` (alongside the standard test, `fakecli`, `testdata`, and foreign-platform exclusions) rather than mutating untouched files in the same package.
3. **Disable Go's test cache on every `gremlins` run.** Always set `GOFLAGS=-count=1` so `"Gathering coverage"` measures a real test run rather than a cached ~0.5 s result.
4. **Run package-local tests first without `-i`.** For `internal/*` packages, run `gremlins` without `-i` first so each mutant executes only the mutated package's own tests (`go test <pkg>`), which are a subset of `-i`'s module-wide suite (`go test -failfast ./...`). Every mutant `KILLED` without `-i` is settled (assuming deterministic tests and verifying the run was not stopped mid-mutant); only mutants reported `LIVED` are checked again with `-i` or by reading source and tests directly.
5. **Compute the timeout coefficient from the run's own coverage baseline.** Set `--timeout-coefficient` to `max(3, ceil(3 × T ÷ X))`, where `T` is the per-mutant test run duration and `X` is the run's own `"Gathering coverage"` duration, constrained so that `X × coefficient ≤ 1800` s (matching the 1800 s `[mutation]` timeout in `.project-standard/gates.toml`).

The technical mechanics, verified runtime numbers, cached-coverage trap, subset precondition, and `gremlins` v0.6.0 stopped-run signal defect live in the owner lesson [Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening](../../../solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md). This process rule governs manual and agent-driven heavy checks; it does not modify `.project-standard/gates.toml`.

## Alternatives considered

- **Run `gremlins unleash -i` upfront across the whole package or full diff.** Rejected: `-i` runs `go test -failfast ./...` (~100 s per mutant), turning a check on one 161-mutant file in `internal/host` into a ~4-hour run when the package's own tests kill package-local mutants much faster and leave only surviving mutants for `-i`.
- **Keep a fixed small `--timeout-coefficient` or omit `GOFLAGS=-count=1`.** Rejected: without `GOFLAGS=-count=1`, a cached `"Gathering coverage"` (~0.5 s) causes every mutant to report `TIMED OUT`; and when `T` is larger than `X` (for example checking a surviving mutant with `-i`), a fixed coefficient of `3` produces false timeouts unless scaled to `max(3, ceil(3 × T ÷ X))` within the 1800 s ceiling.

## Consequences

- Agents state the question and expected wall-clock time before launching heavy checks, preventing multi-hour runs from starting before cheaper screening.
- Focused `--exclude-files` + package-first `gremlins` screening settles zero-`LIVED` changes in `internal/*` without paying the multi-hour `-i` cost on every mutant, reserving `-i` or code reading only for mutants that survive the package's own tests.
- The subset argument assumes tests with stable verdicts and unstopped runs: as documented in the linked lesson and [`issues.md`](../../../../issues.md), any line printed after `Shutting down gracefully...` in a stopped `gremlins` v0.6.0 run is not a verdict and must be rerun.
- `cmd/solodawn` (`package main`) still requires `-i` because `gremlins` v0.6.0 without `-i` resolves `package main` to the module root (see [Go mutation verdict read from the gremlins output](2026-11-20-rules-go-mutation.md)).
- `.project-standard/gates.toml`'s automated `[mutation]` gate (`timeout = 1800`) and related gate records ([2026-11-20-rules-go-mutation.md](2026-11-20-rules-go-mutation.md), [2026-11-20-rules-gremlins-exclusions.md](2026-11-20-rules-gremlins-exclusions.md), [2026-11-23-rules-gremlins-declarations.md](2026-11-23-rules-gremlins-declarations.md), [2026-12-03-rules-mutants-local.md](2026-12-03-rules-mutants-local.md)) remain unchanged.

## Verification

- Verified `gremlins` runtime and cache measurements on 2026-12-03 (`go test -failfast ./...` ~100 s per mutant; ~4 hours for 161 mutants in one `internal/host` file with 2 workers; 40+ hours for whole `internal/home`; ~0.5 s cached `"Gathering coverage"` causing universal `TIMED OUT`), recorded in [gremlins-mutation-run-cost-and-cached-timeout.md](../../../solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md).
- Verified `timeout = 1800` in `.project-standard/gates.toml` (`[mutation]` section) and `gremlins` v0.6.0 exit-code handling in `internal/engine/executor.go:209-217, 258-266` (pull request #545).
- Verified document structure and links with `python3 .project-standard/scripts/check.py` (`0 violation(s)`).
