Feature: The design meeting in the home

  Scenario: The offer opens a requirement and waits for the requester (A12.16)
    Given a board home
    When the secretary posts a meeting card "Show the connection path" with topic "Where the path is read" and attendees "ai-one, ai-two"
    Then the board home answers ok
    And the board home holds requirement REQ-1 "Show the connection path" at stage "offered" with requester Alex, cap 200 and the card in its cards
    And the meeting card is "pending" in the main line and mentions Alex
    And the board home has queued no item

  Scenario: Who may offer, and with whom (A12.17)
    Given a board home
    Then a meeting card posted by "ai-one" is refused with "forbidden"
    And a meeting card with no attendee is refused with "bad_request"
    And a meeting card with 5 attendees is refused with "bad_request"
    And a meeting card that names the secretary as an attendee is refused with "bad_request"
    And a meeting card that names "ai-one" twice is refused with "bad_request"
    When the secretary posts a meeting card "Show the connection path" with topic "t" and attendees "ai-one, ai-two"
    Then a second meeting card for REQ-1 is refused with "conflict"
    And a meeting card for a requirement that does not exist is refused with "not_found"

  Scenario: The requester starts with other attendees and the turns go in order (A12.18)
    Given a board home with a pending meeting card for REQ-1 that proposes "ai-one, ai-two"
    When Alex starts the meeting with "ai-two, ai-three"
    Then the card is "started" by Alex with attendees "ai-two, ai-three"
    And REQ-1 is at stage "meeting", round 1, and it is the turn of "ai-two"
    And the board home has queued "meet ai-two"
    When "ai-two" passes with ready false
    Then it is the turn of "ai-three" and the board home has queued "meet ai-three"
    When "ai-three" passes with ready true
    Then it is the turn of the secretary and the board home has queued "meet secretary"
    When the secretary passes with ready true
    Then REQ-1 is in round 2, it is the turn of "ai-two" and nobody is ready
    And the board home has queued "meet ai-two"

  Scenario: The meeting ends when everyone is ready in one round (A12.19)
    Given a meeting of REQ-1 in round 2 with attendees "ai-one, ai-two"
    When "ai-one" passes with ready true
    And "ai-two" passes with ready true
    And the secretary passes with ready true
    Then the card is "ended" with end "ready" and rounds 2
    And REQ-1 has no meeting and is at stage "planning"
    And the board home has queued "notice secretary meeting_ended"

  Scenario: The meeting ends after its third round, whoever is ready (A12.20)
    Given a meeting of REQ-1 in round 3 with attendees "ai-one, ai-two"
    When "ai-one" passes with ready false
    And "ai-two" passes with ready true
    And the secretary passes with ready true
    Then the card is "ended" with end "rounds" and rounds 3
    And the board home has queued "notice secretary meeting_ended"

  Scenario: Skip, stop, and who may (A12.21)
    Given a board home with a pending meeting card for REQ-1 that proposes "ai-one, ai-two"
    Then a start by "ai-one" is refused with "forbidden"
    And a start by Bob is refused with "forbidden"
    And a start with "ai-one, ai-one" is refused with "bad_request"
    And a stop is refused with "conflict"
    When Alex skips the meeting
    Then the card is "skipped" by Alex, REQ-1 is at stage "planning" and the board home has queued "confirmed secretary"
    And a start is refused with "conflict"
    Given a meeting of REQ-2 in round 1 with attendees "ai-one, ai-two"
    When Alex stops the meeting
    Then the card of REQ-2 is "ended" with end "stopped" and rounds 1
    And the board home has queued "notice secretary meeting_ended"

  Scenario: An attendee that is offline, limited or silent for 15 minutes is passed over (A12.22)
    Given a meeting of REQ-1 in round 1 with attendees "ai-one, ai-two" in which "ai-two" is offline
    When "ai-one" passes with ready true
    Then it is the turn of the secretary, "ai-two" is not ready, and the board home has queued "meet secretary"
    Given a meeting of REQ-2 in round 1 with attendees "ai-one, ai-three" in which "ai-one" is limited
    When Alex starts nothing and the timers run
    Then it is the turn of "ai-three" in REQ-2
    Given a meeting of REQ-3 in round 1 with attendees "ai-two, ai-three"
    When 14 minutes pass and the timers run
    Then it is the turn of "ai-two" in REQ-3
    When 1 more minute passes and the timers run
    Then it is the turn of "ai-three" in REQ-3, "ai-two" is not ready, and the board home has queued "meet ai-three"
    And with the group paused 15 more minutes change nothing

  Scenario: A pass out of turn is refused (A12.23)
    Given a meeting of REQ-1 in round 1 with attendees "ai-one, ai-two"
    Then a pass by "ai-two" is refused with "conflict"
    And a pass by "ai-three" is refused with "conflict"
    And a pass by Alex is refused with "forbidden"
    And a pass for a requirement without a meeting is refused with "conflict"

  Scenario: A person's entry during a meeting empties who was ready (A12.24)
    Given a meeting of REQ-1 in round 1 with attendees "ai-one, ai-two" in which "ai-one" has passed ready
    When a result holds a board entry of REQ-1 whose version Alex wrote
    Then nobody is ready in the meeting of REQ-1
    When a result holds a board entry of REQ-1 whose version "ai-two" wrote
    Then nobody was removed from ready by it

  Scenario: A colleague's AI attends once its owner has confirmed (A12.25)
    Given a board home in which "ai-two" belongs to Bob on a personal account
    And a pending meeting card for REQ-1 that proposes "ai-one, ai-two"
    When Alex starts the meeting
    Then the board home holds a pending confirm card "direct" for "ai-two" to Bob whose request is the meeting card
    And the board home has queued "meet ai-one"
    When "ai-one" passes with ready true
    Then it is the turn of the secretary and "ai-two" is not ready
    When Bob confirms the card
    Then the board home has queued no item
    When the secretary passes with ready false
    And "ai-one" passes with ready true
    Then it is the turn of "ai-two" and the board home has queued "meet ai-two"
    When the meeting ends and the timers run
    Then no confirm card of that meeting is pending

  Scenario: Secretary starts a meeting directly with start true
    Given a board home
    When the secretary posts a direct-start meeting card "Show the connection path" with topic "Where the path is read" and attendees "ai-one, ai-two"
    Then the board home answers ok
    And the card is "started" by secretary with attendees "ai-one, ai-two"
    And REQ-1 is at stage "meeting", round 1, and it is the turn of "ai-one"
    And the board home has queued "meet ai-one"
    When "ai-one" passes with ready true
    And "ai-two" passes with ready true
    And the secretary passes with ready true
    Then the card is "ended" with end "ready" and rounds 1 without an act
    And REQ-1 has no meeting and is at stage "planning"
