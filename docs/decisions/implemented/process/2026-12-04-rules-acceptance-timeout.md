# Agent Note: Rules: the acceptance gate runs with `-timeout 30m`

Status: implemented

## Problem

The merge gate (`python3 .project-standard/scripts/gate.py --stage merge`) runs the acceptance suite through the `[acceptance]` command in `.project-standard/gates.toml`: `go test -tags acceptance -count=1 ./features/...`. That command has no `-timeout`, so Go's default of 10 minutes applies to the test binary. The full suite now takes about 14 minutes on the owner's Mac (845 PASS, 0 FAIL, 861 s with `-timeout 30m` at fb38b8035), so the gate always times out at 600 s and fails on a suite that passes. On 2026-12-04 this tripped the session's breaker. CI runs the same suite with `-timeout 30m` (`.github/workflows/backend.yml`, the acceptance jobs), so the local gate and CI disagree about whether the suite may finish.

This is a rules change (a command in `gates.toml`), recorded as one.

### Summary

1. Language and roots: unchanged.
2. Thresholds: unchanged.
3. Tiers: unchanged.
4. Modules: unchanged.
5. Dependency rules: unchanged.
6. Protected paths and directives: unchanged.
7. Expected debt: none created or removed. The same scenarios must pass; the suite is only allowed to finish.

## Decision

Approval: the owner approved the change in the coordinator session on 2026-12-04 (his words: "我批准改", then "我已让他给你回消息了，然后你来做吧"). It was applied to `.project-standard/` on 2026-12-04 by a subagent of the coordinator, on that explicit word, with `.claude/rules-apply/gate-acceptance-timeout.sh` (backup folder outside the repository; `check.py` and `tamper.py` run by the script). The project-standard session confirmed that `gates.toml` is SoloDawn's own rules file.

Proposed by: Claude (a Sonnet-model subagent), drafted on 2026-12-04 at the coordinator's request, from the failing gate run and the CI workflow, and tried first on a copy of `.project-standard/`. Not `user-directed` and not `user-approved`: the value is taken from CI.

Diff of `.project-standard/gates.toml` (the `[acceptance]` table):

```diff
-# godog suites run under go test behind the build tag "acceptance"; the web feature runs under vitest (@amiceli/vitest-cucumber).
-command = '{ [ ! -f go.mod ] || [ ! -d features ] || go test -tags acceptance -count=1 ./features/...; } && ...'
+# godog suites run under go test behind the build tag "acceptance"; the web feature runs under vitest (@amiceli/vitest-cucumber).
+# -timeout 30m matches CI (.github/workflows/backend.yml) and the gate runner's own 1800 s limit; Go's default of 10 minutes is shorter than the suite (about 14 minutes on a Mac), see docs/decisions/implemented/process/2026-12-04-rules-acceptance-timeout.md.
+command = '{ [ ! -f go.mod ] || [ ! -d features ] || go test -tags acceptance -count=1 -timeout 30m ./features/...; } && ...'
```

Other gate commands that were checked and left alone:

- `[stages] fast`, `go test -count=1 -covermode=count ... ./...` (unit tests): Go's default applies per package test binary. The same suites run in CI (with `-race`, which is slower) without `-timeout` inside a 25-minute job limit and pass. No evidence of a package near 10 minutes.
- `[stages] nightly` and `[mutation] command`: they run gremlins (per-mutant timeout from `--timeout-coefficient`) and Stryker; they do not call `go test` directly.
- the web half of `[acceptance]` (`npx vitest run features`): vitest has its own per-test timeouts.

## Alternatives considered

- **Leave the gate as it is.** It fails on every full run of a passing suite.
- **A value above 30m.** The gate runner stops a command at 1800 s (`common.run`); a larger `-timeout` would never be reached, and CI uses 30m.
- **Run a subset locally.** Weaker than CI: it would let a scenario pass the gate that CI then fails.
- **Add `-timeout` to every `go test` in `gates.toml`.** The unit-test command has no evidence of the problem; a rule change needs a reason.

## Consequences

- The local merge gate and CI use the same limit for the same suite. A hung suite is stopped by Go at 30 minutes; the gate runner's own limit is also 1800 s, so whichever comes first ends it.
- No check is loosened: the same scenarios run and must pass.

## Verification

Tried on a copy of `.project-standard/` under `SoloDawn-test`, twice; the first run applied the edits, the second changed nothing and said so. `check.py` and `tamper.py` run by the script report no finding about the package.
