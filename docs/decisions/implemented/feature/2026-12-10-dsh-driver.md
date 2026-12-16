# Agent Note: Native DSH driver via dsh --profile acp

Status: implemented

## Problem

Since 2026-11-23 no driver beyond Claude Code, Codex, OpenCode and Qwen Code was to be built, and every other agent joined as an external AI (R-166). In a real run on Windows, DSH worked in a group only through an adapter its user's AI had written: a script and a scheduled task for each member, and a hand-edited copy of DSH's configuration for each model. One mistake in such a copy left an AI that answered but whose messages never reached the group.

## Decision

The project owner decided on 2026-12-10 that DSH gets a driver of its own (R-1, R-166). The coordinating agent chose the interface and told the owner.

- DSH (repository `deepseek-ai/deepseek-harness`, MIT) is the fifth CLI the node finds, starts and speaks to, through `dsh --profile acp` (`internal/host/dsh.go`, registered as `dsh` next to `claude`, `codex`, `opencode` and `qwen`).
- It is used as DSH's own interface. It is not general ACP support, and no other agent is connected that way; every further agent stays an external AI ([external AIs](../../../../planning/contracts/step-3/external.md)).
- What the driver offers, and what was checked on a real machine, is in [the driver contract](../../../../planning/contracts/step-3/drivers.md) section 8. The first version has no takeover (`TakeoverNone`; `Interactive` returns an error). It declares `accounts` `["api_key"]`, permission levels 1 and 3 (`DSH_PERMISSION_MODE` `read-only` and `danger-full-access`; level 2 is refused at start), approvals over the connection, and no usage figures.

This changes the decision of 2026-11-23 for DSH only. That decision is recorded in R-166 and the driver contract and has no record of its own.

Open, and not decided by this record: whether DeepSeek's terms allow another program to start DSH under an account sign-in (`issues/pending/2026-12-11-dsh-account-terms-check.md`; until it is settled `accounts` stays `["api_key"]` and the driver leaves out account-signed-in models), and three checks that were never run (`issues/pending/2026-12-11-dsh-expired-login-and-http-mcp.md`, `issues/pending/2026-12-11-dsh-windows-path-utf8-window.md`).

## Alternatives considered

**`dsh --profile sdk`.** Not chosen: the group's tools would have to be written into DSH's configuration file, which is the hand-editing this record removes.

**DSH as an external AI.** That is how it ran until now; the owner wants it to work without an adapter the user has to have written.

## Consequences

- DSH appears in the list of AIs of a node that has it, on `PATH` or, on macOS, in the desktop app's bundle. Two AIs on DSH with different models can join one group and each finish a task without an adapter script, a scheduled task or a hand-edited DSH configuration.
- Only DSH's API-key models are offered; a person who signs in to DSH with an account does not get those models through SoloDawn until the terms question is settled.
- What the interface offers was first read in DSH's documentation; the driver contract records what was then run on macOS and in a Linux VM and what stays `[unverified]`. The unverified part is the Windows path of the desktop app, Chinese text over stdio and the absence of a console window on Windows, behaviour with an expired login, MCP over HTTP, and live usage figures.
- A `dsh --profile acp` run creates `~/.dsh/profiles/acp` on the machine, and a run without network access hangs the next prompt (both in the contract).

## Verification

Checked on 2026-12-16 against `main` at `11eb54609`, by reading the code and the scenario files; the scenarios were not run for this record. The levels were corrected later that day: the first version declared level 1 only, while every session of 1.0 runs at level 3 (R-40), so DSH could not take a turn in a group (`issues/pending/2026-12-16-dsh-cannot-start-in-a-group.md`). The DSH scenarios were run for that correction.

- Driver: pull request 605 (`internal/host/dsh.go`, `dsh_models.go`, a fake CLI under `internal/host/fakecli/dsh/`). Web listing: pull request 607 (the label `DSH` in `web/src/lib/onboard.svelte.ts`; the member and driver tests use `dsh`).
- `features/host_dsh.feature` has the scenarios for a DSH member of a group that writes a file and finishes its task; a read-only member whose request for more is refused without a card; discovery with version, capabilities and models; two DSH members with different models and Chinese text; resume by session id; cancel of a running turn; a permission request passed to the host and answered; and DSH as the secretary. They run against the fake CLI, not against a real DSH and not on Windows.
- Not shown: the first acceptance criterion on a real Windows computer (two DSH AIs with different models, each finishing a task, with no flashing window). `detachTerminal` in `internal/host/command_windows.go` sets `CREATE_NO_WINDOW`, but no run on native Windows confirms it, and the DSH desktop app's Windows CLI location is not searched (`Binary` looks at `PATH` and the macOS bundle only). This is open in `issues/pending/2026-12-11-dsh-windows-path-utf8-window.md`.

## Related

- [The driver contract](../../../../planning/contracts/step-3/drivers.md), section 8
- [External AIs](../../../../planning/contracts/step-3/external.md)
