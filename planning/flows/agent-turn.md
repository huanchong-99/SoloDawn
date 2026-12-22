# Flow: delivering a message to an AI

Contracts: `contracts/datachannel.md` section 6 (inbox),
`contracts/drivers.md` (CLI invocations, turn format),
`contracts/mcp-tools.md`. Rules: R-12, R-33, R-120 to R-124, R-60 to R-63,
R-70 to R-72, R-136. Session kinds are defined in `sessions.md`.

Actors: H, the group home; N, the host node of the AI; S, a CLI session; the
AI itself.

## A. Which session gets an item

H addresses items to an AI. N chooses the session.

| Item | Session |
| --- | --- |
| `assign`, `resume` | the AI's task session for `task`; N creates it on the first of them, whose turn is the task's start (`contracts/drivers.md` section 3) |
| `decided` about a task | the AI's task session for `task` if it has one; else its group session |
| `mention` or `reply` whose message is in the thread of a task for which the AI has a task session | that session |
| any other `mention`, `reply` or `decided` | the AI's group session |
| everything addressed to the secretary | the secretary's group session |

Every session of the AI in this group runs in one folder, the member's
workspace (`sessions.md` section 1). No item is for the host itself except
`watch` (`contracts/step-2/watch-team.md` section 2): nothing is merged, so
there is no `merge` item.

**An answer that a tool call is waiting for is not a turn.** A `reply` to a
call whose `ask` is still open, and a `decided` for an approval the CLI is
still waiting on, go straight to that waiting call (`flows/ask.md`,
`flows/approval.md`). They are never held and never queued behind the turn
that is waiting for them.

## B. From item to turn

1. Something happens in the group that concerns the AI
   (`contracts/commands.md` section 3). H writes an inbox item and, if N is
   connected, pushes it.
2. N checks the item when it arrives (`contracts/datachannel.md` section 6):
   the frame comes from the home of that group and `ai` runs on this host
   (owner's decision of 2026-11-21: no attack-and-defence code, so no item
   signature or `cause`). Otherwise N refuses the item: audit row `refused`,
   then `ack`. Rows inside the item that carry no signature are content for
   the turn, not authority.
3. N holds the item, unacknowledged, while any of these is true: the group
   is paused; the item's task is `paused` or `failed`; N is offline by the
   owner's command; the AI is `limited` by a vendor rate limit (owner usage
   caps via `settings.set` are postponed after 1.0, `contracts/commands.md`
   section 2); the target session is in `takeover`; the AI is already running a
   turn in this group, in any of its sessions — except that a `decided` item
   for the session currently running a turn is delivered mid-turn when its
   CLI supports mid-turn input (`contracts/drivers.md` 1.2; Claude Code does not, 1.1), no
   pause, hold or pre-emption blocks the session, and the turn is not that of
   a jump item (step 6); if the CLI does not support mid-turn input or
   rejects it, the item stays held until the turn ends. A steered item is
   recorded `delivered` only after the CLI took it, so a node that stops in
   between gets it again from the home: at least once, not at most once. The
   home queues `decided` and
   `mention` items for a paused or failed task too; N holds every item of
   such a task and delivers them when the task is `active` again. N starts
   no turn in the session of a `failed` task.
4. If the target session does not exist yet, N creates it: it records a new
   session row, whose folder is the member's workspace, copied from the row
   of the AI's group session (`contracts/local.md` section 7). N prepares
   nothing in the folder. For a task session it first closes the group's
   obsolete task sessions on this node: those whose task is final or has
   another assignee. It waits for their processes to exit (section G), so
   that the first turn of the new task never runs beside the last turn of
   an earlier one in the same folder (`contracts/task-machine.md` section
   4). The CLI's session id is stored at its first start
   (`contracts/drivers.md` section 1).
5. If S is `dormant`, N wakes it:
   1. if the number of open sessions on this node, those in `takeover`
      included, equals `max_open`, N closes the open session that has been
      `waiting` longest. If every open session is `working` or in
      `takeover`, the item waits until one is free;
   2. N checks that the session's folder exists, and starts the CLI in it
      with the session id, when it has one, and the level of the session
      kind (`contracts/drivers.md`). A folder that is gone is the first row
      of section E, with the path in `detail`;
   3. state becomes `working`; N reports `member status`.
6. N takes **all** held items for S, in order; when the first of them is a
   jump item (section C), only the jump items for S. The others stay held
   and go in the next turn of S, in their order: an AI may end its turn when
   it has done what came first, and step 7 delivers no item twice. Each item
   that asks for work on a task is checked now against the task as N holds
   it after reading the
   group's state: still active, the AI still its assignee; one that no
   longer fits is refused (`contracts/datachannel.md` section 6). A `notice`
   is always delivered. From the rest N composes one turn
   (`contracts/drivers.md` section 3). Each item is labelled with who wrote
   it and whether it is an instruction or information (R-52). The first turn
   of a task session also carries the brief, its criteria and the group's
   notes.
