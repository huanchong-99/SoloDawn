---
title: "A day sent as a timestamp is not a moment: read it in UTC and show no time"
date: "2026-12-17"
category: "logic-errors"
module: "web/src/lib/when.ts"
problem_type: logic_error
component: "frontend"
symptoms:
  - "A brief card said the models' notes were read online at 07:00 when it was 10:07"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: low
applies_when:
  - "A protocol field holds a calendar day as milliseconds at 00:00 UTC"
  - "A shared time formatter (shortWhen, clock) is reused for such a field"
tags:
  - "time-zone"
  - "date"
  - "brief"
---

# A day sent as a timestamp is not a moment: read it in UTC and show no time

## Problem

The secretary names the day it read the models' notes. The host sends that day as its 00:00 UTC
in `lookup.at` (`planning/contracts/board.md` 8.3). The brief card printed it with `shortWhen`,
which treats the value as a moment. In Bangkok (UTC+7), midnight UTC is 07:00 local, so every
brief said 07:00, as if it were a time from that morning.

## Symptoms

- 「已联网查过模型说明 · 07:00」 on every brief, whatever time the brief came.

## What did not work

- Nothing else was tried. The `lookup` row of `planning/contracts/messages.md` 2.1 called `at`
  "when it read them", which reads like a moment. That wording is what led the card to use a
  time formatter.

## Solution

`lookupDay` (`web/src/lib/when.ts`) formats the day as a date with no time, in the zone
`Intl.DateTimeFormat` is given: `timeZone: 'UTC'` for a named day.

The host has a fallback: when the secretary names no day, it sends the post's own `ts`. That
value is a moment, so where `at` equals the post's `ts` the card shows its date in the reader's
zone instead. `lookupDay` takes that zone as an optional argument, the reader's own when none is
given. The contract row now says that `at` is a day.

## Why this works

A day carried as midnight UTC is the same day only when read in UTC. Read in local time, it is
the previous day west of Greenwich, and a time of day everywhere else.

## Prevention

- Name a day-only field as a day in its contract, and say how it is encoded.
- Test such a field in a zone east and a zone west of UTC by passing the zone to the function,
  as `web/src/lib/when.test.ts` does for `lookupDay`. Do not set `TZ` from a test:
  `vi.stubEnv('TZ', ...)` worked under `vitest run` but not under Stryker's vitest runner, whose
  dry run then failed. CI's mutation workflow runs in UTC, where such a test would fail the
  whole run.
- A test of a component that shows such a date can pick moments that read alike in every common
  zone (midday UTC), as `web/src/components/brief/brief.test.ts` does.

## Related

- `issues/pending/2026-12-17-brief-card-shows-a-day-as-a-time.md`

## Evidence

- **Source:** the rc17 check of `bf128e918`; `internal/host/tools_sec.go:369` (`lookupAt`).
- **Check:** `npx vitest run src/lib/when.test.ts src/components/brief` with the process `TZ`
  set to UTC, Asia/Bangkok, America/New_York and Pacific/Honolulu; Stryker on `when.ts`.
- **Observed outcome:** a named day reads "Dec 17" in New York (English) and 「12月17日」 in
  Bangkok (Chinese). A post at 20:00 UTC with no named day reads Dec 18 in Bangkok and Dec 17
  in New York.
- **Limits:** the host side was read, not changed. Other clients of `lookup.at` were not checked.
