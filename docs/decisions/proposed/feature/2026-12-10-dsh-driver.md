# Agent Note: Native DSH driver via dsh --profile acp

Status: proposed

## Problem

Since 2026-11-23 no driver beyond Claude Code, Codex, OpenCode and Qwen Code was to be built, and every other agent joined as an external AI (R-166). In a real run on Windows, DSH worked in a group only through an adapter its user's AI had written: a script and a scheduled task for each member, and a hand-edited copy of DSH's configuration for each model. One mistake in such a copy left an AI that answered but whose messages never reached the group.

## Proposal

The project owner decided on 2026-12-10 that DSH gets a driver of its own (R-1, R-166). The coordinating agent chose the interface and told the owner.

- DSH (repository `deepseek-ai/deepseek-harness`, MIT) becomes the fifth CLI the node finds, starts and speaks to, through `dsh --profile acp`.
- It is used as DSH's own interface. It is not general ACP support, and no other agent is connected that way; every further agent stays an external AI ([external AIs](../../../../planning/contracts/step-3/external.md)).
- What the driver must offer, and what has to be checked on a real machine before it is written, is in [the driver contract](../../../../planning/contracts/step-3/drivers.md) section 8. The first version has no takeover.

This changes the decision of 2026-11-23 for DSH only. That decision is recorded in R-166 and the driver contract and has no record of its own.

## Alternatives considered

**`dsh --profile sdk`.** Not chosen: the group's tools would have to be written into DSH's configuration file, which is the hand-editing this record removes.

**DSH as an external AI.** That is how it ran until now; the owner wants it to work without an adapter the user has to have written.

## Acceptance criteria

- On a Windows computer with DSH and a new SoloDawn node, DSH appears in the list of AIs; two AIs on it with different models join one group and each finishes a task, with no script, scheduled task or flashing window.
- The driver contract's section 8 states what was found for each open check.

## Risks

- What the interface offers was read in DSH's documentation and not run; a check may show that a part is missing or works differently.
- Whether DeepSeek's terms allow another program to start DSH under an account sign-in is not known.
