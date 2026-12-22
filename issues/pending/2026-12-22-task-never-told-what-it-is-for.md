### 2026-12-22 · bug · A task that is interrupted at its very start is never told what it is for

- Symptom: seen with the real DSH. A person corrected a sentence of a finished document, and the AI started a task for it whose plan held the exact new sentence. A second correction came at once. The first task went on afterwards, looked its own title up in the list and wrote a sentence of its own. The page said that it had changed the document.
- What happened, from the table of the home and the session file of DSH:
  - 17:57:54.270 the first prompt of the task, with its plan, goes to DSH.
  - 17:57:54.271 DSH begins the turn.
  - 17:57:54.277 the turn ends as `aborted`: the second correction took its place. DSH had not written the prompt into the conversation, which it does when it asks its model.
  - 17:58:02.580, after the turn of the second correction, the turn that goes on: "You were interrupted by a message that came first. Continue the task." It is the first message of that session. The model had no plan, no thread and none of the instructions of a task session.
- Cause: what a turn told counted as known from the moment it was written. `isFirstTaskTurn` (`internal/host/turn.go`) takes a CLI session for a model that has the first prompt, `commitTurnItems` (`internal/host/deliver.go`) acknowledges the items before the write, and the drivers of DSH and Qwen Code cleared the instructions when they had sent them once. So the messages of any turn, a correction or an assignment included, were lost when it ended before the model was asked: by a message that jumped the queue, a pause, "all offline", a crash, a CLI that did not start, or the end of the node.
- Status: resolved in this change. The session keeps what it is told until something comes back for it, and its next turn tells it again, whole, before what is new (`internal/host/told.go`; `planning/flows/agent-turn.md` step 7). Tests: `TestDSHIsToldAgainWhatItWasInterruptedBeforeItsModelRead` with a fake DSH that forgets as the real one did, `internal/host/told_test.go` for each way a turn ends, and "Alex's correction comes before Nova has read the task for Pat's, and Pat's is still done as Pat said" in `features/e2e_live.feature`; the first and the last fail on the old code. Not yet seen with the real DSH.
- The rule holds for every driver. Only DSH was seen to lose a prompt. Claude Code, Codex, OpenCode and Qwen Code were not measured; if one of them keeps the prompt, its model reads the text twice.
- What stays, all of it read from the code and none of it seen:
  - OpenCode and Qwen Code report neither words nor actions. A turn of theirs that worked and was interrupted is told again unless it called a tool of the node.
  - A person's decision that is written into a running turn of Codex is not kept: when that turn ends before the model has read it, it is lost.
  - A lost text that makes the next turn longer than 128 KiB is not told again.
  - A turn that tells two corrections again has both. If its AI starts a task for each, the first task has both on the page, as with two messages in one turn.
  - After a restart of the node nothing continues a group session that was interrupted: what it was told in vain comes with its next message.
