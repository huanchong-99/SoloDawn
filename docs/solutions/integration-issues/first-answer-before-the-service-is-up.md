---
title: "A program answers its first request before its own services are up, and the answer lacks what they know"
date: "2026-12-17"
category: "integration-issues"
module: "host"
problem_type: integration_issue
component: "dsh_driver"
symptoms:
  - "DSH signed in with an account shows no models to the node, while its own window shows them"
  - "The same two requests sent by hand, a moment apart, return the full list"
root_cause: "async_timing"
resolution_type: code_fix
severity: high
applies_when:
  - "A driver reads a list or a state from the answer to the first requests of a program it has just started"
  - "A list is empty for the node and complete when the program is asked by hand"
tags:
  - "dsh"
  - "acp"
  - "startup"
  - "model-list"
---

# A program answers its first request before its own services are up, and the answer lacks what they know

## Symptom

A DSH with a DeepSeek account and no API key had an empty model list on the node, so it counted as not signed in. The node sent `initialize` and, on its answer, `session/new` at once. In 21 of 21 runs that second answer, after about 60 ms, named only the model in use.

## Cause

DSH answers `initialize` some milliseconds before its account service is mounted, and the code that lists the account's models takes a missing service for "signed out". Nothing in the answer says that it is early, and no update follows. With 20 ms between the two requests the models were there.

## Solution

The node never reads the list from the answer to `session/new` or `session/resume`. `dshList` (`internal/host/dsh_models.go`) sets the model in use to the value it has and reads the list from that answer: complete in 15 of 15 runs, also with every core busy. There is no timer and no retry.

## Prevention

- "Ready" from a program's interface means that the interface is ready. When a first answer lacks something, ask the program again in a way that has it compute the answer anew, before adding a wait.
- Let the fake behave like the real program. The fake DSH (`dshEarly` in `internal/host/fakecli/dsh.go`) leaves the account's models out of its first answer, so a driver that trusts that answer fails its tests. Before, the fake gave the full list at once and the tests passed.
- Measure with the speed of the real caller. A check by hand waits between two requests without meaning to.
