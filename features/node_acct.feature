Feature: Node account frames
  On a rendezvous that says acct the node names its owner, sends its owner's
  device log and each new entry of it, and applies the service's devlog
  frames only to a log it keeps, sending none of their entries back to it
  (contracts/rendezvous.md 2.4, contracts/account.md section 5).

  Scenario: The node names its owner, then sends its owner's whole log and each new entry
    Given a node paired by its owner over a rendezvous that says acct
    Then the node sends that rendezvous acct naming its owner and then its owner's whole log
    When the owner's browser adds a tablet to the owner's log over its ctl connection
    Then the node sends that rendezvous a devlog holding just the tablet's entry

  Scenario: The node applies only a valid append to its owner's log from the service
    Given a node paired by its owner over a rendezvous that says acct
    When that rendezvous sends the node a devlog of another person, an append signed by no device of the owner, and a valid append of a tablet
    Then the node keeps 3 entries of its owner's log and no log of the other person
    When the owner's browser adds a phone to the owner's log over its ctl connection
    Then the next devlog the node sends that rendezvous after the owner's whole log holds just the phone's entry, so the tablet's entry did not go back
