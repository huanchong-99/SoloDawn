---
title: "Pass the same -timeout in a local full-suite gate as CI uses"
date: "2026-12-04"
category: "workflow-issues"
module: "features"
problem_type: "workflow_issue"
component: "development_workflow"
severity: "medium"
applies_when:
  - "Writing or updating a local gate command that runs the full Go acceptance suite"
tags:
  - "timeout"
  - "acceptance-tests"
  - "gate"
  - "ci"
---

# Pass the same -timeout in a local full-suite gate as CI uses

## Context

`go test` defaults to `-timeout 10m`. As acceptance scenarios were added through rc.16, the full Go acceptance suite (`./features/...`) grew to about 14 minutes on a developer Mac. CI already passes a 30-minute timeout and stays green, while the local gate command omitted `-timeout` and failed at 10 minutes.

## Guidance

Whenever a gate command runs a whole Go test suite, pass the same `-timeout` flag that CI uses (for example `-timeout 30m` for `./features/...`) instead of relying on Go's 10-minute default.

## Why this matters

When the local gate has a tighter timeout than CI, the suite passes in CI but fails locally once total runtime crosses 10 minutes, turning a healthy suite into a false gate failure.

## When to apply

- When authoring or updating local gate commands for any full test suite whose CI job sets an explicit `-timeout`.

## Examples

```sh
go test -tags acceptance -count=1 -timeout 30m ./features/...
```

## Related

- `issues.md` ("Local gate runs the acceptance suite with Go's default 10-minute timeout").

## Evidence

- **Source:** Coordinator observation during rc.16 (2026-12-04): the full acceptance suite took ~14 minutes on a developer Mac and hit Go's 10-minute default in the local gate while CI ran with 30 minutes.
- **Check:** Compared the local gate command against the CI acceptance job timeout.
- **Observed outcome:** Recorded in `issues.md` so the `[acceptance]` command in `gates.toml` can be aligned with CI's `30m` timeout.
- **Limits:** Applies to Go test suites run through `go test`.
