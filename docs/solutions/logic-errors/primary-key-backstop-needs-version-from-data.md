---
title: "A primary-key version backstop works only when the version comes from the entry data, not from its slice position"
date: "2026-12-04"
category: "logic-errors"
module: "internal/store"
problem_type: "logic_error"
component: "database"
symptoms:
  - "Passing an already-stored log entry to `Extend` inserts it at `end + 1` instead of failing on `PRIMARY KEY (user, ver)`"
  - "The primary-key backstop against duplicate versions never fires"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "Storing versioned log entries in a table whose primary key `(owner, ver)` is expected to reject duplicate or out-of-sequence versions"
tags:
  - "sqlite"
  - "primary-key"
  - "device-log"
  - "store"
---

# A primary-key version backstop works only when the version comes from the entry data, not from its slice position

## Problem

`planning/contracts/account.md` section 10 relies on `PRIMARY KEY (user, ver)` on the `copy` table as a backstop so that inserting an entry whose version already exists fails with an error. If the store computes `ver` from the entry's position after the current end of the table (`end + i + 1`), every insertion uses a fresh version number and the primary-key constraint can never detect a duplicate or stale entry.

## Symptoms

- An entry whose payload carries an already-stored `ver` would be inserted under a newly synthesized `ver` instead of failing the primary-key constraint.

## What did not work

- Computing `ver = lastVer + i + 1` from the slice index without reading `ver` from the entry's payload.

## Solution

Read `ver` from each entry's own payload (`encoding/json`) in `Bind` and `Extend` (`internal/store/accounts_log.go`):

1. Insert the row using the entry's own `ver`, so a `ver` that is already stored fails on `PRIMARY KEY (user, ver)`.
2. Also reject a `ver` that does not equal `end + i + 1`, rolling back the entire transaction on either failure.

## Why this works

When the primary-key column holds the version attested inside the signed entry itself, the database constraint directly enforces uniqueness of entry versions rather than merely numbering rows.

## Prevention

- Whenever a schema's primary key is intended as a backstop for a sequence or version number, extract that key from the stored data rather than generating it from the current table length.

## Related

- `planning/contracts/account.md` section 10 ("One writer per person").
- `internal/store/accounts_log.go`.

## Evidence

- **Source:** PR #562 (`internal/store/accounts_log.go` and `internal/store/accounts_test.go`).
- **Check:** Unit tests in `internal/store/accounts_test.go` verify that a held `ver` fails on the primary key and a non-contiguous `ver` rolls back the transaction.
- **Observed outcome:** `go test -race -cover -count=1 ./internal/store/` passed with 100% statement coverage and 0 surviving mutants.
- **Limits:** Assumes the caller still verifies the entry signature and log continuity (`internal/identity`); the store reads `ver` only to key and check contiguity.
