### 2026-12-04 · bug · Login refusal is lost when `acct.deny` arrives before the asking device subscribes on `/rv`

- Symptom: when a second browser signs in and an already-signed-in device refuses the request quickly (or while the new browser is reconnecting), the new browser never shows "This login was refused" and remains on "Waiting for confirmation" until the 10-minute deadline.
- Cause: `web/src/lib/boot.ts:102` calls `POST /api/login` inside `service.start(failed)` before `wire.own(...)` connects `/rv` and sends `acct`. When `POST /api/login/deny` arrived before `c.acct` was true, `accounts.done` (`internal/rendezvous/login.go:115-124`) dropped `login.done{OK: false}` instead of queuing it.
- Status: resolved in PR #592 (kept in memory until the asking device sends `acct` or the request deadline passes; see `docs/solutions/logic-errors/one-shot-ws-frame-before-client-subscribes.md`).
