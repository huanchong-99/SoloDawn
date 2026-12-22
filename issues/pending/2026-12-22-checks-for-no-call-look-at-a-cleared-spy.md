### 2026-12-22 · bug · Some checks that something was not called look at a spy that was cleared

- Symptom: `web/features/guide.spec.ts`, "no element of the guide has a running animation", passes although `animate` was called in the step before: with a call added there the spy had counted one, and the step still passed. `web/features/stop.spec.ts` checks in two places in the same way that the panel was not hidden (read, not tried).
- Cause: Vitest 5 clears the calls of spies before each test, and each step of a scenario is a test (`docs/solutions/test-failures/a-spy-forgets-its-calls-between-the-steps-of-a-scenario.md`).
- Status: open
