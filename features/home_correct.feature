Feature: A person corrects an AI at a place in its work
  A correction is a text that quotes the words that are wrong. It is one line in the main line
  too, and it jumps the queue from the start. An AI whose owner's word it needs waits for that
  owner, also in the thread of the task the AI works on.

  Background:
    Given a home where the first owner has "ai-one" and the second owner has "ai-three"

  Scenario: An owner's own AI gets the correction at once, and its task stays as it is
    Given "ai-one" works on the task
    When the first owner corrects "ai-one" in the task's thread
    Then "ai-one" is given the correction at once, ahead of its queue, for the task
    And the correction is in the main line and in the task's thread
    And the task is still active and waits for nobody

  Scenario: Another person's AI gets it once its owner agrees, also in the thread of its task
    Given "ai-three" works on the task
    When the first owner corrects "ai-three" in the task's thread
    Then the owner of "ai-three" is asked in the task's thread, and nothing is delivered
    When the owner of "ai-three" answers "confirm"
    Then "ai-three" is given the correction at once, ahead of its queue, for the task

  Scenario: A correction that the AI's owner refuses never reaches the AI
    Given "ai-three" works on the task
    When the first owner corrects "ai-three" in the task's thread
    And the owner of "ai-three" answers "deny"
    Then nothing is delivered
    And the task is still active and waits for nobody

  Scenario: A person on the allow list of an API-key AI needs no card
    Given "ai-three" works on the task
    And "ai-three" runs on an API key whose allow list names the first owner
    When the first owner corrects "ai-three" in the task's thread
    Then "ai-three" is given the correction at once, ahead of its queue, for the task

  Scenario: A correction of a finished task goes to the AI in the main line
    Given "ai-one" has finished the task
    When the first owner corrects "ai-one" in the main line
    Then "ai-one" is given the correction at once, ahead of its queue, for no task
    And the correction names the task
