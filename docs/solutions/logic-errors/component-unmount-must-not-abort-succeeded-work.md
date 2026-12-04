---
title: Component unmount cleanup must not abort work that has already succeeded
category: logic-errors
tags: [abort, lifecycle, svelte, join, unmount, web]
module: web
---

# Component unmount cleanup must not abort work that has already succeeded

## Problem

When a person accepted an invitation in `ReceivedCard.svelte`, `joinGroup` called `connection.serve(ctl, welcome, groups)` before `finally { stop(); }` detached the `AbortSignal` listener. Serving the group updated `home.groups`, which caused `Received.svelte` to unmount `ReceivedCard.svelte` immediately. The card's unmount cleanup ran `pending?.abort()`, which reached `abortPending` and closed the freshly opened WebRTC connection milliseconds after `join ok`.

## Solution

- Disarm the pending abort hook and timeout (`stop()`) before publishing or serving the result of an async operation (`connection.serve(...)`), so state updates triggered by success cannot trigger a cancellation cleanup that undoes the completed work.
- Keep the unmount abort active only while the operation is still in flight; unmounting during a pending join must still cancel it.
- In unit tests for abortable flows, test abort firing synchronously inside the success handoff callback (not only after the outer promise resolves).