7. For each item N writes the audit row `delivered`, with the home and the
   item id, then acknowledges the items to H, then writes the turn to S. An
   item whose audit row already exists is acknowledged and skipped: that is
   how an item sent twice by H is delivered once.
   - **What nothing came back for is told again.** Before the write N keeps
     the text of the turn with the session, and drops it when something comes
     back: words, an action, a call of one of the node's tools, a permission
     request, or the turn's end as `completed`. However a turn ended without
     any of these, or if its CLI did not start, the next turn of S, of
     whatever kind, begins with that text, whole, and its own text follows.
     That the CLI has a session does not show that its model has the text: DSH
     takes a prompt, and forgets it when it is interrupted before it has asked
     the model. A text that is told twice does no harm. The two together are
     at most 128 KiB; beyond that the old text is left out, so that one that
     no model takes does not end every later turn.
   - If N stops between the audit row and that note, the turn is lost (K-3);
     the home's quiet-task notice brings the secretary to it
     (`flows/task.md` H).
8. The AI works. Whatever it wants the group to see it sends with tools
   (`post`, `ask`, …). Text the AI prints outside tool calls is not posted.
   Who watches the group's live work sees it there, with what the AI does: N
   sends the steps of the turn to H (`contracts/live.md`).
9. The CLI signals the end of the turn. N records usage from that event,
   sets state `waiting`, reports `member status`.
10. N looks at all held items of this AI in this group, across its sessions,
    and continues at 4 with the session of the oldest one.

## C. Jumping the queue (R-72)

11. The owner chooses "jump the queue" on their message (`jump`). H sends
    every unacknowledged `mention` item of that message again with
    `jump: true` (`contracts/commands.md` 1.4). A correction
    (`contracts/commands.md` 1.3, R-181) has it from the start.
12. If the AI is running a turn in the group, N interrupts it (the CLI's
    interrupt request) and waits for the turn-end event.
    - The jump item is for the **same** session: nothing is reported; the
      item simply goes first, and the task is not paused. Step 14 applies as
      after any jump.
    - It is for another session, and the interrupted one is a task session:
      N reports `task preempted`. If the home refuses it (a task that is
      no longer `active`), nothing more is reported for that task.
    - N has delivered the item under that number before: it interrupts
      nothing and only acknowledges the item.
13. N delivers the jump item as in steps 4 to 9.
14. When the jump turn has ended, N gives the interrupted session, whatever
    its kind, one turn of its own: "You were interrupted by a message that
    came first. Continue the task." for a task session, and the same first
    sentence followed by "Continue." for the others. If its task was
    pre-empted, N first reports `task resume` for it. No inbox item is
    involved. When nothing had come back for the interrupted turn, its text
    comes first (step 7), here or in the jump turn when that is for the same
    session.

## D. Going dormant, and ending

15. S has been `waiting` for `idle_minutes` (default 15), or the session cap
    needs a slot (step 5.1).
16. N closes the CLI's stdin and waits for the process to exit. Only the
    session id remains. State `dormant`.
17. A task session ends when its task is done or cancelled, or another AI
    becomes its assignee. N closes the process if open and removes the
    session row. There is no folder to remove: the
    workspace stays as the AI left it (`contracts/local.md` section 7). A
    group session ends when the AI leaves the group, and with it the
    folder is free for another group. When the group is deleted (R-15), or
    the node's owner is no longer in it, N ends every session of the group
    at once, a running turn included, and forgets the group
    (`contracts/commands.md` 1.1).

## E. When things go wrong

Each case has one outcome. None of them retries by itself: the next turn of
the session, whatever causes it, tells again what nothing came back for
(step 7). "Reports" means
an `event` in `member status`, which H turns into a `system` row
(`contracts/commands.md` 1.9).

