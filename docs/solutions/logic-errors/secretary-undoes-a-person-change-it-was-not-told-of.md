---
title: "The secretary undoes a person's change to a task that it was not told of"
date: "2026-12-17"
category: "logic-errors"
module: "internal/home"
problem_type: logic_error
component: "home, host"
symptoms:
  - "A person hands a task to another AI; when it is done, the secretary calls the work a mis-dispatch and has the first AI do it again"
  - "A person asks an AI for a change in a task's thread; the AI does it, and the secretary also posts a brief for the same change"
root_cause: "missing_notice"
resolution_type: code_fix
severity: high
applies_when:
  - "A person gets a new way to change a task, a requirement or a brief directly, without the secretary"
  - "The secretary's instructions hold it to what a person confirmed earlier (a brief, its assignees, its criteria)"
tags:
  - "secretary"
  - "notice"
  - "task-machine"
  - "instructions"
---

# The secretary undoes a person's change to a task that it was not told of

## Problem
In a real-model test on 2026-12-17 a person handed a task from one AI to another. The task machine
gave the new AI its `assign` item and wrote nothing else. When the task was done, the secretary
compared it with the confirmed brief, which named the first AI, decided that the brief was not met,
and added a task for the first AI to do the work again. A person's follow-up in a task's thread was
planned a second time the same way: the secretary read it and took it for a new piece of work.

## Cause
The secretary is held to what a person confirmed: its instructions say a confirmed brief and its
criteria change only through a new brief. A person's later change made directly (a hand-over, a
pause, a cancel, a request to an AI) is just as much a person's decision, but it reached the
secretary as nothing, or as text it had to judge. From where the secretary stands, work that differs
from the confirmed brief with no recorded decision behind it is a mistake to correct, so a model
that follows its instructions well undoes the person.

## Solution
Every path by which a person changes a task tells the secretary, and says that it is the person's
decision: rows 11, 12, 13 and 15 of `planning/contracts/task-machine.md` queue a `notice` when an
admin sends them (`told` in `internal/home/machine.go`), the host words each with a line that says
what not to undo (`noticeGuides` in `internal/host/turn.go`), and the hand-over is also written in the
task's thread. The secretary's instructions say that a person's change is confirmed and never undone,
and that a person's own message to an AI is that AI's work. That rule is kept to a person's own
message: an AI's own `New piece:` request, or a change of what was confirmed, still follows the rule
on new pieces, so the exception does not open a way around a person's confirmation.

When a person gets a new direct way to change work, check two things before calling it done: is the
secretary told, and does its instruction say the change outranks what was confirmed before? Only the
secretary's own commands and a host's may stay silent.
