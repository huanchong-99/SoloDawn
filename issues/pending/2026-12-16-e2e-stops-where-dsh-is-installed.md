### 2026-12-16 · limitation · Browser end-to-end tests stop at onboarding on a computer with DeepSeek Harness installed

- Symptom: on a Mac with the DeepSeek Harness app, two scenarios of `web/e2e/accounts-invite.spec.ts` failed in their first step with `expected +0 to be 1` at `finishOnboarding` (`web/e2e/direct.ts`). The page is connected and reads "Found: Claude Code, Codex, DSH".
- Cause: the test node finds the real app by its fixed path (`dshAppBundle`, `internal/host/dsh.go`), which the test's own `HOME` and `PATH` do not hide. Onboarding then asks for the account type of DSH too, and the helpers answer only for Claude Code and Codex (`pairOnOnboarding`, `web/e2e/accounts-fixture.ts`). The other end-to-end files answer the same two; that they fail too is read from the code, not run.
- Status: open. CI runners do not have the app. With DSH answered in a throwaway copy of the test, its scenario passed on the same Mac.
