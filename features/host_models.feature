Feature: Host model discovery
  Scenario: OpenCode lists provider/model ids and variants while Qwen lists nothing (A10.13 host)
    Given a model-discovery host with scripted OpenCode and Qwen Code
    When the model-discovery host receives host.info
    Then the model-discovery host lists OpenCode variants and tiers and no Qwen models
    When the OpenCode listing has an unknown shape
    And the model-discovery host receives host.info with refresh
    Then both model lists are empty

  Scenario: Discovery preserves the CLI listing and applies word-based tier suggestions (A10.13 host)
    Given a model-discovery host with scripted Claude Code and Codex
    When the model-discovery host receives host.info
    Then the model-discovery host lists the scripted ids, names, efforts, fast flags and tiers
    When the scripted codex model listing fails
    And the model-discovery host receives host.info with refresh
    Then the codex models are empty and the other host.info fields are unchanged

  Scenario: Unknown listing shapes give an empty list (A10.13 host)
    Given a model-discovery host with scripted Claude Code and Codex
    When both model listings have an unknown shape
    And the model-discovery host receives host.info
    Then both model lists are empty

  Scenario: A refresh skips the shared 60 second detection and model cache (A10.14 host)
    Given a model-discovery host with scripted Claude Code and Codex
    And the model-discovery host receives host.info
    When the scripted claude list gains a model
    And 59 seconds pass for model discovery
    And the model-discovery host receives host.info
    Then the model-discovery host answers its old list
    When the model-discovery host receives host.info with refresh
    Then the model-discovery host answers the new list

  Scenario: Detection and model listings expire together after 60 seconds (A10.14 host)
    Given a model-discovery host with scripted Claude Code and Codex
    And the model-discovery host receives host.info
    When the scripted claude list gains a model
    And 60 seconds pass for model discovery
    And the model-discovery host receives host.info
    Then the model-discovery host answers its old list
    When the model-discovery host has probed again
    And the model-discovery host receives host.info
    Then the model-discovery host answers the new list

  Scenario: The first member status after each hello carries what the CLI lists, cut to its bounds (rc.16)
    Given a model-discovery host with scripted Claude Code and Codex
    And the scripted claude list has 30 models, the first with an id of 101 characters and the second with 10 levels and a name of 120 characters
    And the model-discovery host receives host.info
    And the model-discovery host has a claude member "One"
    When the model-discovery host says hello to the member's home
    Then the member status offers 24 models: "long-name" with 8 levels and a name of 100 characters, then "model-0" to "model-22"
    When the model-discovery host says hello to the member's home again
    Then the member status offers 24 models: "long-name" with 8 levels and a name of 100 characters, then "model-0" to "model-22"

  Scenario: An AI that joins a group reports what its CLI lists before it has worked
    Given a model-discovery host with scripted Claude Code and Codex
    And the scripted claude list has 30 models, the first with an id of 101 characters and the second with 10 levels and a name of 120 characters
    And the model-discovery host receives host.info
    When the model-discovery host joins claude as "One" to a group
    Then the member status offers 24 models: "long-name" with 8 levels and a name of 100 characters, then "model-0" to "model-22"
