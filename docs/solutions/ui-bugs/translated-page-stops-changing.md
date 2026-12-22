---
title: "A page that the browser translated stops changing"
date: "2026-12-22"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "A Chinese page keeps a language button that says 中文, and a click on it changes nothing"
  - "States, counters and other words stay as they were, while clicks reach their handlers"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "high"
applies_when:
  - "A page that Svelte keeps updating is opened in a browser whose language differs from the page's"
tags:
  - "svelte"
  - "translation"
  - "web"
---

# A page that the browser translated stops changing

## Problem

The owner saw a Chinese page on the product's website whose language button still said 中文 and did nothing. It was the English page, translated by Chrome on its own. The client has the same fault by class: it is a Svelte page that changes all the time.

## Solution

`web/index.html` sets `translate="no"` on `<html>` and carries `<meta name="google" content="notranslate">`. The client has Chinese and English itself, so it needs no translation.

## Why this works

A translation swaps each text node for `<font><font>words</font></font>`. Svelte keeps writing into the text nodes that it made, which are no longer in the document, so nothing on the page changes any more. A page that asks not to be translated keeps its own nodes.

## Prevention

- A page that a script keeps updating, and that has its own languages, asks not to be translated.
- Click tests at every width passed, because an automated browser does not translate. To reproduce the fault in a test, replace each text node with nested `<font>` elements, then click.

## Evidence

- **Source:** the owner's report of the page, and `web/index.html`.
- **Check:** `web/src/lib/prefs.test.ts`, "a browser that translates pages", reads `index.html`.
- **Observed outcome:** the test fails without the two marks and passes with them.
- **In a browser that translates:** Chrome with a Chinese interface translated the English website by
  itself without the two marks, and left it alone with them (2026-12-22).
- **Limits:** the test checks the marks only, and the client itself was not opened in such a browser.
