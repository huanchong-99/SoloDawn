# Agent Note: Rules: package 1.7.1, acceptance runs in CI, the Go mutation run is the package's own engine

Status: implemented

## Problem

Package 1.7.1 of the project standard (the 1.7 release with the change-scoped gates fixed) gives a Go project two things that `gates.toml` did not use yet, and the package's migration notes name the four rule changes below.

1. **The Go mutation run.** The `[mutation]` command started `gremlins unleash -i --diff` itself and piped the log through `.project-standard/local/mutants.py`. `-i` runs `go test -failfast ./...` for every mutant (about 100 s each in this repository; one file of `internal/host` with 161 mutants took about 4 hours, see `docs/solutions/test-failures/gremlins-mutation-run-cost-and-cached-timeout.md`), and a gremlins run that a signal stopped prints `Shutting down gracefully...` and then reports the mutant it was running as LIVED, which gave false verdicts on pull requests #523 and #533. The package adds an engine for exactly this: gremlins only lists the mutants of the changed packages (a dry run), and the gate runs each mutant of the changed functions itself, as a copy of the file with the one token replaced, built in through `go test -overlay` with the tests of the mutant's own package. The working tree is not touched, a mutant that does not compile is not counted, a run that was stopped is an error and never a verdict, and a mutant that survives its own package's tests runs once more on the tests `[mutation] recheck` names. The runner is `python3 .project-standard/scripts/mutation.py --engine gremlins`; `--engine` ignores `[mutation] command`, which is how a project with two languages (here Go and TypeScript) keeps `engine = "command"` and calls the runner for one of them.
2. **Equivalent mutants.** `[mutation] ignore` can name an approved equivalent mutant by the text of its line (`path:kind:text`). The two approved equivalent mutants lived in the `EQUIVALENT` table of `local/mutants.py` (`2026-11-23-rules-gremlins-declarations.md`), which the new runner does not read.
3. **The acceptance suite.** The package adds `[acceptance] ci`. The Go acceptance suite runs on every pull request that touches Go files in `backend.yml` (the four shards of `acceptance-race (n/4)` and their summary job `acceptance-race`, with the race detector), and the web feature (`web/features`) is part of `vitest run`, which the fast stage and the `web` job run. `rebuild` has no branch protection, so "that CI is green before a merge" is this project's own rule, not something GitHub enforces. With `ci` set, the merge stage does not run the acceptance command again; the evidence report lists it as not run on this machine, and `acceptance.py --run` still runs it by hand.
4. **A stopped run through the local helper.** The nightly stage keeps gremlins' own whole-project run, still piped through `local/mutants.py`; the helper now fails on `Shutting down gracefully` instead of reading the lines after it.

### Summary

1. Language and roots: unchanged.
2. Thresholds: unchanged.
3. Tiers: unchanged.
4. Modules: unchanged.
5. Dependency rules: unchanged.
6. Protected paths and directives: unchanged. `gates.toml` changed in four keys (below) and `.project-standard/local/mutants.py` gained one check.
7. Expected debt: none created or removed.

## Decision

Approval: approved by the owner on 2026-12-04, who answered "install both" to the question about the package upgrade (part a) and the two loosenings below (part b: the acceptance `ci` and the two equivalent mutants in `ignore`). Applied the same day by the coordinator with the one-command upgrade script, parts a and b together. The script backed up each part first. Drafted by Claude at the coordinator's request.

`.project-standard/gates.toml`, exactly these keys:

- `[acceptance]`: `ci = "backend.yml acceptance-race"`.
- `[mutation] command`: the Go half (the `git diff --quiet` guard and the block that started `gremlins unleash -i --timeout-coefficient 10 --diff "$b"` and piped through `local/mutants.py`) became `python3 .project-standard/scripts/mutation.py --engine gremlins`; `b=$(git merge-base HEAD rebuild)` and the whole web half (Stryker) are byte for byte as before. The command now reads `b=$(git merge-base HEAD rebuild) && python3 .project-standard/scripts/mutation.py --engine gremlins && f=$(git diff --name-only ...) && { ...stryker... }`.
- `[mutation] recheck = "./..."`.
- `[mutation] ignore`: `'internal/host/limits.go:INCREMENT_DECREMENT:lp.seq++'` and `'internal/node/cmd.go:ARITHMETIC_BASE:time.Sleep(25 * time.Millisecond)'`.
- Five comment lines above `command`; `engine = "command"` and `timeout = 1800` unchanged.

`.project-standard/local/mutants.py`: a line that contains `Shutting down gracefully` is kept as a failing line (a constant, a docstring sentence, a branch in the loop). The `[stages] nightly` command still calls it; its `EQUIVALENT` table is unchanged.

The same package upgrade set `PROJECT.md`'s `Package version` to 1.7.1, added the `Local notes` row and the `Pending issues` row (`issues/pending`) and appended this record to the `Rules approved on` row; those are the upgrade's own bookkeeping and not rules. This record's pull request also adds `issues/pending/.gitkeep`.

## Alternatives considered

- **Keep the 1.6 command and only upgrade the package.** The `-i` cost and the stopped-run false verdicts stay.
- **Switch the whole `[mutation]` to `engine = "gremlins"`.** The web half (Stryker) would have nothing to run it; `RULES.md` says a repository with a second language keeps `engine = "command"` and calls `mutation.py --engine gremlins` from its command.
- **Keep the two equivalent mutants only in `local/mutants.py`.** The new runner does not read it, so both would show as survivors.
- **Name the acceptance job more precisely** (every shard). The gate does not look at the job; the summary job is what a pull request waits for.
- **Leave `[acceptance] ci` out.** The merge stage would keep running the whole acceptance suite locally.

## Consequences

- The Go half of the mutation gate measures the functions the current session changed (the task base, selected by `PROJECT_STANDARD_SESSION`), not the commits since the merge-base with `rebuild`; the web half still uses the merge-base. A gate run without a session sees only uncommitted changes.
- A mutant that survives its package's tests costs one `go test ./...` of the module (99 to 110 s measured); a change whose mutants all die in their own package pays nothing.
- A text key in `ignore` matches every line of that file that reads so.
- `ci` is not checked by the gate; a renamed or removed CI job leaves the merge stage skipping the local run, and the evidence report names the job.
- `local/` is outside the manifest: a package upgrade neither updates nor removes the helper, and a change to it needs a rules branch and a proposal, like `gates.toml`.

## Verification

The script ran on 2026-12-04 with parts a and b, then a second time. The second run reported both parts already in place and changed nothing.

- The script's own assertions all passed on both runs: `scripts/` holds exactly the 24 files of the 1.7.1 manifest (61 package files in all); `gates.toml` equals the backup plus exactly the approved edits and parses to the approved values; `local/mutants.py` equals the backup plus the guard, exits 1 on a `Shutting down gracefully` line and 0 on a clean input; `state/` and `.gitignore` survived unchanged; the package's own reader gets the two local notes and the pending folder from `PROJECT.md`.
- `install.py` left both hook files unchanged, `mutation.py --help` exits 0, `decide.py --probe` shows the decision service answering.
- `gate.py --stage fast` and `tamper.py` exit 3 on the unchanged tree: nothing to measure, which is not a pass. The package files are covered by the manifest assertion.
