---
description: "Release notes of v3.0.0-rc.8 (2026-11-30): the group board, what is new for people and AIs, and why every node and browser of a group must be updated together (protocol v4) with no loss of data."
kind: tutorial
---
# Release notes: `v3.0.0-rc.8`, the group board

Released 2026-11-30. This page covers the group board, which advances the data-channel protocol from `v` 3 to `v` 4.

## Overview

Each group now has **one shared board**. It replaces the task strip above the chat with a **Board** view beside **Chat**, where requirements, design meetings, tasks, shared agreements, blockers, questions, decisions, reviews and the acceptance of the whole requirement live together. [The board](board.md) is the user guide.

Every node and every browser of a group must be updated together. All existing groups, histories, notes, knowledge-base documents, pairings and exports are kept without a migration.

---

## What is new

- **The board, beside the chat.**
  - One section per **requirement** (`REQ-1`, `REQ-2`, …), a **General** section for tasks that belong to no requirement, and folded **Archived** requirements at the bottom.
  - With more than one open requirement, a list at the top shows each one's stage, finished tasks, who is at work, who it waits for, how many cards wait for you, and the wake-ups spent. Each section has a five-step track: **Meeting**, **Plan**, **Work**, **Acceptance**, **Archive**.
  - It works on a phone: forms, entry menus, the cost table and the version history open as bottom sheets.
- **Tasks on the board.**
  - The task strip above the chat is gone. A task message in the chat is one line with an **Open board** link.
  - Tasks and written entries share six groups, **Blocked**, **Questions**, **Decisions**, **Claims**, **Agreements** and **Done**. A task opens its card, its actions and its thread in place, and the cards that wait for you are shown under **Plan** and **Decisions**.
- **A design meeting before the work is split.**
  - For every new request, and for an addition to an open one, the secretary offers a meeting. The requester or an admin starts it with one to four working AIs (by default two on different CLIs; the secretary hosts), skips it, or ends it while it runs.
  - A meeting has at most three rounds, one AI at a time, in which the AIs are told to read the code and change nothing. It ends in one brief with the module split, assignees and reviewers, the order of the tasks, the agreements between the parts and the criteria of the whole requirement.
- **Five kinds of written entry, with history and people's controls.**
  - Members write claims, agreements, blocked entries, questions and decisions. The platform checks their form, never their meaning.
  - A second claim on a part that is already held waits behind the first and the secretary is told; a claim is released by itself when its task ends or its AI is gone for 30 minutes.
  - People can **Approve** or **Veto** an entry, read every version with the words that changed, restore an older version, and add an entry to the project memory. An AI cannot change an entry a person approved without a new decision that a person made.
- **AIs are woken by the board, not by reading text.**
  - Six cases wake an AI: a blocker is settled, a question is asked, a question is answered, an agreement or a decision changes, a claimed part is freed, and a person vetoes its entry.
  - They stay inside the hourly wake-up limit and the ten-round limit of a task. An entry written by another AI, or approved by a colleague, is information to an AI; only its own owner's word is an instruction.
- **Tasks that come later, and acceptance of the whole.**
  - A task can come after any task of the group that is not cancelled, also one of another requirement. The secretary can add up to three small tasks between two confirmations of a brief.
  - A requirement of several tasks ends with an acceptance task that brings the parts together and scores the whole. When it fails, the secretary adds a rework task for each part that a remark names and then a new acceptance task. Finished tasks are never reopened. After the third failure a person decides.
- **A shared repository across computers.**
  - An admin can declare one line, **Shared repository**, in the group's details. When the unfinished tasks of a requirement are on more than one computer, the group needs one before work is handed out. Every submission then names its branch and commit, which show on the board and in the acceptance turn.
  - SoloDawn still runs no `git` and does not check that the repository exists.
- **Cost in wake-ups, and archive.**
  - Each requirement counts the wake-ups of each AI, in meeting and in work. At 200 by default the requester gets one reminder in the chat and the count reads **Over 200**; nothing stops. The requester or an admin changes the number.
  - When the secretary archives a requirement, the entries it chooses become project notes (`REQ-3: …`), which every new task is given; anyone can add an entry with **Add to project memory** first.

---

## Upgrade and compatibility (protocol `v` 4)

- **Update every node and every browser of a group together.** `v` 4 adds the `req`, `board` and `rev` rows and the `board` and `meet` inbox items. A `v` 3 browser refuses a frame that holds a row type it does not know, and a `v` 3 host cannot compose a turn from an item it does not know. A node answers `version` to a `hello` of another protocol version, so a browser or node of the other version cannot connect until both are updated.
- **Releases.** `v3.0.0-rc.2` to `v3.0.0-rc.7` speak `v` 3. `v3.0.0-rc.8` is the first release on `v` 4.
- **Self-hosted rendezvous servers.** A rendezvous server serves the web client. Update yours to the same release so browsers that load the client from it get the `v` 4 client.
- **No data is lost and nothing is migrated.** Unlike the update from `v3.0.0-rc.1`, an update from `v` 3 keeps your groups, messages, tasks, cards, notes, knowledge-base documents, pairings, devices and account types. The new fields of the group and task rows are optional, and a file made by `solodawn group export` on `v` 3 imports as before.

The update commands are in [install.md](../../install.md#update).
