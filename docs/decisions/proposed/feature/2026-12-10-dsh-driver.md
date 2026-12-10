# Agent Note: Native DSH driver via dsh --profile acp

Status: proposed

## Problem

Under the earlier rule of 2026-11-23 (R-166), only four CLIs (Claude Code, Codex, OpenCode, Qwen Code) had managed drivers and every other agent had to join as an external AI without node-managed start, takeover, approval routing, levels, or event-based usage reporting.

## Decision

Decided by the project owner on 2026-12-10 (changes R-1 and R-166, and `planning/contracts/step-3/drivers.md`):

1. **DSH becomes the fifth managed CLI with a driver.** DSH (repository `deepseek-ai/deepseek-harness`, MIT) is found, started and spoken to by the node through DSH's own interface, `dsh --profile acp`.
2. **Not general ACP support.** This uses DSH's own interface only; no other agent is connected through ACP. Every other further agent stays an external AI (R-166, `planning/contracts/step-3/external.md`).
3. **Contract staged with package C.** Only the product rules (R-1, R-166) and the driver-list statement in `planning/contracts/step-3/drivers.md` are recorded here. The DSH driver's own contract, capability table and flags are written with package C after checks on a real machine.

## Earlier records superseded

- Supersedes the 2026-11-23 owner decision recorded in R-166 and `planning/contracts/step-3/drivers.md` that no further managed driver beyond the first four would be built (no separate standalone decision file existed under `docs/decisions/` for that 2026-11-23 rule).

## Consequences

- Package C implements the DSH driver and adds its verified driver contract after real-machine checks.
- All other agents without one of the five drivers continue to join as external AIs.
