---
title: "Filling text placeholders with string replacement reads a value as a pattern"
date: "2026-12-04"
category: "security-issues"
module: "web"
problem_type: security_issue
component: "frontend"
symptoms:
  - "A device named `x {browser} y` is shown as `x Safari y` in the login question"
  - "A value holding `$&` or `` $` `` is shown with the matched text or the text before it"
root_cause: "wrong_api"
resolution_type: code_fix
severity: medium
applies_when:
  - "A translated text has `{name}` placeholders filled from values a person or another device chose"
  - "A helper fills several placeholders one after another with `replace` or `replaceAll` and a string"
tags:
  - "i18n"
  - "placeholders"
  - "self-reported"
  - "string-replace"
---

# Filling text placeholders with string replacement reads a value as a pattern

## Problem

The account texts were filled by `say()`, which called `replaceAll('{name}', String(value))` once
per part. The login question shows what a new device says of itself, so an attacker who logs in
to someone's provider account chooses those words. A name holding `{browser}` was filled again
by the next part, and `$&` or `` $` `` in a value expanded into other text.

## Symptoms

- A device named `x {browser} y` read `x Safari y` on the device asked.
- `$&` in a value turned into the placeholder it replaced.

## What did not work

- Escaping `$` in values: it fixes the patterns but not the second fill of a value that holds
  another placeholder.

## Solution

Fill every placeholder in one pass with a replacement function, which inserts its result as it
is and never sees its own output again:

```ts
text.replace(/\{(\w+)\}/g, (whole, name) =>
  Object.hasOwn(parts, name) ? String(parts[name]) : whole,
);
```

## Why this works

A string replacement is a pattern (`$&`, `` $` ``, `$'`, `$1`), and a loop over parts runs each
later part over text that earlier values put in. A function's return value is literal, and one
pass over the original text never revisits inserted text.

## Prevention

- A placeholder helper has its own test with `$&`, `` $` `` and another `{name}` inside values
  (`web/src/components/account/say.test.ts`).
- Run `pnpm exec vitest run src/messages/texts.test.ts` whenever message files change: it also
  checks that a Chinese character never touches a placeholder.

## Related

- `web/src/components/account/say.ts`
- PR #553's review round fixed the same pattern in the brief and decision cards (names and option
  labels put in with the function form of `replace`).

## Evidence

- **Source:** independent review of PR #554 (rc.16 unit D), which reproduced `x {browser} y`.
- **Check:** `pnpm exec vitest run src/components/account/say.test.ts`, before and after the fix.
- **Observed outcome:** the values stay as written; 4 tests pass.
- **Limits:** other areas fill texts with `.replace('{x}', () => value)` one placeholder at a
  time, which is safe for a single placeholder; texts with several self-reported values were not
  surveyed beyond the account area.
