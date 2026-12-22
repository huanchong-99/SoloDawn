### 2026-12-22 · limitation · A correction stays "got" when the node stops in the middle of the turn that has it

- Symptom: a client goes on saying that the AI has the correction and is working on it (`contracts/live.md` section 6), although the turn ended with the node.
- Cause: the messages of a running turn are in memory only (`livePart.turns`, `internal/host/live_send.go`), and a host that settles sends nothing more, so no `end` step names them. After a restart no turn goes on with them either. The contract accepts the loss of steps that were not sent; it does not say what happens to the `fix` of the message.
- Status: open
