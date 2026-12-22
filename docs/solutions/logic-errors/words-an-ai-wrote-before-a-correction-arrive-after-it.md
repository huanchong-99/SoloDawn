---
title: "Words that an AI wrote before a correction arrive after it"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "An AI seems to ignore a correction: below it stands a sentence that goes on as before"
  - "A correction stands in another place of the work after a reload, or on a computer whose clock is wrong"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Something from a row of the home is put among the steps of live work, or compared with them"
  - "A page counts time from a moment that another computer wrote down"
tags:
  - "live-work"
  - "clock"
  - "order"
  - "web"
---

# Words that an AI wrote before a correction arrive after it

## Problem

A correction interrupts the turn of an AI. The CLI then gives out what it had written so far, so the page got "Now I implement it strictly." 40 ms after the correction and drew it below. The page had put the correction among the steps by `ts`, the time at which the person sent it. That is wrong twice: `ts` is of the home's clock and the number `n` of a step is of the clock of the AI's computer, and even with one clock the words were older than their arrival.

The steps have the right order by themselves: `say`, `end` with `interrupted`, `msg` with the id of the correction.

## Solution

`toldIn` (`web/src/components/live/corrections.svelte.ts`) puts a correction after the `msg` step that names it. Until that step is here it stands at the end, whatever comes, and the card stays the same element while words go in above it. A correction that the AI is never given (refused, or not answered in time) gets no such step and stands by the words that it is about.

For a duration, such as "Working · 45 s", the page notes by its own clock when a step was pushed (`Work.got`). The time in a step is used only for what the page read and did not see arrive, and never as later than now.

## Prevention

- Compare step numbers with step numbers. The time of a message says nothing about its place in the work.
- Try the order of a scenario with a clock that is an hour off (`features/web_correct.feature`, "Where a correction stands in the work").
