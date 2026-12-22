### 2026-12-22 · limitation · One `internal` answer of the home ends the live work of that group until the host attaches again

- Symptom: after the home could not store one `live.put`, the group sees nothing more of the AIs on that computer, although the connection stays and the home works again. For AIs on the home's own computer that lasts until the node starts again, because they attach only then.
- Cause: the host drops the steps of a group and sends none for it after any error answer (`answered`, `internal/host/live_send.go:204`). The rule is `contracts/live.md` section 3, meant for a home from before that contract, which answers `forbidden` or `bad_request` to every `live.put`; `internal` (`internal/home/live.go:63`) is treated the same. It needs a failed write of the home's database, which stops more than live work.
- Status: open
