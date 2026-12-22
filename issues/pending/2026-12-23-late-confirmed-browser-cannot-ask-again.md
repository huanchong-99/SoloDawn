### 2026-12-23 · limitation · A browser that learns after the deadline that it was confirmed cannot go on

- Symptom: a browser asks to be added and is then closed or asleep; a device of the person confirms it within the 10 minutes; the browser comes back after them. It shows that nobody confirmed the sign-in, and "send again" fails. Found by reading and by the unit tests named below, not tried in a browser.
- Cause: a browser adopts the person only while its own request has not reached its deadline (`planning/contracts/envelope.md` section 6; `web/src/lib/account-server.ts`, `#adopt`; its test "does not adopt the person at its deadline exactly"), and the service refuses a new request of a device that the log already holds with 409 (`internal/rendezvous/login.go`, `request`).
- Status: open
