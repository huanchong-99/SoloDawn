---
title: "An open page asks for files of the old build after an update"
date: "2026-12-23"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "A click opens an empty area, without a word, until the page is reloaded"
  - "The network log shows 404 for a file such as `assets/Live-VV8GiYtj.js`"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "The web client gets a new `import()` that stays in the build"
  - "A page is open while the server that serves it is updated"
tags:
  - "dynamic-import"
  - "vite"
  - "update"
---

# An open page asks for files of the old build after an update

## Problem

The program carries the files of one build of the web client. A page that stays open over an update still runs the old build, and asks for the old name of each part that it has not loaded yet. The server has no such file any more. Without a branch for the failure, the place of that part stays empty.

## Solution

`{#await import(…) then …}` gets a `{:catch}`, and a `Promise.all` of imports a `.catch`. Both draw `web/src/components/PartMissing.svelte`: one sentence and a button that reloads the page.

## Why this works

A reload fetches the new `index.html`, which names the files of the new build. The address holds the place in the client, so the person comes back to it.

## Prevention

- Each `import()` that stays in the build says what is shown when it fails. The browser gives the same error for a missing file and for a lost network, so the words must be true of both.
- The page does not reload by itself: what is being typed would be lost.
- A part of our own is hit by every update, also when nothing in it changed: `Live-*.js` imports the main file by its name, which has a hash in it, so its own hash changes too. A library that imports nothing of ours, as xterm, keeps its name from build to build. A walk through an update that opens only the terminal therefore finds nothing.
- In a test, `vi.doMock(path, factory)` with a factory that throws makes the `import()` fail.

## Evidence

- **Source:** two builds of the same source that differ only in `VITE_RELEASE`: the names of `index-*.js` and `Live-*.js` differ, those of `xterm-*.js` and `addon-fit-*.js` do not (2026-12-23).
- **Check:** `web/src/components/part.test.ts`.
- **Observed outcome:** the two tests of a failure fail on the old code and pass with the change. With real programs in Chromium, the live work was missing after the update and was there after the button.
- **Limits:** Firefox and Safari were not tried.
