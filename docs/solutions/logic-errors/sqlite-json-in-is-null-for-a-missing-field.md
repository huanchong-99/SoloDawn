---
title: "A SQLite test on a JSON field that a row may lack is NULL, not false"
date: "2026-12-04"
category: "logic-errors"
module: "store"
problem_type: "logic_error"
component: "database"
symptoms:
  - "Every write of a row without a `state` fails with `NOT NULL constraint failed: row.pending`"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "A generated or computed column tests a JSON field with `IN`, `=` or `<>`"
  - "Some rows of the table do not have that field"
tags:
  - "sqlite"
  - "json"
  - "null"
---

# A SQLite test on a JSON field that a row may lack is NULL, not false

## Problem

The store computes the `pending` column of each row in SQL from its JSON (`internal/store/put.go`).
When the decision state `asked` joined `pending` as an open card, the test
`d->>'$.state.status' IS 'pending'` became `d->>'$.state.status' IN ('pending','asked')`.

## Symptoms

- Writing any row without `state` (a member, a task, a plain message) failed with
  `NOT NULL constraint failed: row.pending`.

## What did not work

- Widening the test alone. `->>` gives NULL for a path the JSON lacks, and in SQL `IN` (like `=`)
  with NULL on its left is NULL, not 0. The old test used `IS`, which treats NULL as a value and
  gives 0, so the NULL only appeared with the rewrite.

## Solution

Wrap the test so a missing field counts as false:
`coalesce(d->>'$.state.status' IN ('pending','asked'), 0)`.

## Why this works

`coalesce` returns its first argument that is not NULL, so a row without `state` gets 0 and a
card gets 1 or 0 as before.

## Prevention

- Any SQL test on a JSON field that not every row has needs `IS` or `coalesce` before it feeds a `NOT NULL` column or a `WHERE` that must count it false.
- A store test that writes a row without the field catches it at once.
