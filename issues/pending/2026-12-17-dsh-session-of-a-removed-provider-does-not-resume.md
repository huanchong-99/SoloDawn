### 2026-12-17 · limitation · a DSH session whose provider was removed cannot go on, even with another model

- Symptom: a member worked with a third-party provider, the person removed that provider from DSH and gave the member another model. Every turn in that session fails with `no adapter registered for provider "…"`. Confirmed on DSH 0.3.0-rc.3.
- Cause: DSH looks the session's last model up while it answers `session/resume`, so the call fails before the driver can set another one (`open` in `internal/host/dsh.go`).
- Status: open. Since pull request 625 the chat gives DSH's reason, where it said `Internal error`. What helps is the provider back in DSH, or a new session. To settle if it happens to someone: take that answer as `NoSession`, which starts a new session and loses the old one's context.
