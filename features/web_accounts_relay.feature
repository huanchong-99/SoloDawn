@web
Feature: Browser end-to-end relay terminal switch

  Verifies the rendezvous --relay-terminal switch over a forced TURN relay path.

  Scenario: Relay terminal is refused without the flag and allowed with --relay-terminal
    Given a node with a fake AI member over a forced TURN relay path
    When the rendezvous runs without --relay-terminal
    Then opening the AI terminal over relay is refused
    When the rendezvous runs with --relay-terminal
    Then opening the AI terminal over relay is allowed
