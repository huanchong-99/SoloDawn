---
title: "Windows-only Go failures show only after the merge, and the first one hides the next"
date: "2026-12-16"
category: "workflow-issues"
module: "ci"
problem_type: workflow_issue
component: "development_workflow"
severity: medium
applies_when:
  - "A pull request adds or changes Go tests that start a program, use the temporary directory or read file times"
  - "A pull request with Go changes has just been merged"
  - "A Windows or macOS job of `Backend` is red on main and the fix cannot be run on that system"
tags:
  - "windows"
  - "ci"
  - "merge"
  - "coverage"
---

# Windows-only Go failures show only after the merge, and the first one hides the next

## Context

A pull request runs the Go jobs on Linux only; `unit (windows-latest)`, `acceptance (windows-latest)` and their macOS counterparts run on the push to `main`. Pull request 605 was green with those jobs `SKIPPED`, and its five new DSH tests then failed on Windows in eight push runs in a row over three days: the checks of the pull requests merged meanwhile could not show it.

The failure reported was not the only one. The stand-in program was built without `.exe`; behind that, the same tests set only `TMPDIR`, which Windows does not read. And the step `Uncovered Windows product statements` comes after `go test` in the same job, so it had been skipped since the first red run and would have refused the statements that only those tests reach.

With the tests fixed, that step did refuse 8 statements, and they were not Windows statements at all: pull requests 603 and 606 had brought them, and the Linux job of both had listed them. But there the step had `continue-on-error: true`, which leaves the job green, for a reason that had ended three weeks before. Since then it blocks on all three systems.

## Guidance

1. After merging a change to Go code or Go tests, read the push run of `Backend` on `main`, not only the pull request's checks. Skipped jobs do not turn a pull request red.
2. In review, look in new Go tests for what differs on Windows:
   - a built or written program needs `.exe` to be found on `PATH` (`agtExeName` in `internal/host`, `hostAgentsExe` in `features`, or `go build -o` with a folder and a trailing separator);
   - the temporary directory comes from `TMP` and `TEMP`, not `TMPDIR`: set all three;
   - a folder in which a file is open cannot be renamed or removed, and the test hosts of `internal/host` have their database open in their folder: to make a session's folder disappear, give the session a path that does not exist.
3. Before pushing a fix that you cannot run on the failing system, look for what is behind the first error. Each try costs a merge and a full push run. Make your own system behave like the other one and run the tests again, and read the steps of the job after the one that failed: they have not run either. Where only the system itself can answer, a workflow file of the branch with a temporary `push` trigger for that branch runs on its runner before the merge; pull request 625 ran the unit tests of `internal/host` that way.
4. A check that blocks in the Windows or macOS job blocks in the Linux job too, unless it is about that system: the Linux job is the only one a pull request has. A step with `continue-on-error: true` is no check, because its job stays green. If one has to start that way, the change that ends the stated reason also removes the line, in every job that has it.

## Why this matters

Only a commit whose push runs are all green can be released, so a red `main` blocks every release, and it hides later Windows failures in the same job.

## When to apply

- Every merge that changes Go code, and every fix for a system the author does not have.

## Examples

On a Mac, `TMPDIR` replaced in the tests by a name that the system does not read, with the program's name already right, showed the second failure and the uncovered statements before any push:

```sh
sed -i '' 's/"TMPDIR"/"TMPDIR_IGNORED"/' internal/host/dsh_test.go
go test -count=1 -run TestDSH -coverprofile=cover.out ./internal/host/
grep 'internal/host/dsh' cover.out | awk '$3 == 0'
```

## Related

- [Linux-gated pull requests and uncurtailed rebuild runs](../../decisions/implemented/process/2026-12-03-linux-gated-pull-requests-and-uncurtailed-rebuild.md): why pull requests run the Linux jobs only.
- [Build releases only from verified commits](../../decisions/implemented/process/2026-12-03-release-only-verified-commits.md)

## Evidence

- **Source:** `.github/workflows/backend.yml` (the `if:` of `unit-windows` and `acceptance-windows`, and the order of the steps of `unit-windows`); the checks of pull request 605; the push runs of `Backend` from 48809442246 (`3c65c5821`) to 49326061666 (`11eb54609`). For point 4: run 49776368248 (`bcffb2d98`) and the Linux logs of the pull requests 603 (run 48870603159) and 606 (run 48874119934). For the open file in point 2: runs 51064438364 (`fc2301618`) and 51088016687.
- **Check:** read the Windows unit log of each of the eight runs; ran the DSH tests on macOS with the example above, then with the fix.
- **Observed outcome:** the same five tests failed in all eight runs. With `TMPDIR` not read, `TestDSHModelsAndWorkspaces/models_error_paths` got the scripted models instead of none, and 14 blocks of `dsh.go` and `dsh_models.go` were not covered; with the fix all DSH tests pass and both files are covered in full. For point 4: the Linux, macOS and Windows jobs of run 49776368248 listed the same 8 statements, and only the Windows job failed; the log of 603 listed 2 and that of 606 listed the same 8, both in green jobs. For the open file: `os.Rename` of the folder with the open `node.db` was refused with `Access is denied` on Windows only, and with a path that does not exist the same test passed there.
- **Limits:** the 14 blocks include those that the failed subtest never reached. The fix had not run on Windows when this was written.
