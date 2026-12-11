Feature: The task machine moves one task row
  The home applies planning/contracts/task-machine.md to a task one event at a time.
  The task's assignee is "ai-assignee".

  Scenario: A report makes the task done at once, and a done task moves no more (A5.12)
    Given a task row that is "active" at step "work"
    When the assignee sends "report" to the task machine
    Then the task row is "done" at step "work" and waits for "nothing"
    And the task machine queues "notice task_done"
    And the task machine writes a "task_done" system message and its pending cards expire
    When the secretary sends "pause" to the task machine
    Then the task machine answers "conflict"
    When the secretary names "ai-other" as the task's assignee
    Then the task machine answers "conflict"
    When the assignee sends "report" to the task machine
    Then the task machine answers "conflict"
    When the admin sends "cancel" to the task machine
    Then the task machine answers "conflict"

  Scenario: Deciding the last card of a pre-empted task leaves the pause to the host
    Given a task row that is "active" at step "work"
    And the task row waits for the approval card "A1"
    When the host sends "preempted" to the task machine
    And a person decides the approval card "A1"
    Then the task row is "paused" at step "work" and waits for "preempted"
    And the task machine queues "decided ai-assignee"
    When the host sends "resume" to the task machine
    Then the task row is "active" at step "work" and waits for "nothing"
