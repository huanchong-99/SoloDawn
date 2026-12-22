### 2026-12-22 · limitation · A correction can come in one turn with other items, and the AI is told to end its turn after it

- Symptom: not observed. The instructions tell an AI to apply a correction, say what it changes and then end its turn. An AI that takes this word for word leaves the other items of the same turn undone, and none of them is given to it again.
- Cause: a jump item goes alone only while the turn it interrupted waits to go on (`itemsToGo`, `internal/host/deliver.go:1291`). Items held while the group was paused, or while the AI was offline, limited or taken over, go together afterwards, the correction first (`selectEligibleBatch`, `flows/agent-turn.md` step 6). A correction that finds the AI working or idle is not affected.
- To fix it, a turn whose first item is a jump would take the jump items alone; the others follow in the next turn.
- Status: open
