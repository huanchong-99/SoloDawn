---
title: "A scroller that moves up was not always moved by the person"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "A list that follows its end stops following although nobody touched it, and offers the way back to the latest line"
  - "A browser test waits for something that appears only at the end of the list, and times out on a slow runner"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A scroller keeps its end in view and lets go when `scrollTop` gets smaller"
  - "Something at the end of the content is replaced by something less tall"
tags:
  - "scroll"
  - "resize-observer"
  - "flaky"
  - "web"
---

# A scroller that moves up was not always moved by the person

## Problem

The live page keeps the last line in view and lets go when the person scrolls up. It took every smaller `scrollTop` for the person's. When an AI began a new paragraph, the line "Working" (32 px) gave way to the first line of the paragraph (28 px). The content was shorter for a moment, the browser moved the scroller up by 4 px to its new end, and by the time of the `scroll` event the content had grown again, so the scroller was no longer at its end either. The page stopped following, and no paragraph was written out any more.

It showed as a scenario that timed out in CI in one of two runs. More time would have hidden it: with the browser slowed down six times it failed in about every second run, and at twenty times in none.

## Solution

`Follow` (`web/src/components/live/follow.svelte.ts`) notes the position and the height of the content at every look. A smaller `scrollTop` is the person's only when the height is the one of the last look. The size observer notes both too, since it also runs between the browser's move and its `scroll` event.

## Prevention

- Test it without chance: change the height of an element at the end twice in one task, reading `scrollHeight` in between, so that the browser moves the scroller before it can tell of it (`web/features/live.spec.ts`, "a line at the end gets shorter and then longer").
- When a browser test times out now and then, slow the browser down in steps (`Emulation.setCPUThrottlingRate`) and record the state at the failure before you give the test more time.
