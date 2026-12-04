@web
Feature: Browser end-to-end account invitations and avatars
  Tests invitation by account (lookup by GitHub login, receive, accept, withdraw, ignore) and
  member row avatars and account marks against the real rendezvous binary, real nodes, and a
  local fake OAuth provider.

  Scenario: Admin invites a person by GitHub login, invitee accepts, and member rows show avatar and account mark
    Given an accounts-enabled rendezvous with two nodes and two signed-in people
    When the admin looks up the second person by GitHub login and sends an invitation
    Then the invited browser shows the received invitation
    When the invited person accepts the invitation
    Then the invited person joins the group and member rows show their avatar and account mark

  Scenario: Withdrawing an invitation ends the invitee accept wait with the unavailable state within 30 s
    Given an accounts-enabled rendezvous with two nodes and an invitation sent by account
    When the admin withdraws the invitation and the invitee attempts to join
    Then the wait ends within 30 s with the unavailable message

  Scenario: Ignoring a received invitation keeps it ignored after a reload
    Given an accounts-enabled rendezvous with two nodes and an invitation sent by account
    When the invitee ignores the invitation and reloads the page
    Then the invitation stays hidden after reload
