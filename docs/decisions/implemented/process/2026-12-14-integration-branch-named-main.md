# Agent Note: The integration branch is named `main` (renamed from `rebuild`)

Status: implemented

## Problem

Until 2026-12-14 the repository had two long-lived branches. `main` held the product line that came before the rebuild and had not moved for a long time; `rebuild` held all current work, every pull request targeted it, every CI workflow ran on pushes to it and the release procedure verified commits on it. The default branch of the repository was `main`, so the GitHub page, `git clone` and any tool that asks for the default branch showed the old line, not the project.

### Summary

1. Code, tests and dependencies: unchanged.
2. Workflows: the six workflows that run on a push, the shared change filter and the release workflow name `main` where they named `rebuild`.
3. Release verification: `.github/scripts/verified.sh` reads the runs of branch `main`.
4. Documents: the release cookbook, four lessons, `web/README.md` and three present-tense lines of `issues.md` name `main`.
5. Code rules: the mutation command of `.project-standard/gates.toml` compares with the merge-base with `origin/main`; that file is protected and changed through [the rules record](2026-12-14-rules-branch-main.md).
6. Not changed: historical records (decision records, observations in lessons and in `issues.md`, task records, `planning/`), and the demo group named `rebuild` in `web/features/demo.ts`, which is a group id and not a branch.

## Decision

Git keeps one branch, `main`, with the content `rebuild` had; the other branches are gone. The owner decided this on 2026-12-14. The renaming itself was done with GitHub's branch rename, which also retargets open pull requests and redirects links to the old branch name; this record covers the repository content that named the branch.

Every place that used `rebuild` as the name of a git branch now uses `main`:

- `.github/workflows/apple-webkit.yml`, `backend.yml`, `browser-vectors.yml`, `e2e.yml`, `macos-app.yml` and `service-smoke.yml`: the `push` trigger is `branches: [main]` and the comments about runs on that branch say `main`. A pull request run is still cancelled by a newer push; a run on `main` is still never cancelled (see [Linux-gated pull requests and uncurtailed runs of the mainline](2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md)).
- `.github/workflows/changes.yml` and `release.yml`: comments only.
- `.github/scripts/verified.sh`: the default commit is the head of `main` and the run query uses `branch=main`.
- [`docs/cookbook/release.md`](../../../cookbook/release.md): every step and command of the release procedure.
- Lessons under `docs/solutions/`: the commands and the conditions in `applies_when` (`origin/main`, `git fetch origin main`). Their dated observations (a run, a commit, a line number "on `rebuild`") are history and keep the name the branch had then.
- `web/README.md` and `issues.md`: the lines that state what runs "on every push" today.

Decision records and observations that say `rebuild` describe a branch that existed under that name; they are not rewritten, because an implemented record keeps its historical choice. Read `rebuild` in them as `main`.

Origin: the owner's decision; this record and the edits were written by an agent on the owner's request.

## Alternatives considered

The owner's instruction named the end state (one branch, `main`, with the content of `rebuild`); no other arrangement was recorded as considered, and none is invented here.

- **Keep the name `rebuild` in files and only rename on GitHub.** Every workflow trigger would then name a branch that no longer exists and no push would start a workflow. Not possible.
- **Rewrite the historical records too.** Rejected: a record of what happened on `rebuild` on 2026-12-03 stays true under that name, and the decision rules forbid editing an implemented record into a different decision.

## Consequences

- Workflow runs of commits made before the rename are recorded under the branch `rebuild`. `verified.sh` asks for runs of `main`, so it answers `missing` for such a commit; a release is cut from a commit pushed to `main` after the rename (see the cookbook).
- Local checkouts follow the rename: `git branch -m rebuild main`, `git fetch origin`, `git branch -u origin/main main`. A local branch named `main` that predates the rename points at the old product line and must be removed first.
- The mutation gate compares with `origin/main`, which does not depend on what a local branch named `main` points at. The rules file of each checkout changes only when its owner applies the rules change; the main checkout's was applied on 2026-12-14, and another checkout's mutation command names a branch that no longer exists until its owner applies it.
- A link to a file at the old branch name redirects on GitHub; a link to a commit does not change.

## Verification

- `git grep -n -w rebuild` outside `planning/`, `docs/tasks/` and the historical records listed above shows only history, the project's own name ("the rebuild"), the group id in `web/features/demo.ts`, the English verb in READMEs and source comments, and the file names that contain `rebuild`.
- Every workflow file parses as YAML, and `python3 .project-standard/scripts/check.py` reports no violation.

## Related

- [Rules: the mutation command compares with `origin/main`](2026-12-14-rules-branch-main.md)
- [Build releases only from verified commits](2026-12-03-release-only-verified-commits.md)
