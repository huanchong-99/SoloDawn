---
title: "A Svelte effect or derived runs again for everything it read, not for what it is about"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "A read that fails is asked for again and again without a pause, and the message about the failure is never seen"
  - "What a person reads moves by the height of each line that arrives below it"
  - "Text that is being written out in place vanishes or stops, because its elements were made anew"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "An `$effect` starts a read and also looks at the state of that read"
  - "An `$effect` or an `{#each}` is about one part of a list that grows: its first element, one text"
  - "Keys of a keyed block are numbers made while a text is parsed"
tags:
  - "svelte"
  - "runes"
  - "effect"
  - "derived"
  - "each"
  - "web"
---

# A Svelte effect or derived runs again for everything it read, not for what it is about

## Problem

Three faults of the live page (`web/src/components/live/`) had one cause: a reaction follows every value it read on its way.

- One effect asked for the text of a document and returned early while its `state` was `reading`. A failure changes the state, so the effect ran again and asked again, without end.
- An effect meant for older work put above the page read `all.at(0)?.key`, where `all` is a derived list. It ran for every new line, so it corrected the scroll position for lines that came in below.
- `{@const said = blocks(line.step.text)}` parsed each paragraph again whenever a step arrived, since the lines are new objects each time. The keys of the blocks were new too, so the paragraph that was being written out was replaced.

## Solution

- Start a read in one effect and look at its state in another. The read itself takes its own state under `untrack` (`Detail.read` in `live.svelte.ts`).
- Put the one value an effect is about in a `$derived` of its own and read that: a derived with an equal value stops there. `const first = $derived(all.at(0)?.key)`, and in a template `{@const text = line.step.text}` before `{@const said = blocks(text)}`.
- Test it with a change that must do nothing: a line that arrives below what is read, a refusal that is asked for once.
