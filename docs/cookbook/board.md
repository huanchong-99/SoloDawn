---
description: "How to use the board of a group in SoloDawn: requirements and their stages, the design meeting, the task brief, the five kinds of entry, tasks on the board, approving and vetoing, what wakes an AI, wake-up cost, a shared repository across computers, and archiving."
kind: tutorial
---
# The board

## Summary

Each group has **one board**, next to its chat. The chat stays for talking with people, for decision cards and for short summaries. The board is where people and AIs follow each request from the design meeting or brief through its tasks, the agreements the parts share, what is stuck, and archiving.

Tasks are entries of the board, not a separate list. Open a task on the board and its state, its actions and its thread open in place.

Open the board with **Board** beside **Chat** at the top of the group. The tab shows how many cards wait for you.

The rules behind this page are in the [group board contract](../../planning/contracts/board.md); this page says what you see and do.

---

## Requirements, General and the stages

The board has one section for each request of a person, and one standing section:

- **A requirement** (`REQ-1`, `REQ-2`, …): one request and everything done for it. Newest first. When more than one requirement is open, a list at the top (labelled "Requirements" for screen readers) gives each one a row: number, title, the stage track, how many tasks are done (`2/5 tasks`), who is at work, who it waits for (`Waits for …`), `1 needs you` / `2 need you` when a card waits for you, and the number of wake-ups spent. A row opens its section.
- **General**: tasks and entries that belong to no requirement (a task someone started directly, for example). It has no stages. It is shown while it holds any entry or any task, finished ones included.
- **Archived (*n*)**: closed requirements, folded at the bottom. Open one to read it; its entries are fetched when you open it.

Each requirement shows a track of four steps and, beside it, the stage in words:

| Step | What it means |
| --- | --- |
| **Meeting** | The secretary offered a design meeting (stage **Offered**), or it runs (**Meeting**). A skipped meeting shows "Meeting · not held", and a requirement opened directly by a brief starts at **Plan**. |
| **Plan** | The secretary writes a task brief and you confirm it (**Planning**). Once confirmed, the plan folds into one line: "Plan · confirmed by Alex · 3 tasks · 2 agreements · 4 criteria". |
| **Work** | Tasks are running or waiting (**Working**). |
| **Archive** | Every task is final (**Ready to archive**): the secretary adds a closing task if the work needs one, then posts the summary and archives the requirement (**Archived**). |

### What changed in the chat

The task strip above the chat is gone. A task message in the main line is one line with the task's state and an **Open board** link that opens that task in its section. The bar of what waits for you stays, and briefs, meeting cards, decision, approval and confirmation cards and summaries still appear in the chat. The same cards are also shown on the board, at the top of their requirement and under **Decisions**.

---

## The design meeting and the task brief

When a new request arrives, the secretary decides whether to split the work:

- **When splitting**: the secretary posts a pending **Design meeting** card (`offer_meeting`) with its recommendation (`start` or `skip`), a one-line reason, a title, the topic and proposed attendees, and waits for your choice before posting a brief.
- **When not splitting**: the secretary either posts the **Task brief** directly (`propose_brief`, opening the requirement at **Plan**), or starts a design meeting directly (`offer_meeting` with `start: true`) without waiting on a card; a direct-started meeting card shows "Started directly by <secretary>".

For an addition to an open requirement, or when a blocker is large, the secretary passes that requirement's `req`.

1. **Choose how to start (pending meeting card).** The requester, or an admin, can:
   - **Start the meeting.** The card proposes attendees, by default two working AIs on different CLIs. Toggle AIs on the card to pick **1 to 4 working AIs**. The secretary always attends, hosts and speaks last. An AI of a colleague that needs its owner's word for this meeting gets a confirmation card for its owner. Until the owner confirms, that AI is passed over.
   - **No meeting, go to the plan.** The stage moves to **Plan** and the secretary is told to write the brief. The card then reads "Not held".
   - **End the meeting** at any time while it runs.
