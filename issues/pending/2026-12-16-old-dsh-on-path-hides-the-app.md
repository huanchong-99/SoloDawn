### 2026-12-16 · limitation · an outdated `dsh` on PATH hides the one in the desktop app

- Symptom: with a `dsh` on `PATH` that is too old to have the `acp` profile, and a current desktop app beside it, every DSH turn fails and the model list is empty. Since pull request 625 the chat gives the reason in DSH's words (`Error: dsh: profile "acp" does not exist; …`), found among the stack and the Node version that follow it, where it said `EOF`.
- Cause: `dshDriver.Binary()` (`internal/host/dsh.go`) takes `PATH` first and looks at the app only without it. The other order was tried and left: a person who puts a `dsh` on `PATH` means that one, and the tests that put a stand-in there would start the real app on a computer that has it.
- Status: open. To settle if it happens to someone: take the app's CLI when the one on `PATH` has no `acp` profile.
