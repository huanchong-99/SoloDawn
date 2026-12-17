### 2026-12-17 · limitation · the web half of the mutation gate mutates only committed files

- Symptom: none seen in a run; found by reading the gate. `finish.py` is to be run before the final commit (`AGENTS.md`), and then the changed web files of the work are not mutated.
- Cause: the `[mutation]` command of `.project-standard/gates.toml` lists the web files for Stryker with `git diff --name-only --diff-filter=AM "$b" HEAD`, which compares the merge-base with the last commit and ignores the working tree, while its Go half (`mutation.py`) measures the session's task, committed or not. A task whose web changes are not committed yet passes the web half with nothing mutated; a task whose earlier commits are on the branch has those mutated too.
- Status: open. Until the command changes (a rules proposal), commit web changes before running `finish.py` so that they are mutated; on branch `fix-handover-web` they were committed and Stryker ran on them.
