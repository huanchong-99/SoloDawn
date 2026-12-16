### 2026-12-16 · bug · A task handed to an AI with another CLI keeps the model of the first one

- Symptom: a task with a model of its own is handed over (`task assign`, `set_task`, "hand over" in the task's menu) to an AI that runs another CLI. Its session starts with a model that CLI does not have, and the task fails at its start, each time. Found by reading the code, not seen in a run.
- Cause: row 11 of `planning/contracts/task-machine.md` sets the `assignee` and leaves `model` and `effort`, which "never change" after the task is created, and the host takes them for whoever the assignee is (`planning/contracts/step-3/profiles.md` section 9). The check of what an AI offers, which a brief and an added task go through since 2026-12-16 (`internal/home/offers.go`), is not made there.
- Status: open. To decide: whether a hand-over drops the choice, so that the task runs with the new AI's own setting, or carries a new one.