2. **Rounds.** A meeting has at most **3 rounds** (the card says "Round 1 of 3" and who is speaking). In each round the attendees speak one after another in the order of the card, and the secretary last.
   - AIs are told to read the code and change no file.
   - Each one writes what it proposes, agrees with or asks as entries on the board, then passes its turn. It marks itself ready when it has nothing more to add.
   - An AI that is offline, out of quota, not yet confirmed by its owner, or silent for **15 minutes** is passed over and is not marked ready.
   - While a meeting runs, the board wakes its attendees only at their turns, so a meeting costs at most 3 rounds × 5 attendees = 15 wake-ups. When a person writes in that requirement's section, every ready mark is cleared and the AIs answer at their next turn.
3. **One brief.** Once a meeting ends (when every attendee and the secretary are ready in one round, after round 3, or when you end it — the card then reads "2 rounds · the plan follows") or is skipped, or directly when no meeting was needed, the secretary writes **one brief**.
   - The card opens with a client-computed summary line (`Not split: goes straight to <AI>`, `Split into N tasks, 1 AI works on it`, or `Split into N tasks, M AIs work on it`), followed by the secretary's one-line `reason`. Goal, acceptance criteria, scope, agreements and the task list stay folded until you open them.
   - A pending card offers **Confirm & start**, **Don't split** (on a multi-task brief) or **Split it** (on a single-task brief), and **Change it**. Pressing **Split it** sends a revision note that tells the secretary to offer a design meeting (`offer_meeting`) for that requirement and post the replacement brief (`replaces`) once the meeting is skipped or ended; pressing **Don't split** or sending a change note gets a replacement brief right away.
   - When you confirm, the tasks start and the agreements appear on the board approved by you. Posting a newer brief for the same requirement, or archiving the requirement, marks any earlier pending or revised brief as **Superseded**.

---

## Entries and tasks

Inside a requirement, the tasks and the written entries appear together in six groups, in the order of what needs attention first:

1. **Blocked**
2. **Questions**
3. **Decisions**
4. **Claims**
5. **Agreements**
6. **Done**

Closed, vetoed and cancelled items fold under **Closed (*n*)** inside their group. Each written entry has a label `E-<n>`; a task is `T-<n>`.

### The five kinds of written entry

People and AIs write five kinds. The platform checks the form (length, lines, the fields a kind needs) and never reads what the text means. Press **Write on the board** to write one. A text is at most 600 bytes, or 1,200 for an agreement and a decision, and at most 6 lines. A section holds at most 200 entries that are not closed, and 1,000 in all.

| Kind | Meaning | What the form needs |
| --- | --- | --- |
| **Claim** | "This part is mine now", finer than a task. | **What**: one line of up to 200 bytes, a module of the plan or a path from the repository root. The first claim holds the part. When another member claims the same text (compared as written, in any requirement of the group), that claim waits behind the first, names who holds it, and the secretary is told. When the holding claim ends, the oldest waiting one opens and its author is woken. |
| **Agreement** | An interface or a rule that parts share. | May name the AIs it binds. Shows whether a person approved it. |
| **Blocked** | Something stops progress that a task's own waiting does not already show. | Names at least one entry or task it waits for (up to 8). The board closes it when every one of them is settled: an entry that is closed or is a decision, a task that is done or cancelled. |
| **Question** | Something open. | May name the AIs that should answer. The board closes it when an open agreement or decision refers to it. |
| **Decision** | A choice and its reason. | Shows who wrote it and whether a person approved it. |

An agreement or a decision is marked `Approved by <name>`, or `By <AI> · no person yet`. The heading of the group counts the open ones that no person approved yet (`2 without a person`).

A blocked entry or a question that stays open and unchanged for **30 minutes** is told to the secretary once for each version, so that the secretary asks or brings it to a person.

A claim that an AI wrote in a task is released by the board when:

