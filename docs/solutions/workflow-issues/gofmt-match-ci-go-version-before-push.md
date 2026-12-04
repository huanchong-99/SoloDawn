---
title: "Run gofmt -l . with CI's Go minor version right before every push"
date: "2026-12-04"
category: "workflow-issues"
module: "go"
problem_type: "workflow_issue"
component: "development_workflow"
severity: "low"
applies_when:
  - "Formatting Go files before pushing a pull request to SoloDawn"
tags:
  - "go"
  - "gofmt"
  - "ci"
---

# Run gofmt -l . with CI's Go minor version right before every push

## Context

`gofmt` output can differ across Go minor versions. In particular, Go 1.27 changed indentation of multi-value `return StructA{...}, StructB{...}` expressions compared to Go 1.26 (removing the extra inner tab). Running `gofmt -l .` with an older local Go toolchain (1.26.x) prints nothing locally, yet CI's `gofmt -l cmd internal features` step on Go 1.27.x fails.

## Guidance

1. Use the same Go minor version that `.github/workflows/backend.yml` declares (`go-version: '1.27.x'`).
2. Run `gofmt -l .` over the whole repository right before every push, not only on the files you think you touched, and fix any listed file with `gofmt -w`.

## Why this matters

A single formatting mismatch in a test file fails the CI `test` job even when all tests pass, costing an extra push and review/CI cycle.

## When to apply

- Immediately before pushing any Go change to a pull request.

## Examples

```sh
go version            # verify it matches .github/workflows/backend.yml (1.27.x)
gofmt -l .            # must print nothing
```

## Evidence

- **Source:** PR #580 (`rc16/n-push`), 2026-12-04.
- **Check:** Local `go1.26.2`'s `gofmt -l .` printed nothing on `internal/node/acct_test.go`, while `go1.27.4`'s `gofmt -d internal/node/acct_test.go` reported an indentation diff on a multi-value `return proto.PushSubscription{...}, proto.VAPIDKeys{...}` literal.
- **Observed outcome:** Reformatting with `go1.27.4` `gofmt -w` left `gofmt -l .` and `gofmt -l cmd internal features` empty.
- **Limits:** Applies whenever local Go and CI Go differ in minor version.
