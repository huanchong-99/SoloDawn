---
title: "A baseline for arrivals or pulses taken at mount counts the data that is still loading"
date: "2026-12-04"
category: "ui-bugs"
module: "web"
problem_type: "ui_bug"
component: "frontend"
symptoms:
  - "The waiting strip pulses when a chat opens, for cards that were waiting all along"
  - "A page of older messages makes the strip pulse"
root_cause: "async_timing"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A component counts what is new (arrivals, unread marks, pulses) against what it saw first"
  - "Its data arrives after mount: rows of a group that is not live yet, or an older page read later"
tags:
  - "svelte"
  - "baseline"
  - "animation"
  - "waiting-strip"
---

# A baseline for arrivals or pulses taken at mount counts the data that is still loading

## Problem

The waiting strip pulses once for each card that comes to wait for the person (PR #552). The
first version took the cards waiting at mount as its baseline. A chat often mounts before its
group has been read, so the baseline was empty and the cards the read then brought counted as
arrivals.

## Symptoms

- Opening a chat whose group was still loading pulsed the strip for cards that already waited.
- Reading an older page of messages brought cards that also counted as new.

## What did not work

- `new Arrivals(untrack(waitingIds))` at mount: it fixes the baseline before the rows are there.

## Solution

Take the baseline when the group is first live, together with its cursor, and count a card only
when its id is new and its row is newer than that cursor (`web/src/components/chat/arrivals.svelte.ts`):

```ts
see(live: boolean, cards: readonly Card[], cursor: number): void {
  if (this.#floor === undefined) {
    if (!live) return;
    this.#floor = cursor;
  } else if (cards.some((card) => this.#fresh(card))) {
    untrack(() => this.count++);
  }
  this.#seen = new Set(cards.map((card) => card.id));
}
```

## Why this works

`live` says the group's rows have been read; until then nothing counts. Comparing a card's row
sequence with the cursor at that moment separates a card that arrived later from one that an
older page brought.

## Prevention

- Take baselines for counts, pulses and "new" marks after the data has loaded, not at mount.
- Test the case where something already waits when the view opens on a group that is still empty
  (`web/src/components/chat/pulse.test.ts:37`), and the case of an older page (`pulse.test.ts:45`).

## Related

- `web/src/components/chat/Chat.svelte` (the `arrivals.see` effect).

## Evidence

- **Source:** review round of PR #552 ("pulse baseline after the read").
- **Check:** `pnpm exec vitest run src/components/chat/pulse.test.ts src/components/chat/arrivals.test.ts`.
- **Observed outcome:** the strip does not pulse for cards present when the group is first live,
  nor for an older page, and pulses once for a later arrival.
- **Limits:** observed in the demo and in unit tests; not on a real node.
