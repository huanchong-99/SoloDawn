# Agent Note: Gate pull requests on Linux and changed WebKit tests, and let rebuild runs finish

Status: implemented

## Problem

Two CI bottlenecks slowed merges and left pushes on `rebuild` unverified:

1. **Scarce macOS runners on pull requests.** Every pull request touching `web/` or the core Go packages requested two `macos-26` runners (`Apple WebKit vectors` in `browser-vectors.yml` and `Apple WebKit end-to-end` in `e2e.yml`), and pushes to `rebuild` requested six macOS runners at once. During peak hours (11:00–19:00 UTC), GitHub routinely cancelled queued macOS jobs after ~15 minutes without a runner, adding 25+ minutes to pull requests and leaving `rebuild` commits unverified. Across ~450 merged pull requests, every real deterministic Apple WebKit catch before merge occurred in pull requests that added or changed files under `web/e2e/`.
2. **Cancelled runs on `rebuild`.** All five `rebuild` workflows set `cancel-in-progress: true` for both pull requests and pushes. When merges landed faster than the ~26-minute macOS acceptance run, newer pushes cancelled in-flight `rebuild` runs and caused downstream gate jobs (`acceptance-race`, `test (macos-latest)`, `test (windows-latest)`) to report failure, leaving fewer than a third of `rebuild` pushes verified in full.

## Decision

Decided by the coordinator and reviewers on 2026-12-03; implemented on `rebuild`.

1. **Pull requests run Linux browsers unconditionally and Apple WebKit only when its own tests or browser packages change.**
   - [`.github/workflows/changes.yml`](../../../../.github/workflows/changes.yml) adds a seventh output, `apple`. On non-PR events (`push` to `rebuild`), `apple` is always `true`. On pull requests, `apple` is `true` only when the diff touches `.github/*`, an unrecognized file, the tests or crypto vectors Apple WebKit runs (`web/e2e/*`, `web/features/e2e.ts`, `features/web_e2e.feature`, `web/vitest.vectors.ts`, `web/src/lib/vectors.test.ts`, `web/features/browser-crypto.ts`, `internal/proto/testdata/crypto.json`), or the packages that pin Playwright's browser (`web/package.json`, `web/pnpm-lock.yaml`).
   - [`.github/workflows/e2e.yml`](../../../../.github/workflows/e2e.yml) and [`.github/workflows/browser-vectors.yml`](../../../../.github/workflows/browser-vectors.yml) run only the three Linux browsers (`Chrome 137`, `Edge 137`, `Firefox 136`) on `ubuntu-24.04` whenever `e2e` or `web` is `true`, removing Apple WebKit and macOS conditionals from both matrices.
   - A new workflow, [`.github/workflows/apple-webkit.yml`](../../../../.github/workflows/apple-webkit.yml) (`name: Apple WebKit`), runs both `pnpm test:vectors --project webkit` and `pnpm exec vitest run --config e2e/config.ts --project webkit` sequentially in a single `macos-26` job (`vectors and end-to-end`) whenever `apple` is `true`. Combining both into one job claims one macOS runner per run instead of two, and the end-to-end step runs with `if: ${{ !cancelled() }}` so one run reports both results even when a vector fails.
   - Every push to `rebuild` runs `Apple WebKit`, and the release verification script (`.github/scripts/verified.sh`) requires `Apple WebKit` to succeed before any release tag is built.
2. **Runs on `rebuild` finish once started.**
   - All six `rebuild` workflows (`backend.yml`, `e2e.yml`, `browser-vectors.yml`, `macos-app.yml`, `service-smoke.yml`, and `apple-webkit.yml`) set:
     - `group: ${{ github.workflow }}-${{ github.event.pull_request.number || github.ref }}`
     - `cancel-in-progress: ${{ github.event_name == 'pull_request' }}`
   - Pull requests continue to cancel superseded runs on new pushes. On `rebuild`, a started run always completes; at most one newer push waits in the queue and supersedes older unstarted waiting pushes, so the newest commit is always next.

## Alternatives considered

