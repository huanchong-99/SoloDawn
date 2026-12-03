# Agent Note: Weigh cost before heavy checks; mutation runs cover the changed files, the package's own tests first

Status: implemented

## Problem

Running heavy verification commands without weighing their cost first wastes hours on checks whose answer is already available in minutes. On 2026-12-03, invoking `gremlins unleash -i` across a whole Go package or file ran `go test -failfast ./...` (~100 s per mutant in this repository): one file of `internal/host` (161 mutants, 2 workers) takes about 4 hours, and whole `internal/home` would take 40+ hours. Running `gremlins` without `GOFLAGS=-count=1` also lets Go's test cache answer `"Gathering coverage"` in about 0.5 s so every mutant ends as `TIMED OUT`.

## Decision

Decided on 2026-12-03 by the coordinator (the main session), acting under the owner's written authorization delegating decisions that need the owner's assent, prompted by the owner asking why the slow `-i` mutation run came first instead of a fast focused check.

The working rule for heavy local checks and targeted Go mutation runs is:

1. **Weigh cost before starting any heavy run.** Before starting any long-running check, state what question the run answers and its expected duration.
2. **Scope mutation runs to the changed files.** Exclude every other file of the package with `--exclude-files` (alongside the standard test, `fakecli`, `testdata`, and foreign-platform exclusions) rather than mutating untouched files in the same package.
3. **Disable Go's test cache on every `gremlins` run.** Always set `GOFLAGS=-count=1` so `"Gathering coverage"` measures a real test run rather than a cached ~0.5 s result.
4. **Run package-local tests first without `-i`.** For `internal/*` packages, run `gremlins` without `-i` first so each mutant executes only the mutated package's own tests (`go test <pkg>`), which are a subset of `-i`'s module-wide suite (`go test -failfast ./...`). Every mutant `KILLED` without `-i` is settled (assuming deterministic tests and verifying the run was not stopped mid-mutant); only mutants reported `LIVED` are checked again with `-i` or by reading source and tests directly.
5. **Compute the timeout coefficient from the run's own coverage baseline.** The timeout coefficient is `max(3, ceil(3 × T ÷ X))`, with `X` the run's own `"Gathering coverage"` time and `X × coefficient ≤ 1800` s.

The technical mechanics, verified runtime numbers, cached-coverage trap, subset precondition, and `gremlins` v0.6.0 stopped-run signal defect live in the owner lesson [Go mutation runs with gremlins: -i runtime, cached coverage timeouts, and package-first screening](../../../solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md). This process rule governs manual and agent-driven heavy checks; it does not modify `.project-standard/gates.toml`.

## Alternatives considered

- **Run `gremlins unleash -i` upfront across a whole package or file.** That was the prior practice that prompted the owner's question: `-i` runs `go test -failfast ./...` (~100 s per mutant), taking about 4 hours on one 161-mutant file in `internal/host` with 2 workers when the package's own tests kill package-local mutants first.

No other alternative was weighed or recorded by the coordinator.

## Consequences

- Agents state the question and expected wall-clock time before launching heavy checks, preventing multi-hour runs from starting before cheaper screening.
- Focused `--exclude-files` + package-first `gremlins` screening settles zero-`LIVED` changes in `internal/*` without paying the multi-hour `-i` cost on every mutant, reserving `-i` or code reading only for mutants that survive the package's own tests.
- The subset argument assumes tests with stable verdicts and unstopped runs: as documented in the linked lesson and [`issues.md`](../../../../issues.md), any line printed after `Shutting down gracefully...` in a stopped `gremlins` v0.6.0 run is not a verdict and must be rerun.
- `cmd/solodawn` (`package main`) still requires `-i` because `gremlins` v0.6.0 without `-i` resolves `package main` to the module root (see [Go mutation verdict read from the gremlins output](2026-11-20-rules-go-mutation.md)).
- `.project-standard/gates.toml`'s automated `[mutation]` gate (`timeout = 1800`) and related gate records ([2026-11-20-rules-go-mutation.md](2026-11-20-rules-go-mutation.md), [2026-11-20-rules-gremlins-exclusions.md](2026-11-20-rules-gremlins-exclusions.md), [2026-11-23-rules-gremlins-declarations.md](2026-11-23-rules-gremlins-declarations.md), [2026-12-03-rules-mutants-local.md](2026-12-03-rules-mutants-local.md)) remain unchanged.

## Verification

- Verified `gremlins` runtime and cache measurements on 2026-12-03 (`go test -failfast ./...` ~100 s per mutant; ~4 hours for 161 mutants in one `internal/host` file with 2 workers; 40+ hours for whole `internal/home`; ~0.5 s cached `"Gathering coverage"` causing universal `TIMED OUT`), recorded in [gremlins-mutation-run-cost-and-cached-timeout.md](../../../solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md).
- Verified `gremlins` v0.6.0 exit-code handling in `internal/engine/executor.go:209-217, 258-266` (pull request #545).
- Verified document structure and links with `python3 .project-standard/scripts/check.py` (`0 violation(s)`).
