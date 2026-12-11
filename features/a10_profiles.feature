Feature: AI profiles, assignment by skills and escalation to a stronger AI
  Working AIs S (strong), M (standard) and L (light) of one owner, and the
  secretary C (standard unless a scenario says otherwise).

  Scenario: The profile of a member (A10.8)
    Given the profiles cast
    When a new AI member "N" joins
    Then the member row of "N" has tier "standard" and skills ""
    When the owner sends member set for "N" with tier "strong" and skills "Go backend"
    Then the member row of "N" has tier "strong" and skills "Go backend"
    And member set for "N" with tier "light" is "forbidden" from its host, another person and an admin who is not its owner
    And member set for "N" is "bad_request" with tier "expert", with skills of 201 code points and with skills holding a line break
    And in the owner's browser the AI member panel of "N" shows tier "strong" and skills "Go backend"
    When the owner sets tier "light" and skills "docs" for "N" in the browser
    Then the member row of "N" has tier "light" and skills "docs"
    And no other person's browser offers the editor of "N"

  Scenario: The secretary's member list and rules (A10.9)
    Given the profiles cast
    And the owner sends member set for "S" with tier "strong" and skills "Go backend"
    And the owner sends member set for "L" with tier "light" and skills "docs"
    And L is limited and the host of S is offline
    When C takes its next turn
    Then the turn lists every AI member with its folder, tier, state and skills as in section 3 of the profiles contract
    And the turn lists L as "limited" and S as "offline"
    And C's instructions hold the rules of assignment
    And list_members answers as in step 1, with each AI's folder

  Scenario: Discovering models (A10.13)
    Given a host with fake CLIs "claude,codex,opencode,qwen", with two models except none for qwen
    And the first listed models of fake claude and codex are scripted with fast
    When the profiles host reads its agents
    Then host.info lists under each agent but qwen its two models with id, name, levels and fast as scripted
    And each listed model has the tier of the table for its id's words, else "standard"
    And the models of qwen are []
    When the listing of the fake codex fails
    And the host reads its agents with refresh
    Then the models of codex are [] and host.info is otherwise as before
    And the suggested tier of "gemini-3-pro" is "standard" and of "gpt-6-mini" is "light"
    And the claude entry "default" has the tier of its resolvedModel
    And the browser's dialog for adding an AI offers the listed models and their levels
    And for an agent with no models the dialog offers two text fields

  @pending @live
  Scenario: Discovering models with each real CLI (A10.13)
    Given a host with each real CLI signed in
    When the host reads its agents
    Then the models of each agent are what the CLI's own picker shows

  Scenario: Refreshing models (A10.14)
    Given a host with the fake CLI "claude" scripted to list two models
    And the profiles host reads its agents
    When the fake claude's list gains a model
    And the host reads its agents within 60 seconds
    Then host.info answers the old list
    When the host reads its agents with refresh
    Then host.info answers the new list and a push carries it
    And the refresh button on the browser's AI member panel shows the new model without a restart of the node

  Scenario: Choosing a model (A10.15)
    Given the profiles cast
    When host.join adds the agent "claude" as "Opus" with model "opus", effort "high" and tier "strong"
    And host.join adds the agent "claude" as "Haiku" with model "haiku", effort "" and tier "light"
    Then the member rows of "Opus" and "Haiku" have the model, effort and tier they joined with
    And host.info lists both members under the agent "claude"
    And host.leave for the agent "claude" without member is "bad_request"
    And host.leave for the agent "claude" with member "Haiku" removes only "Haiku"
    And each member's sessions start the fake CLI with its own model and effort as in section 10.4
    And a member with model "" and effort "" passes neither
    When the owner sends member set for "Opus" with model "sonnet"
    Then the next turn of "Opus" resumes its session in a new process with model "sonnet"
    When the fake claude exits and the fake codex answers thread/start with an error on a refused model
    Then each emits turn_interrupted with "crash", a task session ends in task fail, no session_replaced is sent and the session keeps its id

  @pending @live
  Scenario: Choosing a model with each real CLI (A10.15)
    Given a host with each real CLI signed in
    When host.join adds each agent with a model from its list
    Then the model each CLI reports is the one chosen

  Scenario: The owner's edit stays (A10.16)
    Given the profiles cast with a member "Opus" whose model "opus" is suggested "strong"
    When the owner sends member set for "Opus" with tier "light" and skills "docs"
    And a refresh suggests "standard" for "opus"
    And a refresh lists no "opus"
    And a refresh lists no models
    And the node restarts
    Then the profile of "Opus" is unchanged byte for byte since the member set
    And the browser's AI member panel of "Opus" shows tier "light", "not listed" for its model and no suggestion
