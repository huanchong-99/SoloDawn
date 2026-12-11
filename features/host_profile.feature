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
