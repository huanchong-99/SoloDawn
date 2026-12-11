Feature: A requirement from the request to the archive
  Two working AIs driven by scripted CLIs, "Atlas" and "Birch", and a scripted secretary, on
  real nodes. Each script says which tool the CLI calls in which turn.

  Scenario: A12.63 One requirement on one computer, with a meeting and two parts
    Given one node with a group, the secretary and joined AIs "Atlas" and "Birch" on two CLIs
    When the owner writes "Show the connection path" in the main line
    Then the secretary's turn calls offer_meeting and the main line holds a pending meeting card for REQ-1
    When the owner starts the meeting
    Then "Atlas", "Birch" and the secretary each get a turn marked "meet" in that order, each writes one entry and passes ready, and the meeting ends in round 1
    And the secretary's next turn calls propose_brief with req "REQ-1", one agreement and tasks for "Atlas" and "Birch"
    When the owner confirms the brief of REQ-1
    Then the board of REQ-1 holds the agreement approved by the owner, and T-1 and T-2 under Claims in board_read
    And "Atlas" claims "path.go", "Birch" writes a blocked entry that waits for that claim, and "Birch" gets a turn marked "board" with "unblocked" when "Atlas" closes it
    And both submit with branch and commit
    Then REQ-1 is at stage "ready" and the secretary's turn carries the notice "req_ready"
    When the secretary's turn calls archive_requirement keeping the agreement
    Then REQ-1 is archived, the group has a note that starts with "REQ-1:", and the first turn of the next task of that group carries that note
    And the cost of REQ-1 names "Atlas", "Birch" and the secretary, each with "meet" 1

  Scenario: A12.64 Two computers: the brief is refused until a shared repository is declared
    Given two nodes of one owner with a group on the first, the secretary and "Atlas" on the first and "Birch" on the second, and requirement REQ-1 at stage "planning"
    When the secretary's turn calls propose_brief with req "REQ-1" and tasks for "Atlas" on the first computer and "Birch" on the second
    Then the tool fails with "conflict" and its text says that an admin sets the shared repository in the group's details
    When the owner sets the group's shared repository to "git@example.com:team/site.git"
    And the secretary's turn calls propose_brief again
    Then the brief is pending
    And after the owner confirms it, submit_task of "Atlas" without branch fails with "bad_request", and with branch and commit the task is done
