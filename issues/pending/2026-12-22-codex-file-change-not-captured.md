### 2026-12-22 · known limitation · The Codex file changes the driver reports were never seen in a turn of the real CLI

- Symptom: the driver turns a `fileChange` item into `Did` events with the path, the hunks and the text before (`codexEdits` in `internal/host/codex.go`), but its tests use items written after the schema and the published source of Codex 0.174.0, not a capture. The same holds for the command actions `read`, `search` and `listFiles`, for `webSearch` and for tool calls of other MCP servers.
- Cause: the one turn meant to capture them ended with `unauthorized` before the model did anything, because the sign-in of the Codex CLI on the test computer had been revoked.
- To check in one turn once Codex is signed in: let it add a file, change one line of it and rename it, and read one file. Compare `path` (absolute?), `diff` for `add` and `update`, the `Moved to:` tail, and the `commandActions` with `planning/contracts/drivers.md` section 1.2, and keep the lines as a fixture in `internal/host/fakecli/testdata/`.
- Status: open