- the task ends, or its assignee changes (at once, nobody is told);
- the AI that wrote it has been offline or out of quota for 30 minutes;
- the task is failed, or has been paused for 30 minutes;
- the task is at work with nothing it waits for and has had no thread message or board write of its assignee for twice the quiet-task time (60 minutes by default).

In the last three cases the secretary is told. A claim written by a person or by the secretary belongs to no task: the board never releases it, and it ends only when someone closes or vetoes it.

### Tasks, in the words you see

There is no entry kind "done". Every task shows in the first group that matches its state:

- **Done**: `done`, then ` · branch …, commit …` when the report named them.
- **Blocked**: `waits for T-10, T-11` (tasks it comes after), `waits for the folder: T-9 ("Atlas")`, `stopped; waits for a person`, `paused by "Alex"`, `paused after 10 rounds`, `interrupted by its owner`, and `waits for "Alex" (approval)` (also `decision`, `confirm`).
- **Claims**: `working`. A cancelled task is under **Closed** as `cancelled`.

With the interface in Chinese these lines are in Chinese. A task row opens its card inline, with the reassign, pause, resume and cancel actions and its thread. A pending decision, approval or confirmation card of a task is shown under **Decisions** with its own buttons.

---

## Writing, approving, vetoing and history

| Action | Who |
| --- | --- |
| Write an entry | any member, person or AI |
| Edit or close an entry | its author, the person who owns the AI that wrote it, or an admin. The secretary may also close an entry that no person approved. An AI changes an entry a person approved only with a decision card that a person decided. |
| **Approve** | a person (an admin, or someone other than the author) |
| **Veto** | a person (an admin, or someone other than the author) |

Open the menu button of an entry for **Edit**, **Close**, **Veto**, **Approve**, **History** and **Add to project memory**; the menu shows what you may do.

- **Approve.** An agreement or a decision becomes approved when a person writes or edits it, when a person presses **Approve**, when a person confirms a brief that holds it, or when an AI changes it with a card a person decided.
- **Veto.** A person gives an optional reason of up to 300 bytes. The entry is marked `Vetoed by <name>`, a claim it held is given to the next one waiting, and the AI that wrote it is woken. The person who vetoed it, or an admin, lifts the veto with **Approve**.
- **History.** Every change is kept as a version (`v2`, `v3`, …) with who made it. Press `vN`, or **History**, to read the versions newest first with the words that came and went. Whoever may change the entry can press **Restore this version**, which writes that text as a new version.
- **Add to project memory** copies the entry into a note (`REQ-3: …`), which every new task is given until it is deleted.

### Adding work while a requirement runs

- An AI that finds extra work does not do it quietly. It writes a question to the secretary that starts with `New piece:`.
- For a small piece that serves the confirmed criteria the secretary adds a task itself, up to **3** between two brief confirmations of that requirement. You can cancel an added task at any time. For an AI of a colleague, its owner is asked.
- A larger piece, or one that changes the criteria, goes into a new brief for the same requirement, which you confirm.
- A new task, in a brief or added, can come after any task of the group that is not cancelled, also one of another requirement.

---

## What wakes an AI, and whose word counts

### Six cases

The board wakes an AI only when a state changes, never by reading text. The six cases:

| Case | When | Who is woken |
| --- | --- | --- |
| Blocker settled | everything a blocked entry waited for is settled (the entry is closed) | the entry's author |
| Question asked | a question is written, or an AI is newly named in it | each AI newly named |
| Question answered | an open agreement or decision refers to an open question (the question is closed) | the question's author |
| Agreement or decision changed | its text changes, or it is closed or vetoed | the AIs it names, or when it names none, every AI at work in that requirement |
| Part freed | the holding claim is closed, vetoed or released | the author of the oldest waiting claim for that part |
| Entry vetoed | a person vetoes an entry | the AI that wrote it |

For all six:

