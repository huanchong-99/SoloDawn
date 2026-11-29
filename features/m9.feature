Feature: A requirement from the request to the archive
  Two working AIs driven by scripted CLIs, "Atlas" and "Birch", and a scripted secretary, on
  real nodes. Each script says which tool the CLI calls in which turn.

  Scenario: A12.63 One requirement on one computer, with a meeting, two parts and an acceptance
    Given one node with a group, the secretary and joined AIs "Atlas" and "Birch" on two CLIs
    When the owner writes "Show the connection path" in the main line
    Then the secretary's turn calls offer_meeting and the main line holds a pending meeting card for REQ-1
    When the owner starts the meeting
    Then "Atlas", "Birch" and the secretary each get a turn marked "meet" in that order, each writes one entry and passes ready, and the meeting ends in round 1
    And the secretary's next turn calls propose_brief with req "REQ-1", one agreement, tasks for "Atlas" and "Birch" and a last task with accept true
    When the owner confirms the brief of REQ-1
    Then the board of REQ-1 holds the agreement approved by the owner, and T-1 and T-2 under Claims and T-3 under Blocked in board_read
    And "Atlas" claims "path.go", "Birch" writes a blocked entry that waits for that claim, and "Birch" gets a turn marked "board" with "unblocked" when "Atlas" closes it
    And both submit with branch and commit and both reviews pass
    Then T-3 starts by itself, its first turn lists T-1 and T-2 with their branches and commits, and its review passes
    And REQ-1 is at stage "accepted" and the secretary's turn carries the notice "req_accepted"
    When the secretary's turn calls archive_requirement keeping the agreement
    Then REQ-1 is archived, the group has a note that starts with "REQ-1:", and the first turn of the next task of that group carries that note
    And the cost of REQ-1 names "Atlas", "Birch" and the secretary, each with "meet" 1

  Scenario: A12.64 Two computers: the brief is refused until a shared repository is declared
    Given two nodes of one owner with a group on the first, the secretary and "Atlas" on the first and "Birch" on the second, and requirement REQ-1 at stage "planning"
    When the secretary's turn calls propose_brief with req "REQ-1" and a task for "Atlas" reviewed by "Birch"
    Then the tool fails with "conflict" and its text says that an admin sets the shared repository in the group's details
    When the owner sets the group's shared repository to "git@example.com:team/site.git"
    And the secretary's turn calls propose_brief again
    Then the brief is pending
    And after the owner confirms it, submit_task of "Atlas" without branch fails with "bad_request", and with branch and commit the task goes to review

  Scenario: A12.65 A failed acceptance reworks one part and a second acceptance passes
    Given one node with requirement REQ-1 whose tasks T-1 of "Atlas" and T-2 of "Birch" are done and whose acceptance task T-3 of "Atlas", reviewed by "Birch", is at review
    When "Birch" submits a review of T-3 with score 60 and an item that names T-2
    Then T-3 is cancelled with "not passed, 60 of 90" in board_read and the secretary's turn carries the notice "accept_failed" with that review
    When the secretary's turn calls add_task with fixes "T-2" for "Birch" reviewed by "Atlas", and add_task with accept true for "Atlas" reviewed by "Birch"
    Then T-4 is active and its first turn lists the remark that names T-2
    And T-5 is queued and starts when T-4 is done
    And when the review of T-5 passes REQ-1 is at stage "accepted"
