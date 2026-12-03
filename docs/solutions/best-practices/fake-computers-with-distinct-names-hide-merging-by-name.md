---
title: "Fake computers that always have different names hide code that merges computers by name"
date: "2026-12-04"
category: "best-practices"
module: "web"
problem_type: "best_practice"
component: "testing_framework"
severity: "medium"
applies_when:
  - "Code lists, groups or deduplicates computers (or other devices) that the person names"
  - "Test fixtures make fake computers, each with its own name"
tags:
  - "test-fixtures"
  - "deduplication"
  - "devices"
---

# Fake computers that always have different names hide code that merges computers by name

## Context

The create-group dialog of PR #555 lists the computers a group spans (`computersOf`,
`web/src/components/groups/create.ts:22-30`). Two computers may share a display name (two laptops
called "MacBook Pro"). The fake computers in the dialog's tests each have their own name
(`makeNode('dev-ws', 'workstation', …)`, `makeNode('dev-lap', 'laptop', …)` in
`create_copies.test.ts`), so a version that deduplicated by name instead of by device would have
passed them all, and two computers would have shown as one.

## Guidance

- Deduplicate and key devices by their id, never by their name.
- Give at least one test two fake computers with different ids and the same name, and assert that
  both appear (`create.test.ts:45`, "names each computer once, by its device"):

```ts
const ws = { device: 'd1', hostName: 'MacBook Pro' };
const twin = { device: 'd2', hostName: 'MacBook Pro' };
expect(computersOf([ws, undefined, twin, ws])).toEqual([
  { device: 'd1', name: 'MacBook Pro' },
  { device: 'd2', name: 'MacBook Pro' },
]);
```

## Why this matters

Fixtures that differ in every field cannot tell which field the code keys on. A name is chosen by
a person and is not unique; merging by it drops a computer from the group's list.

## When to apply

- Whenever code builds a set, map or list of devices, members or homes from rows that carry both
  an id and a name.

## Related

- `web/src/components/groups/create_copies.test.ts` (the dialog's fake computers).

## Evidence

- **Source:** PR #555 (`computersOf` and its test, added with the shared-repository guidance of
  the create-group dialog).
- **Check:** `pnpm exec vitest run src/components/groups/create.test.ts`.
- **Observed outcome:** the test with two "MacBook Pro" computers expects both, in the order they
  were chosen; a version keyed by name returns one.
- **Limits:** the merged commits of PR #555 hold only the version keyed by device; the name-keyed
  failure was not reproduced for this lesson.
