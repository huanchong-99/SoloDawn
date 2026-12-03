---
title: "An AI acting for a person must be judged by its owner's authority, not by the AI's seat"
date: "2026-12-04"
category: "security-issues"
module: "internal/home"
problem_type: "security_issue"
component: "authorization"
symptoms:
  - "A secretary owned by a non-admin member could settle a decision card addressed only to other people or admins"
root_cause: "wrong_authorization_subject"
resolution_type: "design_fix"
severity: "high"
applies_when:
  - "Adding an action that lets an AI (such as the secretary) decide or act on behalf of a person"
  - "Checking who may settle, approve, or answer a card in `internal/home`"
tags:
  - "authorization"
  - "secretary"
  - "owner-authority"
  - "decision-card"
---

# An AI acting for a person must be judged by its owner's authority, not by the AI's seat

## Problem

When rc.16 introduced secretary-first decision handling (`asked` cards and `act` `settle`), checking only that the actor holds the secretary seat would let a secretary settle a question that its owner has no authority to answer (for example, a card addressed to other people when the secretary's owner is not an admin and not in `to`).

## Symptoms

- An AI holding the secretary seat could exercise decision authority broader than the person who owns it.

## What did not work

- Authorising `settle` solely on `member.Role == "secretary"` without checking the secretary's owner against the card's own decision rule.

## Solution

Bind the secretary's authority to its owner's (`planning/contracts/messages.md` 3.3, `planning/contracts/commands.md` 1.4):

1. A decision card is created in state `asked` only when the secretary's owner could decide that card themselves (the owner is in `to`, or is an admin of the group).
2. `act` `settle` is accepted only when the secretary's owner passes the same rule that lets a person answer that card.

## Why this works

An AI has no key or authority of its own (`planning/architecture.md` section 4); its host signs on its behalf for its owner. Judging delegated actions by the owner's own rule for that action prevents privilege escalation through an AI's role in a group.

## Prevention

- For any new action where an AI acts or decides on behalf of a person, reuse the person's authorization predicate evaluated on the AI's owner, never a separate seat-only check.

## Related

- `planning/contracts/messages.md` section 3.3.
- `planning/contracts/commands.md` section 1.4.
- `planning/architecture.md` section 4 ("Trust model").

## Evidence

- **Source:** PR #565 (independent review commit `2e9e0d0f`, "the secretary acts within its owner's authority").
- **Check:** Verified against `planning/contracts/messages.md` 3.3 and `planning/contracts/commands.md` 1.4.
- **Observed outcome:** Both card routing (`asked`) and `settle` are gated on whether the secretary's owner could decide the card themselves.
- **Limits:** Applies at the contract and home enforcement layer; home implementation lands in the S-HOME unit.
