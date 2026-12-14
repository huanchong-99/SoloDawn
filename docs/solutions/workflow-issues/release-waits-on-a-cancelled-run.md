---
title: "Release verification waits must exit on cancelled or failed runs and advance to a newer green commit"
date: "2026-12-03"
category: "workflow-issues"
module: "release"
problem_type: workflow_issue
component: "development_workflow"
severity: medium
applies_when:
  - "Waiting for required workflows on main before cutting a release or release candidate"
  - "A required workflow run on the target main commit finishes as cancelled or failed"
  - "Writing a script or shell wait around .github/scripts/verified.sh or GitHub Actions runs"
tags:
  - "release"
  - "ci"
  - "verified-sh"
  - "concurrency"
  - "polling"
---

# Release verification waits must exit on cancelled or failed runs and advance to a newer green commit

## Context

On 2026-12-03, the initial `v3.0.0-rc.15` target commit `f280a5889` on `rebuild` (the mainline branch was named `rebuild` until 2026-12-14; it is `main` now) had `Browser end-to-end / Edge 137 end-to-end` (run `47032129649`, job `143999320314`) cancelled at the 30-minute job timeout. Because [`.github/scripts/verified.sh`](../../../.github/scripts/verified.sh) requires every listed workflow's newest run on `rebuild` for `<commit>` to finish with `conclusion == "success"`, a commit with a completed `cancelled` run can never pass `verified.sh` on its own. An outer wait loop written to exit only on success spun for an hour waiting on `f280a5889` while the next commit on `rebuild` (`55b8b4a62`, docs-only) had already finished all required workflows green.

## Guidance

Follow the release verification rules in [`docs/cookbook/release.md`](../../cookbook/release.md):

1. Write every release or CI wait so it exits on any terminal state — `success`, `failure`, or `cancellation`. Invoke `sh .github/scripts/verified.sh --wait <commit>` directly instead of wrapping `verified.sh` or `gh run` checks in an outer loop that retries until exit `0`.
2. When a target commit has a cancelled run and `main` has moved on, release the newest commit on `main` whose required workflows are all green (on 2026-12-03, `55b8b4a62` rather than `f280a5889`).
3. Never rerun an older commit on `main` once a newer commit exists. The `main` workflows share a per-workflow concurrency group (`${{ github.workflow }}-${{ github.event.pull_request.number || github.ref }}`) with `cancel-in-progress: false`; rerunning an older commit can occupy the single waiting slot and displace the newest commit's queued run.

## Why this matters

- Once all workflow runs on a commit have completed, a `cancelled` or `failure` verdict never becomes `success` without a new run. A wait that exits only on `success` burns wall-clock time and GitHub API calls without ever terminating.
- Rerunning an older commit instead of advancing to a newer green commit contends with the newest `main` commit in GitHub Actions' single waiting concurrency slot and delays verification of head.

## When to apply

- Before tagging any release or release candidate on `main`.
- Whenever automating or scripting a wait over `.github/scripts/verified.sh` or GitHub Actions workflow runs.

## Examples

Avoid an outer loop that only exits on `success`:

```sh
# Bad: spins indefinitely when a completed run ended as cancelled (exit 2) or failed (exit 1).
until sh .github/scripts/verified.sh "$commit"; do
  sleep 60
done
```

Run `verified.sh --wait` once so it exits as soon as no run is still in progress (exit `0` on `verified`, `1` on `FAILED`, `2` on completed `not run`), and if `main` has moved on, select the newest verified commit:

```sh
sh .github/scripts/verified.sh --wait "$commit"

# Or find the newest already-verified commit on main:
for c in $(git rev-list -n 20 origin/main); do
  sh .github/scripts/verified.sh "$c" >/dev/null 2>&1 && { echo "$c"; break; }
done
```

## Related

- [Publish a release or release candidate](../../cookbook/release.md): owns the release verification steps, concurrency rule, and wait-exit rule.
- [Build releases only from verified commits](../../decisions/implemented/process/2026-12-03-release-only-verified-commits.md): why the release workflow enforces `.github/scripts/verified.sh` with no override.
- [Linux-gated pull requests and uncurtailed rebuild runs](../../decisions/implemented/process/2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md): `rebuild` workflow concurrency (`cancel-in-progress: false`).

## Evidence

- **Source:** `.github/scripts/verified.sh` (`verdict` at lines 46–92, `--wait` loop at lines 94–110), `.github/workflows/e2e.yml` (`concurrency`, lines 15–17), `docs/cookbook/release.md`, GitHub Actions runs `47032129649` (`f280a5889`) and `47034103318` (`55b8b4a62`), and the coordinator's 2026-12-03 report of the one-hour outer wait loop.
- **Check:** Read `.github/scripts/verified.sh` (`verdict` and the `--wait` loop) and inspected runs `47032129649` (job `143999320314`) and `47034103318` via `gh run view`.
- **Observed outcome:** Run `47032129649` on `f280a5889` completed with job `143999320314` (`Edge 137 end-to-end`) cancelled after exceeding the `30m0s` job limit (`04:01:49Z`–`04:32:04Z`, `30m15s` elapsed), for which `verified.sh` sets `unrun=true` (`vstatus=2`, `not run`) and never exits `0`; an outer wait waiting only for success spun for an hour (per the coordinator's 2026-12-03 report), while the next commit `55b8b4a62` (docs-only) completed `Browser end-to-end` (`47034103318`) with `success`.
- **Limits:** `verified.sh --wait` itself exits once all required runs are completed (`vstatus` is `0`, `1`, or `2`) or after 90 minutes; the unbounded spin happens when a caller wraps `verified.sh` or `gh run` checks in a loop that only terminates on `success`.
