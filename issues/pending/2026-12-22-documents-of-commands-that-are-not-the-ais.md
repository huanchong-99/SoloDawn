### 2026-12-22 · known limitation · A document that a command changed is found by looking at the folder, and that has gaps

- Symptom: while a task runs, up to eight documents that somebody else changes in its folder, or that a `git pull` brings, are shown as written by the AI and count as its edits. A document that a command only touched counts as well, though its text is the same and is not sent again. In the view of one task, the first change of a document that an earlier task wrote has no marks.
- Cause: no CLI tells which files a command changed, so the host compares the documents in the folder by time and size (`wrote` in `internal/host/live_docs.go`); it cannot see who changed them. The view of one task reads only the steps of that task, so the page does not have the version before (`web/src/components/live/Paper.svelte`).
- Status: open
