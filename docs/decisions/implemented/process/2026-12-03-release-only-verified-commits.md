# Agent Note: Build releases only from commits verified by every required workflow

Status: implemented

## Problem

`.github/workflows/release.yml` builds and packages release artifacts whenever a `vMAJOR.MINOR.PATCH` or `vMAJOR.MINOR.PATCH-rc.N` tag is pushed. Previously, the workflow started the macOS `build` job immediately without verifying that the tagged commit had passed every required workflow on `rebuild`.

Checklist-only enforcement broke under macOS runner scarcity. During peak queue hours, GitHub cancels macOS jobs that wait without a runner, creating pressure to ship anyway and mention unrun checks in release notes. Commit `ceebfa2f4` (`v3.0.0-rc.12`) shipped without `Service smoke` on macOS (`smoke (macos-latest)` was cancelled without a runner), and release preparation faced recurring pressure to treat an unrun macOS check as something to note rather than something to wait for. Shipping a release or release candidate without full verification risks breaking the application on its primary desktop target.

## Decision

Decided by the coordinator and reviewer on 2026-12-03; implemented on `rebuild`.

One read-only POSIX shell script, [`.github/scripts/verified.sh`](../../../../.github/scripts/verified.sh), owns the definition of a verified commit on `rebuild`. It depends only on `gh` and `jq`, never writes to GitHub or git, and accepts `[--wait] [<commit>]` (defaulting to the head of `rebuild`):

1. It resolves the commit SHA and fetches workflow runs on branch `rebuild` for that `head_sha` (`actions/runs?branch=rebuild&head_sha=<sha>&per_page=100`), selecting the newest run on `rebuild` by creation time for each required workflow: `Backend`, `Browser end-to-end`, `Browser vectors`, `Service smoke`, and `macOS app`. `push` runs, reruns, and `gh workflow run --ref rebuild` dispatches count, while `pull_request` runs do not.
2. It exits `0` (`verified`) only when every required workflow has a completed newest run whose conclusion is `success`.
3. For any completed run that did not succeed, it inspects the non-success, non-skipped jobs and excludes `backend.yml`'s three summary gate jobs (`acceptance-race`, `test (macos-latest)`, `test (windows-latest)`), which fail only because a needed upstream job was cancelled. Any other job with conclusion `failure` marks the workflow `FAILED` and makes the script exit `1` (`not verified: a job failed`).
4. Otherwise, the workflow is marked `not run` (exit `2`, `not verified yet`), and the script prints the exact rerun command: `gh run rerun --repo <repo> <id> --failed` when jobs exist, or `gh run rerun --repo <repo> <id>` when the run was cancelled before any job started.
5. Missing or in-progress runs also exit `2`. With `--wait`, the script polls every minute for up to 90 minutes while runs are in progress (or missing for fewer than 3 minutes) before returning the final verdict.
6. To keep POSIX `sh` `set -eu` active throughout `verdict()`, the script stores the verdict code in `vstatus` rather than calling `verdict` on the left-hand side of `||`, and wraps every `gh api` call in a `gh_api` helper that retries up to 3 times with a 2-second pause before printing an error to stderr and exiting `2`. A transient API error therefore cannot leave `$jobs` empty and misclassify a failed run as `not run`.

[`.github/workflows/release.yml`](../../../../.github/workflows/release.yml) enforces the gate in a `verified` job that runs before `build` (`needs: verified`):

- Runs on `ubuntu-latest` with `timeout-minutes: 5` and read-only permissions (`actions: read`, `contents: read`).
- Checks out the tagged commit and runs `.github/scripts/verified.sh "$(git rev-parse HEAD)"` with `GH_TOKEN: ${{ github.token }}`. Using `git rev-parse HEAD` resolves annotated tags to the commit SHA.
- Provides no override or skip input. Weakening or changing the gate requires editing `.github/scripts/verified.sh` or `.github/workflows/release.yml` in a reviewed pull request.

"The same tree passed on a PR" is **not** accepted as evidence and the gate refuses it. Pull-request runs execute only the Linux subset and skip macOS acceptance, unit, smoke, app, and Apple WebKit checks, run against GitHub's transient `refs/pull/N/merge` rather than the commit itself, and would falsely pass merged PR head commits such as `a978e14c1` that never ran the full `rebuild` suite. During a GitHub Actions outage, operators wait for delayed runs, dispatch manually on `--ref rebuild`, or tag an earlier verified commit on `rebuild`.

[`docs/cookbook/release.md`](../../../cookbook/release.md) documents the matching release procedure and enforces the 2026-12-03 release tag and cadence policy: verify with `.github/scripts/verified.sh`, tag only verified commits, watch `Release`, check `SHA256SUMS` and the built binary and web client in an empty scratch directory outside the work tree, publish with bilingual (Chinese and English) release notes, and never note unrun checks. Tags are immutable and cadence-limited: never delete, move, force-push, or re-push a tag; if a `Release` run does not start, wait, and if truly stuck leave that tag untouched and cut a new `rc` number later; publish about one `rc` per day at most.

