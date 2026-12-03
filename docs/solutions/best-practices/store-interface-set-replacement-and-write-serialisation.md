---
title: "State whether a store set parameter replaces or appends, and who serialises concurrent writes"
date: "2026-12-04"
category: "best-practices"
module: "internal/store"
problem_type: "best_practice"
component: "database"
symptoms:
  - "Revoking a device removes it from the signed log, yet `Owners(device)` still returns the person"
  - "Concurrent log extensions race on read-judge-write when neither the store nor the caller serialises writes per person"
root_cause: "underspecified_contract"
resolution_type: "documentation_fix"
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

## Problem

When a contract defines a database seam whose method takes a slice representing "the current complete set" (such as `valid []string` in `AccountStore.Bind` and `AccountStore.Extend`), leaving unstated whether the store replaces the stored set or inserts into it allows an implementation to append rows instead of deleting removed ones. In the account service, appending to `copy_device` would leave a revoked device listed as valid: `Owners` would still name its person, and the service would continue issuing relay credentials and forwarding `devlog` and `login` frames to it. Similarly, when the store does not judge entries itself, leaving write serialisation unstated lets concurrent read-judge-write sequences race.

## Symptoms

- A revoked device remains in `copy_device` after `Extend`, silently defeating revocation at the store layer.
- Two concurrent callers read the same stored log, judge against it independently, and overwrite or conflict on write.

## What did not work

- Naming the parameter `valid []string` without explicitly stating that it is the complete set and that the store must delete existing rows for that owner before inserting the new set.
- Assuming SQLite's single-writer lock alone serialises a read-judge-write cycle that spans `Copy` and `Extend`.

## Solution

Specify both contracts explicitly on the interface (`planning/contracts/account.md` section 10):

1. State that `valid` is the complete set of valid devices after the new entries are applied, never a diff, and that the store deletes every `copy_device` row for that person before writing one row per element of `valid` inside the same transaction.
2. State who serialises concurrent writes: the account service holds its writer lock from `Copy` through `Bind`/`Extend`, so no other request or frame writes that person's copy concurrently.

## Why this works

The store implementation cannot import `internal/identity` to recompute valid devices, so it relies on the contract to tell it the exact write semantics. Making replacement and write serialisation explicit removes ambiguity between the caller and the store.

## Prevention

- Whenever a contract interface accepts a derived set, write explicitly whether the store replaces the set as a whole or merges into it.
- Whenever invariant checking lives outside the store transaction, state explicitly which layer serialises read-judge-write.

## Related

- `planning/contracts/account.md` section 10 ("`entries` and `valid`", "One writer per person").
- `internal/store/accounts_log.go`.

## Evidence

- **Source:** PR #561 (independent review of the account contract, commit `0f82312d` and follow-up on `planning/contracts/account.md`).
- **Check:** Verified against `planning/contracts/account.md` section 10 and `internal/store/accounts_log.go`.
- **Observed outcome:** `Bind` and `Extend` replace `copy_device` for the person in one transaction, and the service serialises writes under its writer lock.
- **Limits:** Applies to any store seam where the caller computes derived state outside the store.
