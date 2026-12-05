# Agent Note: Team-plan seats require per-request confirmation like personal subscriptions

Status: implemented

## Problem

An AI member whose `account` is `team` behaved like `api_key` under R-53: its owner could list
colleagues in `allow` and let them direct it without a per-request `confirm` card, and the host
labelled their messages as `instruction` (`internal/home/cmd_confirm.go`,
`internal/host/turn_info.go`). In the web client, `team` omitted the personal-account allow-list
hint, the member account note, and the secretary warning.

On 2026-12-05, checking the vendors' official terms showed that a team-plan seat is assigned to
one named person rather than shared across colleagues:

- Anthropic Team and Enterprise seats are assigned to individual named users and may not be shared
  or used by others (https://support.claude.com/en/articles/12004354-purchase-and-manage-seats-on-team-plans).
- OpenAI's Services Agreement (section 3.2) assigns each end-user account to a single end user
  (https://openai.com/policies/services-agreement/).
- By contrast, Anthropic explicitly permits an organization's own API key to be used by its
  authorized users, with usage billed to the key owner
  (https://code.claude.com/docs/en/legal-and-compliance).

## Decision

Decided by the project coordinator on 2026-12-05:

1. **`personal` and `team` behave identically for authority.** Only the AI's owner has standing to
   direct it without confirmation (R-51). Any request from another person creates a `confirm` card,
   and `allow` is kept on the member row with no effect.
2. **`api_key` is unchanged.** Only an `api_key` AI honours its owner's `allow` list without
   per-request confirmation (R-53).
3. **The `team` account type stays.** Owners still declare `team` when a CLI is signed into a team
   seat; only its authority rule changes.
4. **Web client and docs match.** The allow-list editor note, the member account note, the
   secretary warning, the pairing/external hints, and the rules and contracts treat `team` the same
   as `personal` and point shared secretaries to `api_key`.

## Alternatives considered

**Keep `team` on the allow list.** Rejected because letting colleagues direct a named team seat
without the seat holder's per-request confirmation conflicts with the vendors' single-user seat
terms verified on 2026-12-05.

**Remove the `team` account type.** Rejected because knowing whether a CLI runs on a personal
subscription, a team-plan seat, or an API key remains useful to the owner and avoids a wire-shape
change.

## Consequences

- Teams that want colleagues to direct an AI or a shared secretary without per-request confirmation
  cards must use an `api_key` account.
- Existing `team` members with entries in `allow` keep those entries on disk, but the home ignores
  them and raises `confirm` cards until the owner switches the account to `api_key`.

## Verification

- Go unit tests: `internal/home` (`cfmEnough`, `cftAsks`, `cfmMeetCards`, and mention gating) and
  `internal/host` (`wordEnough` and turn label composition) verify that a listed user on a `team`
  AI gets a `confirm` card / `information` label while an `api_key` AI honours `allow`.
- Go acceptance: `features/s2_confirm.feature` (A9.14) verifies that switching a listed AI to
  `team` produces a `confirm` card while `api_key` delivers without one.
- Web tests: `AllowEditor.svelte`, `groupinfo/trust.ts`, `MemberPanel.svelte`, and
  `web/features/confirm.spec.ts`, `trust.spec.ts`, `member.spec.ts`, plus `details.test.ts` and
  `setup.test.ts` verify the UI behaviour and copy for `personal`, `team`, and `api_key`.
