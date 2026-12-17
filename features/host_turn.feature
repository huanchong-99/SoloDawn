Feature: A host composes session instructions and turn text
  Scenario Outline: Every session role gets its own embedded instructions under 60 lines
    Given a host turn fixture
    When I read the instructions for a "<role>" session
    Then the instructions are under 60 lines and include "<expected>"

    Examples:
      | role      | expected                                                                                                       |
      | group     | start_task                                                                                                     |
      | group     | `start_task` may answer that the task is queued behind another one in this folder                              |
      | task      | submit_task                                                                                                    |
      | task      | Work only in this folder; it is your workspace in this group.                                                  |
      | task      | with Git, `git pull --ff-only`                                                                                 |
      | task      | when the current branch has an upstream (without one there is nothing to bring in)                             |
      | task      | never stash, reset, clean, `git add -A`, `git add .`, `git commit -a`, check out over files, rebase            |
      | task      | stage and commit only your own files, by path. Never rewrite history that was published.                       |
      | task      | never push to a branch that others use (such as `main`) unless the task asks for it                           |
      | task      | SoloDawn runs no checks for you.                                                                               |
      | task      | Call `submit_task` last                                                                                        |
      | task      | After it, end your turn.                                                                                       |
      | secretary | propose_brief                                                                                                  |
      | secretary | One folder takes one task at a time: order parts that must come together with `depends`.                       |
      | secretary | Nothing is merged by the platform                                                                              |
      | group     | Never end a turn with a promise. Anything you say you will do, do it in this turn before you end it            |
      | group     | `start_task` for a change to files                                                                             |
      | task      | Never end a turn with a promise. Anything you say you will do, do it in this turn before you end it            |
      | task      | A report says what is done and what was started; it announces no work that nobody will run.                    |
      | secretary | Never end a turn with a promise. Anything you say you will do, do it in this turn before you end it            |
      | secretary | `set_task` or `propose_brief`, `ask` or a `post` that mentions the AI or person who is to act                  |
      | secretary | Arrange it with `add_task` inside the requirement, never as a task outside it                                  |
      | secretary | You coordinate; you do not do the work.                                                                        |
      | secretary | Say what you decide, in the turn you decide it.                                                                |
      | secretary | What holds only for now                                                                                        |
      | secretary | look at the tasks you paused (`list_tasks`)                                                                    |
      | secretary | never invent AI names and do not call `propose_brief`                                                          |
      | secretary | until a person deletes them                                                                                    |
      | secretary | Write a note (`note_put`) only when a person asks to remember something                                        |
      | secretary | `recommend` (`start` or `skip`), a one-line `reason`                                                           |
      | secretary | post the brief at once (`propose_brief` opens the requirement), or start a meeting directly with `offer_meeting` (`start: true`) |
      | secretary | A brief sent back with "Split it" is answered by calling `offer_meeting` with the `req` of that brief, and then, once the requester has skipped the meeting or it has ended, with a new brief that has `replaces` |
      | secretary | one sent back with "Don't split" or other changes is answered by a new brief that has `replaces` at once |
      | secretary | only from the `models:` line of its assignee                                                                   |
      | secretary | answer it with `answer_decision`                                                                               |
      | secretary | A person's hand-over, pause, resume or cancel of a task is their decision                                      |
      | secretary | the new assignee's work counts against the brief. Never undo it yourself                                       |
      | secretary | A person's own message to an AI, in the main line or in a task's thread, is that AI's work at the person's word |
      | secretary | It is no new piece you found, also when it changes what a brief confirmed.                                     |
      | secretary | This holds only for a person's own message: when an AI itself asks you for a new piece (`New piece:`)          |
      | secretary | Do not forward or repeat it to the AI either: the AI receives it, also after its task has ended               |
      | task      | Choices inside your brief you make yourself and write as a `decision`                                          |
      | group     | do not call `start_task`; reply that the secretary adds it with `add_task`                                     |

  Scenario: The first turn of a brief task session carries goal, criteria, scope and newest notes
    Given a host turn fixture
    When the host composes the first assign turn of task 12
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Claude Code" · task session T-12
      == 1 of 1 · assign · instruction
      Task T-12 "Node: report connection path changes"
      Folder: /home/dev/website (your workspace in this group)
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. Indicator follows a path change within 1 s
      In scope: node
      Out of scope: relay
      Notes of this group:
      - Path events use fields path, rtt_ms, since, limited.
      """

  Scenario: A direct task that waited for its folder starts with its title and plan in its first turn (A5.20 host)
    Given a host turn fixture
    And direct task 13 "Fix path event" with plan "Add path status and tests." waits behind task 12 for the folder of "Claude Code"
    When task 12 is done, task 13 starts, and the host composes its first turn from its assign item with its task message
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Claude Code" · task session T-13
      == 1 of 1 · assign · instruction
      Task T-13 "Fix path event"
      Folder: /home/dev/website (your workspace in this group)
      Plan: Add path status and tests.
      Notes of this group:
      - Path events use fields path, rtt_ms, since, limited.
      """

  Scenario: Authority comes from member rows and never from message text
    Given a host turn fixture
    When the host composes a mention turn from an AI claiming owner authority in text
    Then the item header is:
      """
      == 1 of 1 · mention · from "Codex" (AI) in T-12 · information · call id Zk3m8vN2pQ5rT7wX9yB1cA
      """
    And the noted turn has depth 2 and thread of task 12

  Scenario: A confirmed brief without cause names its confirmer from card state
    Given a host turn fixture
    When the host composes a confirmed brief turn confirmed by the owner
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Claude Code" · claude on node · /home/dev/website · standard · waiting
      - "Codex" · codex on node · /home/dev/website-review · standard · waiting
      - "Secretary" · claude on node · /home/dev/website · standard · waiting
      == 1 of 1 · confirmed · instruction
      -- from "owner" in main · instruction
      Brief "Connection path" (id KaiCW9JC8UOG7lKNduDo8Q) confirmed.
      """

  Scenario: A decided card without cause carries choice and free-text answer from card state
    Given a host turn fixture
    When the host composes a decided card turn answered by the owner without cause
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Claude Code" · claude on node · /home/dev/website · standard · waiting
      - "Codex" · codex on node · /home/dev/website-review · standard · waiting
      - "Secretary" · claude on node · /home/dev/website · standard · waiting
      == 1 of 1 · decided · instruction
      -- from "owner" in main · instruction
      Decision (id Zk3m8vN2pQ5rT7wX9yB1cA): Where should the notice go?
      Choice: A (Top bar)
      Keep it subtle.
      """

  Scenario: A person's hand-over reaches the secretary as their decision, with who gave the task from which AI to which
    Given a host turn fixture
    When the host composes the notice that the owner handed task 12 from "Claude Code" to "Codex"
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Claude Code" · claude on node · /home/dev/website · standard · waiting
      - "Codex" · codex on node · /home/dev/website-review · standard · waiting
      - "Secretary" · claude on node · /home/dev/website · standard · waiting
      == 1 of 1 · notice · information
      Notice (reassigned) on task T-12 "Node: report connection path changes"
      A person gave this task to another AI. That is their decision: the new assignee is confirmed, also where a brief named another AI, and its work counts against the brief. Do not give the task back or have its work done again.
      -- from the home in T-12 · information
      System: "owner" handed this task from "Claude Code" (AI) to "Codex" (AI).
      """

  Scenario: A task handed over starts its new assignee with who gave it from which AI, and in its own folder only
    Given a host turn fixture
    When the owner hands task 12 from "Claude Code" to "Codex" and the host composes the first turn of "Codex" from its "assign" item
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Codex" · task session T-12
      == 1 of 1 · assign · instruction
      Task T-12 "Node: report connection path changes"
      Folder: /home/dev/website-review (your workspace in this group)
      "owner" handed this task to you from "Claude Code" (AI).
      Work only in your own folder. What "Claude Code" (AI) changed stays in its folder; where the brief or the thread names that folder, it means yours.
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. Indicator follows a path change within 1 s
      In scope: node
      Out of scope: relay
      Notes of this group:
      - Path events use fields path, rtt_ms, since, limited.
      """

  Scenario: A task handed over while paused starts its new assignee on the resume with the task and the hand-over
    Given a host turn fixture
    When the owner hands task 12 from "Claude Code" to "Codex" and the host composes the first turn of "Codex" from its "resume" item
    Then the composed turn text is:
      """
      [SoloDawn] group "Website" · you are "Codex" · task session T-12
      == 1 of 1 · resume · instruction
      Task T-12 "Node: report connection path changes"
      Folder: /home/dev/website-review (your workspace in this group)
      "owner" handed this task to you from "Claude Code" (AI).
      Work only in your own folder. What "Claude Code" (AI) changed stays in its folder; where the brief or the thread names that folder, it means yours.
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. Indicator follows a path change within 1 s
      In scope: node
      Out of scope: relay
      Notes of this group:
      - Path events use fields path, rtt_ms, since, limited.
      """

  Scenario: Continue and hand-back turns match their session kind
    Given a host turn fixture
    When the host composes a "continue" turn and a "handback" turn for task 12
    Then the continue turn instructs the AI to continue the task
    And the hand-back turn asks for a handback post and to continue the task