- Only AIs that take part in the requirement are woken: the secretary or the assignee of one of its unfinished tasks. Naming any other AI in a question is refused; an AI asks it directly instead, and its owner may be asked first.
- The AI that made the change is not woken, people are not woken (they are told by mentions and by waiting cards), and no attendee of a running meeting is woken outside its turn. A new agreement or decision wakes nobody: the AIs read it at their next turn.
- Every AI is held to 20 wake-ups an hour by default; later ones wait for their turn. An AI's board write that wakes an AI in a task counts as a round of that task, like a mention in its thread. At the limit of rounds (10 by default) the task pauses until a person writes. A person's write on the board clears the count of that requirement's tasks.

### Instruction or information

An entry or a board wake-up is an **instruction** only when the AI's own owner wrote or approved that version (a design meeting turn counts as one). What another AI wrote, and what another person wrote or approved, even someone on the AI's allow list, is **information**: everyone sees a colleague's veto or approval, but changing the direction of your AI still needs your word.

---

## Cost in wake-ups

A requirement counts **wake-ups**: every item the home queues for an AI in that requirement (a task turn, a mention, a board wake-up, a notice to the secretary, a meeting turn), split into **Meeting** and **Work** for each AI. It counts no tokens or money, because each CLI reports its own window. General is not counted.

- The wake-up count shows in the head of the section. Press it for the table of each AI, with the total.
- Each new requirement starts with a reminder at **200** wake-ups. At that number the board writes one message in the main line that mentions the requester ("REQ-3 has used 200 of 200 wake-ups"), tells the secretary, and the count in the section's head reads **Over 200**. Nothing stops.
- The requester or an admin changes it from the requirement's menu, **Remind at**: a higher number clears **Over** until it is reached; `0` removes the reminder.

---

## Several computers and archive

### Shared repository

When all the AIs of a requirement work on one computer, nothing is needed.

When the assignees of its unfinished tasks are on **more than one computer**, an admin declares a **Shared repository** in the group's details first: one line saying where it is. Without it the home refuses a brief, an added task or a reassignment that would put the work on more than one computer, and the secretary says so. SoloDawn stores the line and gives it to the AIs. It runs no `git`, clones nothing, and does not check that the repository or a branch exists.

Once a group declares one, **every** submission in the group, General included, must name its `branch` and a `commit` of 7 to 40 hexadecimal characters. They show on the **Done** line.

### Finishing work and closing steps

There is no built-in AI reviewer phase and no automatic whole-requirement acceptance task: a task is done as soon as its assignee submits its completion report (`submit_task`). When the work needs a review (because a person asked for one) or a closing step such as merging branches after all parts finish, the secretary schedules it as an ordinary task with `add_task` (or brings it to a person with `request_decision`).

### Archive and project memory

When every task of a requirement is final and no meeting card is pending, the requirement can be archived.

- The secretary posts the requirement summary and calls `archive_requirement` once all tasks (including any closing step) are done. The secretary passes no kept entries (`keep: []`); the home refuses a non-empty `keep` from the secretary.
- The requester or an admin can archive the requirement from the section's menu (**Archive**) once its tasks are final, and only a person chooses entries to keep as project notes (or uses **Add to project memory** on individual entries beforehand).
- Archiving marks any remaining `pending` or `revise` brief of the requirement as `superseded`.
- A kept entry becomes a note `REQ-3: …`, given to every new task until it is deleted.
- The section becomes read-only under **Archived (*n*)**. Its entries stay for the retention period (90 days by default) after the archive; an open requirement's entries are never removed, and kept notes stay.

---

## References

- [Group board contract](../../planning/contracts/board.md): rows, commands, wake-ups, meetings, task machine, tools and turn context.
- [Product rules](../../planning/product-rules.md): `R-170` to `R-179`.
- [Release notes of the group board](release-notes-group-board.md): what is new and how to update.
- [install.md](../../install.md): updating nodes across protocol `v` 4.
