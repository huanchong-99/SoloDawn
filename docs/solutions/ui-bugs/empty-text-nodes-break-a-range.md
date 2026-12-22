---
title: "A drawn page holds empty text nodes, and a Range on one throws"
date: "2026-12-22"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "Something that is placed beside words stays where it was when the pointer goes to another element"
  - "The console shows `IndexSizeError: Failed to execute 'setEnd' on 'Range'`, raised in an effect"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Code walks the text nodes of a page that Svelte draws, and makes ranges of what it finds"
tags:
  - "svelte"
  - "range"
  - "selection"
  - "web"
---

# A drawn page holds empty text nodes, and a Range on one throws

## Problem

The live page finds the words that a person points at by walking text nodes, and measures them with a `Range`. Svelte leaves empty text nodes where a block or a component begins or ends, also between and inside the cells of a table. The walk noted such a node as the place of the space between two cells, and asked for the box of its first character. There is none, so `setEnd` threw inside the effect that places "This is wrong". The error stops that effect quietly for the person: the button stayed at the paragraph before.

A paragraph showed nothing of it, and the test DOM has no layout, so only a table row in a real browser did.

## Solution

`wordsIn` (`web/src/components/live/pick.ts`) skips a node of which no character lies in the range, before it notes anything about it. That also covers a selection that begins at the very end of a text node.

## Prevention

- In a walk over text nodes, leave out the empty ones first.
- Try what measures text on each kind of block in a real browser, a table row too (`web/features/correct.spec.ts`, "With a mouse"), and listen to `pageerror` when something does not move.
