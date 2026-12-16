Feature: Tasks in a requirement
  A task may belong to a requirement of the group board. The secretary adds a
  task to a requirement that has a confirmed brief, three between two
  confirmations. A submission says on which branch and at which commit
  its work is, and what an assignee writes on the board for its task counts
  as activity.

  Scenario: The secretary adds tasks to a requirement, three between two confirmations (A12.30)
    Given a board home with requirement REQ-1 in work
    And Bob has the working AI "ai-bob"
    When the secretary adds T-3 "Log every switch" to REQ-1 for "ai-three"
    Then the board home answers ok
    And T-3 was added to REQ-1 under its brief with the plan "Plan: Log every switch"
    And T-3 is "active"
    And the board home has queued "assign ai-three"
    When the secretary adds T-4 "Show the path in the list" to REQ-1 for "ai-bob"
    Then the board home answers ok
    And Bob is asked to confirm the role of "ai-bob" in T-4
    And the board home has queued no item
    When the secretary adds T-5 "Warn when relayed" to REQ-1 for "ai-three" after T-3
    Then the board home answers ok
    And T-5 is "queued" with wait "depends"
    When the secretary adds T-6 "Keep the last path" to REQ-1 for "ai-three"
    Then the board home answers "limit"

  Scenario: An added task names only a model that the assignee's CLI offers
    Given a board home with requirement REQ-1 in work
    And in the board home the CLI of "ai-three" lists "gpt-5.4 (low, high) gpt-5.4-mini"
    When the secretary adds T-3 "Log every switch" to REQ-1 for "ai-three" with model "opus"
    Then the board home answers "conflict"
    And the board home says 'It offers ["gpt-5.4" "gpt-5.4-mini"]: take one of these'
    When the secretary adds T-3 "Log every switch" to REQ-1 for "ai-three" with model "gpt-5.4-mini"
    Then the board home answers ok

  Scenario: A submission says where its work is, and must with a shared repository (A12.36)
    Given a board home with requirement REQ-1 in work
    When "ai-one" submits T-1 on branch "t1-path" at commit "9f2c1ab"
    Then the board home answers ok
    And T-1 has branch "t1-path" and commit "9f2c1ab"
    When "ai-two" submits T-2
    Then the board home answers ok
    And T-2 has neither branch nor commit
    Given the group has the shared repository "git@example.com:team/website.git"
    When the secretary adds T-3 "Log every switch" to REQ-1 for "ai-three"
    And "ai-three" submits T-3
    Then the board home answers "bad_request"
    When "ai-three" submits T-3 on branch "t3-path" at commit "9f2c1a"
    Then the board home answers "bad_request"
    When "ai-three" submits T-3 on branch "t3-path" at commit "9f2c1ab"
    Then the board home answers ok
    And T-3 has branch "t3-path" and commit "9f2c1ab"

  Scenario: The stage of a requirement follows its tasks (A12.37)
    Given a board home with requirement REQ-1 in work
    When "ai-one" submits T-1
    Then REQ-1 is at stage "working"
    When "ai-two" submits T-2
    Then REQ-1 is at stage "ready"
    And the board home has queued "notice secretary task_done, assign ai-two, notice secretary task_done, notice secretary req_ready"

  Scenario: What an assignee wrote on the board for its task keeps the task from being quiet (A12.38)
    Given a board home with requirement REQ-1 in work
    And task 1 is active with no wait and was last active 30 minutes ago
    And "ai-one" wrote an open agreement E1 for task 1 10 minutes ago
    When the timers run
    Then the board home has queued no item
    When 19 minutes pass and the timers run
    Then the board home has queued no item
    When 1 more minute passes and the timers run
    Then the board home has queued "notice secretary quiet"
