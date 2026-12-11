---
title: "Extract inline closures out of if-initializer statements so Go coverprofile covers the condition for gremlins"
date: "2026-12-11"
category: "test-failures"
module: "tooling"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "gremlins reports NOT COVERED CONDITIONALS_NEGATION on the condition of an if statement whose initializer contains an inline func literal, even when both branches execute and go test -cover reports 100.0% statement coverage"
root_cause: "missing_tooling"
resolution_type: code_fix
severity: medium
applies_when:
  - "Writing or mutating a Go if statement whose initializer passes an inline func(...) { ... } literal on the same line as the condition"
tags:
  - "gremlins"
  - "mutation-testing"
  - "coverage"
  - "go"
---

# Extract inline closures out of if-initializer statements so Go coverprofile covers the condition for gremlins

## Problem

When a Go `if` statement puts an inline `func(...) { ... }` closure inside its initializer on the same line as the condition, `go test -coverprofile` stops the line's cover block at the closing `}` of the closure and starts the next block on the following line. Any operator in the `; <cond>` suffix (such as `err != nil`) falls outside every cover block, so `gremlins` reports `NOT COVERED` even when tests exercise both branches and `go test -cover` reports 100.0% statement coverage. `.project-standard/local/mutants.py` treats non-declaration, non-`case` `NOT COVERED` mutants as gate failures.

## Symptoms

- `gremlins unleash --diff ...` prints `NOT COVERED CONDITIONALS_NEGATION at internal/home/webpush.go:179:98` on `if err := l.cfg.Store.Write(func(tx *store.Tx) error { return wpushReadSubs(tx, loaded) }); err != nil {`.
- `go test -race -count=1 -cover ./internal/home/...` reports `coverage: 100.0% of statements`, and the test kills the hand-applied `err == nil` mutant.

## What did not work

- Adding `TestWebPushReloadSubsReportsStoreErrorAndKeepsLoadedSubs` to cover both the healthy and store-error branches of `wpushReloadSubs`. Both branches executed (`180.3,182.1 2 1` and `183.2,185.18 3 1`), yet `gremlins` still reported `NOT COVERED` at `internal/home/webpush.go:179:98`.

## Solution

Bind the closure to a local variable on the line preceding the `if` statement, matching `wpushLoad` in the same file:

```go
read := func(tx *store.Tx) error { return wpushReadSubs(tx, loaded) }
if err := l.cfg.Store.Write(read); err != nil {
	l.cfg.Report(err)
	return
}
```

## Why this works

On `go1.27.4 darwin/arm64`, inspecting `go test -coverprofile` for the single-line form in `wpushReloadSubs` showed:

- `webpush.go:178.2,179.55 2 1` (up to `{` of the inline closure)
- `webpush.go:179.57,179.91 1 1` (body of the inline closure, ending at `}`)
- `webpush.go:180.3,182.1 2 1` (the `if` body)

Columns 92 through 106 of line 179 (`}); err != nil {`) were not included in any cover block, so `gremlins` never saw column 98 as covered. When the closure is assigned on the preceding line (as in `wpushLoad`, `webpush.go:166-167`), `go test -coverprofile` emits `167.2,167.48 1 1` covering the entire `if` header through `{`, so `gremlins` runs the mutant and kills it.

## Prevention

- Avoid writing `if err := fn(func(...) { ... }); err != nil {` on one line in Go packages under the `gremlins` mutation gate; assign the closure on its own line before the `if`.
- When `gremlins` reports `NOT COVERED` on a line that `go test -cover` shows as covered, inspect the exact line/column ranges in `go test -coverprofile`.

## Related

- PR #603 (`slim/delete-group`, `internal/home/webpush.go`, `wpushReloadSubs`).
- `.project-standard/local/mutants.py` (rejects `NOT COVERED` outside package-level declarations and `case`/`default` lines).

## Evidence

- **Source:** PR #603 (`internal/home/webpush.go:164-186`) and diff `gremlins` run on `slim/no-review` (`62bac4297`, base `e3b087be8`).
- **Check:** Ran `go test -count=1 -coverprofile=<tmp> ./internal/home -run TestWebPushReloadSubsReportsStoreErrorAndKeepsLoadedSubs` before and after extracting `read := func(...)`, followed by `gremlins unleash`.
- **Observed outcome:** Before extraction, `coverprofile` omitted columns 92–106 of line 179 (`179.57,179.91 1 1` followed by `180.3,182.1 2 1`) and `gremlins` reported `NOT COVERED CONDITIONALS_NEGATION at internal/home/webpush.go:179:98`; after extraction, `coverprofile` covered the entire `if` header (`180.2,180.48 1 1`) and `gremlins` killed the mutant (`Not covered: 0`).
- **Limits:** Verified with `go1.27.4 darwin/arm64` and `gremlins` against `internal/home/webpush.go`.
