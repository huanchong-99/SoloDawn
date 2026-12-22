---
title: "A slide that is measured while it runs cancels itself"
date: "2026-12-22"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "An element that should slide to its new place jumps there, although `animate` was called"
  - "`animate` is called twice, with the same distance and opposite signs"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "low"
applies_when:
  - "An element is slid from where it was to where it is now, and the page may be drawn again before that is over"
tags:
  - "animation"
  - "layout"
  - "svelte"
  - "web"
---

# A slide that is measured while it runs cancels itself

## Problem

Words that go in above a correction push its card down. The process measured the card with `getBoundingClientRect` before and after each drawing and slid it over the difference. A row that arrived in the same moment drew the page again: "before" was measured before the slide had begun, "after" when it had just put the card back to its old place. The difference had the opposite sign, the second slide replaced or evened out the first, and the card jumped.

## Solution

`Process.svelte` measures where the card is laid out, not where it is seen: `offsetTop` less the `scrollTop` of the scroller. A transform does not change either. The slides are added up (`composite: 'add'`), so a second one goes on from where the first has the card.

## Prevention

- Measure for a slide with `offsetTop`, or cancel the slides that run before measuring, as `MemberPanel.svelte` does.
- Look at the place of the element frame by frame in a real browser: that `animate` was called says little.
