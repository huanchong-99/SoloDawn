### 2026-12-22 · bug · A correction that changed a file is said to have changed nothing when a second one interrupts it

- Symptom: an AI changes a document for a correction, and a second correction interrupts that turn before it ends. When the AI has gone on and ended, the first correction says "answered, no file change seen", beside the change itself.
- Cause: the interrupted turn ends with `edits` 1 and the correction gets `stopped`. The turn that goes on takes over the message and ends `completed` with `edits` 0, and `liveFix` (`internal/home/live.go:160`) wrote the count of that last step alone.
- Not on the host: an `end` has one number for all its messages. Had the turn that goes on added the edits of those before it, the edits of the task from before the correction would count for the correction too.
- What stays: after an interruption the turn that goes on is for the correction and for the rest of the task, and its edits count for the correction (`planning/contracts/live.md` section 6).
- Status: resolved in this change: the home adds up the edits of every turn that had the message. Tests: `TestLiveFixAddsUpTheEditsOfInterruptedTurns` in `internal/home`, and "A second correction interrupts the first, and what Nova changed for the first still counts" in `features/e2e_live.feature`; both fail on the old code.
