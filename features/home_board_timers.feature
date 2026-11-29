Feature: The board's timers in the home
  The claims timer releases claims whose task finished, whose author left the
  task's roles or went offline or limited for 30 minutes, or whose task paused
  for 30 minutes, failed, or stayed quiet for twice idle_notice_minutes. The
  board_stale timer tells the secretary once per version when an open blocked
  entry or question is 30 minutes old. Both stay silent while the group is
  paused.

  Scenario: A claim is released when its owner has been offline for 30 minutes (A12.39)
    Given a board home with requirement REQ-1 in work
    And "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1
    And "ai-one" went offline 29 minutes ago
    When the timers run
    Then E1 is "open" and the board home has queued no item
    When 1 more minute passes and the timers run
    Then E1 is "closed" with why "released", version 2, written by "system"
    And the board home holds version 2 of E1 as a rev row
    And the board home has queued "notice secretary claim_released" naming E1 and REQ-1

  Scenario Outline: When a claim outlives its owner (A12.40)
    Given a board home with requirement REQ-1 in work
    And <claim>
    And <condition>
    When the timers run
    Then E1 is "<status>"

    Examples:
      | claim                                                                               | condition                                                          | status |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | "ai-one" has been limited for 29 minutes                           | open   |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | "ai-one" has been limited for 30 minutes                           | closed |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | "ai-one" has been dormant for 3 hours                              | open   |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | task 1 has been paused for 29 minutes                              | open   |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | task 1 has been paused for 30 minutes                              | closed |
      | "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1               | task 1 is failed                                                   | closed |
      | "ai-one" wrote an open claim E1 on "internal/conn/switch.go" for task 1 3 hours ago | task 1 is active with no wait and was last active 59 minutes ago   | open   |
      | "ai-one" wrote an open claim E1 on "internal/conn/switch.go" for task 1 3 hours ago | task 1 is active with no wait and was last active 60 minutes ago   | closed |
      | "ai-one" wrote an open claim E1 on "internal/conn/switch.go" for task 1 3 hours ago | task 1 is active with wait approval and was last active 3 hours ago | open   |

  Scenario: A claim ends with its task and with a new assignee, without a notice (A12.41)
    Given a board home with requirement REQ-1 in work
    And "ai-one" has an open claim E1 on "a.go" for task 1
    And "ai-two" has a waiting claim E2 on "a.go" for task 2 behind E1
    When the board home's task 1 is done and the timers run
    Then E1 is "closed" with why "released" and the board home has queued no notice
    Given "ai-two" has an open claim E3 on "b.go" for task 2
    When task 2 gets the assignee "ai-three" and the reviewer "ai-one" and the timers run
    Then E3 is "closed" with why "released" and the board home has queued no notice
    And a claim of Alex without a task is "open" after 3 hours

  Scenario: A stale question tells the secretary once per version (A12.42)
    Given a board home with requirement REQ-1 in work
    And task 1 is active with wait approval and was last active 3 hours ago
    And "ai-two" wrote an open question E4 for task 2 29 minutes ago
    And "ai-one" wrote an open agreement E5 3 hours ago
    And "ai-one" wrote an open claim E6 for task 1 3 hours ago
    When the timers run
    Then the board home has queued no item
    When 1 more minute passes and the timers run
    Then the board home has queued "notice secretary board_stale" naming E4, and nothing for E5 or E6
    When 2 hours pass and the timers run
    Then the board home has queued no item
    When "ai-two" changes the text of E4, 30 minutes pass and the timers run
    Then the board home has queued "notice secretary board_stale" naming E4
    And an open blocked entry of the same age is told the same way

  Scenario: A paused group releases nothing and tells nobody (A12.43)
    Given a board home with requirement REQ-1 in work and the group paused
    And "ai-one" has an open claim E1 on "a.go" for task 1
    And "ai-one" has been offline for 2 hours
    And "ai-two" wrote an open question E4 for task 2 2 hours ago
    When the timers run
    Then E1 is "open" and the board home has queued no item
