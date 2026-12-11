---
title: "Optional card-state field must propagate to every downstream status that copies from it"
date: "2026-12-12"
category: "integration-issues"
module: "proto"
problem_type: integration_issue
component: "api_layer"
symptoms:
  - "Ending a direct-started design meeting (start: true) produced an ended row without state.act, causing web/src/lib/peer.ts to drop the entire rows push on valibot schema validation failure"
  - "internal/proto.MeetingEndedState required Act as a non-pointer Envelope even though meetEnd copied state from MeetingStartedState where Act was nil"
root_cause: "missing_validation"
resolution_type: code_fix
severity: high
applies_when:
  - "Making a field optional on one card state struct or schema variant in internal/proto and web/src/lib/proto.ts"
  - "Adding a state transition in internal/home that copies fields from an earlier card status into a downstream status"
tags:
  - "proto"
  - "valibot"
  - "card-state"
  - "rows-push"
  - "golden-fixtures"
---

# Optional card-state field must propagate to every downstream status that copies from it

## Problem

When `start: true` let the secretary start a design meeting directly without a person's `act start`, `MeetingStartedState.Act` was made optional (`*Envelope` with `omitempty`) in Go and `act: v.optional(Envelope)` in `web/src/lib/proto.ts`. However, `meetEnd` in `internal/home/cmd_meeting.go` copies the `started` state's fields into `ended` (`Act` remains `nil`), while `MeetingEndedState.Act` stayed a required value `Envelope` and `web/src/lib/proto.ts` kept `...acted` (required `act`) on the `ended` variant. Because `web/src/lib/peer.ts` validates an entire `rows` push frame as a single valibot schema, one ended direct-started meeting row caused the web client to reject and drop the whole `rows` batch.

## Symptoms

- A self-started meeting (`body.start: true`) stored `state.status = "ended"` with no `act` field on the wire after `meetEnd`.
- Decoding that row with `p.MsgRow` or inside a `rows` `p.Frame` in `web/src/lib/proto.ts` failed because `MeetingState`'s `ended` variant still spread `acted` (requiring `act: Envelope`).
- Existing golden tests missed the mismatch because `row-msg-meeting-started-self` covered only the `started` status and no golden fixture exercised the `started -> ended` transition without `act`.

## What did not work

- Making `act` optional only on the `started` variant (`MeetingStartedState` and `MeetingState`'s `started` branch) and adding a golden fixture only for `row-msg-meeting-started-self` left the downstream `ended` state broken when the meeting finished.

## Solution

Share the optional-`act` field definition across every status reachable from the optional origin, and add a golden fixture and `rows`-push decode test for each downstream status:

1. In `internal/proto/messages.go`, change `MeetingEndedState.Act` from `Envelope` to `*Envelope` with `json:"act,omitempty"`.
2. In `web/src/lib/proto.ts`, share `const meetingStarted = { by: str, at: int, act: v.optional(Envelope), attendees: strs }` across both the `started` and `ended` variants of `MeetingState`.
3. Add the golden fixture `internal/proto/testdata/row-msg-meeting-ended-self.json` (updating `wire.json` and `web/src/lib/mock.ts`), decode it inside a `p.Frame` `rows` push in `web/src/lib/proto.test.ts`, render it in `web/src/components/meeting/meeting.test.ts`, and extend `features/home_meeting.feature` to end a self-started meeting and verify `state.act` is omitted on disk.

## Why this works

`web/src/lib/peer.ts` drops an entire `rows` frame when any row in `rows` fails valibot decoding, so wire schema drift on any reachable terminal status breaks live sync for the whole batch. Tracing the Go transition graph from the relaxed status (`started -> ended` via `meetEnd`) ensures every downstream Go struct and TypeScript variant accepts the omitted field, and a golden fixture per status guarantees Go and Web stay in lockstep.

## Prevention

- Whenever a card-state field becomes optional for one status, audit every downstream transition in `internal/home` that copies from that card's `State` and update every corresponding Go struct (`internal/proto/messages.go`) and Web variant (`web/src/lib/proto.ts`).
- Add a golden wire fixture under `internal/proto/testdata/` for each affected downstream status and decode it inside a `rows` `p.Frame` in `web/src/lib/proto.test.ts`.
- In Go acceptance tests, exercise the full lifecycle through terminal status (`started -> ended`) and assert the raw JSON omits the optional field.

## Related

- `internal/proto/messages.go` (`MeetingStartedState`, `MeetingEndedState`)
- `internal/home/cmd_meeting.go` (`meetEnd`)
- `web/src/lib/proto.ts` (`MeetingState`)
- `web/src/lib/peer.ts` (`rows` frame decoding)

## Evidence

- **Source:** Round-3 review finding M-1 on PR #609 (`slim/task-card`).
- **Check:** Verified `meetEnd` copies `card.State` fields into `ended` (`internal/home/cmd_meeting.go:374`), updated `MeetingEndedState` and `MeetingState`, regenerated `row-msg-meeting-ended-self.json` and `wire.json`, ran `features/home_meeting.feature`, `web/src/lib/proto.test.ts`, and `Stryker` on `src/lib/proto.ts`.
- **Observed outcome:** Direct-started meeting transitions cleanly to `ended` without `act` on disk, decodes inside a `rows` `p.Frame` in the web client, and renders as settled in `MeetingCard`.
- **Limits:** Applies to card states whose transitions copy fields from earlier statuses; terminal states reached only via a person's `act` (such as `skipped`) keep required `act`.
