Feature: DSH fifth built-in driver

  Scenario: A DSH member finishes a task of its group
    Given a group with the DSH member "Worker"
    When "Worker" is given a task, writes "page.html" and submits the task
    Then the task is done, "page.html" is in the workspace of "Worker" and nobody was asked for permission

  Scenario: What a DSH member says and does reaches the home of its group as steps
    Given a group with the DSH member "Worker"
    And "rules.md" in the workspace of "Worker" says "Split evenly."
    When "Worker" is given a task, says "I change the rule.", runs "go test ./..." without success, changes "rules.md" to "Each pays their own." and submits the task
    Then the home has these steps of the task of "Worker":
      | k   | act  | text               | ok    | more                                                     |
      | say |      | I change the rule. |       |                                                          |
      | act | run  | go test ./...      | false | FAIL\n[exit code: 1]                                     |
      | doc |      | rules.md           |       | Split evenly.                                            |
      | act | edit | rules.md           | true  | @@ -1,1 +1,1 @@\n-Split evenly.\n+Each pays their own.\n |
      | doc |      | rules.md           |       | Each pays their own.                                     |
      | end |      | completed          |       |                                                          |

  Scenario: A DSH member that submits a task is no longer limited by an earlier failed sign-in
    Given a group with the DSH member "Worker"
    And "Worker" is "limited" because DSH had no API key
    When "Worker" is given a task, submits it and is closed before its turn ends
    Then the task is done and "Worker" is "dormant"

  Scenario: A read-only DSH member that asks for more is refused without a card
    Given a group with the DSH member "Worker"
    And the group runs its sessions read only
    When "Worker" is given a task and asks to run a command outside its sandbox
    Then DSH is told no, "Worker" goes on and nobody was asked for permission

  Scenario: DSH is discovered automatically with its version, capabilities and models
    Given a fake DSH binary on PATH advertising its models
    When the host probes its agents
    Then DSH is discovered with version "0.2.2-rc.5", api_key only, takeover none, and 2 models

  Scenario: A DSH that is signed in with an account needs no API key
    Given a fake DSH binary on PATH with an account sign-in and no API key
    When the host probes its agents
    Then DSH offers "deepseek-account/deepseek-flash" and is reported as usable

  Scenario: A DSH without a sign-in and without an API key is known before its first turn
    Given a fake DSH binary on PATH without a sign-in and without an API key
    When the host probes its agents
    Then DSH offers no model and is reported as not usable

  Scenario: A DSH session with a chosen model and no sign-in left blames the sign-in
    Given a fake DSH session that has lost its sign-in and its API key
    When a turn runs with the model "deepseek-official/deepseek-flash"
    Then the turn is refused as a sign-in problem

  Scenario: A DSH session whose model is left to DSH does not stay on an earlier choice
    Given a fake DSH session that worked with "DeepSeek-V4-Pro"
    When the session goes on with the model left to DSH
    Then the turn runs with the first model that DSH lists

  Scenario: Two DSH members in one group run with different models and preserve Chinese text
    Given a fake DSH binary on PATH for two members in one group
    When the two DSH members run turns with different models and Chinese text
    Then both DSH turns complete with their own model, thinking level and intact UTF-8 text

  Scenario: A DSH session resumes the same conversation by session id
    Given a fake DSH binary on PATH for a first start and a resume
    When the DSH session runs a turn, closes, and starts again
    Then the second start resumes the same DSH session id and completes

  Scenario: A running DSH turn can be cancelled and stays usable
    Given a fake DSH binary on PATH that accepts cancellation
    When a DSH turn is interrupted
    Then the DSH turn ends with status "interrupted"

  Scenario: A DSH permission request reaches the host and the answer reaches DSH
    Given a fake DSH binary on PATH that asks permission for a bash command
    When the DSH turn triggers a permission request and the host allows it
    Then the host received the command to decide on and the DSH turn completes

  Scenario: DSH can run as the group secretary
    Given a fake DSH binary on PATH expecting secretary instructions
    When a DSH secretary session runs its first turn
    Then the DSH secretary receives the secretary instructions and completes
