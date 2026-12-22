### 2026-12-22 · known limitation · A document that was renamed or deleted stays in the live work as if it were there

- Symptom: An AI renames `a.md` to `b.md` with a command: the live page lists both, and `a.md` opens with its last text and can be corrected. An AI deletes `b.md` with a command: it stays listed too, and a correction such as "delete this file" can end with "answered, no file change seen", although the file is gone.
- Cause: `internal/host/live_docs.go:61` compares the documents that are there after a command with those before it, and looks only at what is in the new list. The new name of a renamed document comes as a document of its own, one that is gone sends no `doc` step, and a deletion by a command is not counted as an edit. `planning/contracts/live.md` does not say what a renamed or deleted document should look like. Found in a review and shown on the host.
- Status: open
