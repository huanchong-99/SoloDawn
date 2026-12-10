Feature: Deleting a group (R-15)
  The owner of a group deletes it with one command, also while an AI works.
  Everything of the group goes, the files in the AIs' folders stay as they
  are and the folders are free for another group at once, a computer that was
  away cleans up by itself when it connects again, and only a person who was
  in the group is told that it was deleted (contracts/commands.md 1.1).

  Scenario: The owner deletes a group while an AI works, and it is gone for every member
    Given P has the group "Delta" on P1 with Q as a member
    And P-work on P2 is in "Delta" with a folder that holds files
    And P-work is working on a turn that does not end
    When P deletes the group "Delta"
    Then the group "Delta" is gone from the lists of P and Q
    And P2 holds no home of "Delta" and has no open AI

  Scenario: The folder of the AI of a deleted group is free for another group at once, and no file in it changed
    Given P has the group "Delta" on P1 with Q as a member
    And P-work on P2 is in "Delta" with a folder that holds files
    And P-work is working on a turn that does not end
    And P has the group "Echo" on P1
    Then P-work cannot join "Echo" with that folder: it is refused with "conflict"
    When P deletes the group "Delta"
    And P2 holds no home of "Delta" and has no open AI
    Then P-work joins "Echo" with that folder
    And the folder holds exactly the files and times it held before the deletion

  Scenario: A computer that was offline cleans up by itself when it connects again
    Given P has the group "Delta" on P1 with Q as a member
    And P-work on P2 is in "Delta" with a folder that holds files
    And P has the group "Echo" on P1
    And P2 is stopped
    When P deletes the group "Delta"
    And P2 is started again
    Then P2 holds no home of "Delta" and has no open AI
    And P-work joins "Echo" with that folder
    And the folder holds exactly the files and times it held before the deletion

  Scenario: A computer of another person that was offline cleans up by itself when it connects again
    Given P has the group "Delta" on P1 with Q as a member
    And Q-team on Q1 is in "Delta" with a folder that holds files
    And Q1 is stopped
    When P deletes the group "Delta"
    And Q1 is started again
    Then Q1 holds no home of "Delta" and has no open AI
    And the folder holds exactly the files and times it held before the deletion

  Scenario Outline: Someone who is not the owner is refused
    Given P has the group "Delta" on P1 with Q as <role>
    When Q deletes the group "Delta"
    Then the delete is answered "forbidden"
    And the group "Delta" still answers a sync of P and of Q

    Examples:
      | role     |
      | a member |
      | an admin |

  Scenario: A former member who is in no other group is told when it connects again
    Given P has the group "Delta" on P1 with Q as a member
    When P deletes the group "Delta"
    And Q's browser connects to P1 again
    Then its welcome lists no group and names "Delta" as deleted

  Scenario: A former member is told that the group was deleted, a stranger that it does not exist
    Given P has the group "Delta" on P1 with Q as a member
    And P has the group "Echo" on P1 with Q and R as members
    When P deletes the group "Delta"
    Then Q, who was in "Delta", is answered "deleted" to a sync and a command for it
    And R, who never was, is answered "not_found" to a sync for it

  # Pending: the home answers this stranger's command unknown_device, not not_found (issues.md, 2026-12-11).
  @pending
  Scenario: A command of a stranger for a deleted group is answered not_found
    Given P has the group "Delta" on P1 with Q as a member
    And P has the group "Echo" on P1 with Q and R as members
    When P deletes the group "Delta"
    Then R, who never was, is answered "not_found" to a command for it
