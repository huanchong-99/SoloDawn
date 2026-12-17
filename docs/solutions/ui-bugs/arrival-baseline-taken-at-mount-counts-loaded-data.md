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
  - "On a phone the finished guide opened its sheet again 1.2 s after every reload"
  - "A reload announced \"Done: Create your first group\" to a screen reader"
root_cause: "async_timing"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "A component counts what is new (arrivals, unread marks, pulses) against what it saw first"
  - "Its data arrives after mount: rows of a group that is not live yet, or an older page read later"
  - "A component opens, announces or notifies when state derived from host.info or group rows turns true"
tags:
  - "svelte"
  - "baseline"
  - "animation"
  - "waiting-strip"
  - "guide"
  - "reload"
---

# A baseline for arrivals or pulses taken at mount counts the data that is still loading

## Problem

The waiting strip pulses once for each card that comes to wait for the person (PR #552). The
first version took the cards waiting at mount as its baseline. A chat often mounts before its
group has been read, so the baseline was empty and the cards the read then brought counted as
arrivals.

The first-run guide had the same fault in another form (rc17, 2026-12-17). It opened its finale
when its five steps turned all done, against `wasAllDone` taken at mount and when the guide
became visible. After a reload the client holds no rows and no `host.info`; they come back tens
of milliseconds after the page is drawn, so every load turned the steps done and opened the
finale again: on a phone the sheet, over the composer.

## Symptoms

- Opening a chat whose group was still loading pulsed the strip for cards that already waited.
- Reading an older page of messages brought cards that also counted as new.
- At 390 × 844 the 「一切就绪」 sheet opened 1251 ms after each reload of a finished guide; when
  `host.info` came before the group's read, the reload also announced step 4 as done.

## What did not work

- `new Arrivals(untrack(waitingIds))` at mount: it fixes the baseline before the rows are there.
- For the guide, waiting until every group is `live`: a read that is refused or times out leaves
  its group not live and is not asked again on that connection, and a group moved here that the
  node does not list yet is refused too, so the home arrived for the whole session and no step
  was announced again. The end of the read, not its success, is what ends the arrival.
- For the guide, a baseline at mount or when the guide becomes visible: both come before the
  computer reconnects. Guarding on the computer alone, as the guide's announcer
  (`createAnnouncer`, `web/src/lib/guide.svelte.ts`) did, misses the groups: their rows come in
  a read of their own, before `host.info` or after it.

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

The guide acts only on a change to data already held: the announcer takes a computer whose
`host.info` arrives for an arrival, and `createArrivals` (`web/src/components/guide/arrivals.ts`)
takes a home for one from a new connection until no read of its groups waits for its answer
(`Group.reading`), and in the update in which the last one ends. While either says so nothing is
announced, and the finale opens only on a step the announcer reports that completes the five
(`GuideDock.svelte`).

## Why this works

`live` says the group's rows have been read; until then nothing counts. Comparing a card's row
sequence with the cursor at that moment separates a card that arrived later from one that an
older page brought.

Every new connection reads each group again (`Link.online`, `web/src/lib/groups.svelte.ts`), not
only the first after mount, and the node answers `sync` asynchronously
(`internal/node/session.go`), so the rows of a group, `host.info` and the read's end come in
separate updates in an order nobody fixes. A group made or joined on a connection already read
is still a change: it does not come with a new connection.

## Prevention

- Take baselines for counts, pulses and "new" marks after the data has loaded, not at mount.
- Ask what turns the state true on a load of the page and on a reconnection, per source of data
  (a computer's `host.info`, each group's read), and test both orders of arrival.
- Wait for the end of a load, not for its success: test a refused read and a group that is never
  read (`web/src/components/guide/arrivals.test.ts`).
- Test the case where something already waits when the view opens on a group that is still empty
  (`web/src/components/chat/pulse.test.ts:37`), and the case of an older page (`pulse.test.ts:45`).
- Test a reload as a new `Home` that connects after the page is drawn, with the order of
  `host.info` and the group's read set by the test, as G.9 in `web/features/guide.spec.ts` does.

## Related

- `web/src/components/chat/Chat.svelte` (the `arrivals.see` effect).
- `web/src/components/guide/GuideDock.svelte` and `web/src/components/guide/arrivals.ts`.
- `issues/pending/2026-12-17-guide-finale-opens-after-every-load.md`

## Evidence

- **Source:** review round of PR #552 ("pulse baseline after the read"); the rc17 check of
  `1634f8845` for the guide.
- **Check:** `pnpm exec vitest run src/components/chat/pulse.test.ts src/components/chat/arrivals.test.ts`;
  `npx vitest run features/guide.spec.ts -t "G.9"` and `npx vitest run src/components/guide/arrivals.test.ts`
  in `web/`, on the old guide and on the fix.
- **Observed outcome:** the strip does not pulse for cards present when the group is first live,
  nor for an older page, and pulses once for a later arrival. On the old guide both orders of a
  load open the sheet after 1.2 s and the one with `host.info` first announces step 4; with the
  fix neither happens, and G.1 to G.8 still announce the steps and open the finale.
- **Limits:** the strip was observed in the demo and in unit tests, the guide in unit and
  happy-dom tests and in Chromium against the test rig; neither on a real node.
