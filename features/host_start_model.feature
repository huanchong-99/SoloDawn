Feature: Host model choice
  Scenario Outline: Server CLI choice reaches each process launch (A10.15 host)
    A changed choice closes the idle process at the member's next turn and
    resumes the session with it. For Qwen, resume retains the daemon's creation
    settings; changed model and level apply only to the next new session, not
    this resumed session.

    Given a model-choice host with fake OpenCode and Qwen Code
    When the model-choice host joins "<agent>" as "One" with model "provider/unlisted", effort "custom" and tier "standard"
    And model-choice member "One" starts a turn
    Then the model-choice process received model "provider/unlisted" and effort "custom"
    When the home publishes model "provider/next" and effort "next-effort" for model-choice member "One"
    Then the model-choice running process is unchanged
    When model-choice member "One" takes its next turn
    Then the model-choice process received model "provider/next" and effort "next-effort"
    And the model-choice session retained its CLI id
    Examples:
      | agent    |
      | opencode |
      | qwen     |

  Scenario Outline: Empty choices pass no server CLI configuration (A10.15 host)
    Given a model-choice host with fake OpenCode and Qwen Code
    When the model-choice host joins "<agent>" as "One" with model "", effort "" and tier "standard"
    And model-choice member "One" starts a turn
    Then the model-choice process received model "" and effort ""
    Examples:
      | agent    |
      | opencode |
      | qwen     |

  Scenario Outline: A refused server CLI choice crashes a task and keeps its session (A10.15 host)
    Given a model-choice host with fake OpenCode and Qwen Code
    When the model-choice host joins "<agent>" as "One" with model "provider/refused", effort "high" and tier "standard"
    And model-choice member "One" starts a task whose model is refused
    Then model-choice reports a crash and task fail with the original session id
    Examples:
      | agent    |
      | opencode |
      | qwen     |

  Scenario: Several members share a CLI account and leave individually (A10.15 host)
    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "claude" as "One" with model "opus", effort "high" and tier "strong"
    And the model-choice host joins "claude" as "Two" with model "haiku", effort "" and tier "light"
    Then both model-choice profiles are forwarded unchanged to the home
    And model-choice host.info lists both members under claude
    And model-choice leave without member is bad_request
    When model-choice leave selects "Two"
    Then only model-choice member "One" remains

  Scenario Outline: A changed choice applies at the member's next turn, by a resume in a new process (A10.15 host)
    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "<agent>" as "One" with model "unlisted", effort "custom" and tier "standard"
    And model-choice member "One" starts a turn
    Then the model-choice process received model "unlisted" and effort "custom"
    When the home publishes model "next-model" and effort "next-effort" for model-choice member "One"
    Then the model-choice running process is unchanged
    When model-choice member "One" takes its next turn
    Then the model-choice process received model "next-model" and effort "next-effort"
    And the model-choice session retained its CLI id
    Examples:
      | agent  |
      | claude |
      | codex  |

  Scenario Outline: Empty choices pass no model or effort (A10.15 host)
    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "<agent>" as "One" with model "", effort "" and tier "standard"
    And model-choice member "One" starts a turn
    Then the model-choice process received model "" and effort ""
    Examples:
      | agent  |
      | claude |
      | codex  |

  Scenario Outline: A refused model crashes a task without replacing its session (A10.15 host)
    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "<agent>" as "One" with model "refused", effort "high" and tier "standard"
    And model-choice member "One" starts a task whose model is refused
    Then model-choice reports a crash and task fail with the original session id
    Examples:
      | agent  |
      | claude |
      | codex  |

  Scenario Outline: A task's own model and effort start its task session only (rc.16)
    The task row wins over the member row in the task's session; a model of
    the task's own takes the CLI's default effort. The member's group session
    keeps the member's choice.

    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "<agent>" as "One" with model "opus", effort "high" and tier "standard"
    And model-choice member "One" starts a turn
    Then the model-choice process received model "opus" and effort "high"
    When the task of model-choice member "One" chooses model "<model>" and effort "<effort>"
    And model-choice member "One" starts a turn on its task
    Then the model-choice process received model "<started model>" and effort "<started effort>"
    Examples:
      | agent  | model  | effort | started model | started effort |
      | claude | sonnet | low    | sonnet        | low            |
      | claude | sonnet |        | sonnet        |                |
      | codex  |        | low    | opus          | low            |
      | codex  |        |        | opus          | high           |

  Scenario Outline: The secretary coordinates at the group's level and answers at its own (rc.16)
    Given a model-choice host with fake Claude Code and Codex
    When the model-choice host joins "<agent>" as secretary "Sec" with model "opus" and effort "high"
    And the model-choice group sets the secretary's effort "low"
    And model-choice secretary "Sec" takes a coordination turn
    Then the model-choice process received model "opus" and effort "low"
    When model-choice secretary "Sec" is spoken to in the main line
    Then the model-choice process received model "opus" and effort "high"
    And the model-choice session retained its CLI id
    Examples:
      | agent  |
      | claude |
      | codex  |