- **Run Playwright WebKit on Linux (GTK/WPE) for pull requests.** Rejected:
  - GTK/WPE uses a different Ed25519 implementation from Apple's WebKit port (`web/vitest.vectors.ts` restricts WebKit to `process.platform === 'darwin'`; `web/features/browser-crypto.ts` asserts Apple WebKit's empty-message signature refusal; [2026-11-20-browser-baseline.md](../architecture/2026-11-20-browser-baseline.md) documents Linux-only Ed25519 key-generation defects).
  - End-to-end flows run over WebRTC data channels (`web/src/lib/peer.ts`), where Linux WebKit uses a different WebRTC stack with platform-specific data-channel behavior not shared with Safari on macOS/iOS.
  - Linux WebKit is not a supported user browser ([`web/README.md`](../../../../web/README.md)); chasing Linux-WebKit-only failures would spend engineering time on an unsupported engine.
- **Run Apple WebKit on a nightly `schedule`, rerun lost runners via `workflow_run`, or trigger runs via `workflow_dispatch`.** Rejected: the repository's default branch is `main`, while all rebuild workflows live only on `rebuild`. GitHub triggers `schedule`, `workflow_run`, and `workflow_dispatch` only for workflows present on the default branch (`gh workflow run "Apple WebKit" --ref ci/apple-and-concurrency` returned `could not find any workflows named Apple WebKit`), so `workflow_dispatch:` was removed from `apple-webkit.yml` and not added to `backend.yml`, `e2e.yml`, or `browser-vectors.yml`.
- **Use `queue: max` or GitHub's merge queue.** Rejected: `queue: max` would backlog dozens of 26-minute runs behind busy merge bursts, and a merge queue requires organization-level settings plus an extra full CI round on every merge.
- **Pay for hosted macOS runners immediately.** Deferred: narrowing pull-request macOS demand and collapsing Apple WebKit into a single job are free structural wins that should be measured first.

## Consequences

- Most pull requests (Go-only changes and web changes outside `web/e2e/`, crypto vectors, and `package.json`/`pnpm-lock.yaml`) no longer wait for a macOS runner, while keeping Chrome 137, Edge 137, and Firefox 136 coverage unchanged on Linux.
- A Safari/Apple-WebKit-only regression introduced outside the `apple` path list is caught post-merge on `rebuild` rather than pre-merge; it is tracked as an open accepted limitation in [`issues.md`](../../../../issues.md), and the release gate prevents shipping any commit whose `Apple WebKit` run did not pass. If two such regressions reach `rebuild` in a month, widen `apple` in `changes.yml` to include `web/src/sw.ts` and the browser-engine modules under `web/src/lib/`.
- Merging rapidly onto `rebuild` can make the newest commit wait for one in-flight run to finish before starting, trading peak burst latency for predictable full verification.
- The check names `Apple WebKit vectors` and `Apple WebKit end-to-end` are replaced by `Apple WebKit / vectors and end-to-end`.

## Verification

- All workflow YAML files parse cleanly and `go run .github/scripts/shardguard/main.go .` passes unchanged.
- Local macOS runs of `pnpm test:vectors --project webkit` and `pnpm exec vitest run --config e2e/config.ts --project webkit` match the exact test-file and test counts of the last green `Apple WebKit vectors` and `Apple WebKit end-to-end` jobs on `rebuild`.
- Three temporary draft probe pull requests (Go file only, `web/src/components/` file, and `web/e2e/` file) verify `changes.yml` routing (`apple=false` skips `Apple WebKit`, `apple=true` runs it) and are closed with their branches deleted.
- Three rapid pushes to a temporary scratch branch with push concurrency verify that run 1 finishes, run 2 is cancelled before starting, and run 3 runs after run 1 completes.
- `python3 .project-standard/scripts/check.py` reports `0 violation(s)` and `gate.py --stage merge` passes.

## Related

- [The integration branch is named `main`](2026-12-14-integration-branch-named-main.md): since 2026-12-14 the branch this record calls `rebuild` is named `main`; read it so here.
