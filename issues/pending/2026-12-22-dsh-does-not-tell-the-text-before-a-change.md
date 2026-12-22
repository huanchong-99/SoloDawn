### 2026-12-22 · known limitation · DSH does not tell the text a file had, so an edit can be shown without its change

- Symptom: a step for an edit by DSH can lack its hunks, and the first change of a document its text before, although the edit worked.
- Cause: DSH 0.3.0-rc.4 gives the text before a change in no line of its ACP interface. The driver reads the file when it reads the `tool_call` (`edits` in `internal/host/dsh.go`), 7 to 8 ms before DSH changes it. It came in time for all 7 file changes measured on an idle Mac; on a busy computer it can come too late, and then finds the new text and reports the edit without a change rather than a wrong one (`dshEdited`).
- Also not told by DSH: what a command had printed when its turn was cancelled, and anything of a message or a file while the AI still writes it.
- Not checked with the real CLI: `apply_patch` that moves or deletes a file or stops half way, `read_image`, `glob`, `web_search`, and `pwsh` with the rest of Windows. They follow the published source.
- Would end it: a DSH that sends a `diff` content or the text before with its result, as the protocol allows.
- Status: open
