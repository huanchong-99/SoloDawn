Feature: The secretary decides first in the home
  A decision card that a working AI asks for goes to the secretary first, as asked, when the secretary
  could answer it for its owner. The secretary settles it within its owner's authority or refers it to
  the people with its opinion; after 5 minutes on the home's clock the home hands it on by itself, never
  while the group is paused, and at once when the group resumes. A person may answer it at any time.
  The secretary also reports each task it adds, in the same transaction.

  Scenario: An AI's decision goes to the secretary first and to the people after 5 minutes
    Given a board home with requirement REQ-1 in work
    When "ai-one" asks the decision D1 on task 1 for "Alex"
    Then the board home answers ok
    And D1 is "asked" and task 1 waits for "secretary"
    And the board home has queued "notice secretary decision_asked"
    When 4 minutes pass and the timers run
    Then D1 is "asked" and task 1 waits for "secretary"
    When 1 minute passes and the timers run
    Then D1 is "pending" and task 1 waits for "decision"
    And the board home has queued ""

  Scenario: No hand-on while the group is paused, and at once when it resumes
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    And "Alex" pauses the group
    When 10 minutes pass and the timers run
    Then D1 is "asked"
    When "Alex" resumes the group
    Then the board home answers ok
    And D1 is "pending"

  Scenario: The secretary settles a card within its owner's authority
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    When "secretary" settles D1 with option "B" saying "A badge is enough."
    Then the board home answers ok
    And D1 is decided "B" by "secretary" with the opinion "A badge is enough." settled
    And D1 is "decided" and task 1 waits for "nothing"
    And the board home has queued "decided ai-one"

  Scenario: Only the secretary settles or refers, and a settle names an option of the card
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    When "ai-two" settles D1 with option "A" saying "Header."
    Then the board home answers "forbidden"
    When "ai-two" refers D1 saying "Ask Alex."
    Then the board home answers "forbidden"
    When "secretary" settles D1 with option "C" saying "Neither."
    Then the board home answers "bad_request"
    And D1 is "asked" and task 1 waits for "secretary"

  Scenario: A member's own secretary cannot settle a card for the owner alone
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    And the secretary now belongs to "Bob"
    When "secretary" settles D1 with option "A" saying "Header."
    Then the board home answers "forbidden"
    And D1 is "asked"

  Scenario: The secretary refers a card to the people with its opinion
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    When "secretary" refers D1 saying "I would take B."
    Then the board home answers ok
    And D1 is "pending" and task 1 waits for "decision"
    And D1 has the opinion "I would take B." and recommends "A"

  Scenario: A person answers while the secretary has the card
    Given a board home with requirement REQ-1 in work
    And "ai-one" has asked the decision D1 on task 1 for "Alex"
    When "Alex" chooses option "A" on D1
    Then the board home answers ok
    And D1 is decided "A" by "Alex" with no opinion
    When "secretary" settles D1 with option "B" saying "Too late."
    Then the board home answers "conflict"

  Scenario: The secretary's own decision goes to the people at once
    Given a board home with requirement REQ-1 in work
    When "secretary" asks the decision D1 on task 1 for "Alex"
    Then the board home answers ok
    And D1 is "pending" and task 1 waits for "decision"
    And the board home has queued ""

  Scenario: The secretary adds a task and reports it in the same transaction
    Given a board home with requirement REQ-1 in work
    When the secretary adds task 3 to REQ-1 for "ai-three" with model "gpt-5.4-mini", check "read" and why "A page of text."
    Then the board home answers ok
    And task 3 has model "gpt-5.4-mini" and check "read"
    And the report of task 3 follows its task message, with model "gpt-5.4-mini" and why "A page of text."
    And the board home has queued "assign ai-three"
