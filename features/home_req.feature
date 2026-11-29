Feature: Tasks in a requirement
  A task may belong to a requirement of the group board. The secretary adds a
  task to a requirement that has a confirmed brief, three between two
  confirmations. A requirement of several tasks ends with an acceptance task,
  which waits for every other task of the requirement and whose review scores
  the whole: when it does not pass, the task ends, rework tasks fix the parts
  it named, and a new acceptance task follows; the third that does not pass
  stops for a person. A submission says on which branch and at which commit
  its work is, and what an assignee writes on the board for its task counts
  as activity.

  Scenario: The secretary adds tasks to a requirement, three between two confirmations (A12.30)
    Given a board home with requirement REQ-1 in work
    And Bob has the working AI "ai-bob"
    When the secretary adds T-3 "Log every switch" to REQ-1 for "ai-three" reviewed by "ai-one"
    Then the board home answers ok
    And T-3 was added to REQ-1 under its brief with the plan "Plan: Log every switch"
    And T-3 is "active"
    And the board home has queued "assign ai-three"
    When the secretary adds T-4 "Show the path in the list" to REQ-1 for "ai-bob" reviewed by "ai-one"
    Then the board home answers ok
    And Bob is asked to confirm the role of "ai-bob" in T-4
    And the board home has queued no item
    When the secretary adds T-5 "Warn when relayed" to REQ-1 for "ai-three" reviewed by "ai-two" after T-3
    Then the board home answers ok
    And T-5 is "queued" with wait "depends"
    When the secretary adds T-6 "Keep the last path" to REQ-1 for "ai-three" reviewed by "ai-two"
    Then the board home answers "limit"
    When the secretary adds T-6 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    Then the board home answers ok
    When "ai-one" submits T-1
    And "ai-two" reviews T-1 with score 95
    Then T-1 is "done"
    When the secretary adds T-7 "Fix the first part" to REQ-1 for "ai-one" reviewed by "ai-two" fixing T-1
    Then the board home answers ok
    And T-7 is "active"

  Scenario: An acceptance task waits for every other task of its requirement (A12.31)
    Given a board home with requirement REQ-1 in work
    When the secretary adds T-3 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    Then the board home answers ok
    And T-3 is "queued" with wait "depends"
    And T-3 stores no depends
    When the secretary adds T-4 "Accept it again" to REQ-1 for "ai-three" reviewed by "ai-two" as the acceptance task
    Then the board home answers "conflict"
    When the secretary adds T-4 "Polish the indicator" to REQ-1 for "ai-three" reviewed by "ai-two" after T-3
    Then the board home answers "bad_request"
    When "ai-one" submits T-1
    And "ai-two" reviews T-1 with score 95
    Then T-1 is "done"
    And T-2 is "active"
    And T-3 is "queued" with wait "depends"
    When the secretary adds T-4 "Log every switch" to REQ-1 for "ai-one" reviewed by "ai-three"
    Then the board home answers ok
    When the secretary cancels T-2
    Then T-2 is "cancelled"
    And T-3 is "queued" with wait "depends"
    When "ai-one" submits T-4
    And "ai-three" reviews T-4 with score 95
    Then T-4 is "done"
    And T-3 is "active"

  Scenario: A part added once the acceptance task started puts a new acceptance task in its place (A12.31)
    Given a board home with requirement REQ-1 in work
    And task 1 and task 2 are done
    When the secretary adds T-3 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    Then T-3 is "active"
    And REQ-1 is at stage "accepting"
    When the secretary adds T-4 "Add the echo file" to REQ-1 for "ai-three" reviewed by "ai-two"
    Then the board home answers ok
    And T-3 is "cancelled"
    And T-4 is "active"
    And T-5 takes the place of T-3 as the acceptance task
    And T-5 is "queued" with wait "depends"
    And REQ-1 is at stage "working"
    And the board home has queued "assign ai-three"
    When "ai-three" submits T-4
    And "ai-two" reviews T-4 with score 95
    Then T-4 is "done"
    And T-5 is "active"
    And REQ-1 is at stage "accepting"

  Scenario: A passed acceptance accepts the requirement (A12.32)
    Given a board home with requirement REQ-1 in work
    And task 1 and task 2 are done
    When the secretary adds T-3 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    Then T-3 is "active"
    And REQ-1 is at stage "accepting"
    When "ai-three" submits T-3
    And "ai-one" reviews T-3 with score 95
    Then the board home answers ok
    And T-3 is "done"
    And REQ-1 is at stage "accepted"
    And the board home has queued "assign ai-three, review ai-one, notice secretary req_accepted"

  Scenario: A failed acceptance ends its task, frees its folder and tells the secretary (A12.33)
    Given a board home with requirement REQ-1 in work
    And task 1 and task 2 are done
    And task 3 of General waits for the folder of "ai-three"
    When the secretary adds T-4 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-4
    Then the board home has queued "assign ai-three, review ai-one"
    When "ai-one" reviews T-4 with score 60, faulting T-1
    Then the board home answers ok
    And T-4 is "cancelled"
    And T-4 keeps the review score 60
    And T-3 is "active"
    And the board home has queued "notice secretary accept_failed, assign ai-three"
    And the "notice" item of "secretary" for T-4 names the review of T-4

  Scenario: A rework task carries the failed acceptance review (A12.34)
    Given a board home with requirement REQ-1 in work
    And task 1 and task 2 are done
    And REQ-2 "Export as CSV" has the done task 3 of "ai-two" reviewed by "ai-one"
    When the secretary adds T-4 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-4
    And "ai-one" reviews T-4 with score 60, faulting T-1
    Then T-4 is "cancelled"
    When the secretary adds T-5 "Fix the event order" to REQ-1 for "ai-one" reviewed by "ai-two" fixing T-1
    Then the board home answers ok
    And T-5 is "active"
    And the "assign" item of "ai-one" for T-5 names the review of T-4
    When the secretary adds T-6 "Fix the acceptance" to REQ-1 for "ai-two" reviewed by "ai-one" fixing T-4
    Then the board home answers "conflict"
    When the secretary adds T-6 "Fix the export" to REQ-1 for "ai-two" reviewed by "ai-one" fixing T-3
    Then the board home answers "conflict"

  Scenario: The third failed acceptance of a requirement stops for a person (A12.35)
    Given a board home with requirement REQ-1 in work
    And task 1 and task 2 are done
    When the secretary adds T-3 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-3
    And "ai-one" reviews T-3 with score 60
    Then T-3 is "cancelled"
    When the secretary adds T-4 "Accept the whole again" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-4
    And "ai-one" reviews T-4 with score 60
    Then T-4 is "cancelled"
    And the board home has queued "notice secretary accept_failed, notice secretary accept_failed"
    When the secretary adds T-5 "Accept the whole once more" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-5
    And "ai-one" reviews T-5 with score 60
    Then the board home answers ok
    And T-5 is "failed"
    And T-5 stopped for "accept_rounds"
    And the board home has queued "assign ai-three, review ai-one, notice secretary task_failed"
    When the secretary resumes T-5
    Then the board home answers "forbidden"
    When Alex resumes T-5
    Then the board home answers ok
    And T-5 is "active"

  Scenario: A submission says where its work is, and must with a shared repository (A12.36)
    Given a board home with requirement REQ-1 in work
    When "ai-one" submits T-1 on branch "t1-path" at commit "9f2c1ab"
    Then the board home answers ok
    And T-1 has branch "t1-path" and commit "9f2c1ab"
    When "ai-one" submits T-1
    Then the board home answers ok
    And T-1 has neither branch nor commit
    Given the group has the shared repository "git@example.com:team/website.git"
    When "ai-one" submits T-1
    Then the board home answers "bad_request"
    When "ai-one" submits T-1 on branch "t1-path" at commit "9f2c1a"
    Then the board home answers "bad_request"
    When "ai-one" submits T-1 on branch "t1-path" at commit "9f2c1ab"
    Then the board home answers ok
    And T-1 has branch "t1-path" and commit "9f2c1ab"

  Scenario: The stage of a requirement follows its tasks (A12.37)
    Given a board home with requirement REQ-1 in work
    When "ai-one" submits T-1
    And "ai-two" reviews T-1 with score 95
    Then REQ-1 is at stage "working"
    When "ai-two" submits T-2
    And "ai-one" reviews T-2 with score 95
    Then REQ-1 is at stage "ready"
    And the board home has queued "review ai-two, notice secretary task_done, assign ai-two, review ai-one, notice secretary task_done, notice secretary req_ready"
    When the secretary adds T-3 "Accept the whole" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    Then REQ-1 is at stage "accepting"
    When "ai-three" submits T-3
    And "ai-one" reviews T-3 with score 60
    Then REQ-1 is at stage "ready"
    And the board home has queued "notice secretary accept_failed"
    When the secretary adds T-4 "Accept the whole again" to REQ-1 for "ai-three" reviewed by "ai-one" as the acceptance task
    And "ai-three" submits T-4
    And "ai-one" reviews T-4 with score 95
    Then REQ-1 is at stage "accepted"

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
