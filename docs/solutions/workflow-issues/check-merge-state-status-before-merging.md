---
title: "Check mergeStateStatus right before merging after waiting for CI"
date: "2026-12-04"
category: "workflow-issues"
module: "github"
problem_type: "workflow_issue"
component: "development_workflow"
severity: "low"
applies_when:
  - "Merging a pull request after waiting for CI checks to finish while other PRs are landing on `rebuild`"
tags:
  - "github"
  - "merge"
  - "ci"
  - "conflicts"
---

# Check mergeStateStatus right before merging after waiting for CI

## Context

When several units land onto `rebuild` in parallel, the base branch can advance while a pull request is waiting for CI. Even if all checks on the PR's head commit turn green, the PR's merge state can flip to `DIRTY` (conflicting with the moved base) before the merge command runs.

## Guidance

Right before merging a pull request, query its current `mergeStateStatus` (and `mergeable` state) rather than assuming it is still clean from when CI started:

```sh
gh pr view <number> --json mergeStateStatus,mergeable,headRefOid
```

If `mergeStateStatus` is `DIRTY`, merge the current `origin/rebuild` into the PR branch, resolve conflicts, and let checks re-run before merging.

## Why this matters

Attempting to merge a `DIRTY` PR fails at the last step, and merging against a stale mental model of the base branch wastes a round trip when parallel PRs touch shared files such as `issues.md` or wire schemas.

## When to apply

- Immediately before merging any pull request into a moving base branch (`rebuild`).

## Examples

```sh
gh pr view 568 --json mergeStateStatus,mergeable
```

## Related

- `issues.md` ("Parallel pull requests conflict in `issues.md` because every entry is added at the top of its section").

## Evidence

- **Source:** Coordinator workflow during the rc.16 parallel landing round (2026-12-04).
- **Check:** Observed PRs becoming `DIRTY` while waiting for CI as sibling PRs merged into `rebuild`.
- **Observed outcome:** Checking `mergeStateStatus` immediately before merging catches base drift before attempting the merge.
- **Limits:** Process guidance for the merge step; GitHub still enforces conflict rejection server-side.
