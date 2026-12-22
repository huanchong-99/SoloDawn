---
title: "Frames arrive in order, but their async handling ends out of order"
date: "2026-12-22"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "A test of two pushes with a short sleep between them times out once in a while, and passes alone"
  - "Something split over several frames is refused or loses a part, although every frame arrived"
  - "A state that had ended, such as a failed pairing, comes back a moment later"
root_cause: "async_timing"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "An async handler of pushed frames awaits inside a loop over what a frame holds"
  - "An async handler awaits a database or a signature check before it takes its place in a queue"
  - "A handler sets a state after an await"
tags:
  - "async"
  - "order"
  - "race"
  - "device-log"
  - "web"
---

# Frames arrive in order, but their async handling ends out of order

## Problem

A connection delivers its frames in order, and the page calls an async handler for each without waiting for the one before (`void this.#onPush(frame)`). From the first `await` on, the handlers of two frames run in turns. A device log that came in two frames was refused as incomplete: pairing failed with `unadopted`, and paired browsers lost entries without a word.

## Symptoms

- `onboard.test.ts` timed out in one of three full runs. It slept 15 ms between two frames, so the race showed only when checking the first took longer.
- With both frames sent in the same turn it fails every time.

## What did not work

- Reading it as load: the file passed 96 times, 12 copies side by side.
- Relying on the queue inside `DeviceLog.apply`: it keeps the order of the calls, and the loop `for (const env of entries) await log.apply(env)` makes the second call only after a wait, when the next frame has already made its first.

## Solution

- Take every place in the queue in the turn in which the frame arrives, then wait for all: `Promise.all(entries.map((env) => log.apply(env)))` (`appendEntries` in `web/src/lib/devlog.ts`, `#onDevlog` in `web/src/lib/onboard.svelte.ts`). `Promise.all` also takes care of the rejections after the first.
- Where a handler has to read something before it can begin, such as the stored log, the frames themselves wait in a queue (`#take` in `web/src/lib/account-server.ts`). A request to a server does not belong in it: one that hangs would hold every frame after it.
- After the wait, ask again what was asked before it: whether this run is still the one that goes on, and whether the answer is still wanted.

## Why this works

What a handler does before its first `await` is done before the next frame is delivered. An order that is fixed there holds, however long the checks take.

## Prevention

- Look for `void this.#onFrame(frame)` and ask what the handler has done before its first `await`.
- Test two frames in the same turn, without a sleep between them. A sleep in a test between two pushes hides this race and makes the test depend on the computer.
- To test what comes late, hold the slow step (`checks` in `web/src/lib/onboard.test.ts` holds `crypto.subtle.verify`) and let go of it after the state has changed.

## Related

- `issues/pending/2026-12-22-second-frame-of-a-device-log-overtakes-the-first.md`
- `docs/solutions/logic-errors/words-an-ai-wrote-before-a-correction-arrive-after-it.md`: the order of steps against the order in which they arrive.

## Evidence

- **Source:** `web/src/lib/onboard.svelte.ts`, `web/src/lib/devlog.ts`, `web/src/lib/account-server.ts`; `planning/contracts/datachannel.md` section 3.1.
- **Check:** the new tests in `onboard.test.ts`, `devlog.test.ts` and `account-server.test.ts` against the code before and after the fix.
- **Observed outcome:** six of them fail on the old code, five of these in each of three runs; all pass on the new code, three times.
- **Limits:** not seen with a real node, whose log is split only from about 150 entries on. The handlers of the Go side were read and take one frame after the other: each connection has one reader.
