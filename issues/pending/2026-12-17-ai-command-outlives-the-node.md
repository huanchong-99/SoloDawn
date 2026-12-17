### 2026-12-17 · limitation · a shell command that an AI is running goes on after its node has ended

- Symptom: a node was ended with SIGTERM while a DSH member ran a shell command. The command, started by DSH as `bash -c`, and the browser it had started went on. Pausing the group before that ends the command.
- Cause: the CLI runs in a session of its own (`detachTerminal`, `internal/host/command_unix.go:13`), and only the cancel of its start kills that session. When the node ends, the CLI sees its input close and ends by itself; nothing ends what it had started. Seen with DSH on macOS; whether another CLI ends its own commands then was not tried.
- Status: open
