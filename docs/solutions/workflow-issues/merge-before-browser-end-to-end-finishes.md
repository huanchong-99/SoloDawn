---
title: "Wait for the browser end-to-end tests before merging; search web/e2e/ before changing a text or a button's target"
date: "2026-12-04"
category: "workflow-issues"
module: "web/e2e"
problem_type: "workflow_issue"
component: "development_workflow"
severity: "medium"
applies_when:
  - "A pull request changes a text, a button's label or where a button leads"
  - "A pull request is about to be merged while `Browser end-to-end` jobs are pending or failed"
tags:
  - "e2e"
  - "ci"
  - "merge"
  - "texts"
---

# Wait for the browser end-to-end tests before merging; search web/e2e/ before changing a text or a button's target

## Context

PR #554 changed what a second browser sees when it joins a computer that is already set up: it is
taken back ("Reconnected: your groups and AIs are all here") and its done button leads to the group
list, not to the computers page of a first setup. It was merged into the preview branch while its
`Chrome 137 end-to-end`, `Edge 137 end-to-end` and `Firefox 136 end-to-end` jobs had failed. The
end-to-end helper `pairSecondBrowser` (`web/e2e/m2.spec.ts`) still expected the first-setup page,
and was fixed afterwards in PR #555 (commit "e2e follows the "+ Add" hint and a second browser's
rejoin"). The same commit changed the create dialog's 3-AI hint, and with it the line of
`web/e2e/three-ais.spec.ts` that pins the old text ("Add AI").

## Guidance

1. Before changing a text, a label or a button's target, search `web/e2e/` (and `web/features/`)
   for the old words and selectors, and update the specs in the same pull request.
2. Do not merge while a `Browser end-to-end` job of the pull request is pending or failed. Unit
   tests and `pnpm check` do not run the real-browser specs.

## Why this matters

A merged failure breaks every later pull request on the branch until someone fixes specs that the
change's author knew best.

## When to apply

- Every pull request that changes a user-visible text or a navigation target.

## Examples

```sh
rg -n "Add AI|finishOnboarding" web/e2e web/features
```

## Related

- [Linux-gated pull requests and uncurtailed rebuild runs](../../decisions/implemented/process/2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md): which browser jobs run on a pull request.

## Evidence

- **Source:** the checks of PR #554 (three browser end-to-end jobs failed) and the fix in PR #555
  to `web/e2e/m2.spec.ts` and `web/e2e/three-ais.spec.ts`.
- **Check:** read the diff of that commit.
- **Observed outcome:** the helper now waits for `.rejoined` and the group list; the 3-AI spec
  expects the new "+ Add" hint.
- **Limits:** the failed job logs of PR #554 were not reread for this lesson.
