# Agent Note: Native DSH driver via dsh --profile acp

Status: implemented

## Problem

Since 2026-11-23 no driver beyond Claude Code, Codex, OpenCode and Qwen Code was to be built, and every other agent joined as an external AI (R-166). In a real run on Windows, DSH worked in a group only through an adapter its user's AI had written: a script and a scheduled task for each member, and a hand-edited copy of DSH's configuration for each model. One mistake in such a copy left an AI that answered but whose messages never reached the group.

## Decision

The project owner decided on 2026-12-10 that DSH gets a driver of its own (R-1, R-166). The coordinating agent chose the interface and told the owner.

- DSH (repository `deepseek-ai/deepseek-harness`, MIT) is the fifth CLI the node finds, starts and speaks to, through `dsh --profile acp` (`internal/host/dsh.go`, registered as `dsh` next to `claude`, `codex`, `opencode` and `qwen`).
- It is used as DSH's own interface. It is not general ACP support, and no other agent is connected that way; every further agent stays an external AI ([external AIs](../../../../planning/contracts/step-3/external.md)).
- What the driver offers, and what was checked on a real machine, is in [the driver contract](../../../../planning/contracts/step-3/drivers.md) section 8. The first version has no takeover (`TakeoverNone`; `Interactive` returns an error). It declares `accounts` `["api_key"]`, permission levels 1 and 3 (presets `read-only` and `danger-full-access`, carried by the `--patch` file of every start; level 2 is refused at start), approvals over the connection, and no usage figures.

This changes the decision of 2026-11-23 for DSH only. That decision is recorded in R-166 and the driver contract and has no record of its own.

This record left open whether DeepSeek's terms allow another program to start DSH under an account sign-in, and its driver left out the models of an account. The owner settled that on 2026-12-17: [how DSH is signed in is its own matter](2026-12-17-dsh-any-sign-in.md), and those models are offered. Two checks were never run (`issues/pending/2026-12-11-dsh-expired-login-and-http-mcp.md`).

## Alternatives considered

**`dsh --profile sdk`.** Not chosen: the group's tools would have to be written into DSH's configuration file, which is the hand-editing this record removes.

**DSH as an external AI.** That is how it ran until now; the owner wants it to work without an adapter the user has to have written.

## Consequences

- DSH appears in the list of AIs of a node that has it, on `PATH` or, on macOS and Windows, in the desktop app's own folder. Two AIs on DSH with different models can join one group and each finish a task without an adapter script, a scheduled task or a hand-edited DSH configuration.
- Until 2026-12-17 only DSH's API-key models were offered. Since then every model that DSH lists is ([record](2026-12-17-dsh-any-sign-in.md)).
- What the interface offers was first read in DSH's documentation; the driver contract records what was then run on macOS, on Windows and in a Linux VM and what stays `[unverified]`: the desktop app on Linux, a turn with a real model on Windows, an expired account sign-in, MCP over HTTP, and live usage figures.
- A `dsh --profile acp` run creates `~/.dsh/profiles/acp` on the machine, and a run without network access hangs the next prompt (both in the contract).

## Verification

Checked on 2026-12-16 against `main` at `11eb54609`, by reading the code and the scenario files; the scenarios were not run for this record. The levels were corrected later that day: the first version declared level 1 only, while every session of 1.0 runs at level 3 (R-40), so DSH could not take a turn in a group (`issues/pending/2026-12-16-dsh-cannot-start-in-a-group.md`). The DSH scenarios were run for that correction.

- Driver: pull request 605 (`internal/host/dsh.go`, `dsh_models.go`, a fake CLI under `internal/host/fakecli/dsh/`). Web listing: pull request 607 (the label `DSH` in `web/src/lib/onboard.svelte.ts`; the member and driver tests use `dsh`).
- `features/host_dsh.feature` has the scenarios for a DSH member of a group that writes a file and finishes its task; a read-only member whose request for more is refused without a card; discovery with version, capabilities and models; two DSH members with different models and Chinese text; resume by session id; cancel of a running turn; a permission request passed to the host and answered; and DSH as the secretary. They run against the fake CLI.
- Real DSH: `TestDSHLive` (`features/host_dsh_live_test.go`) takes the installed desktop app 0.3.0-rc.3 through a group and through the driver with a scripted model. It passed on 2026-12-16 on macOS and, started by the workflow `DSH live`, on GitHub's Windows runner with the app installed by its own installer and no `dsh` on `PATH`.
- Not shown: two DSH AIs with different real models that each finish a task on a person's own Windows computer.

## Related

- [How DSH is signed in is DSH's own matter](2026-12-17-dsh-any-sign-in.md), which reverses the part about API keys only
- [The driver contract](../../../../planning/contracts/step-3/drivers.md), section 8
- [External AIs](../../../../planning/contracts/step-3/external.md)
