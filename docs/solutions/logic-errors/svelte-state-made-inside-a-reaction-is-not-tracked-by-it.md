---
title: "Svelte state made inside an effect or a derived value is not tracked by it"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "A component that is the first to ask for a cached object with `$state` never updates; one that asks later does"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A `.svelte.ts` module makes objects with `$state` fields on demand and keeps them, for example in a map by key"
  - "The first call can come from a template, a `$derived` or an `$effect`"
tags:
  - "svelte"
  - "runes"
  - "state"
  - "derived"
  - "effect"
  - "cache"
  - "web"
---

# Svelte state made inside an effect or a derived value is not tracked by it

## Problem

`LiveWork.work(ai)` in `web/src/lib/live.svelte.ts` makes an object with `$state` fields the first time it is asked for and gives the same one afterwards. When the first caller is a `$derived`, an `$effect` or a template, Svelte (5.58) treats that state as the reaction's own and does not subscribe the reaction to it: it shows the first value for good. Nothing warns, and any later reader updates, so the fault moves with the order in which components mount. Making the object under `untrack` changes nothing.

## Solution

- Make the object inside `$effect.root(() => { made = new Thing(); })()`, which runs it outside the reaction (`outside` in `live.svelte.ts`).
- Give such an object getters, not `$derived` fields: a derived value made in that root goes stale when the root is destroyed.
- Test it with an effect that is the first to ask for the object, then change the state and expect the effect to run again.
