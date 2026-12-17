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
  - "After a person's hand-over, the new AI works in the earlier AI's folder, which the confirmed brief names"
  - "The secretary repeats a person's follow-up to the AI that is already doing it"
root_cause: "missing_notice"
resolution_type: code_fix
severity: high
applies_when:
  - "A person gets a new way to change a task, a requirement or a brief directly, without the secretary"
  - "The secretary's instructions hold it to what a person confirmed earlier (a brief, its assignees, its criteria)"
  - "A task changes hands while its brief still names the earlier assignee"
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

A second real-model check the same day found the same gap on the other side of the hand-over. The new
assignee got the task and the brief a person had confirmed, whose criterion named the earlier AI's
folder, and no word that the task had changed hands; it wrote into the earlier AI's folder. Its `assign`
item now carries the hand-over record, and the host words it: who handed it the task from which AI, and
that it works in its own folder only, so a brief or thread that names the earlier folder means its own
(`handOverLines` in `internal/host/turn.go`). And the rule on a person's own message, which forbade
planning it again, did not forbid passing it on: the secretary found a follow-up unanswered because it
was queued behind the AI's turn, and repeated it to an AI already on it. The rule now names forwarding
too.

When a person gets a new direct way to change work, check three things before calling it done: is the
secretary told, does its instruction say the change outranks what was confirmed before, and is every AI
whose input still shows the earlier state (the new assignee reading a brief that names another AI) told
how to read it? Only the secretary's own commands and a host's may stay silent. A rule that keeps the
secretary off another AI's work lists every way it could act on it: plan, add, hand over and forward.
