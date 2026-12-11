Feature: Cost and archive of a requirement in the home

  Scenario: Wake-ups of a requirement are counted per AI (A12.44)
    Given a board home with requirement REQ-1 in work
    When Alex mentions "ai-one" in the thread of task 1
    Then the cost of REQ-1 is "ai-one work 1"
    When Alex mentions "ai-one" and "ai-two" in the thread of task 1
    Then the cost of REQ-1 is "ai-one work 2, ai-two work 1"
    When Alex mentions "ai-one" in the main line
    Then the cost of REQ-1 is "ai-one work 2, ai-two work 1"
    When "ai-one" submits task 1
    Then the cost of REQ-1 is "ai-one work 2, ai-two work 2, secretary work 1"
    And a result with an item "meet" for "ai-three" and requirement REQ-1 makes the cost "ai-one work 2, ai-two work 2, secretary work 1, ai-three meet 1"
    And an item of a task without a requirement changes no cost

  Scenario: The secretary's wake-up for a card of a requirement counts for it (A12.44)
    Given a board home
    And requirement REQ-1 at stage "offered" with a pending meeting card
    When Alex skips the meeting of REQ-1
    Then the board home answers ok
    And the board home has queued "confirmed secretary"
    And the cost of REQ-1 is "secretary work 1"

  Scenario: At the cap the requester is reminded once, and again when a raised cap is reached (A12.45)
    Given a board home with requirement REQ-1 in work whose cap is 3 and whose cost is "ai-one work 2"
    When Alex mentions "ai-one" in the thread of task 1
    Then REQ-1 is over
    And the main line holds one "req_over" message with n 3 and cap 3 that mentions Alex
    And the board home has queued "mention ai-one, notice secretary req_over"
    And the cost of REQ-1 is "ai-one work 3, secretary work 1"
    When Alex mentions "ai-one" in the thread of task 1
    Then the main line holds one "req_over" message
    When Alex sets the cap of REQ-1 to 6
    Then REQ-1 is not over
    When Alex mentions "ai-one" in the thread of task 1
    Then REQ-1 is over and the main line holds two "req_over" messages
    When Alex sets the cap of REQ-1 to 0
    Then REQ-1 is not over and further wake-ups write no "req_over" message

  Scenario: Who may set the title and the cap (A12.46)
    Given a board home with requirement REQ-1 in work
    Then "req set" of the cap by "ai-one" is refused with "forbidden"
    And "req set" of the cap by Bob is refused with "forbidden"
    And "req set" with no field is refused with "bad_request"
    And "req set" with a title of 121 characters is refused with "bad_request"
    And "req set" with a cap of -1 is refused with "bad_request"
    When Alex sets the title of REQ-1 to "Show the path"
    Then REQ-1 has the title "Show the path"

  Scenario: Archive is refused while work or a card is open (A12.47)
    Given a board home with requirement REQ-1 in work
    Then an archive of REQ-1 by Alex is refused with "conflict"
    When task 1 and task 2 are done
    Then an archive of REQ-1 by "ai-one" is refused with "forbidden"
    And an archive of REQ-1 by Bob is refused with "forbidden"
    Given requirement REQ-2 at stage "offered" with a pending meeting card
    Then an archive of REQ-2 by Alex is refused with "conflict"

  Scenario: Archive keeps what is named as notes and takes the section out of the state (A12.48)
    Given a board home with requirement REQ-1 whose task 1 and task 2 are done
    And "ai-one" wrote an open agreement E5 "Path events use fields path, rtt_ms." and an open decision E7
    When Alex archives REQ-1 keeping E5
    Then REQ-1 is at stage "archived" with its archived time
    And the board home holds a context note "REQ-1: Path events use fields path, rtt_ms." by Alex
    And no row of E5 or E7 was written by the archive
    And the board home's state holds no entry of REQ-1
    And an archive that keeps an entry of another requirement is refused with "not_found"
    Given requirement REQ-3 with one task that is done
    And "ai-one" wrote an open agreement E9 "Keep UTC." on REQ-3
    Then an archive of REQ-3 by the secretary keeping E9 is refused with "forbidden"
    When the secretary archives REQ-3 keeping nothing
    Then REQ-3 is at stage "archived"
    Given requirement REQ-4 with two done tasks and a done acceptance task
    When the secretary archives REQ-4 keeping nothing
    Then REQ-4 is at stage "archived"

  Scenario: Archive supersedes pending and revise briefs of the requirement
    Given a board home with requirement REQ-1 whose task 1 and task 2 are done
    And REQ-1 has a pending brief B1 and a revise brief B2
    When Alex archives REQ-1 keeping nothing
    Then REQ-1 is at stage "archived" with its archived time
    And brief B1 and brief B2 are "superseded"
    And confirming brief B1 by Alex is refused with "conflict"
