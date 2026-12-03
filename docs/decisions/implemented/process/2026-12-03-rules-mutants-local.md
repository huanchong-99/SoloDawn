# Agent Note: Rules: the mutation verdict helper moves to `.project-standard/local/`

Status: implemented

## Problem

The package upgrade from 1.5.1 to 1.6 changes what `.project-standard/scripts/` may hold. In 1.5.1 SoloDawn keeps one file there that the package does not ship: `mutants.py`, the verdict filter that the Go mutation commands pipe gremlins' output through (it drops NOT COVERED mutants on package-level const and var lines and on case lines, and the listed equivalent mutants; see `docs/decisions/implemented/process/2026-11-23-rules-gremlins-declarations.md`). Version 1.6 lists exactly 59 package files in `manifest.json`, `scripts/mutants.py` is not one of them, and the 1.6 tamper gate reports every file in the package folder that the manifest does not list as `unexpected file in the package`. The upgrade procedure ("Upgrade an installed package" in `workflows/adopt.md`, 1.6) says where a project's own gate helper goes instead: `.project-standard/local/`, which the upgrade never touches and the tamper gate treats like `gates.toml` (a change needs a rules branch and a proposal), together with the command in `gates.toml` that calls it.

Two commands in `gates.toml` call the helper by path, so they have to change in the same step, or the harden stage and the mutation gate would fail on a missing file after the upgrade. This is a rules change, recorded as one.

### Summary

1. Language and roots: unchanged.
2. Thresholds: unchanged.
3. Tiers: unchanged.
4. Modules: unchanged.
5. Dependency rules: unchanged.
6. Protected paths and directives: unchanged. The one change to `gates.toml` is the path of the mutation verdict helper, in the three lines that name it (below). The helper itself moves, byte for byte, from `.project-standard/scripts/mutants.py` to `.project-standard/local/mutants.py`; its behaviour is the same.
7. Expected debt: none created or removed. The mutation verdict is the same before and after (the same file, called from another path).

## Decision

Approval: approved by the owner and applied to `.project-standard/` on 2026-12-03 by the coordinator's subagent at the owner's explicit instruction, which ran `.claude/rules-apply/upgrade-ps-1.6.sh --no-merge` (a backup folder outside the repository); the tamper check passed after applying.

Applied on 2026-12-03 by the coordinator's subagent at the owner's instruction ("你直接自己处理"), not by the owner in person; the owner confirmed this override the same morning.

Proposed by: Claude (a Sonnet-model subagent), drafted on 2026-12-03 at the coordinator's request, from the package maintainer's upgrade steps, and tried first on a full copy of the project. The owner approves or rejects; nothing was applied before that. Not `user-directed` and not `user-approved`: the choice is the maintainer's procedure, adopted as the agent's proposal.

The three lines of `.project-standard/gates.toml` that name `.project-standard/scripts/mutants.py` (found by `grep -n mutants.py`; the package maintainer's note said one reference, there are three, because the harden stage under `[stages]` carries the same Go command as `[mutation]`). Each changes only by that path:

- line 129, the Go mutation command in `[stages]` (the harden stage): `... | python3 .project-standard/scripts/mutants.py; }; }',` becomes `... | python3 .project-standard/local/mutants.py; }; }',`;
- line 147, the comment above `[mutation]`: `... are dropped by .project-standard/scripts/mutants.py (see ...` becomes `... are dropped by .project-standard/local/mutants.py (see ...`;
- line 151, the `[mutation]` `command`: `... | python3 .project-standard/scripts/mutants.py; }; }; } && f=$(git diff ...` becomes `... | python3 .project-standard/local/mutants.py; }; }; } && f=$(git diff ...`.

Nothing else in `gates.toml` changes. The same package upgrade also replaces `PROJECT.md`'s `Package version` (1.5.1 to 1.6), adds the `Legacy history` row, and appends this record to the `Rules approved on` row; those are the upgrade's own bookkeeping and not rules.

## Alternatives considered

- **Leave `mutants.py` in `scripts/`.** The 1.6 tamper gate would report it as an unexpected package file on every run, and the upgrade script removes package files the new manifest no longer lists, so the helper would be deleted by the next upgrade.
- **Add it to the manifest by hand.** The manifest is the package's own list and every upgrade replaces it; a hand-added line was the 1.5.1 workaround (the 11-23 record) and is exactly what 1.6 removes.
- **Inline the filter into the gremlins commands.** The filter is about 60 lines of Python with a table of equivalent mutants; inside a TOML string it could not be read or tested.
- **Rewrite it as a package feature.** Out of scope: the package maintainer chose `local/` for project-owned helpers.

## Consequences

- The helper is the project's own file from now on: a package upgrade neither updates nor removes it, and a change to it (like a new entry in its `EQUIVALENT` table) is a rules change on a rules branch with a proposal, as for `gates.toml`.
- The 1.6 package ships its own versions of `changes.py` and `dup.py`, which replace the 1.5.1 copies patched under `2026-11-27-rules-ff-absorb.md` and `2026-11-27-rules-dup-go-imports.md`. 1.6 carries both behaviours: the dup gate ignores Go package clauses and import declarations, and a fast-forward of HEAD to the checked-out branch's upstream joins the task base (the patched 1.5.1 script named `origin/rebuild`; 1.6 uses the branch's upstream, so the same sessions are covered and others on other upstreams too).
- `scripts/` now holds exactly the 22 files of the 1.6 manifest (`recall.py` added, `mutants.py` gone); `install.py --worktree <path>` copies the package, `local/` included, into a git worktree; the rsync recipe for worktrees is not needed any more.

## Verification

Tried on a full copy of the project (`SoloDawn-test/ps16-trial`), twice, with `upgrade-ps-1.6.sh --root <the copy>`; the first run applied the upgrade, the second changed nothing and said so (a hash of the package and of the host files before and after was identical).

- `check.py`: `0 violation(s); baseline_approved=true`. `tamper.py`: `pass: 0 finding(s)`; no `manifest:` finding and no `unexpected file` finding.
- The script's own assertions, all passing on both runs: `scripts/` holds exactly the files the 1.6 manifest lists; `local/mutants.py` exists and is byte-identical to the old helper; `gates.toml` differs from the backup on exactly the three lines (129, 147, 151), each only by the path; `state/` and `PROJECT.md` survived (Package version 1.6, the Legacy history row present, nothing else changed); `.gitignore` has the same sha256 before and after `install.py`.
- `state/index.md` last line: `236 documents indexed; 89 are scored at a prompt.`; the section `Legacy history (indexed, not recalled)` lists 18 files under the twelve declared history paths.
- `decide.py --probe`: the decision service answers.
