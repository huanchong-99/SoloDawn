---
title: "State whether a store set parameter replaces or appends, and who serialises concurrent writes"
date: "2026-12-04"
category: "best-practices"
module: "internal/store"
problem_type: "best_practice"
component: "database"
severity: "high"
applies_when:
  - "Designing a database seam interface in a contract where a parameter carries a derived set (such as valid devices)"
  - "Implementing a store method whose caller judges invariants before calling the store"
tags:
  - "contracts"
  - "store-seam"
  - "revocation"
  - "concurrency"
---

# State whether a store set parameter replaces or appends, and who serialises concurrent writes

## Context

In `planning/contracts/account.md` section 10, `AccountStore.Bind` and `AccountStore.Extend` accept `valid []string` representing the person's current set of valid devices, while the store cannot import `internal/identity` to recompute that set itself. During the independent review of PR #561, two underspecified points were caught in the contract: it did not say explicitly that `valid` replaces the stored set rather than appending to it, and it did not name which layer serialises concurrent read-judge-write calls per person.

## Guidance

1. Whenever a store interface takes a parameter meaning "the current complete set", state explicitly that the store replaces the stored set as a whole (deleting existing rows for that owner before inserting the new set in the same transaction) rather than appending to it.
2. Whenever invariant checking lives outside the store transaction, state explicitly which layer serialises writes per person across read, judgement, and write.

## Why this matters

If a store implementation appends to `copy_device` instead of replacing it, revoking a device removes it from the signed log while leaving it in `copy_device`, silently defeating revocation at the store layer. If neither the store nor the caller serialises read-judge-write per person, two concurrent callers can judge against the same snapshot and overwrite or conflict on write.

## When to apply

- When specifying any `Store` seam in a contract whose method accepts a caller-derived set alongside log entries.
- When implementing a store write whose caller reads current state, validates entries, and then writes back.

## Examples

In `planning/contracts/account.md` section 10:

- "`valid` is the complete set of devices that are valid at the end of the log once those entries are appended, never a difference. The store deletes every `copy_device` row of that person and writes one per device of `valid`."
- "The account service serialises what it writes for one person: from the `Copy` it judges entries against to the `Bind` or `Extend` that stores the outcome, it lets no other request and no other frame write that person's copy."

In `extend` (`internal/store/accounts_log.go:119-121`), the store deletes every `copy_device` row of the person and inserts the new `valid` slice in the same transaction.

## Related

- `planning/contracts/account.md` section 10 ("`entries` and `valid`", "One writer per person").
- `internal/store/accounts_log.go:119-121`.

## Evidence

- **Source:** PR #561 (independent review of the account contract, commit `0f82312d` and follow-up on `planning/contracts/account.md`) and PR #562 (`internal/store/accounts_log.go:119-121`).
- **Check:** Verified against `planning/contracts/account.md` section 10 and `internal/store/accounts_log.go:119-121`.
- **Observed outcome:** `Bind` and `Extend` delete and re-insert `copy_device` for the person inside one transaction, and the service serialises writes per person.
- **Limits:** Caught in contract review before implementation; the append-only failure was not reproduced in code.
