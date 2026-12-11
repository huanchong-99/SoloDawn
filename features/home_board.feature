Feature: The written entries of the group board in the home
  Members write claims, agreements, blocked entries, questions and decisions
  into the section of a requirement. The home checks the form of an entry,
  keeps every version of it, lets a claim wait behind the holder of its part,
  takes the word of a person on an entry, and wakes an AI in six cases that it
  judges without reading a text.

  Scenario: An entry keeps every version with its text, its writer and its time (A12.4)
    Given a board home with requirement REQ-1 in work
    When "ai-one" writes the claim E1 on "internal/conn/switch.go" for task 1 with the text "Emit a path event"
    Then the board home answers ok
    And E1 is "open"
    When 2 minutes pass and the timers run
    And "ai-one" changes the text of E1 to "Emit a path event on every switch"
    And 3 minutes pass and the timers run
    And "Alex" changes the text of E1 to "Emit a path event, also back to direct"
    Then the board home answers ok
    And E1 stands at version 3, written by "Alex"
    And the versions of E1 are:
      | version | text                                   | by     | minutes later |
      | 1       | Emit a path event                      | ai-one | 0             |
      | 2       | Emit a path event on every switch      | ai-one | 2             |
      | 3       | Emit a path event, also back to direct | Alex   | 5             |

  Scenario Outline: The home checks the form of an entry (A12.5)
    Given a board home with requirement REQ-1 in work
    When "ai-one" puts <entry> on the board
    Then the board home answers "<answer>"
    And the refusal of the board home says "<sentence>"

    Examples:
      | entry                        | answer      | sentence                                                 |
      | a claim without what         | bad_request | a claim, and no other entry, says in what what it claims |
      | a question of 601 bytes      | bad_request | the bytes of the text: 601, above the limit of 600       |
      | an agreement of 1201 bytes   | bad_request | the bytes of the text: 1201, above the limit of 1200     |
      | a question of 7 lines        | bad_request | the lines of the text: 7, above the limit of 6           |
      | a question with 9 refs       | bad_request | the members of refs: 9, above the limit of 8             |
      | a claim with to              | bad_request | only a question, an agreement or a decision has to       |
      | a blocked entry without refs | bad_request | a blocked entry names in refs what it waits for          |
      | a question of 600 bytes      |             |                                                          |
      | an agreement of 1200 bytes   |             |                                                          |
      | a question of 6 lines        |             |                                                          |

  Scenario: The second claim on a part waits and gets the part when the first is closed (A12.6)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    When "ai-one" writes the claim E1 on "internal/conn/switch.go" for task 1
    And "ai-two" writes the claim E2 on "internal/conn/switch.go" for task 2
    Then the board home answers ok
    And E2 is "waiting"
    And E2 waits behind E1
    And the board home has queued "notice secretary claim_conflict"
    When "ai-three" writes the claim E3 on "internal/conn/switch.go"
    Then E3 waits behind E1
    And the board home has queued "notice secretary claim_conflict"
    When "ai-one" closes E1
    Then E1 is "closed"
    And E2 is "open"
    And E2 stands at version 2, written by "system"
    And E3 is "waiting"
    And E3 waits behind E2
    And E3 stands at version 2, written by "system"
    And the board item of "ai-two" is "claim_free" for E2 of REQ-1, in the session of task 2

  Scenario: A claim collides across two requirements, and a claim that the home closes frees its part (A12.6)
    Given a board home with requirement REQ-1 in work
    And the requirement REQ-2 in work with task 3 of "ai-three"
    When "ai-one" writes the claim E1 on "web/src/lib/path.ts" for task 1
    And "ai-three" writes the claim E2 in REQ-2 on " web/src/lib/path.ts" for task 3
    Then E2 is "waiting"
    And E2 waits behind E1
    And the board home has queued "notice secretary claim_conflict"
    When the board home closes E1 as released
    Then E2 is "open"
    And the board item of "ai-three" is "claim_free" for E2 of REQ-2, in the session of task 3

  Scenario: A blocked entry is closed by the home when all it waits for is settled (A12.7)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    And "ai-one" has an open claim E1 on "internal/conn/switch.go" for task 1
    When "ai-two" writes the blocked entry E2 for task 2 about "E1, task 1"
    Then the board home answers ok
    And E2 is "open"
    When "ai-one" closes E1
    Then E2 is "open"
    And the board home has queued no item
    When a result of the board home ends task 1 as done
    Then E2 is "closed"
    And E2 stands at version 2, written by "system" with why "unblocked"
    And the board item of "ai-two" is "unblocked" for E2 of REQ-1, in the session of task 2

  Scenario: A blocked entry whose refs are settled already is written closed and wakes nobody (A12.7)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    And "ai-one" has a closed claim E1 on "internal/conn/switch.go" for task 1
    And a result of the board home ends task 1 as cancelled
    When "ai-two" writes the blocked entry E2 for task 2 about "E1, task 1"
    Then the board home answers ok
    And E2 is "closed"
    And E2 stands at version 2, written by "system" with why "unblocked"
    And the versions of E2 are:
      | version | text | by     | minutes later |
      | 1       | E2   | ai-two | 0             |
      | 2       | E2   | system | 0             |
    And the board home has queued no item

  Scenario: A question wakes who it names, and its answer wakes who asked (A12.8)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    When "ai-one" writes the question E1 for task 1 to "ai-two"
    Then the board item of "ai-two" is "asked" for E1 of REQ-1, in the session of task 2
    When "ai-two" writes the decision E2 for task 2 about "E1"
    Then E1 is "closed"
    And E1 stands at version 2, written by "system" with why "answered"
    And the board item of "ai-one" is "answered" for E1 of REQ-1, in the session of task 1
    When "ai-one" writes the question E3 for task 1
    And "ai-one" writes the agreement E4 for task 1 about "E3"
    Then E3 is "closed"
    And the board home has queued no item

  Scenario: A question to an AI that takes no part is refused (A12.9)
    Given a board home with requirement REQ-1 in work
    When "ai-one" writes the question E1 for task 1 to "ai-three"
    Then the board home answers "conflict"
    And the refusal of the board home says "to names an AI that takes no part in the requirement: use ask to reach it"
    When "ai-one" writes the question E2 for task 1 to "ai-two"
    Then the board home answers "conflict"
    When "ai-one" writes the question E3 for task 1 to "secretary"
    Then the board home answers ok
    And the board item of "secretary" is "asked" for E3 of REQ-1, in no session of a task

  Scenario: A changed, closed or vetoed agreement tells whom it binds (A12.10)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    When "Alex" writes the agreement E1 to "ai-two"
    Then the board home answers ok
    And the board home has queued no item
    When "Alex" changes the text of E1 to "Path events use fields path, rtt_ms, since."
    Then the board item of "ai-two" is "changed" for E1 of REQ-1, in the session of task 2
    When "Bob" vetoes E1
    Then the board home has queued "board ai-two changed"
    When "Bob" approves E1
    Then E1 is "open"
    And the board home has queued no item
    When "Alex" closes E1
    Then the board home has queued "board ai-two changed"
    When "Alex" writes the agreement E2
    And "Alex" changes the text of E2 to "Every part has a test."
    Then the board home has told "changed" for E2 to "ai-one, ai-two" and to nobody else

  Scenario: An AI changes what a person approved only with a decided card (A12.11)
    Given a board home with requirement REQ-1 in work
    And the decision card D1 is pending
    And the decision card D2 is decided by "Bob"
    And the decision card D3 is settled by "secretary"
    When "ai-one" writes the agreement E1 for task 1
    And "Alex" approves E1
    Then E1 is approved by "Alex"
    When "ai-one" changes the text of E1 to "Changed without a person"
    Then the board home answers "forbidden"
    And the refusal of the board home says "a person approved this entry: bring the change to a person with request_decision"
    When "ai-one" closes E1
    Then the board home answers "forbidden"
    When "ai-one" changes the text of E1 to "Changed with a card nobody decided" with the card D1
    Then the board home answers "conflict"
    When "ai-one" changes the text of E1 to "Changed with a card the secretary settled" with the card D3
    Then the board home answers "conflict"
    When "ai-one" changes the text of E1 to "Changed as Bob decided" with the card D2
    Then the board home answers ok
    And E1 is approved by "Bob" with the card D2
    And E1 stands at version 3, written by "ai-one"

  Scenario Outline: Who may write what: <who> <act>, an entry of <author> (A12.12)
    Given a board home with requirement REQ-1 in work
    And "Bob" has the working AI "ai-bob"
    And "<author>" writes the agreement E1
    When "<who>" <act>
    Then the board home answers "<answer>"

    Examples: A new entry: everyone
      | author | who       | act                    | answer |
      | Alex   | Alex      | writes the question E2 |        |
      | Alex   | Bob       | writes the question E2 |        |
      | Alex   | secretary | writes the question E2 |        |
      | Alex   | ai-two    | writes the question E2 |        |

    Examples: A change: the author, the owner of the AI that wrote it, an admin
      | author | who       | act                                  | answer    |
      | ai-one | ai-one    | changes the text of E1 to "Changed." |           |
      | Bob    | Bob       | changes the text of E1 to "Changed." |           |
      | ai-bob | Bob       | changes the text of E1 to "Changed." |           |
      | Bob    | Alex      | changes the text of E1 to "Changed." |           |
      | ai-bob | Alex      | changes the text of E1 to "Changed." |           |
      | Alex   | Bob       | changes the text of E1 to "Changed." | forbidden |
      | ai-one | Bob       | changes the text of E1 to "Changed." | forbidden |
      | ai-one | secretary | changes the text of E1 to "Changed." | forbidden |
      | ai-one | ai-two    | changes the text of E1 to "Changed." | forbidden |
      | Bob    | ai-bob    | changes the text of E1 to "Changed." | forbidden |

    Examples: A close: those, and the secretary for an entry that no person approved
      | author | who       | act       | answer    |
      | ai-one | ai-one    | closes E1 |           |
      | Bob    | Bob       | closes E1 |           |
      | ai-bob | Bob       | closes E1 |           |
      | Bob    | Alex      | closes E1 |           |
      | ai-bob | Alex      | closes E1 |           |
      | Alex   | Bob       | closes E1 | forbidden |
      | ai-one | Bob       | closes E1 | forbidden |
      | ai-one | secretary | closes E1 |           |
      | Bob    | secretary | closes E1 | forbidden |
      | ai-one | ai-two    | closes E1 | forbidden |
      | Bob    | ai-bob    | closes E1 | forbidden |

    Examples: An approval: every person, and no AI
      | author | who       | act         | answer    |
      | ai-bob | Bob       | approves E1 |           |
      | ai-bob | Alex      | approves E1 |           |
      | ai-one | Bob       | approves E1 |           |
      | Alex   | Bob       | approves E1 |           |
      | ai-one | ai-one    | approves E1 | forbidden |
      | ai-one | secretary | approves E1 | forbidden |
      | ai-one | ai-two    | approves E1 | forbidden |

    Examples: A veto: every person, and no AI
      | author | who       | act       | answer    |
      | ai-bob | Bob       | vetoes E1 |           |
      | ai-bob | Alex      | vetoes E1 |           |
      | ai-one | Bob       | vetoes E1 |           |
      | Alex   | Bob       | vetoes E1 |           |
      | ai-one | ai-one    | vetoes E1 | forbidden |
      | ai-one | secretary | vetoes E1 | forbidden |
      | ai-one | ai-two    | vetoes E1 | forbidden |

  Scenario: A veto marks an entry, frees the part of a claim and wakes its author (A12.13)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    When "ai-one" writes the claim E1 on "internal/conn/switch.go" for task 1
    And "ai-two" writes the claim E2 on "internal/conn/switch.go" for task 2
    Then the board home has queued "notice secretary claim_conflict"
    When "Bob" vetoes E1 with the reason "Too early"
    Then E1 is "vetoed"
    And E1 was vetoed by "Bob" with the reason "Too early"
    And E2 is "open"
    And the board home has queued "board ai-one vetoed, board ai-two claim_free"
    When "Alex" approves E1
    Then the board home answers ok
    And E1 is "waiting"
    And E1 waits behind E2
    And the board home has queued "notice secretary claim_conflict"
    When "Alex" vetoes E2
    Then E1 is "open"
    When "Bob" approves E2
    Then the board home answers "forbidden"
    And the refusal of the board home says "a veto is lifted by who gave it or by an admin"
    When "Alex" approves E2
    Then E2 is "waiting"
    And E2 waits behind E1

  Scenario: No board item reaches an attendee of the running meeting of the requirement (A12.14)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    And REQ-1 has a running meeting that "ai-two" attends
    When "ai-one" writes the question E1 for task 1 to "ai-two, secretary"
    Then the board home answers ok
    And the board home has queued no item
    When "Alex" writes the question E2 to "ai-one, ai-two"
    Then the board home has queued "board ai-one asked"

  Scenario: Board questions count the rounds of the task they wake, and a person's entry starts them again (A12.15)
    Given a board home with requirement REQ-1 in work
    And task 2 is active
    When "ai-two" asks "ai-one" 3 questions on the board
    And "ai-one" asks "ai-two" 9 questions on the board
    Then task 1 has counted 3 rounds and task 2 has counted 9
    And task 2 of the board home is "active"
    When "ai-one" asks "ai-two" 1 question on the board
    Then task 1 has counted 3 rounds and task 2 has counted 10
    And task 2 of the board home is "paused" with the wait "rounds"
    And the secretary is told of the rounds limit of task 2 with its system message
    When "Alex" writes the question E1
    Then task 1 has counted 0 rounds and task 2 has counted 0
    And task 2 of the board home is "active"

  Scenario: The hourly cap holds a board item like any other (A12.15)
    Given a board home with requirement REQ-1 in work
    When "ai-one" asks "secretary" 20 questions on the board
    Then the board home holds back 0 of the 20 items of "secretary"
    When "ai-one" asks "secretary" 1 question on the board
    Then the board home holds back 1 of the 21 items of "secretary"

  Scenario: A requirement holds 200 entries that are not closed (A12.15)
    Given a board home with requirement REQ-1 in work
    And REQ-1 holds 199 open entries
    When "ai-one" writes the question E1 for task 1
    Then the board home answers ok
    When "ai-one" writes the question E2 for task 1
    Then the board home answers "limit"
    And the refusal of the board home says "the requirement holds 200 entries, 200 of them not closed: at most 1000 and 200"
    When "ai-one" closes E1
    And "ai-one" writes the question E3 for task 1
    Then the board home answers ok
