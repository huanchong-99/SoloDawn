# Agent Note: How DSH is signed in is DSH's own matter

Status: implemented

## Problem

The first DSH driver offered DSH's API-key models only, because DeepSeek's terms do not say whether another program may start DSH under an account sign-in ([2026-12-10](2026-12-10-dsh-driver.md)). A person who had signed in to DSH with a DeepSeek account got an empty model list, an AI marked as not signed in, and pages that said only an API key works, although DSH itself could run. The pairing page also asked how DSH signs in, with one answer to choose, and then showed "API key" for whatever the person used.

## Decision

The project owner decided on 2026-12-17 (translated): "Why should you care whether DSH costs money, or whether it is signed in? We do not. It is enough that DSH can be used. Whether it uses a third party or something else is not our concern; we only call the program." The coordinating agent worked out the rest and delegated the implementation.

- Every model that DSH lists is offered, whatever its provider. DSH counts as usable when it lists one beside the leftover model in use (`dshList`, `dshModels` in `internal/host/dsh_models.go`).
- The declaration stays `accounts` `["api_key"]`. On the wire that type means that the AI's owner may let others direct it without a confirmation each time (R-53). It does not say how DSH is signed in, and the pages show "DSH's own sign-in" instead (`accountLabel` in `web/src/lib/onboard.svelte.ts`).
- A CLI whose driver allows one account type is not asked about. The node declares the type itself when it finds the CLI (`onlyAccount` in `internal/host/caps.go`); this holds for OpenCode and Qwen Code too.
- One text serves every CLI that cannot sign in: it has no working sign-in or API key.

This reverses the part of the record of 2026-12-10 that offered API-key models only. The rest of that record stands.

## Alternatives considered

**Keep API keys only until DeepSeek's terms are clear.** That was the rule until now. The owner reversed it: the terms are between DeepSeek and the person who uses DSH, and the node starts the official program as its user would. The reading of the terms stays in [the driver contract](../../../../planning/contracts/step-3/drivers.md) section 8.

**A fourth account type for DSH, or all three types with a question.** Not chosen: a type only decides who may direct the AI, and for DSH there is nothing to decide. A new value would change a wire shape and every place that reads it.

**A special case for DSH where the account is declared.** Not chosen: the rule about a single type needs no name of a CLI.

## Consequences

- A DSH that is signed in with a DeepSeek account, or with another provider, works like one with a key. Turns are paid however that sign-in is paid; SoloDawn neither knows nor says so.
- The owner of a DSH AI can let others direct it, whatever pays for it. Nothing warns them that others then use their account.
- Whether DeepSeek accepts this use of an account sign-in is still not stated in its terms. If it ever forbids it, this record is the place to start from.
- The node asks DSH twice for its models, because its first answer can lack those of an account ([lesson](../../../solutions/integration-issues/first-answer-before-the-service-is-up.md)).
- A node from before this change leaves the only type open, and the pages then still offer the one answer.

## Verification

Measured on 2026-12-17 on macOS with the desktop app 0.3.0-rc.3 and an account sign-in, with a throwaway build of the same two changes to the model list: a secretary and two members finished tasks with DeepSeek's own models through the web page. What was run is in the driver contract, section 8. The change itself is covered with the fake CLI, which leaves the account's models out of its first answer as the real one does: `features/host_dsh.feature`, `internal/host/dsh_test.go`, `features/web_driver.feature`.

Not shown: a real model on Windows, and an account sign-in that has expired (`issues/pending/2026-12-11-dsh-expired-login-and-http-mcp.md`).

## Related

- [Native DSH driver via dsh --profile acp](2026-12-10-dsh-driver.md)
- [The driver contract](../../../../planning/contracts/step-3/drivers.md), sections 2, 5 and 8
