### 2026-12-17 · limitation · the mutation gate runs into its 1800 s limit on a branch with many host changes

- Symptom: `finish.py` on the branch of pull request 625 ended with `mutation (fail): command exit 124` after 1800 s, without a verdict. The branch's own 57 mutants took 40 minutes on an idle 12-core Mac; nearly all are in `internal/host`, whose tests take about 35 s for each.
- Cause: `timeout = 1800` in `[mutation]` of `.project-standard/gates.toml` covers the whole run. After `origin/main` is merged into a branch that has a commit of its own, the session's task counts the merged commits as its changes too, so their mutants are added.
- Status: open. For a verdict run `python3 .project-standard/scripts/mutation.py --engine gremlins --since origin/main`, which measures the branch's own changes and has no limit for the whole run. `finish.py` cannot file such a task. A higher limit is a change of the rules.
