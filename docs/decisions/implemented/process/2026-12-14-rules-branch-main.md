# Agent Note: Rules: the mutation command compares with `origin/main`

Status: implemented

## Problem

The `[mutation] command` of `.project-standard/gates.toml` starts with `b=$(git merge-base HEAD rebuild)`: the Go and web mutation runs measure what the task branch changed since its merge-base with the integration branch. The integration branch was renamed from `rebuild` to `main` on 2026-12-14 (see [the integration branch is named `main`](../../implemented/process/2026-12-14-integration-branch-named-main.md)). `rebuild` was a local branch of the main checkout only; once GitHub renamed the branch and the checkout followed, `git merge-base HEAD rebuild` would have failed with `unknown revision` and the merge gate cannot pass. The comment above the command (`[mutation]`) also named `rebuild`.

Naming the local branch `main` instead would have been wrong in every checkout that still has the old product line as its local `main` (the main checkout had one, 473c66b9e): the merge-base would be a commit from before the rebuild and the mutation run would treat the whole rebuild as changed.

### Summary

1. Language and roots: unchanged.
2. Thresholds: unchanged.
3. Tiers: unchanged.
4. Modules: unchanged.
5. Dependency rules: unchanged.
6. Protected paths and directives: unchanged. `gates.toml` changed in two places (one comment, one command); the owner applied it with `.claude/apply-gates-main.sh`, which also appended the record to the `Rules approved on` row of `PROJECT.md`. No package script and `manifest.json` change.
7. Expected debt: none created or removed. The same mutants are run against the same range; only the name of the revision changed.

## Decision

Originated by the coordinator on 2026-12-14, after the owner decided that the repository keeps one branch named `main`; drafted by an agent. The owner approved by running the script, which he did on 2026-12-14 (the `Rules approved on` row of `PROJECT.md` records the change as made by the owner). Not `user-directed` and not `user-approved`: the choice of `origin/main` over a local `main` is the agent's own.

`.project-standard/gates.toml` now compares with `origin/main`: the comment above `[mutation]` (line 135) says "its merge-base with origin/main (every pull request targets main)" and the command (line 156) starts with `b=$(git merge-base HEAD origin/main)`. These two exact-text edits were made:

```diff
-# its merge-base with rebuild (every pull request targets rebuild). Exit code is the verdict. Go: gremlins 0.6.0 ignores
+# its merge-base with origin/main (every pull request targets main). Exit code is the verdict. Go: gremlins 0.6.0 ignores
...
-command = 'b=$(git merge-base HEAD rebuild) && python3 .project-standard/scripts/mutation.py --engine gremlins && f=$(git diff ...
+command = 'b=$(git merge-base HEAD origin/main) && python3 .project-standard/scripts/mutation.py --engine gremlins && f=$(git diff ...
```

(the rest of the command line is unchanged). Not edited: line 1 (`SoloDawn (rebuild)` is the project's name), and every `.project-standard/` script, none of which names a branch.

`.claude/apply-gates-main.sh` (kept outside the repository, like earlier rules scripts) made these edits and one entry in `PROJECT.md`; it refuses when its targets are not what it expects, writes a backup of `gates.toml` before changing it, runs `check.py` and `tamper.py`, and is safe to run twice.

This is the rules half of [the integration branch is named `main`](2026-12-14-integration-branch-named-main.md), which owns the rename itself and every other file that named the branch; this record is not repeated there.

## Alternatives considered

- **`git merge-base HEAD main` (the literal rename).** Rejected: the result depends on a local branch. A checkout that kept its old local `main` measures from the wrong commit; a checkout whose local `main` is not updated measures from an old commit. `origin/main` is what every checkout fetches.
- **`git merge-base HEAD @{upstream}`.** Rejected: a unit branch's upstream is its own remote branch, not the integration branch.
- **Leave `gates.toml` and keep a local branch named `rebuild`.** Rejected: it keeps a name that no longer exists anywhere else alive in every checkout, and a stale local `rebuild` has the same wrong-merge-base problem as a stale local `main`.
- **`gate.py --since origin/main` instead of the merge-base in the command.** The change-scoped gates already take it; the mutation command reads the merge-base itself for its web half. Changing the command's structure is a larger rules change than this rename needs.

## Consequences

- The mutation command needs the remote-tracking ref `origin/main`. A checkout without the remote (a copy that was never connected to GitHub) cannot compute the merge-base and fails at the first command, visibly; it needs its own rules file.
- A stale `origin/main` (no `git fetch` for days) gives an older merge-base: more files are mutated, never fewer.
- Until the owner ran the script, the merge gate failed in every checkout whose local `rebuild` was gone; that window is closed on the main checkout.
- Line 1 of `gates.toml` still reads `SoloDawn (rebuild)`: it is the project's name, not a branch.

## Verification

Checked on 2026-12-16 against `main` at `11eb54609`:

- `grep -n 'merge-base HEAD' .project-standard/gates.toml` shows `origin/main` at line 156 and no `rebuild` on that line; `grep -n rebuild` finds only the name on line 1.
- In a unit worktree cut from `origin/main`, `git merge-base HEAD origin/main` returns the head of `origin/main`, the fork point of the unit.
- `python3 .project-standard/scripts/check.py` reports no violation (see the pull request that moved this record).
- Not re-run for this record: `tamper.py`, whose result belongs to the session in which the script ran, and a mutation run end to end on a branch with changes.

## Related

- [The integration branch is named `main`](2026-12-14-integration-branch-named-main.md)
