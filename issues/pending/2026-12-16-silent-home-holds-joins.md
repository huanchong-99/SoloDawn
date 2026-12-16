### 2026-12-16 · limitation · A home that stays connected and does not answer holds every `host.join` of the node

- Symptom: while a home answers neither `member add_ai` nor the first `member status` of a join, that join does not end, and the joins to other groups and homes wait behind it. Found by reading the code, not seen in a run.
- Cause: joins run one at a time (`joinPart.joining`, `internal/host/join.go`), and the lock is held across both requests. They end with the context of the command, but the node gives every host command the context of its connections, which lasts as long as the node (`sesDispatchHostCmd`, `internal/node/session.go`), so neither a time limit nor the browser that left ends them. The end of the connection to that home does.
- Status: open. `member add_ai` was sent this way before; since 2026-12-16 the report after it is as well.
