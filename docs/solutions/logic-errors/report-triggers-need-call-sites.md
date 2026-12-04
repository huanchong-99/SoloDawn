---
title: "Data reported to a remote party needs every trigger wired to a call site"
date: "2026-12-04"
category: "logic-errors"
module: "internal/host"
problem_type: logic_error
component: "host"
symptoms:
  - "An idle AI's member row keeps stale offers after its CLI's model list changes on refresh or background reprobe"
  - "The dedup helper already notices the change, yet no member status is sent until something else triggers one"
root_cause: "missing_trigger"
resolution_type: code_fix
severity: medium
applies_when:
  - "A contract requires reporting a local state change to a remote peer by piggybacking on an existing message"
  - "The field is added inside the message builder without checking every place the underlying state can change"
tags:
  - "host"
  - "offers"
  - "member-status"
  - "triggers"
---

# Data reported to a remote party needs every trigger wired to a call site

## Problem
`planning/contracts/commands.md` §1.9 requires the host to send `offers` in the first
`member status` after each `hello`, "and again when the list of that CLI in its `host.info`
changes". Adding `Offers` to `sendMemberStatus` with change deduplication (`offersPart.changed`)
satisfied the first trigger, but left an idle AI with stale `offers` whenever a manual
`host.info` refresh (`Agents(ctx, true)`) or the 60-second background reprobe (`agtReprobe`)
discovered a new model list.

## Cause
The implementation started from *what message the field rides on* (`sendMemberStatus`) rather
than *where the data changes* (`agtProbe`). Because `agtProbe` only updated the in-memory cache
(and `agtReprobe` only pushed `host.info`), nothing called `sendMemberStatus` when a CLI's
models changed.

## Solution
For any data reported to a remote party, list every trigger the contract names and verify each
one against an actual call site in the code:

1. Connection / `hello` → `flushHomeRuntime` → `sendMemberStatus` → `memberOffers`.
2. Model list change (manual refresh `agtProbe(refresh=true)` and background `agtReprobe`) →
   `agtProbe` compares the previous and new `agtFound` slices and calls `pushChangedOffers`,
   which sends `sendMemberStatus` for each local AI of each changed CLI while `offersPart`
   deduplicates against what that connection last sent.
