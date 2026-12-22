---
title: "Safari sends the Enter that ends a composition after the composition is over"
date: "2026-12-22"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "In Safari, the Enter that accepts a candidate of an input method (Chinese, Japanese) sends the half-written text"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Code acts on a key of a text field that a person may write in with an input method"
tags:
  - "safari"
  - "input-method"
  - "keyboard"
  - "web"
---

# Safari sends the Enter that ends a composition after the composition is over

## Problem

Safari delivers `compositionend` before the `keydown` of the Enter that accepts a candidate, so that event has `isComposing === false` and code that asks only that takes it for a plain Enter ([WebKit bug 165004](https://bugs.webkit.org/show_bug.cgi?id=165004)). Only `keyCode === 229` still says that the key belongs to the input method.

The Escape that cancels a candidate is the input method's too: a handler that closes something on Escape, also one on the window, leaves it alone.

## Solution

A key handler of a text field asks `imeKey` (`web/src/lib/ime.ts`), which looks at both.

## Prevention

- Do not ask `event.isComposing` alone.
- A test sends the Enter as Safari reports it: `isComposing: false`, `keyCode: 229`.