## Alternatives considered

- **Keep verification in the human release checklist only.** Rejected because checklist-only discipline already bent under macOS runner scarcity (`v3.0.0-rc.12` at `ceebfa2f4` shipped without `Service smoke` on macOS) and encouraged documenting unrun checks instead of waiting. Enforcing the check in `release.yml` ensures "no runner" always means "not yet", never "noted".
- **Add a manual override or skip input to `release.yml`.** Rejected because a bypass switch gets reached for during slow macOS queues, which is the exact pressure the gate exists to resist. Any genuine change to the required workflow set belongs in a reviewed pull request so it is visible and auditable.
- **Record a "last verified commit" file, tag, or branch in the repository.** Rejected because a stored pointer creates a second source of truth that goes stale after reruns, needs write permissions to maintain, and can drift from GitHub Actions. Querying GitHub Actions read-only on demand keeps one authoritative source shared by `release.yml` and operators.
- **Accept pull-request runs when the tree matches `rebuild`.** Rejected: "the same tree passed on a PR" is not accepted as evidence and the gate refuses it. Pull-request runs execute only the Linux subset and skip macOS acceptance, unit, smoke, app, and Apple WebKit checks, run against GitHub's transient `refs/pull/N/merge` rather than the commit itself, and would falsely pass merged PR head commits such as `a978e14c1` that never ran the full `rebuild` suite. During an outage, operators wait for delayed runs, dispatch workflows on `--ref rebuild`, or tag an earlier verified commit on `rebuild`.

## Consequences

- Releases wait for macOS runners during busy queue hours, or the publisher tags an earlier commit on `rebuild` that already passes `.github/scripts/verified.sh`. Tagging outside peak queue hours avoids long waits.
- Every tag push runs a short Linux `verified` job before allocating a macOS runner for `build`, preventing wasted macOS build minutes on unverified tags.
- `backend.yml`'s three summary gate job names (`acceptance-race`, `test (macos-latest)`, `test (windows-latest)`) are listed explicitly in `.github/scripts/verified.sh`. If one of those jobs is renamed without updating the script, a cancelled upstream job is reported as a real failure (`FAILED`) rather than `not run` — failing safe rather than allowing an unverified release.
- A run that has both a real failing job and unfinished jobs is reported as `FAILED` (exit `1`), so unfinished jobs stay unrun until the real failure is resolved.
- Introducing a new required workflow on `rebuild` requires adding its name to the `workflows` list in `.github/scripts/verified.sh`.
- Release tags follow strict immutability and cadence rules (2026-12-03): never delete, move, force-push, or re-push a tag; if a `Release` run does not start, wait, and if truly stuck leave that tag untouched and cut a new `rc` number later; publish about one `rc` per day at most.

## Verification

- `sh -n .github/scripts/verified.sh` succeeds with zero syntax errors.
- A POSIX `sh` `set -eu` check confirms that a failing `gh_api` call inside `verdict()` aborts immediately with exit `2` instead of continuing with empty JSON.
- Read-only runs of `.github/scripts/verified.sh` against real `rebuild` commits confirm every verdict path without pushing any tag:
  - `41be6a6a1` and `f556b331e` (`v3.0.0-rc.13`): all five workflows `ok`, prints `verified`, exits `0`.
  - `294da08e3` (`origin/rebuild` head): all five workflows `ok`, prints `verified`, exits `0`.
  - `c93c6bf4e`: `Backend FAILED` (`failure  test`), exits `1` (during testing, `gh_api` also recovered cleanly from a live GitHub HTTP 502 on this commit).
  - `134370c42`: `Backend FAILED` (`acceptance (windows-latest, 2/2)` alongside cancelled `acceptance (macos-latest)` and summary gate jobs), `Browser end-to-end not run` (`Apple WebKit end-to-end`), exits `1`.
  - `92c15752d`: `not run` for `Backend`, `Browser end-to-end`, `Browser vectors`, and `macOS app` with rerun commands, `Service smoke ok`, exits `2`.
  - `b891930cc`: `not run` for all five workflows with rerun commands, exits `2`.
  - `ceebfa2f4` (`v3.0.0-rc.12`): `Service smoke not run` (`smoke (macos-latest)`) with rerun command, exits `2`.
  - `4f5af28c2`: `not run` on macOS jobs across `Backend`, `Browser end-to-end`, `Browser vectors`, and `Service smoke` with rerun commands, `macOS app ok`, exits `2`.
  - `a978e14c1` (a merged pull-request head commit not on `rebuild`): all five workflows `missing` on `rebuild`, prints `not verified yet`, exits `2`.

## Related

- [The integration branch is named `main`](2026-12-14-integration-branch-named-main.md): since 2026-12-14 the branch this record calls `rebuild` is named `main`; read it so here.
