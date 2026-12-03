---
title: "Reusing a shared style's ::before or ::after for a ring brings that style's background and transition"
date: "2026-12-04"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "A ring drawn on a pseudo-element of a chip takes the chip's hover fill"
  - "The ring's opacity is also driven by the shared hover transition"
root_cause: "scope_issue"
resolution_type: "code_fix"
severity: "low"
applies_when:
  - "A component draws a ring, glow or mark on a `::before` or `::after` that a shared style already uses"
  - "The shared style gives that pseudo-element a `background`, a `transition` or an `opacity` rule for hover or press"
tags:
  - "css"
  - "pseudo-element"
  - "animation"
  - "waiting-strip"
---

# Reusing a shared style's ::before or ::after for a ring brings that style's background and transition

## Problem

The waiting strip's count pill sends a ring outward when a card arrives (PR #552). The ring is
drawn on `.needbar b a::before`. Every chip of the strip, the pill included, already uses that
pseudo-element in `web/src/styles/base.css` as its press and hover layer:
`background: var(--surface-3)`, `opacity: 0`, `transition: opacity …`, and `opacity: 1` on
`:active` and on `:hover` (`base.css:933-951`).

## Symptoms

- Without a reset, the ring keeps the hover layer's `background: var(--surface-3)`, and the shared
  `:hover` and `:active` rules set its `opacity` to 1: the ring becomes a filled layer over the pill.
- The inherited `transition` acts on the ring's `opacity`, the same property its keyframes move.

## What did not work

- Declaring only what the ring needs (`inset`, `border`, `border-radius`, `animation`): every
  property the shared rule sets and the ring does not override still applies.

## Solution

Reset what the shared rule brings, in the rule that turns the pseudo-element into the ring
(`web/src/components/chat/Chat.svelte`, design pass of PR #552):

```css
.top :global(.needbar b a::before) {
  inset: -3px;
  border: 2px solid var(--dawn);
  border-radius: inherit;
  background: none;
  transition: none;
}
```

The pill's own hover layer moved to `::after`, which it then defines in full.

## Why this works

A pseudo-element matched by two rules gets the union of their declarations. Setting `background`
and `transition` explicitly removes the shared layer's fill and easing, so only the ring's
`border` and keyframes remain.

## Prevention

- Before drawing on `::before` or `::after`, search the shared styles (`web/src/styles/base.css`)
  for the same element's pseudo-element and reset each property it sets that the new use does not
  want: at least `background`, `transition`, `opacity` and `z-index`.
- Check the result while hovering and pressing, not only at rest.

## Related

- `web/design/README.md`, section 3.7 (motion).

## Evidence

- **Source:** PR #552, the design pass of the waiting strip (`Chat.svelte`), which added the
  `background: none; transition: none;` reset when it moved the ring onto `::before`.
- **Check:** read `web/src/styles/base.css:933-951` (the shared `.needbar a::before` layer and
  its hover rule) against the ring rule in `Chat.svelte`.
- **Observed outcome:** the ring rule resets both properties; the pill's hover layer is a separate
  `::after`.
- **Limits:** the effect without the reset is read from the cascade, not from a screenshot of it;
  no test covers it, since unit tests do not render CSS.
