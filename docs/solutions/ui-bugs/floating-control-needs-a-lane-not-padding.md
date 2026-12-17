---
title: "A control fixed over a scrolled page needs a lane of its own, not padding or a raise"
date: "2026-12-17"
category: "ui-bugs"
module: "web/src/components/guide"
problem_type: ui_bug
component: "frontend"
symptoms:
  - "The folded guide pill covers the Save button of a form, a folder path or chat text"
  - "A test that the pill keeps clear of one control passes while other content is covered"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: medium
applies_when:
  - "A button, pill or banner is position: fixed over a page that scrolls under it"
  - "A check of such a control compares its box with one chosen element"
tags:
  - "layout"
  - "overlay"
  - "guide"
  - "chromium"
---

# A control fixed over a scrolled page needs a lane of its own, not padding or a raise

## Problem

The folded guide pill is fixed at the bottom right. The page under it runs to the bottom of the
screen, so whatever scrolls there passes under the pill. In a test of `bf128e918` it covered the
「保存」 button of the defaults form at 1360 px and a folder path at 390 px.

## Symptoms

- The pill covered page content at every width where content reached the bottom right corner.
- `features/guide.spec.ts` checked only that the pill and the composer's send button do not
  overlap. That check passed throughout.

## What did not work

- Padding at the end of the side column (76 px). It only lets the column's last line scroll
  clear of the pill. Every other line still passes under it.
- Raising the pill to 124 px over a chat. That kept it off the send button but put it over chat
  text and the side column's links (`issues.md`, the limitation of 2026-11-28).
- A lane that came and went with the pill. Opening the dock removed the pill, `main` grew by
  the lane, and the dock's own watch of the page's size (`observeDockLayout` in
  `web/src/lib/guide.svelte.ts`) took that for a change of the page and folded the dock at once
  ("auto-collapses on #/nodes at 1280 x 800" in `features/guide.spec.ts` timed out).

## Solution

The pill stands in a lane of its own (`web/src/components/guide/GuideDock.svelte`):

- While the guide shows, `main` ends 64 px above the bottom on a hairline, and the pill sits in
  that lane, 12 px from its edges.
- On a phone the lane sits on the bottom navigation, which drops its own hairline.
- Beside a group's side column (1024 px and wider), the chat keeps its height. The column ends in
  an opaque sticky band (`.side::after`, the last item of the flex column), and the pill keeps
  within the column.
- The lane hangs on an element that is there whether the guide is folded or open (the
  `.guide-layer`'s `lane` class), so opening or folding the guide never resizes the page.

## Why this works

Padding and a raise only move where the pill and the page meet. The cause was that the page owned
the pixels under the pill. Now the frame of the app owns them, or a band that paints over the
column's content, so nothing can scroll under the pill.

## Prevention

- Test what lies under a fixed control, not its distance from one element. Scroll each scroll
  container to the middle, then call `document.elementsFromPoint` at a few points inside the
  control. The first element that is not part of the control must be outside `main`, or the
  band itself. See "the folded pill covers nothing" in `web/features/guide.spec.ts`.
- Keep a reserved lane independent of which form the control takes; anything that watches the
  page's size will otherwise react to the control's own change.
- Run the check once against the old layout before trusting it. Injecting the old styles with
  `page.addStyleTag` made all five sizes fail.
- A box check (`boundingBox` of the control against a target's) must first scroll the target
  into view. A target below the edge of `main` is hidden there, yet its box can reach into the
  lane: `web/e2e/guide.spec.ts` failed in every CI browser at 1280 × 800 on a Save button at
  y 785-815 under a pill at y 748-788, while `main` ended at y 736. The old test had passed only
  because it never scrolled to the button, which then lay under the old pill.
  (`issues/pending/2026-12-17-guide-e2e-measured-a-button-below-the-page.md`)

## Related

- `issues/pending/2026-12-17-guide-pill-covers-content.md`
- `web/design/README.md`, "The guide pill"

## Evidence

- **Source:** the screenshots `02b-*` and `33-computers-390` of the rc17 check; task
  `e1fa43f2-c127-45e1-8947-90c3d0cd1b74`.
- **Check:** `npx vitest run features/guide.spec.ts -t "covers nothing"` in Chromium at
  1360 × 860, 390 × 844 (touch), 768 × 900, 1360 × 640 and 1024 × 640 (touch); then the same test
  with the old layout injected.
- **Observed outcome:** with the lane, the six points under the pill held only the lane at all
  five sizes. With the old layout, all five sizes found page content there (the Save button's
  row, inputs, the composer, side-column buttons).
- **Limits:** the "covers nothing" check runs in Chromium only. `web/e2e/guide.spec.ts`, with
  its box checks scrolled into view, passes in Chromium and Firefox; Apple WebKit only in CI.
