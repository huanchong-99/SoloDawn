Feature: What an AI says and does reaches its group's home as steps

  Background:
    Given an AI works in its folder and its home takes live work

  Scenario: Words and actions become steps, and the end names the message its turn gave
    When the home gives the working AI a message
    And the AI says "I change the rule.", edits "bill.ts" and runs "go test ./..." without success
    And the turn of the AI ends "completed"
    Then the home has these steps of the AI, each later than the one before:
      | k   | act  | text               | more                       |
      | msg |      |                    |                            |
      | say |      | I change the rule. |                            |
      | act | edit | bill.ts            | @@ -1 +1 @@\n-even\n+own\n |
      | act | run  | go test ./...      | FAIL\n                     |
      | end |      | completed          |                            |
    And the last step names that message and counts 1 edit

  Scenario: The first change of a document gives the text before it and the text after it
    When the AI changes its document "rules.md" from "Split evenly." to "Each pays their own."
    Then the home has these steps of the AI, each later than the one before:
      | k   | act  | text     | more                                                 |
      | doc |      | rules.md | Split evenly.                                        |
      | act | edit | rules.md | @@ -1 +1 @@\n-Split evenly.\n+Each pays their own.\n |
      | doc |      | rules.md | Each pays their own.                                 |

  Scenario: A command writes a document, changes one and moves one
    Given the AI works on a task, and its folder holds the documents "draft.md" and "rules.md"
    When a command of the AI writes "new.md", changes "rules.md" and moves "draft.md" to "plan.md"
    And the turn of the task ends
    Then the home has these steps of the AI, each later than the one before:
      | k   | act | text      | more                |
      | doc |     | rules.md  |                     |
      | act | run | make docs |                     |
      | doc |     | new.md    | Written.            |
      | doc |     | plan.md   | draft.md as it was. |
      | doc |     | rules.md  | Changed.            |
      | end |     | completed |                     |
    And the last step counts 3 edits

  Scenario: Of many documents that one command checked out, only the ones the home knows are sent
    Given the AI works on a task, and its folder holds the documents "draft.md" and "rules.md"
    When the AI changes its document "rules.md" from "rules.md as it was." to "Each pays their own."
    And a command of the AI checks out "rules.md" and 8 documents more
    And the turn of the task ends
    Then the home has these steps of the AI, each later than the one before:
      | k   | act  | text         | more                                                       |
      | doc |      | rules.md     | rules.md as it was.                                        |
      | act | edit | rules.md     | @@ -1 +1 @@\n-rules.md as it was.\n+Each pays their own.\n |
      | doc |      | rules.md     | Each pays their own.                                       |
      | act | run  | git checkout |                                                            |
      | doc |      | rules.md     | Checked out.                                               |
      | end |      | completed    |                                                            |
    And the last step counts 2 edits

  Scenario: A secret stays on the computer of the AI
    When the AI runs a command that prints an access key, and changes the file ".env"
    Then the home has these steps of the AI, each later than the one before:
      | k   | act  | text     | more              |
      | act | run  | show-key | key: [redacted]\n |
      | act | edit | .env     |                   |

  Scenario: Of a long output its end is kept, and less of it when the command worked
    When the AI runs a command with 5000 lines of output, once with success and once without
    Then the outputs the home has are the last 1024 and the last 4096 bytes

  Scenario: Steps without an answer go again when the home is back
    Given the connection breaks while the home takes the next steps
    When the AI says "I am still here."
    And the home of the AI is connected again
    Then the home has the step "I am still here." once from each connection, as the same step

  Scenario: A home that refuses live work is left alone until it connects again
    Given the home of the AI refuses live work
    When the AI says "One."
    And the AI says "Two."
    Then the home was asked once
    When the home of the AI is connected again
    And the AI says "Three."
    Then the home that is back has only "Three."
