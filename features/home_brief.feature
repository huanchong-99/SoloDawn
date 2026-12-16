Feature: Briefs and their confirmation in the home
  The secretary posts a brief; its requester or an admin confirms it or sends it back. Confirming
  creates the brief's tasks through row 1 of the task machine. The group has an owner, who is an
  admin and the requester of every brief, a secretary, and three working AIs: "ai-one", "ai-two"
  and "ai-three". The brief has two tasks: task 1 for "ai-one", and task 2
  for "ai-two", which depends on task 1.

  Scenario: Nothing starts before the brief is confirmed
    Given a group home with a secretary and three working AIs
    When the secretary posts the brief
    Then the home answers ok
    And the brief is "pending"
    And the home holds no task and has queued no item

  Scenario: A confirm sent twice creates the tasks once
    Given a group home with a secretary and three working AIs
    And the secretary has posted the brief
    When the owner confirms the brief
    And the owner sends the same confirm again
    Then the home answers ok to both
    And the brief is "confirmed"
    And the home holds 2 tasks
    And task 1 is "active" and task 2 is "queued" until task 1 is done
    And the home has queued "assign ai-one task 1, confirmed secretary"

  Scenario: A task that depends on another starts only after that one is done (A5.6)
    Given a group home with a secretary and three working AIs
    And the secretary has posted the brief
    And the owner has confirmed the brief
    When the secretary gives task 2 to "ai-three" while it is queued
    Then task 2 is "queued" and the home has queued no work item
    When 15 minutes pass and task 1 is done
    Then task 2 is "active", started when task 1 was done, and the home has queued "notice secretary task 1, assign ai-three task 2"

  Scenario: A brief of two tasks for one AI queues the second until the first is done, which then starts by itself (A5.20)
    Given a group home with a secretary and three working AIs
    And the secretary has posted a brief of two tasks for "ai-one"
    When the owner confirms the brief
    Then task 1 is "active" and task 2 is "queued" waiting for "busy"
    And the home has queued "assign ai-one task 1, confirmed secretary"
    When 15 minutes pass and task 1 is done
    Then task 2 is "active", started when task 1 was done, and the home has queued "notice secretary task 1, assign ai-one task 2"

  Scenario: Sending a brief back tells the secretary, and a new brief supersedes it
    Given a group home with a secretary and three working AIs
    And the secretary has posted the brief
    When the owner sends the brief back with the note "Include the relay path."
    Then the brief is "revise" with the note "Include the relay path."
    And the home has queued "confirmed secretary"
    And the home holds no task
    When the secretary posts a brief that replaces it
    Then the home answers ok
    And the brief is "superseded" with the note "Include the relay path."

  Scenario Outline: Only the requester or an admin decides a pending brief
    Given a group home with a secretary and three working AIs
    And the secretary has posted the brief
    When <who> sends "<action>" on the brief
    Then the home answers "<code>"
    And the brief is "pending"
    And the home holds no task and has queued no item

    Examples:
      | who                                 | action  | code      |
      | the secretary, for itself           | confirm | forbidden |
      | the owner's laptop, for "ai-one"    | confirm | forbidden |
      | the owner's laptop, for "ai-one"    | revise  | forbidden |
      | the owner, with an arg              | confirm | bad_request |

  Scenario: Proposing a brief fails with conflict when the group has no working AI beside the secretary
    Given a group home with only a secretary and no working AI
    When the secretary posts a brief assigning "Ghost"
    Then the home answers "conflict" with "Add AI"
    And the home holds no task and has queued no item

  Scenario Outline: A brief names only models that the assignee's CLI offers
    Given a group home with a secretary and three working AIs
    And the CLI of "ai-one" lists "<listed>"
    When the secretary posts a brief whose task for "ai-one" has model "<model>" and effort "<effort>"
    Then the home answers "conflict"
    And the refusal says '<valid>'
    And the home holds no task and has queued no item
    When the secretary posts a brief whose task for "ai-one" has model "<corrected>" and effort ""
    Then the home answers ok

    Examples:
      | listed                           | model        | effort | valid                                                   | corrected       |
      | gpt-5.4 (low, high) gpt-5.4-mini | opus         |        | It offers ["gpt-5.4" "gpt-5.4-mini"]: take one of these | gpt-5.4-mini    |
      | gpt-5.4 (low, high) gpt-5.4-mini | gpt-5.4      | ultra  | It offers ["low" "high"]: take one of these             |                 |
      | opus sonnet                      | claude-gpt-5 |        | or leave model out for the AI's default                 | claude-opus-5-5 |

  Scenario: A brief may name any model while the list of the assignee's CLI is not known
    Given a group home with a secretary and three working AIs
    When the secretary posts a brief whose task for "ai-one" has model "opus" and effort "high"
    Then the home answers ok

  # A brief in a requirement of the group board. These scenarios run on the board home: Alex owns
  # the group and its AIs, and Bob is a member. The board brief of a scenario has two tasks: task 1
  # for "ai-three", and task 2 for "ai-one", which
  # depends on task 1.

  Scenario: A confirmed brief of a requirement puts its agreements on the board (A12.26)
    Given a board home
    And the board home has the requirement REQ-1 at stage "planning"
    And "ai-two" has an open agreement E1
    When the secretary posts the board brief B1 for REQ-1 with the agreement "Path events use fields path and since." for "ai-one" and the entry E1
    Then the board home answers ok
    And the board home has queued no item
    When Alex confirms the board brief B1
    Then the board home answers ok
    And the board brief B1 left the agreement "Path events use fields path and since." of the secretary for "ai-one", approved by Alex
    And the board brief B1 approved E1 for Alex as its version 2, with its words as "ai-two" wrote them
    And the tasks of the board brief B1 belong to REQ-1
    And the board brief B1 is the newest card of REQ-1
    And REQ-1 is at stage "working"
    And the board home has queued "assign ai-three, confirmed secretary"

  Scenario Outline: A requirement takes no brief before its meeting has ended (A12.27)
    Given a board home
    And the board home has the requirement REQ-1 at stage "<stage>"
    When the secretary posts the board brief B1 for REQ-1
    Then the board home answers "conflict"

    Examples:
      | stage   |
      | offered |
      | meeting |

  Scenario: A brief without a requirement opens a new requirement at planning (A12.27)
    Given a board home
    When the secretary posts the board brief B1 for no requirement with the entry E1
    Then the board home answers "bad_request"
    When the secretary posts the board brief B2 for no requirement with the agreement "Path events use fields path and since." for "ai-one"
    Then the board home answers ok
    And REQ-1 is at stage "planning"
    When Alex confirms the board brief B2
    Then the board home answers ok
    And the board brief B2 left the agreement "Path events use fields path and since." of the secretary for "ai-one", approved by Alex
    And the tasks of the board brief B2 belong to REQ-1
    And REQ-1 is at stage "working"

  Scenario: A task of a brief comes after a task of another brief (A12.28)
    Given a board home with requirement REQ-1 in work
    When the secretary posts the board brief B1 for REQ-1 whose first task comes after task 1
    And Alex confirms the board brief B1
    Then the board home answers ok
    And task 1 of the board brief B1 is "queued" waiting for "depends" behind task 1
    When the work of task 1 is submitted in the board home
    Then task 1 of the board brief B1 is "active"
    And task 2 of the board brief B1 is "queued" waiting for "depends"
    Given task 2 is cancelled
    When the secretary posts the board brief B2 for REQ-1 whose first task comes after task 2
    Then the board home answers "conflict"

  Scenario: A requirement that works on two computers needs the shared repository of the group (A12.29)
    Given a board home
    And the board home has the requirement REQ-1 at stage "planning"
    And "ai-three" works on the computer "desktop"
    When the secretary posts the board brief B1 for REQ-1
    Then the board home answers "conflict"
    And the board brief was refused with "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"
    When the secretary posts the board brief B2 for no requirement
    Then the board home answers "conflict"
    Given the group of the board home declares the repository "git@example.com:team/website.git"
    When the secretary posts the board brief B3 for REQ-1
    Then the board home answers ok
    Given the group of the board home declares the repository ""
    When Alex confirms the board brief B3
    Then the board home answers "conflict"
    Given the group of the board home declares the repository "git@example.com:team/website.git"
    When Alex confirms the board brief B3
    Then the board home answers ok
    And REQ-1 is at stage "working"

  Scenario: A newer brief of the same requirement supersedes the pending one, and "Don't split" leads to a replacement brief
    Given a board home
    And the board home has the requirement REQ-1 at stage "planning"
    When the secretary posts the board brief B1 for REQ-1
    Then the board home answers ok
    When the secretary posts the board brief B2 for REQ-1
    Then the board home answers ok
    And the board brief B1 is "superseded"
    When Alex confirms the board brief B1
    Then the board home answers "conflict"
    When Alex sends the board brief B2 back with the note "Don't split; make it one task."
    Then the board home answers ok
    And the board brief B2 is "revise"
    And the board home has queued "confirmed secretary"
    When the secretary posts the board brief B3 replacing B2
    Then the board home answers ok
    And the board brief B2 is "superseded"
    When Alex confirms the board brief B3
    Then the board home answers ok
    And the tasks of the board brief B3 belong to REQ-1
    And REQ-1 is at stage "working"
    When the secretary posts the board brief B4 for REQ-1
    Then the board home answers ok

  Scenario: A pre-upgrade pending brief without reason and outside req.cards still confirms and supports task add
    Given a board home
    And the board home has the requirement REQ-1 at stage "planning"
    And REQ-1 has a pre-upgrade pending brief B1 without reason or card entry
    When Alex confirms the board brief B1
    Then the board home answers ok
    And the board brief B1 is the newest card of REQ-1
    And REQ-1 is at stage "working"
    When the secretary adds a task "Follow-up" to REQ-1
    Then the board home answers ok
