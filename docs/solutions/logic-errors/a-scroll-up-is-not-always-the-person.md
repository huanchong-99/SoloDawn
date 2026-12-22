---
title: "A scroller that moves up was not always moved by the person"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "A list that follows its end stops following although nobody touched it, and offers the way back to the latest line"
  - "A list that follows its end goes on following although the person scrolled up, or was reading"
  - "A browser test waits for something that appears only at the end of the list, and times out on a slow runner"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A scroller keeps its end in view and lets go when `scrollTop` gets smaller"
  - "Something at the end of the content goes, or is replaced by something less tall"
tags:
  - "scroll"
  - "resize-observer"
  - "mutation-observer"
  - "flaky"
  - "web"
---

# A scroller that moves up was not always moved by the person

## Problem

The live page keeps the last line in view and lets go when the person scrolls up. It took every smaller `scrollTop` for the person's. But the browser moves a scroller up as well, when its content gets shorter than where it stands. When a turn of an AI ends, the line "Working" goes, 44 px with its margin; when the next turn begins before the next frame, the line is back before the `scroll` event comes. The event then finds a scroller that went up and is not at its end, although nobody touched it.

The first repair compared the height of the content with that of the last look and took a move up for the person's only when it was the same. That was wrong in both directions:

- Content that goes and comes back has the same height. In random turns at 60 frames a second, 37 of 163 ended the following.
- Content that grew in the same frame hid the scroll of a person. With words being written at 4 frames a second, none of 6 single notches of a wheel, Page Up or Home let the end go.

The reverse mistake stood beside it: a scroller at its end was taken for a person who had come back to it. A turn that ended while the person wrote a correction moved the pane to its new end, the page followed again, and the words that were written about went out of sight.

## Solution

`Follow` (`web/src/components/live/follow.svelte.ts`) asks where the scroller went, not how tall its content is. The browser only ever moves it to the new end, so up to anywhere else is the person's, and only a move down is a person who comes back. This can be told only until something is added after the end, and any number of changes can fall between two frames. A `MutationObserver` therefore looks after each change: it runs before the next message is handled, while a `ResizeObserver` and the `scroll` event wait for the frame, and a `ResizeObserver` says nothing when the size is what it was.

## Prevention

- Do not tell who scrolled by comparing two frames: ask at each change, or let the browser keep the end (`flex-direction: column-reverse`, as the main line of the chat does).
- Test it without chance: two `requestAnimationFrame` callbacks of the same frame, one for each change, run with nothing drawn between them, and each is followed by all its microtasks, as a message is (`become` in `web/features/live.spec.ts`). Two changes in one task are another case: the second can be drawn before a `MutationObserver` hears of the first.
- Test the person too: a `scrollIntoView` in the same task as a change is a scroll that no input event announces.
- To see a page at 1 to 4 frames a second while its scripts run at full speed, lay 6 to 60 full-size elements with `backdrop-filter: blur(60px)` over it, above one that moves in each frame. `Emulation.setCPUThrottlingRate` slows the scripts as well, which is right for a test that times out now and then: go up in steps and record the state at the failure before you give the test more time.
