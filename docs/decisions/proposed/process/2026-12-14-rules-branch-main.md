# Agent Note: Rules: the mutation command compares with `origin/main`

Status: proposed

## Problem

The `[mutation] command` of `.project-standard/gates.toml` starts with `b=$(git merge-base HEAD rebuild)`: the Go and web mutation runs measure what the task branch changed since its merge-base with the integration branch. The integration branch was renamed from `rebuild` to `main` on 2026-12-14 (see [the integration branch is named `main`](../../implemented/process/2026-12-14-integration-branch-named-main.md)). `rebuild` is a local branch of the main checkout only; once GitHub has renamed the branch and the checkout follows, `git merge-base HEAD rebuild` fails with `unknown revision` and the merge gate cannot pass. The comment above the command (`[mutation]`) also names `rebuild`.

Naming the local branch `main` instead would be wrong in every checkout that still has the old product line as its local `main` (the main checkout has one, 473c66b9e): the merge-base would be a commit from before the rebuild and the mutation run would treat the whole rebuild as changed.

### Summary

1. Language and roots: unchanged.
2. Thresholds: unchanged.
3. Tiers: unchanged.
4. Modules: unchanged.
5. Dependency rules: unchanged.
6. Protected paths and directives: unchanged. `gates.toml` changes in two places (one comment, one command), and the owner applies it with `.claude/apply-gates-main.sh`; the script also appends the record to the `Rules approved on` row of `PROJECT.md`. No package script and `manifest.json` change.
7. Expected debt: none created or removed. The same mutants are run against the same range; only the name of the revision changes.

## Proposal

Originated by the coordinator on 2026-12-14, after the owner decided that the repository keeps one branch named `main`; drafted by an agent. The owner approves by running the script; nothing is applied before that. Not `user-directed` and not `user-approved`: the choice of `origin/main` over a local `main` is the agent's own.

Two exact-text edits of `.project-standard/gates.toml`:

```diff
-# its merge-base with rebuild (every pull request targets rebuild). Exit code is the verdict. Go: gremlins 0.6.0 ignores
+# its merge-base with origin/main (every pull request targets main). Exit code is the verdict. Go: gremlins 0.6.0 ignores
...
-command = 'b=$(git merge-base HEAD rebuild) && python3 .project-standard/scripts/mutation.py --engine gremlins && f=$(git diff ...
+command = 'b=$(git merge-base HEAD origin/main) && python3 .project-standard/scripts/mutation.py --engine gremlins && f=$(git diff ...
```

(the rest of the command line is unchanged). Not edited: line 1 (`SoloDawn (rebuild)` is the project's name), and every `.project-standard/` script, none of which names a branch.

`.claude/apply-gates-main.sh` (kept outside the repository, like earlier rules scripts) makes these edits and one entry in `PROJECT.md`, refuses when its targets are not what it expects, writes the backup of `gates.toml` before changing it, prints the diff, runs `check.py` and `tamper.py`, and is safe to run twice.

## Alternatives considered

- **`git merge-base HEAD main` (the literal rename).** Rejected: the result depends on a local branch. A checkout that kept its old local `main` measures from the wrong commit; a checkout whose local `main` is not updated measures from an old commit. `origin/main` is what every checkout fetches.
- **`git merge-base HEAD @{upstream}`.** Rejected: a unit branch's upstream is its own remote branch, not the integration branch.
- **Leave `gates.toml` and keep a local branch named `rebuild`.** Rejected: it keeps a name that no longer exists anywhere else alive in every checkout, and a stale local `rebuild` has the same wrong-merge-base problem as a stale local `main`.
- **`gate.py --since origin/main` instead of the merge-base in the command.** The change-scoped gates already take it; the mutation command reads the merge-base itself for its web half. Changing the command's structure is a larger rules change than this rename needs.

## Acceptance criteria

- `grep -n 'merge-base HEAD' .project-standard/gates.toml` prints `origin/main` and no `rebuild`; the TOML parses with the package reader and `check.py` reports no violation.
- `python3 .project-standard/scripts/tamper.py` reports no `manifest:` or `hooks:` finding after the script ran. Findings about the working tree (`gates.toml changed on branch ...`, a session whose snapshot predates the edit) come from the edit itself and clear when a session starts afterwards or the task is finished.
- On a unit branch, `b=$(git merge-base HEAD origin/main)` returns a commit that is an ancestor of `origin/main`'s head and the first commit of the unit.
- After the script ran, this record moves to `docs/decisions/implemented/process/` with `Status: implemented` and the sections that lifecycle requires.

## Risks

- The command now needs the remote-tracking ref `origin/main`. A checkout without the remote (a copy that was never connected to GitHub) cannot compute the merge-base and fails at the first command, visibly; it needs its own rules file.
- Between the rename and the owner running the script, the merge gate fails in every checkout whose local `rebuild` is gone. The script should be run before the first unit gate after the rename.
- A stale `origin/main` (no `git fetch` for days) gives an older merge-base: more files are mutated, never fewer.
