Feature: The board tools of the host

  Background:
    Given a host with AI "Atlas" on a scripted home that holds REQ-3 "Show the connection path" at stage "working"
    And tasks T-12 "Node: report path changes" (active, "Atlas"), T-13 "Web: indicator" (queued, depends on T-12, "Birch") and T-11 "Proto: the path event" (done, branch "t11-proto", commit "9f2c1ab"), all of REQ-3

  Scenario: board_put writes an entry for the session's requirement and answers from the row (A12.49)
    Given "Atlas" is in the task session of T-12
    When "Atlas" calls board_put with kind "claim", what "internal/conn/switch.go" and text "Emit a path event on every switch."
    Then the home receives "board put" signed for "Atlas" with the id of REQ-3 as req, the id of T-12 as task, kind "claim", status "open", refs [] and to []
    And when the home's row has pos 812 and status "open" the tool answers {"entry":"E-812","rev":1,"status":"open"}
    When the home's row of the next claim has pos 813, status "waiting" and waits for an entry of "Birch"
    Then the tool answers {"entry":"E-813","rev":1,"status":"waiting","holder":"Birch"}

  Scenario: board_put resolves labels and refuses what it cannot send (A12.50)
    Given "Atlas" is in the task session of T-12 and the host holds E-812, a claim of "Atlas", and E-640, a question of "Birch"
    When "Atlas" calls board_put with entry "E-812", status "closed" and text "Switch events wired."
    Then the home receives "board put" with the id of E-812, status "closed", text "Switch events wired." and the kind, req, task and what of that entry
    When "Atlas" calls board_put with kind "blocked", text "Waiting for the event." and refs ["E-640","T-13"]
    Then the refs sent are the id of E-640 and the id of T-13
    When "Atlas" calls board_put with kind "question", text "Which fields?" and to ["Birch"]
    Then the to sent is the member id of "Birch"
    And a call with refs ["E-999"] fails with "not_found" and nothing is sent
    And a call with neither kind nor entry fails with "bad_request" and nothing is sent
    And a call with entry "T-12" fails with "bad_request", which says that T-12 is a task, and nothing is sent
    And a call whose text holds a line "AWS_SECRET_ACCESS_KEY=abc" fails with "secret" and nothing is sent
    And an answer "limit" of the home is the tool's error "limit: …"

  Scenario: In a group session the requirement is named (A12.51)
    Given "Atlas" is in its group session
    Then board_put with kind "question" and text "Which fields?" fails with "bad_request" and nothing is sent
    When "Atlas" calls board_put with kind "question", text "Which fields?" and req "REQ-3"
    Then the home receives "board put" with the id of REQ-3 as req and no task
    When "Atlas" calls meeting_pass with req "REQ-3" and ready true
    Then the home receives "req pass" signed for "Atlas" with the id of REQ-3 and ready true, and the tool answers {"ok":true}

  Scenario: board_read returns written entries and tasks as entries (A12.52)
    Given "Atlas" is in the task session of T-12 and the host holds E-812 (claim, open, "Atlas", what "internal/conn/switch.go"), E-825 (agreement, open, approved by "Alex") and E-700 (question, closed)
    When "Atlas" calls board_read
    Then the result names REQ-3 with its title and the stage "working"
    And its entries are, in this order: E-825 agreement; T-13 blocked "waits for T-12"; T-12 claim "working"; E-812 claim; T-11 done "done" with branch "t11-proto" and commit "9f2c1ab"
    And E-825 has approved "Alex" and E-700 is not among them
    When "Atlas" calls board_read with closed true
    Then E-700 is among the entries
    When "Atlas" calls board_read with entry "E-812"
    Then the host sends a fetch of kind "rev" for the id of E-812 and the result holds its versions, newest first
    When "Atlas" calls board_read with entry "T-12"
    Then the result is T-12 as the section lists it, "claim" and "working", with no versions, and nothing is fetched
    When "Atlas" calls board_read with req "REQ-1", which is archived
    Then the host sends fetches of kind "board" for REQ-1 until "more" is false
    And the tool lists of the five kinds of session are those of tools.json
