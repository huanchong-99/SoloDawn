---
title: "max_open counts sessions open at once on a whole computer, not the AIs a group may have"
date: "2026-12-04"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "The create-group dialog disables \"+ Add\" and the unticked CLIs once a computer has max_open chosen AIs"
  - "The dialog says a computer is full"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A screen reads `max_open` from a computer's `host.info`"
  - "A screen limits how many AIs can be added to a group or a computer"
tags:
  - "max-open"
  - "create-group"
  - "host-info"
---

# max_open counts sessions open at once on a whole computer, not the AIs a group may have

## Problem

The first version of PR #555 read `HostInfoPush.max_open` as the number of AIs a computer may
run: at that count the create-group dialog disabled "+ Add" and the unticked CLIs and said the
computer was full (`full()`, `create.ts`).

## Symptoms

- A person could not add a fifth AI on a computer with `max_open` 4, though the node runs any
  number of members.

## What did not work

- Counting only the managed AIs of the chosen computer against `max_open`: the count is still not
  what `max_open` limits.

## Solution

`max_open` only informs (`overLimit`, `web/src/components/groups/create.ts:6-16`): the dialog never
disables a choice, and when more chosen AIs are on a computer than it runs at once, one neutral
line under its CLIs says the others take turns (`CreateGroup.svelte:614-621`). The test
"never stops at max_open" (`create_copies.test.ts:143`) adds past the limit.

## Why this works

`max_open` is the number of sessions open at the same time on the whole computer, those in
takeover included. When it is reached, the node closes the open session that has waited longest
before it wakes another (`planning/flows/agent-turn.md:67-70`). A member beyond it sleeps and wakes
in turn; it is never refused.

## Prevention

- No screen uses `max_open` to cap "add AI" or the members of a group.
- Read a limit's meaning in `planning/` before turning it into a disabled control.

## Related

- `planning/flows/agent-turn.md`, step 5.

## Evidence

- **Source:** PR #555, commit "max_open informs instead of capping".
- **Check:** `pnpm exec vitest run src/components/groups/create_copies.test.ts src/components/groups/create.test.ts`.
- **Observed outcome:** past `max_open`, "+ Add" stays enabled and the turn-taking line shows.
- **Limits:** checked in unit tests and the demo; not against a real node at its limit.
