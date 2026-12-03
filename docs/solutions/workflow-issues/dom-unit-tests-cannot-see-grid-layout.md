---
title: "DOM unit tests cannot catch grid layout bugs: take wide and narrow screenshots before accepting a UI unit"
date: "2026-12-04"
category: "workflow-issues"
module: "web"
problem_type: "workflow_issue"
component: "testing_framework"
severity: "medium"
applies_when:
  - "A UI change adds elements to a CSS grid, or changes its columns"
  - "A UI unit is about to be accepted on the strength of its unit tests"
tags:
  - "css-grid"
  - "happy-dom"
  - "screenshots"
  - "acceptance"
---

# DOM unit tests cannot catch grid layout bugs: take wide and narrow screenshots before accepting a UI unit

## Context

PR #553 added the secretary's settings to each task of a brief (`BriefCard.svelte`). A task row
is a grid of three columns (`.split li`, `grid-template-columns: auto minmax(0, 1fr) auto`). The
new `.choice` block was a fourth child, so the grid placed it in the next row's first column, the
narrow number column. The functional commit's tests (`brief.test.ts`) passed; the design pass then
found "the task rows that collapsed into the number column" and gave the block the width under the
title (`BriefCard.svelte:478`, `.split li > :global(.choice) { grid-column: 2 / -1; }`).

## Guidance

- The web unit tests run in happy-dom (`web/vite.config.ts`), which, like jsdom, computes no
  layout: a test can find an element and its text wherever the grid puts it.
- Before accepting a UI unit, take screenshots at a wide and a narrow width (the rc.16 units used
  1440 × 900 and 390 × 844) of each changed screen, and look at them.
- When adding a child to a grid, give it a placement (`grid-column`) or check the auto-placement.

## Why this matters

Layout bugs pass every DOM test and reach review or the owner. A screenshot shows them at once.

## When to apply

- Every UI unit, before acceptance; every change that adds children to a grid or flex container.

## Related

- `web/design/README.md` (the design notes of each card).

## Evidence

- **Source:** PR #553, the functional commit and the visual pass ("Fixes the task rows that
  collapsed into the number column").
- **Check:** read the `.split li` grid and the `.choice` placement in
  `web/src/components/brief/BriefCard.svelte:433-437,478-480`.
- **Observed outcome:** without `grid-column: 2 / -1`, a fourth child of a three-column grid is
  auto-placed in the first column of a new row.
- **Limits:** no test pins the placement; the wide and narrow screenshots are the check.
