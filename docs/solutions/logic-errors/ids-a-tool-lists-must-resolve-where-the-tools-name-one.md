---
title: "Every id a tool lists must resolve, or be refused by its kind, wherever a tool takes that kind of id"
date: "2026-12-17"
category: "logic-errors"
module: "internal/host"
problem_type: logic_error
component: "host"
symptoms:
  - "An AI passes an id that a read tool just listed to another tool and gets `not_found: unknown … (valid: …)`"
  - "The valid list in the error names only some of the ids the read tool showed"
root_cause: "resolver_covers_stored_rows_only"
resolution_type: code_fix
severity: medium
applies_when:
  - "A read tool lists items of two origins under one id field, such as stored rows next to rows mapped from another table"
  - "Another tool argument names one of those items by the same id"
tags:
  - "host"
  - "mcp-tools"
  - "board"
  - "ids"
---

# Every id a tool lists must resolve, or be refused by its kind, wherever a tool takes that kind of id

## Problem
`board_read` lists the written entries of a section (`E-812`, `board` rows) and the tasks as entries (`T-12`, mapped from `task` rows, `contracts/board.md` 3.1). The `entry` argument of `board_put`, of `board_read` and of a `propose_brief` agreement went through one resolver over the `board` rows. In a real-model test an AI read its task as `T-5` and passed it as `entry`: the answer was `unknown entry "T-5" (valid: E-30, …)`, and the AI spent three steps finding out what it could do.

## Cause
The resolver was written for the stored kind only. The mapped kind shares the id field of the listing, so the model reads both as one namespace; the resolver called a listed id unknown, and the error's valid list hid the other kind.

## Solution
Decide, for every argument that names an item, what each listed kind means there, and code it in the shared resolver: resolve the kinds that make sense (`board_read` `entry` `T-12` answers the task as listed), and refuse the others by their kind with what to use instead (`board_put` `entry` `T-12` is `bad_request`: a task moves with the task tools, `refs` can name it). Say the same in the tool's description, which is what the model reads before it calls.

## Prevention
When a listing mixes origins, test each tool argument that names an item with one id of every origin the listing shows (`TestBoardToolsTakeTheTaskIDsBoardReadShows` in `internal/host/tools_board_test.go`).
