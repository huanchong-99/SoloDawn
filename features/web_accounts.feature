@web
Feature: Browser end-to-end account flows

  Real browsers, real node binaries, and the real rendezvous binary driven against a local
  fake OAuth provider through the rc.16 account flows. The 10-minute login request timeout
  is covered by unit tests and is intentionally omitted here.

  Scenario: First sign-in with Google binds the account to the browser's person
    Given an accounts-enabled rendezvous with one node
    When a fresh browser signs in with Google, pairs with the node, and binds the account
    Then the browser enters the app as the Google account

  Scenario: First sign-in with GitHub binds the account to the browser's person
    Given an accounts-enabled rendezvous with one node
    When a fresh browser signs in with GitHub, pairs with the node, and binds the account
    Then the browser enters the app as the GitHub account

  Scenario: Adding a second browser confirms the matching number and shares groups
    Given an accounts-enabled rendezvous with one node and a signed-in browser with a group
    When a second browser signs in with the same account and the first browser picks the matching number
    Then the second browser is confirmed and both browsers show the same group

  Scenario: Picking a wrong number refuses the new browser without adding it
    Given an accounts-enabled rendezvous with one node and a signed-in browser
    When a second browser signs in and the first browser picks a wrong number
    Then the second browser is told the login was refused and is not added

  Scenario: Picking Not me refuses the new browser without adding it
    Given an accounts-enabled rendezvous with one node and a signed-in browser
    When a second browser signs in and the first browser chooses Not me
    Then the second browser is told the login was refused and is not added

  Scenario: Removing a device stops that browser and the last device cannot be removed
    Given an accounts-enabled rendezvous with one node and two signed-in browsers
    When the first browser removes the second browser in My devices
    Then the removed browser is forgotten and reloads
    And once only one device remains its remove button is disabled

  Scenario: Signing out of the account only keeps the browser paired
    Given an accounts-enabled rendezvous with one node and a signed-in browser with a group
    When the browser logs out of the account only
    Then it returns to the login screen and signing back in enters straight into the group

  Scenario: Logging out and removing this device revokes the browser key
    Given an accounts-enabled rendezvous with one node and two signed-in browsers
    When the second browser chooses log out and remove this device
    Then the second browser is forgotten and signing back in requires confirmation again

  Scenario: Recovery by starting over cuts off old devices and connects a new computer
    Given an accounts-enabled rendezvous with two nodes and a bound browser on the first node
    When a second browser signs in and chooses Start over in recovery
    Then it pairs with the second node and binds the account to the new person

  Scenario: Storage loss recovers via pair-browser and reports groups and AIs are here
    Given an accounts-enabled rendezvous with one node and two signed-in browsers with a group
    When the second browser loses its local storage and recovers with solodawn pair-browser
    Then it shows that groups and AIs are here and enters the group

  Scenario: Reloading during login confirmation adopts the person by account
    Given an accounts-enabled rendezvous with one node and a signed-in browser with a group
    When a second browser signs in, reloads while waiting, and the first browser confirms it
    Then the second browser adopts the person by account and sees the group

  Scenario: Accounts off answers 404 on auth providers and preserves pairing
    Given a rendezvous started without oauth and one node
    When a fresh browser checks auth providers and opens the app
    Then auth providers answers 404 and pairing works without login

  Scenario: Already-paired browser binds its existing person to a fresh account on first sign-in
    Given a browser already paired with a node before signing in
    When that browser signs in to a fresh account on an accounts-enabled rendezvous
    Then it sees the bind card and confirming binds its existing devices and groups to the account

  Scenario: Already-paired browser signing into a bound account sees conflict and rebinds
    Given an accounts-enabled rendezvous with a bound account and another already-paired browser
    When the second already-paired browser signs into the bound account
    Then it sees the conflict card with both device sets and can rebind to replace the old devices
