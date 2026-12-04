Feature: Host profile turns and escalation
  Scenario: The secretary sees the assignment roster and rules (A10.9 host)
    Given the host has the secretary's synced AI profiles
    When the secretary takes its next turn
    Then the turn begins with:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Claude Code" · claude on node · /home/dev/website · strong · offline · window 40% used, resets in 3 h · Go backend
      - "Codex" · codex on node · /home/dev/website-review · light · limited · window 100% used · docs
      - "Secretary" · claude on node · /home/dev/website · standard · working on T-12
      == 1 of 1 · confirmed · instruction
      """
    And the secretary instructions contain the assignment rules
    And list_members still returns:
      """
      {"members":[
        {"name":"Claude Code","kind":"ai","state":"offline","host":"node","workspace":"/home/dev/website","account":"personal","usage":{"window_pct":40,"window_resets":1763609000000}},
        {"name":"Codex","kind":"ai","state":"limited","host":"node","workspace":"/home/dev/website-review","account":"personal","usage":{"window_pct":100}},
        {"name":"Secretary","kind":"ai","state":"working","host":"node","workspace":"/home/dev/website","account":"personal","task":"T-12","usage":{}},
        {"name":"owner","kind":"human"}
      ]}
      """

  Scenario: Repeated failed reviews tell the assignee whom to ask (A10.10 host)
    Given the host has a standard assignee and an offline strong secretary
    When the host composes a turn after the 1st failed review
    Then the turn has no escalation line
    When the host composes a turn after the 2nd failed review
    Then the turn ends with the escalation line:
      """
      This is failure 2 in a row of the same kind (review). Before you submit again, call ask to one of: "Secretary" (strong). Then continue with the answer.
      """
    When the host composes a turn after the 3rd failed review
    Then the turn ends with the escalation line:
      """
      This is failure 3 in a row of the same kind (review). Before you submit again, call ask to one of: "Secretary" (strong). Then continue with the answer.
      """
    And the task instructions say to ask before submitting

  Scenario: An unanswered escalation blocks submission before the report reaches the home (A10.10 host)
    Given a task session whose task asks its assignee to ask a stronger AI first
    When the assignee submits the task before the answer
    Then the submission returns conflict naming the offline strong secretary and no report was posted
    When the host receives the task row with the escalation answered and the assignee retries
    Then the retried submission posts its summary as the report in the task's thread

  Scenario: The secretary's roster lists what each working AI's CLI offers (rc.16)
    Given the host has the secretary's synced AI profiles
    And "Codex" lists the models "gpt-5.4" with levels "low, medium, high" and "gpt-5.4-mini" without levels
    And the secretary's own CLI lists models too
    When the secretary takes its next turn
    Then the turn begins with:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Claude Code" · claude on node · /home/dev/website · strong · offline · window 40% used, resets in 3 h · Go backend
      - "Codex" · codex on node · /home/dev/website-review · light · limited · window 100% used · docs
        models: gpt-5.4 (low, medium, high) · gpt-5.4-mini
      - "Secretary" · claude on node · /home/dev/website · standard · working on T-12
      == 1 of 1 · confirmed · instruction
      """

  Scenario Outline: A review turn names the review method the task chose (rc.16)
    Given the host has the secretary's synced AI profiles
    When "Codex" reviews task 12 whose check is "<check>"
    Then the review turn has after "Pass score: 90" the line "<line>"
    Examples:
      | check   | line                                                                                    |
      | read    | Review method: read the code. Do not run it, and ask no person.                         |
      | test    | Review method: run the project's tests, and read what they do not cover.                |
      | browser | Review method: try it in a browser, as the requester agreed when confirming the brief.  |

  Scenario: A review turn of a task without check names no method (rc.16)
    Given the host has the secretary's synced AI profiles
    When "Codex" reviews task 12 whose check is ""
    Then the review turn names no review method

  Scenario: The secretary has an AI's decision first (rc.16)
    Given the host has the secretary's synced AI profiles
    When the secretary is given the decision_asked notice of the card "Codex" asked on task 12, recommending "A"
    Then the turn ends with:
      """
      == 1 of 1 · notice · information
      Notice (decision_asked) on task T-12 "Node: report connection path changes"
      -- from "Codex" (AI) in T-12 · information
      Decision (id Zk3m8vN2pQ5rT7wX9yB1cA): Where should the path appear?
      - A (Header): Always visible.
      - B (Only on the indicator): Quiet; easy to miss.
      Its author recommends A.
      You have this question first: no person is asked yet. Answer with answer_decision, decision "Zk3m8vN2pQ5rT7wX9yB1cA": with choice to settle it yourself, without choice to hand it to the people with your opinion, which then says the option you would take. After 5 minutes it goes to them as it is.
      """