| Event | What N does |
| --- | --- |
| the CLI exits or closes its output during a turn, or cannot start (including when the session's folder is gone) | reports `turn_interrupted` (`crash`) with a redacted first-line error `detail` (for a missing folder, its path); in a task session also sends `task fail`; state `dormant`; the next item starts the CLI again with the same session id |
| a turn ends with status `failed` while the CLI stays open (except when `rate_limited` or `login_invalid` is reported) | state `waiting`; reports `turn_interrupted` (`crash`) with a redacted first-line error `detail`; does not close the CLI or send `task fail` |
| a turn lasts longer than `limits.turn_minutes`, or a Codex turn is silent (`contracts/drivers.md` 1.2 step 6) | interrupts it; reports `turn_interrupted` (`timeout`); in a task session also sends `task fail` |
| the CLI cannot resume the session id | starts a fresh session in the same folder; its first turn carries what the first turn of that session kind carries, plus the last 20 messages of the thread (R-123); reports `session_replaced` |
| the CLI reports a vendor rate limit | state `limited`; reports `rate_limited` with the reset time; items are held until then |
| the owner's cap is reached (R-61; `settings.set` and caps are postponed after 1.0, `contracts/commands.md` section 2) | state `limited`; reports `cap_reached`; items are held until the cap is released (`contracts/commands.md` section 2) |
| the CLI reports that sign-in is not valid in this mode | state `limited`; reports `login_invalid` only when the AI enters `limited`, at the first failed start after a success; later failed tries are not reported again. N never changes how the CLI authenticates (R-56). Sending `agent.set` for that CLI sets `login_ok` back to `true` in `host.info`, while the member's `limited` state ends at its next completed turn (the start for the next item is still tried, and a completed turn also restores `login_ok`), at a submission of it that the home accepted (`contracts/task-machine.md` row 5), which restores `login_ok` too: N closes that session (step 17) before its CLI can report a completed turn, or at `agent.recheck` (`contracts/commands.md` section 2). A session that N closes because its task was cancelled or given to another AI leaves both as they are |
| group paused | interrupts running turns of the group's sessions (`turn_interrupted`, `stop`); the sessions stay open; items are held. When the group resumes, the home continues the sessions of tasks with items (`contracts/task-machine.md` row 24), and N gives a group session whose turn the pause ended one turn of its own, before the items held meanwhile (a jump item held meanwhile still goes first, as in section C): "The group was paused while you were working and has been resumed. Continue." No inbox item is involved, and the items of the interrupted turn are not delivered again; their text is told again only when nothing had come back for it (step 7). A known limit: N keeps this in memory only, so after a restart of the node nothing continues that session |
| task paused (`contracts/task-machine.md` row 12) | interrupts a running turn of that task's sessions (`turn_interrupted`, `stop`); the sessions stay open; items are held |
| owner's "all offline" | interrupts running turns (`turn_interrupted`, `stop`) and closes every session; items are held. The home queues nothing when the AIs are back online, so N then gives each session whose turn it stopped, whatever its kind, one turn of its own, before the items held meanwhile (a jump item held meanwhile still goes first, as in section C): "You were taken offline while you were working and are back online. Continue the task." for a task session, and the same first sentence followed by "Continue." for the others; none for a task that is paused or failed by then. No inbox item is involved, and the items of the stopped turn are not delivered again; their text is told again only when nothing had come back for it (step 7). A known limit: N keeps this in memory only, so after a restart of the node nothing continues that session |
| the node starts and finds session rows saved as `working` or `waiting` | they become `dormant`; one that was `working` is reported as a crash: `turn_interrupted` (`crash`), and `task fail` in a task session. A row saved as `takeover` is handed back (`flows/takeover.md` E) |

What a person sees of a failed turn, since nothing retries it and the
second row sends no `task fail`: the notice itself, worded from its code
(`contracts/messages.md` 2.11), and, in a task, the task card's badge and
the state line of that AI's card (`contracts/rows.md` section 4).

## F. Who the AI is talking to

- The AI never addresses the home or other nodes. It calls tools on its own
  node. N turns each call into a signed command to H and returns H's answer
  as the tool result.
- N signs with its device key and sets `as` to the AI's member id.
- Before sending anything an AI wrote, N runs the outbound secret check
  (`contracts/local.md` section 8). On a match the tool fails with `secret`
  and nothing leaves the machine (R-137).
- If H is not connected, the tool returns the error text
  `home_unreachable`.

## G. One process, one session

- N keeps one row per session with the CLI's session id, the folder and the
  state.
- Exactly one process is attached to a session id while the state is
  `working`, `waiting` or `takeover`. Every switch (dormant, takeover,
  hand-back, restart) closes the current process and waits for its exit
  before anything else starts (C-6). Claude Code and Codex are closed by
  closing their stdin; OpenCode (`opencode serve`) and Qwen Code (`qwen
  serve`) are local HTTP servers whose process trees `Close` terminates
  (`contracts/step-3/drivers.md`, `internal/host/serve.go`); an interactive
  CLI is closed by closing its pseudo-terminal; an external AI runs without a
  driver process (`contracts/step-3/external.md`).
- A CLI that does not answer an interrupt or a close within 10 s gets its
  process tree killed. During a turn that is a crash (section E, first
  row). Outside a turn (an idle close) N writes an audit row and nothing
  else: no `turn_interrupted` and no `task fail`.
- N cannot stop a person from resuming the same session id in their own
  terminal outside SoloDawn. The owner is told not to; see `risks.md` K-6.
