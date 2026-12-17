# Agent Note: A person's change to a task stands

Status: implemented

## Problem

A real-model test of `main` on 2026-12-17 (DeepSeek through DSH) showed the secretary undoing what
people had decided, twice.

A person handed a task from one AI to another with "Reassign" in the task's menu. The new AI did the
work. Nothing in the chat or in the task's thread said that the task had changed hands, and the
secretary was not told. When the task was done, the secretary compared it with the confirmed brief,
which had named the first AI, judged that the requirement was not met, and added a task that had the
first AI do the same work again. The person's choice was undone and the work paid for twice.

The same person posted a follow-up in a task's thread to that task's AI. The AI made a task of its own
from it and did it, as direct work does (R-71). The secretary, reading the thread for its summary, took
the follow-up for a new piece of work that changed what the brief had confirmed, and posted a new brief
for it. Confirming that brief would have run the work twice.

Both came from the same gap: a person's decision about the work reached the secretary as nothing, or as
something to plan, while its instructions told it to hold every task to the brief a person confirmed.

## Decision

A person's change to a task is that person's decision, and the secretary is told so
([task machine](../../../../planning/contracts/task-machine.md) rows 11 to 15 and section 5):

- `task assign` that gives a task to another AI writes a `system` message `reassigned` in the task's
  thread, with who gave it (`by`) and the AIs it went from and to, whoever sent it
  ([messages](../../../../planning/contracts/messages.md) 2.11). When an admin sent it, the secretary
  gets a `notice` `reassigned` with that message.
- An admin's `task pause`, `resume` and `cancel` give the secretary a `notice` `paused`, `resumed` or
  `cancelled`. The secretary's own commands and a host's give it none.
- The host words each of these notices with a line saying that it is the person's decision and what not
  to undo, and words the hand-over with the members' names, in a notice and in `read_thread`
  ([drivers](../../../../planning/contracts/drivers.md) section 3).
- The new assignee is told too. The first turn of a task session, whatever item opens it (an `assign`,
  or a `resume` of a task given to the AI while it was paused), is the task's start, and the host reads
  the task's thread from the home for the newest `reassigned` message whose `to` is this AI: it words it
  as who handed it the task from which AI and that it works in its own folder only, the earlier AI's
  changes staying in that AI's folder, so that a brief or a thread that names that folder means its own
  (drivers section 3, [agent turn](../../../../planning/flows/agent-turn.md) section A).
- The secretary's instructions say that a person's hand-over, pause, resume or cancel is confirmed, also
  where a brief named another AI, and is never undone; and that a person's own message to an AI is that
  AI's work, which the secretary does not plan again, also when it changes what a brief confirmed, and
  does not forward or repeat to the AI either: the AI receives it, also after its task has ended
  (`internal/host/instructions/secretary.md`, R-22). That holds only for a person's own message: an
  AI's own `New piece:` request, or a change of what was confirmed, still follows the rule on new pieces
  ([board](../../../../planning/contracts/board.md) 7.2).

The coordinator, to whom the owner has delegated the project's decisions, asked on 2026-12-17 that the
hand-over be visible in the thread and to the secretary as a person's decision, and that a follow-up to
a task's AI stay that AI's work. Extending the notices to a person's pause, resume and cancel, and the
codes and wording, were chosen in the fix as the same class: each is a person's decision that the
secretary could otherwise undo without knowing it was one.

A second real-model check the same day (`1634f8845`) showed two more faults of the same change. After a
person's hand-over, the new AI wrote into the earlier AI's folder, because the confirmed brief named that
folder and nothing told the new AI that the task had changed hands. And the secretary, finding a
person's follow-up unanswered in a finished task's thread, repeated it to the AI three seconds after that
AI had started on it: the follow-up had been queued behind the AI's last turn. The coordinator asked that
the new assignee be told of the hand-over and its folder, and that the rule on a person's own message
also forbid forwarding it. The fix first carried the record on the `assign` item that the hand-over
queues; that missed every task that waited after the hand-over, and the coordinator then asked for one
rule in the host: the first turn of a task session, whatever item opens it, carries the task and the
hand-over read from the thread. The wording was chosen in the fix.

## Alternatives considered

**The thread record alone, without a notice.** The thread would show the hand-over, but the secretary
reads a thread only when it chooses to, and in the test it judged the finished task without doing so.
The notice tells it at the moment of the change.

**Show who paused a task in `list_tasks` instead of telling the secretary.** It would cover the pause
only: who resumed or cancelled a task is in no row.

**Have the home refuse the secretary's undo.** A `set_task` back to the earlier AI could be refused, but
a task added again for the same work cannot be recognised by the home, and a person may well ask the
secretary to change a task back. The rule belongs to the secretary's judgement, told what happened.

**Deliver a person's follow-up in a thread to the secretary as well, or link the task the AI made to
it.** The secretary saw the follow-up already; what made it act was its rule for new pieces, not a lack
of information. `start_task` has no field for the message that led to a task
([MCP tools](../../../../planning/contracts/mcp-tools.md) section 1), and the instruction is enough.

**Have the home give the record to the `assign` item that the hand-over queues.** It costs no request,
but only a task that starts in the same command gets it: a task that waits (`queued` behind a
dependency, for another owner's word, or `paused`) is started by another command, and a paused one by a
`resume`, so every path that starts a task would have to find the record again. The first version of the
fix did this and missed them all.

**A field on the task row that names the earlier assignee.** It would survive the wait as well, but it
changes the row contract and the web client's schema for a fact the thread already records.

**Rely on the task instructions alone.** They already say to work only in the session's folder; the
model read a brief that a person confirmed with the earlier AI's folder in it, and had no word that the
task had changed hands. The brief stays as the person confirmed it: the home does not rewrite criteria.

**Tell the secretary which mentions are still queued for an AI.** The home knows its queue, but the
secretary would get a new field in its turn for a case that the rule settles: a person's message reaches
its AI by itself.

## Consequences

The secretary gets one more turn for each pause, resume, cancel or hand-over a person makes. It is a
short turn, and it is what keeps the secretary from acting against the change later.

The hand-over is in the thread for people too: the web client words it as "<by> handed T-5 from <AI> to
<AI>". A task handed over shows one more message in its thread count.

The new assignee's first turn has two more lines, however the task starts. Every first turn of a task
session costs one more request to the home, a page of 100 messages of the thread, and one more for each
further 100 messages it reads back to the newest hand-over, or to the thread's start when there is none. A task handed over while paused now starts its new AI with the
task's lines on the resume, as an `assign` would; a resume of the AI's own session is unchanged.

Whether the secretary and the new assignee keep to their instructions is the model's: the fix gives them
the facts and the rule, and does not enforce them.

## Related

- The issue entries "A person's hand-over left no record, and the secretary undid it", "A person's
  follow-up to a task's AI was planned again by the secretary", "After a person's hand-over, the new AI
  wrote into the earlier AI's folder", "The secretary repeated a person's follow-up to the AI that was
  already doing it" and "A task handed over while it waits starts its new AI without the hand-over, and a
  paused one without its brief" of 2026-12-17
- [How the secretary decides](../feature/2026-12-03-how-the-secretary-decides.md)
