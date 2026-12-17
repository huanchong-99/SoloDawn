### 2026-12-17 · limitation · a DSH key that stands only in a project folder's `.env` is reported as missing

- Symptom: the pairing page and the computers page say that DSH has no working sign-in or API key, and its model list is empty, although a member that works in that folder answers. Checking again does not change it. Confirmed on DSH 0.3.0-rc.3: the models appear when DSH starts in the folder that holds the `.env`, and not when only the session's `cwd` names it.
- Cause: DSH reads the `.env` of the folder it is started in. The driver starts a member's DSH in the member's folder (`internal/host/dsh.go`), while the probe belongs to the computer and no folder (`UsableModels` in `internal/host/dsh_models.go`).
- Status: open. The key in DSH's own settings, in the `.env` of the DSH home or in the node's environment is seen. To settle if it happens to someone: let a turn that DSH completes outweigh an empty list.
