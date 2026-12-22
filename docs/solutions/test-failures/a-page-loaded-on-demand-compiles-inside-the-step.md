---
title: "A page loaded on demand compiles inside the first step that opens it"
date: "2026-12-22"
category: "test-failures"
module: "web"
problem_type: test_failure
component: "testing_framework"
symptoms:
  - "The first scenario of a file fails on CI, `expected [] to not deeply equal []` after about a second, and every later one passes"
  - "The page still shows what stood there before the step"
root_cause: "async_timing"
resolution_type: test_fix
severity: low
applies_when:
  - "A test opens a component that the client loads with `import()`"
tags:
  - "vitest"
  - "dynamic-import"
  - "ci"
---

# A page loaded on demand compiles inside the first step that opens it

## Problem

`Chat.svelte` loads the live page with `{#await import('../live/Live.svelte')}`. In a test, Vite compiles that component and all it imports at the moment of the `import()`, so the first step that opens the page waits for the compiler. `vi.waitFor` gives it one second; a CI runner that compiles for several test files at once needed more as soon as the page had grown.

## Solution

The spec imports the component itself (`import '../src/components/live/Live.svelte'`). The compile then belongs to the loading of the file, which no step waits for.

## Prevention

- A spec that opens a page loaded on demand imports that page at its top. In Chromium, `devChromium` takes the same as its `warm` script.
- To see it on a fast computer, delay the `transform` of that one module by 1.2 s in a temporary Vite plugin: the old spec fails with the very lines of CI, the new one passes. Do not run both at once: they share Vite's cache, and one of them is then not delayed.
