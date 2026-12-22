### 2026-12-23 · bug · A failed browser scenario prints no process logs

- Symptom: the CI log of a failed scenario of `web/e2e/accounts.spec.ts` has an empty `stderr` where the output of the rendezvous and the nodes belongs.
- Cause: `web/e2e/failures.ts` prints in `afterEach` what the nets that were stopped have logged (`web/e2e/nodes.ts`, `takeLogs`), and its comment says that a test stops its nets before that. Each step of a scenario is a test of its own, and the three specs of features stop their nets in `AfterEachScenario`, after the last step: nothing has been collected when the failed step is reported.
- Status: open
