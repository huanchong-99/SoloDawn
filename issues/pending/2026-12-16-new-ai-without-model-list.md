### 2026-12-16 · bug · The secretary did not know the models of an AI that had not worked yet

- Symptom: in a new group the secretary's turn has no `models:` line for the other AIs at the first request, so the first brief names no model.
- Cause: the line comes from the `offers` of the member row, which travel with the first `member status` of a connection (`memberOffers`, `internal/host/run.go`). `host.join` sent no status for an AI that the host starts itself, so there was none before its first turn or the next connection to the home.
- Status: resolved by the pull request that adds this file: `host.join` reports the state of every AI it adds (`joinFinishJoined`, `internal/host/join.go`).
