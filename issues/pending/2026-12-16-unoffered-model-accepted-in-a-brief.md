### 2026-12-16 · bug · A brief with a model that the assignee does not offer was accepted, and its task could never run

- Symptom: the secretary named a model by its plain name instead of the id its turn lists. The home accepted the brief, the person confirmed the card, and the task failed at its start, every time.
- Cause: `briefChoiceValid` (`internal/home/cmd_brief.go`, used for `task add` too) looks at the length and the characters only, and the first to refuse the name was the CLI, after the person had confirmed. The contract said that the home compares nothing with the list.
- Status: resolved by the pull request that adds this file: `propose_brief` and `add_task` are refused with the valid names (`internal/home/offers.go`; decision: `docs/decisions/implemented/bug-fix/2026-12-16-the-secretary-names-only-offered-models.md`).
