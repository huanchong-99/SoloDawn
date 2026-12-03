Feature: SQLite account database of a rendezvous
  Scenario: A revoked device stops naming its person in the account database
    Given an account bound to a person whose copied log holds two valid devices that have both connected
    When the copy is extended by a revoke of the second device with only the first still valid
    Then the copy holds the two adds and then the revoke
    And the first device still names that person and the second names nobody
    And only the first device keeps its last connection time

  Scenario: Linking takes a GitHub sign-in out of an account bound to nobody
    Given an account signed in with Google and another signed in with GitHub only, each with a session
    When the GitHub sign-in is linked to the Google account
    Then the Google account lists its Google and its GitHub logins in that order
    And the GitHub-only account and its session are gone
