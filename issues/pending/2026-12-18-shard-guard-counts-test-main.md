### 2026-12-18 · bug · The shard guard counts a `TestMain` in `features/` as a top-level test

- Symptom: the Backend job `test` failed on pull request #636 at "Every acceptance test and scenario in one shard on every OS": the top-level tests read from the source listed `TestMain`, and `go test -list` did not.
- Cause: `.github/scripts/shardguard/main.go` (`topTestName`) took every function named `Test…` with one parameter as a test. `features/` had no `TestMain` until #636 added one to remove the fake DSH build; `go test` runs `TestMain(m *testing.M)` as the package's setup and never lists it.
- Status: resolved in #636: `topTestName` skips `TestMain`.
