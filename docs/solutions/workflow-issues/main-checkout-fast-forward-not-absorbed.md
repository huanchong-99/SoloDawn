---
title: "Moving a checked-out branch without merge or pull --ff-only prevents .project-standard from absorbing later fast-forwards"
date: "2026-12-03"
category: "workflow-issues"
module: "development"
problem_type: workflow_issue
component: "development_workflow"
severity: medium
applies_when:
  - "Advancing a checked-out mainline branch (such as main) in a checkout with an active .project-standard session"
  - "The Stop hook or gate.py measures hundreds of upstream files that the current session did not edit"
tags:
  - "git"
  - "reflog"
  - "fast-forward"
  - "project-standard"
  - "stop-hook"
---

# Moving a checked-out branch without merge or pull --ff-only prevents .project-standard from absorbing later fast-forwards

## Context

In `.project-standard` 1.6, a long-lived session on the main checkout (such as a coordinator session on `rebuild`) relies on `absorb_fast_forward` in `.project-standard/scripts/changes.py` (lines 17 and 27–60) to fold fast-forwarded upstream commits into the session's `base_commit` and snapshot so upstream changes are not measured as the session's own edits. On 2026-12-03, the checked-out `rebuild` branch (the mainline branch was named `rebuild` until 2026-12-14; it is `main` now) was moved by ref updates that did not leave a matching `pull` or `merge` fast-forward reflog subject; as a result, a later fast-forward merge was not absorbed and the `Stop` hook's merge stage measured 236 upstream files as the session's own changes.

## Guidance

Advance a checked-out branch in any checkout with an active `.project-standard` session **only** with:

```sh
git fetch origin main
git merge --ff-only origin/main
```

or:

```sh
git pull --ff-only
```

Do **not** move the checked-out branch with `git update-ref`, `git reset --hard`, or `git fetch -u origin main:main` (plain `git fetch origin main:main` is refused by Git while `main` is checked out, and `-u` writes a `fetch` reflog subject that does not match).

## Why this matters

`absorb_fast_forward` (`.project-standard/scripts/changes.py:27-60`) updates `state["base_commit"]` and the session snapshot only when `HEAD` is an ancestor of `@{upstream}` and **every** `HEAD` move in `git reflog --format="%H %gs" HEAD` since the oldest reflog entry pointing at `base_commit` (`reversed(log[:at[-1]])`, lines 45–53) has a `%gs` subject matching `FAST_FORWARD = re.compile(r"(?:pull|merge)\b[^:]*: Fast-forward")` in full (`FAST_FORWARD.fullmatch(why)`):

- `git merge --ff-only origin/main` writes `merge origin/main: Fast-forward`, which matches.
- `git update-ref refs/heads/main <sha>` writes an empty `%gs` subject; `git reset --hard origin/main` writes `reset: moving to origin/main`; `git fetch -u origin main:main` writes a `fetch ...` subject. None of these matches `FAST_FORWARD.fullmatch`.
- Once a single non-matching `HEAD` move enters the reflog after `base_commit`, `absorb_fast_forward` returns early without advancing `state["base_commit"]`. Because every later invocation rescans from `at[-1]` (the oldest entry at that unchanged `base_commit`), **every subsequent fast-forward is blocked from being absorbed for the rest of the session**, even if later updates use `git merge --ff-only` or `git pull --ff-only`.

## When to apply

- Whenever updating the checked-out `main` branch in a checkout managed by `.project-standard`.
- When diagnosing why the `Stop` hook, `gate.py`, or `finish.py` suddenly reports hundreds of upstream files as changed in a session that edited none of them.

## Examples

Reflog subjects that `absorb_fast_forward` accepts versus rejects:

```text
# Accepted (matches FAST_FORWARD.fullmatch):
a855365... merge origin/main: Fast-forward

# Rejected (stops absorption for this move and every later fast-forward since base_commit):
00252c0...                                      # git update-ref refs/heads/main <sha> (empty %gs)
c36377d... reset: moving to origin/main      # git reset --hard origin/main
```

## Related

- [Rules: a fast-forward of HEAD to the remote mainline is an outside change](../../decisions/implemented/process/2026-11-27-rules-ff-absorb.md): rationale and reflog-scan invariants of `absorb_fast_forward`.
- [Rules: the mutation verdict helper moves to `.project-standard/local/`](../../decisions/implemented/process/2026-12-03-rules-mutants-local.md): notes `.project-standard` 1.6 shipping `changes.py` using `@{upstream}`.

## Evidence

- **Source:** `.project-standard/scripts/changes.py` (`FAST_FORWARD` at line 17, `absorb_fast_forward` at lines 27–60) and the main checkout's `HEAD` reflog on 2026-12-03 (`a94bf4133` → `2d6db8119` → `e8d0686a3` → `a94bf4133` → `e8d0686a3`).
- **Check:** Read `.project-standard/scripts/changes.py:17, 27-60`; inspected `git reflog --format="%H %gs" HEAD` on a temporary repository after `git merge --ff-only`, `git update-ref refs/heads/rebuild`, `git reset --hard`, and `git fetch origin rebuild:rebuild`; inspected the main checkout's `HEAD` reflog and counted `git diff --name-only --no-renames a94bf4133 e8d0686a3`.
- **Observed outcome:** In the temporary repository, `git merge --ff-only` recorded `merge origin/rebuild: Fast-forward`, `git update-ref refs/heads/rebuild` recorded an empty `%gs` subject, `git reset --hard` recorded `reset: moving to origin/rebuild`, and `git fetch origin rebuild:rebuild` refused to update a checked-out branch. On the main checkout on 2026-12-03, three empty-subject `HEAD` reflog moves (`03:27`, `04:22`, `04:49`) sat between base `a94bf4133` and the `04:52` `merge origin/rebuild: Fast-forward` to `e8d0686a3`, leaving `236` upstream files (`a94bf4133..e8d0686a3`) unabsorbed and measured by the `Stop` hook's merge stage.
- **Limits:** Applies to `.project-standard` 1.6's `.project-standard/scripts/changes.py`; if a later version treats non-commit `HEAD` moves as outside arrivals, this reflog requirement will change. `absorb_fast_forward` also declines to absorb when the branch has no `@{upstream}`, when `HEAD` is not an ancestor of `@{upstream}`, or when `base_commit` is no longer present in `HEAD`'s reflog.
