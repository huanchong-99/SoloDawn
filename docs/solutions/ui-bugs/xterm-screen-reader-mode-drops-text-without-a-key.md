---
title: "xterm's screen reader mode drops text that arrives without a key, so it cannot be always on"
date: "2026-12-16"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "A screen reader hears nothing of what the terminal prints while `screenReaderMode` is off"
  - "With `screenReaderMode` on, an emoji picked from a panel or dictated text never reaches the CLI"
root_cause: "wrong_api"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Setting or changing the options of the xterm.js terminal on the takeover page"
  - "Someone proposes `screenReaderMode: true` as a one-line accessibility fix"
tags:
  - "xterm"
  - "accessibility"
  - "screen-reader"
  - "ime"
---

# xterm's screen reader mode drops text that arrives without a key, so it cannot be always on

## Problem

The takeover page showed nothing of the terminal to assistive technology. `screenReaderMode: true`
looks like the whole fix, and the issue record named it as the one-line change. It also takes
something away from everybody who uses no screen reader.

## Symptoms

- With the mode on, text inserted without a key press (an emoji panel, dictation) is not sent.
- Text composed in an input method is sent in both modes, so a test with Chinese input alone finds
  nothing wrong.

## What did not work

- The option always on: see above.

## Solution

The mode is a choice, off at first and kept in the browser. A button right before the terminal,
seen only while it has the keyboard focus, turns it on and off; the running terminal takes the new
value from its options (`screenReader` in `web/src/lib/terminal.svelte.ts`,
`web/src/routes/Terminal.svelte`).

## Why this works

`_inputEvent` of `@xterm/xterm` 6.0.0 (`src/browser/CoreBrowserTerminal.ts`) sends such text only
while `screenReaderMode` is off: in the mode the event has to reach the screen reader, and handling
it as well could double the characters. The loss is by design, so only who needs the mode should
have it.

## Prevention

- Before an option of xterm becomes the default, search its source for every place that reads the
  option.
- Try input in three ways: a key, a composition, and an `insertText` without a key.

## Related

- [web/README.md](../../../web/README.md), "Terminal takeover".

## Evidence

- **Source:** `src/browser/CoreBrowserTerminal.ts` of `@xterm/xterm` 6.0.0, `_inputEvent`.
- **Check:** the same three kinds of input sent to a terminal in Chromium, with the mode off and on.
- **Observed outcome:** off, all three arrive; on, the `insertText` without a key is lost and the
  other two arrive.
- **Limits:** the input events were simulated, and no real screen reader was used.
