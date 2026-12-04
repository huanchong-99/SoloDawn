---
title: "A new kind of entry credential must end when the person becomes a member by any path or is removed"
date: "2026-12-04"
category: "security-issues"
module: "internal/home"
problem_type: security_issue
component: "service_layer"
symptoms:
  - "A person removed from a group connected again on an invitation by person they never used, and join answered ok"
  - "The group's member rows for that person went from 0 back to 1"
root_cause: "missing_permission"
resolution_type: code_fix
severity: high
applies_when:
  - "A new way to enter a group is added beside links, codes and member add_person"
  - "A credential stays stored while its holder enters the group some other way"
tags:
  - "invitation"
  - "membership"
  - "removal"
  - "joining"
---

# A new kind of entry credential must end when the person becomes a member by any path or is removed

## Problem

The invitation by person of rc.16 (people.md 2.7) ended only when a `join` on that invitation
succeeded. A person invited by account who came in by a code, a link or `member add_person`
left the invitation open for up to 7 days. Once an admin removed them, their browser was still
named by it, connected again as a joining peer and `join` let them back in.

## Symptoms

- After `member remove`, the removed person's device reconnected as a joining connection and
  `join` answered `ok`; the member rows of the person went from 0 back to 1 (Fable review of
  PR #574, reproduced with a probe test).

## What did not work

- Ending the invitation inside the `join` on it (`peopleNewJoin`): every other way in passes
  through `peopleEnter` and never reached that line.

## Solution

`peopleEnter` (`internal/home/cmd_people.go`), the one function every way in goes through, ends
the person's open invitations by person to the group (`peopleInvitedEnd`, `store.Tx.EndInvited`),
and `peopleRemoved` ends them too. The contract says so in people.md 2.4 point 5 and in the
"ends" list of 2.7.

## Why this works

The credential's life is bound to the fact it stands for, "this person is not a member yet",
rather than to one path into the group. Codes already had this rule for removal (2.4 point 5);
the new credential had been defined by its own success only.

## Prevention

- When a new entry credential is added, define its end as "the person became a member, by any
  path, or was removed", and test entering by every other path while it is open.
- Test "remove, then come back on the old credential": it must be refused.

## Related

- `planning/contracts/step-2/people.md` 2.4 and 2.7
- `docs/solutions/security-issues/replayed-answer-repeats-no-after-commit-step.md`

## Evidence

- **Source:** PR #574 security review; `internal/home/cmd_people.go` (`peopleEnter`, `peopleRemoved`).
- **Check:** `TestPeopleEnteringOrLeavingEndsInvitations` (`internal/home`) and
  `TestInvitedEndsWhenThePersonEntersAnotherWay` (`internal/node`); with the write removed the
  node test times out waiting for the invitation to end.
- **Observed outcome:** with the fix, the invitation is gone after a join by code or
  `add_person`, and the removed person's device is no joining peer and its `join` is `forbidden`.
- **Limits:** checked for codes, `add_person` and removal; a link join goes through the same
  `peopleEnter`.
