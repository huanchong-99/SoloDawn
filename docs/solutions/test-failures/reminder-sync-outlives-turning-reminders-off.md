---
title: "A reminder sync still running when reminders are turned off sends on after off"
date: "2026-12-04"
category: "test-failures"
module: "web"
problem_type: test_failure
component: "frontend"
symptoms:
  - "expected [ { t: 'push', …(6) }, …(3) ] to have a length of 3 but got 4 at web/features/reminder.spec.ts:412"
  - "Then expected { t: 'push', … } to match object { t: 'push', g: …, off: true } at web/features/reminder.spec.ts:424"
  - "Only on a heavily loaded machine; the same tree passes when the load drops"
root_cause: "concurrency"
resolution_type: code_fix
severity: medium
applies_when:
  - "Several callers start the same async operation on one object without waiting for each other (a click handler and a Svelte $effect)"
  - "One operation resets state that another, still running, reads or writes after its awaits"
  - "A wait in a test passes once a count reaches a value and the next step assumes nothing more arrives"
tags:
  - "web-push"
  - "reminders"
  - "svelte-effect"
  - "race"
  - "flaky-test"
---

# A reminder sync still running when reminders are turned off sends on after off

## Problem
The scenario "Enabling notifications subscribes the browser, syncs homes, updates choices, and turns off" in `web/features/reminder.spec.ts` failed in two steps on a loaded machine: after the person turned browser notifications off, the home "workstation" had received four `push` commands instead of three, and the third was `on`, not `off`.

## Symptoms
- `expected [...] to have a length of 3 but got 4` in "When the person turns browser notifications off" (`reminder.spec.ts:412`), after the 1 s of `vi.waitFor`.
- "And both browser subscriptions are unsubscribed and both homes received push off" then finds `on` at index 2 (`reminder.spec.ts:424`).
- With a log in `Reminders.#pushHome`, the extra command is sent after `disable` started, with `enabled` already false.

## What did not work
- Running the spec under 16 or 48 `yes` processes on all 8 cores (load 17 and 50): 60 of 60 runs passed. Each step takes about 50 ms, so the 1 s wait never runs out there.
- Raising the `vi.waitFor` timeout: the fourth command is never taken back, so a longer wait cannot pass.

## Solution
`Reminders` (`web/src/lib/push.ts`) runs `enable`, `sync` (and so `setKind`) and `disable` one at a time on one promise chain:

```ts
#turn: Promise<unknown> = Promise.resolve();

#inTurn<T>(work: () => Promise<T>): Promise<T> {
  const done = this.#turn.then(work);
  this.#turn = done.catch(() => {});
  return done;
}
```

`enable` still asks for the notification permission before it waits for its turn, so the request stays inside the click. The checks of `this.enabled` in `#finishSync` and `#pushHome`, which guarded against a `disable` in the middle of a sync, can no longer be false there and are gone. The unit test "runs a sync begun before disable to its end first, and one begun after it not at all" in `push.test.ts` starts a `setKind`, a `sync`, a `disable` and a `sync` together and expects `on`, `on`, `off`; before the fix it got `on`, `off`, `on`, `on`.

## Why this works
Unchecking "A task is done" starts two syncs: `ReminderCard` calls `reminders.setKind`, which calls `sync`, and the `$effect` of `ReminderSync.svelte` (line 74) sees `activeKinds` change and calls `sync` too. Each sync checks `enabled` once at its start and then awaits the service worker registration, a new P-256 key pair and IndexedDB for each home. The step waits only until each home has two commands; the second sync may still be generating keys. Turning notifications off then reset `#sent`, unregistered the scopes and sent `off`, and the second sync, past its check, found nothing in `#sent`, registered the scope again and sent `on`. Key generation runs on Node's thread pool, so its length against the test's own work changes only when the CPU is scarce. With one chain, the second sync finds the first one's command in `#sent` and sends nothing, and a sync queued after `disable` finds reminders off.

## Prevention
- An object whose async methods share state (`#sent`, the registrations, the stored keys) and are called from more than one place runs them one at a time, or every method rechecks its preconditions after each await. One chain is less code and also stops duplicate commands.
- Keep a permission request before the chain: browsers accept it only during the click.
- To reproduce a flake that only a loaded machine shows, pin the test and the CPU hogs to the same few cores (`taskset -c 0,1` for both). Load spread over every core slowed this spec too little; pinned, 2 of 43 runs failed. A random wait of up to 200 ms before the key generation in `loadVapid`, kept out of the commit, made 11 of 20 loaded runs fail before the fix and 0 of 20 after.
