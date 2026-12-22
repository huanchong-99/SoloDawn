### 2026-12-22 · bug · The search for documents walks through the home folder of an AI that works there

- Symptom: not observed, found by reading. An AI may have the user's home folder as its folder, or one above it. The host then looked through `~/Library`, Desktop, Documents and Downloads before each turn of a task, after each command and at the end. macOS asks the person at that computer for permission in the node's name, and the turn waits for the answer.
- Cause: `listDocs` (`internal/host/live_docs.go:26`) walked whatever folder the session has.
- What it costs: a document that a command writes in such a folder is not shown, unless a file tool changed it before.
- Status: resolved in this change: `holdsNoDocs` leaves such a folder out. Test: `TestLiveDocumentsInTheHomeFolder` in `internal/host`. Not tried with a real home folder, because that would open those windows.
