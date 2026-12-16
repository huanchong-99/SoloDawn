---
description: "Verify a commit on main, tag it, watch the Release workflow, verify the built artifacts and publish a GitHub release or pre-release."
kind: tutorial
---
# Publish a release or release candidate

## Summary

A SoloDawn release is built only from a commit on `main` where every required workflow finished its newest run with success. Both the person publishing and the [Release workflow](../../.github/workflows/release.yml) check that fact with the same read-only script, [`.github/scripts/verified.sh`](../../.github/scripts/verified.sh). This guide walks through verifying a commit, tagging it, watching the build, checking the six artifacts and `SHA256SUMS`, and publishing the GitHub release or pre-release.

## Prerequisites

- `git`, the GitHub CLI (`gh`) signed in with permission to push tags and create releases, `jq`, and `shasum` (or `sha256sum`).
- A local checkout with `origin/main` fetched (`git fetch origin main`).
- The target commit on `main` (normally the head of `main`) and the tag name (`vMAJOR.MINOR.PATCH` for a release, or `vMAJOR.MINOR.PATCH-rc.N` for a release candidate, with no leading zeros).

## Steps

### 1. Confirm the commit and tag

Confirm the exact commit SHA to release (normally `git rev-parse origin/main`) and the release tag before touching git or GitHub. Keep `rc` builds at least several hours apart; never several within minutes. Choose a new tag number — never delete, move, force-push, or re-push a tag (if an earlier tag's `Release` run never started, wait, and if truly stuck leave that tag untouched and cut a new `rc` number later).

For the final **v3.0.0** only, the commit must also be without the rendezvous answer that names no server: first merge a change that removes `SignOldChallenge`, `VerifyOldChallenge`, every use of them, and the words about the old form in the [contract](../../planning/contracts/rendezvous.md) (section 2.1). The server keeps sending `named`: the release candidates after v3.0.0-rc.16 look for it. The release notes say that computers up to v3.0.0-rc.16 can no longer sign in to an updated rendezvous and must be updated. Why: [decision](../decisions/implemented/bug-fix/2026-12-16-rendezvous-answer-names-the-server.md). Delete this paragraph in that change.

### 2. Verify the commit on `main`

Run the verification script against the target commit. The script queries workflow runs on branch `main` only (`push`, rerun, and `--ref main` dispatch); passing on a pull request with the same tree does not count as verified on `main`:

```sh
sh .github/scripts/verified.sh <commit>
```

The command must print `verified` and exit `0` before you create a tag. Handle any other verdict as follows:

- `running` (exit `2`): wait for the in-progress runs to finish:

  ```sh
  sh .github/scripts/verified.sh --wait <commit>
  ```

  Run `--wait` directly instead of wrapping `verified.sh` or `gh run` queries in a loop that only exits on `success`: every wait must exit on `success`, `failure`, or `cancellation`, because a completed cancelled or failed run never turns green on its own.

- `not run` (exit `2`): only while `<commit>` is still the newest commit on `main` (`origin/main` head) and no merge is in flight, run the `gh run rerun` commands printed by the script, then run `sh .github/scripts/verified.sh --wait <commit>`. Repeat at most once an hour. Rerunning an older commit enters the same `main` concurrency group and displaces the newest commit's waiting run; if `main` has moved on, verify the new head or tag an earlier verified commit instead. Do not tag an unverified commit.
- `FAILED` (exit `1`): stop and report the failing workflow and job. Do not rerun and do not tag.
- To release the newest commit that is already verified instead of waiting:

  ```sh
  for c in $(git rev-list -n 20 origin/main); do
    sh .github/scripts/verified.sh "$c" >/dev/null 2>&1 && { echo "$c"; break; }
  done
  ```

### 3. Create and push the annotated tag

Once `verified.sh` prints `verified`, create an annotated tag on that commit and push it (keep `rc` builds at least several hours apart; never several within minutes):

```sh
git tag -a <tag> <commit> -m "<tag>"
git push origin <tag>
```

Never delete, move, force-push, or re-push a tag after creating or pushing it. If the `Release` run does not start, wait rather than re-pushing; if truly stuck, leave that tag untouched and cut a new `rc` number later.

### 4. Watch the Release workflow

Find and watch the `Release` workflow run triggered by the tag push:

```sh
gh run list --workflow Release --limit 5
gh run watch <run-id>
```

If a `Release` run does not start after the tag push, wait — never delete, move, force-push, or re-push the tag to re-trigger it. If it is truly stuck, leave that tag untouched and cut a new `rc` number later (at least several hours apart; never several within minutes).

The `verified` job repeats step 2 inside GitHub before `build` starts. If `build` is cancelled because no macOS runner arrived, rerun only the failed job:

```sh
gh run rerun <run-id> --failed
```

### 5. Download and check the built artifacts

Download the workflow artifact into an empty scratch directory outside the repository work tree so release binaries are never left inside a git checkout, then verify its contents:

```sh
dir=$(mktemp -d)
gh run download <run-id> -n "solodawn_<tag>" -D "$dir"
cd "$dir"
shasum -a 256 -c SHA256SUMS
```

Confirm all three checks before publishing:

- `SHA256SUMS` lists and matches all six released files (four Linux and Windows binaries plus two zipped macOS `SoloDawn.app` bundles).
- The binary for this computer prints `<tag>` when run with `version` (for macOS, unpack the matching zip and run `SoloDawn.app/Contents/MacOS/solodawn version`).
- The embedded web client built into the binary names `<tag>` in its onboarding prompt.

### 6. Publish the GitHub release

Write `<notes-file>` with a **bilingual (Chinese and English)** release body. Keep `rc` builds at least several hours apart; never several within minutes — and never delete, move, force-push, or re-push a tag — if a `Release` run did not start, wait, and if truly stuck leave that tag untouched and cut a new `rc` number later.

For a release candidate, publish as a pre-release without changing the "Latest" badge:

```sh
gh release create <tag> --prerelease --latest=false \
  --title "<tag>" --notes-file <notes-file> \
  solodawn_<tag>_* SHA256SUMS
```

For a final `vMAJOR.MINOR.PATCH` release, omit `--prerelease` and `--latest=false` so GitHub marks it as the latest release.

Check the published GitHub release page: seven files attached (the six release files and `SHA256SUMS`), the bilingual (Chinese and English) release notes, the expected pre-release status, and for a release candidate that "Latest" is unchanged.

### 7. Report the release

Record and report:

- The released commit SHA and tag.
- Links to the `Release` workflow run and the published GitHub release.
- The contents of `SHA256SUMS`.

### Rules that never bend

- **Never** tag a commit that is not verified on `main` — passing on a pull request with the same tree does not count as verified on `main`.
- **Never** write in release notes that a check did not run — such a commit is not released.
- **Never** delete, move, force-push, or re-push a tag (nor reuse one).
- **Wait** if a `Release` run does not start after pushing a tag; if truly stuck, leave that tag untouched and cut a new `rc` number later.
- **Keep `rc` builds at least several hours apart; never several within minutes.**
- **Write every wait to exit on success, failure, or cancellation** — never loop until `success` on a commit whose run can fail or be cancelled, and when `main` has moved on past a cancelled run, release the newest commit whose required workflows are all green instead of rerunning the older commit.

## Verify

Before closing a release, confirm every item below is true:

- `sh .github/scripts/verified.sh <commit>` prints `verified` and exits `0`.
- The `Release` workflow run for `<tag>` completed with both `verified` and `build` succeeding.
- `shasum -a 256 -c SHA256SUMS` passes for all six release files, the local binary prints `<tag>`, and the web client names `<tag>`.
- The GitHub release page shows seven downloadable files, the right pre-release flag, and (for an RC) an unchanged "Latest" release.

## Failure and recovery

| Symptom | Cause and fix |
| --- | --- |
| `verified.sh` prints `running` (exit `2`) | One or more required workflows are still in progress. Run `sh .github/scripts/verified.sh --wait <commit>` (checks every minute for up to 90 minutes). |
| `verified.sh` prints `not run` with `gh run rerun` lines (exit `2`) | One or more jobs were cancelled without a runner or before starting. Only while `<commit>` is still the newest commit on `main` and no merge is in flight, run the printed rerun commands (rerunning an older commit enters the same `main` concurrency group and displaces the newest commit's waiting run), then wait with `--wait` (repeat at most once an hour); if `main` has moved on, verify the new head or tag an earlier verified commit. |
| `verified.sh` prints `FAILED` (exit `1`) | A real test or check job failed. Stop and report; fix the failure on `main` rather than rerunning or tagging. |
| `verified.sh` prints `missing` (exit `2`) | GitHub has not recorded a run for that workflow on the commit yet (for example right after a push or during a GitHub Actions outage). Wait up to 3 minutes with `--wait`; if still missing, wait for GitHub Actions to recover or tag an earlier verified commit. Commits made before the branch was renamed from `rebuild` to `main` (2026-12-14) have their runs recorded under the branch `rebuild`, so they print `missing` here and cannot be released; release a commit pushed to `main` after the rename. Commits on `main` from before `Apple WebKit` joined the workflow set have no `Apple WebKit` run and always show `Apple WebKit missing` — do not rerun old commits to try to clear it. |
| `verified.sh` prints `gh api failed after 3 attempts` on stderr (exit `2`) | Transient GitHub API error or missing authentication. Check `gh auth status` and GitHub status, then retry once the API recovers. |
| `Release` workflow run does not start after tag push | GitHub Actions event delivery may be delayed or degraded. Wait; never delete, move, force-push, or re-push the tag. If truly stuck, leave that tag untouched and cut a new `rc` number later (at least several hours apart; never several within minutes). |
| `Release` workflow fails in `verified` and skips `build` | The tagged commit is not verified on `main`. Never delete, move, force-push, or re-push the tag; verify a commit and publish under the next tag number. |
| `Release` workflow fails in `build` because no macOS runner arrived | macOS runner queue timed out. Rerun only the failed job with `gh run rerun <run-id> --failed`. |
| `Release` workflow fails on the tag format check | The tag contains leading zeros or does not match `vMAJOR.MINOR.PATCH` or `vMAJOR.MINOR.PATCH-rc.N`. Never delete, move, force-push, or re-push the tag; leave it untouched and create a valid new tag on the verified commit. |

## References

- [Release workflow](../../.github/workflows/release.yml): enforces `.github/scripts/verified.sh` in the `verified` job before `build` runs.
- [Verification script](../../.github/scripts/verified.sh): read-only check of the required workflows on a commit of `main`.
- [Installation guide](../../install.md): how users verify `SHA256SUMS` and install released binaries and macOS apps.
- [Decision: build releases only from verified commits](../decisions/implemented/process/2026-12-03-release-only-verified-commits.md): why the release gate lives in the workflow with no override.
- [Lesson: release waits on a cancelled run](../solutions/workflow-issues/release-waits-on-a-cancelled-run.md): why release waits must exit on cancelled or failed runs and advance to the newest green commit on `main`.
