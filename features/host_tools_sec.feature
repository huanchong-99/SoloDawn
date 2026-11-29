Feature: Secretary coordination and decision MCP tools
  Scenario: Secretary proposes a brief and updates a task while working sessions cannot see secretary tools
    Given a host group with secretary "Secretary", AIs "Claude Code" and "Codex", owner "owner", and task "T-12"
    Then only "request_decision" of the HS-11 tools is listed to working AI "Claude Code"
    When secretary "Secretary" invokes "propose_brief" with '{"title":"Path notice","goal":"Show path changes.","criteria":["Updates within 1 s"],"scope_in":["host"],"scope_out":["relay"],"tasks":[{"title":"Emit path event","assignee":"Claude Code","reviewer":"Codex"}]}'
    Then the secretary tool call returns a random id
    And the home received a signed "brief" post from "Secretary" mentioning "owner" with pass 90
    When secretary "Secretary" invokes "set_task" with '{"task":"T-12","reviewer":"Claude Code","action":"pause"}'
    Then the secretary tool call returns ok
    And the home received "task" commands "assign, pause" for task "T-12"

  Scenario: Decision cards number options from A, default to the group's people in task sessions, and block secrets
    Given a host group with secretary "Secretary", AIs "Claude Code" and "Codex", owner "owner", and task "T-12"
    When task session "Claude Code" on "T-12" invokes "request_decision" with '{"question":"Where does the badge go?","options":[{"label":"Header","effect":"Always visible"},{"label":"Footer","effect":"Quiet"}],"recommended":1}'
    Then the secretary tool call returns a random id
    And the home received a "decision" post on "T-12" recommending "B" to "owner"
    When task session "Claude Code" on "T-12" invokes "request_decision" with '{"question":"Leak sk-proj-EXAMPLEexampleEXAMPLEexample_EXAMPLE-00?","options":[]}'
    Then the secretary tool call fails with "secret: this looks like a secret; remove it and send again"

  Scenario: Proposing a brief with fewer than two working AIs beside the secretary refuses without forwarding or accepting invented names
    Given a host group with secretary "Secretary", one working AI "Claude Code", owner "owner"
    When secretary "Secretary" invokes "propose_brief" with '{"title":"Path notice","goal":"Show path changes.","criteria":["Updates within 1 s"],"scope_in":["host"],"scope_out":["relay"],"tasks":[{"title":"Emit path event","assignee":"Claude Code","reviewer":"Ghost"}]}'
    Then the secretary tool call fails with "conflict: cannot propose brief: a group needs at least 2 working AIs besides the secretary so assignee and reviewer are different AIs; do not invent AI names — tell the person in the main line to add working AIs via Add AI"
    And the home received no commands

  Scenario: offer_meeting posts the meeting card (A12.53)
    Given the secretary of a group with the person "Alex" and working AIs "Atlas" and "Birch"
    When the secretary calls offer_meeting with title "Show the connection path", topic "Where the path is read" and attendees ["Atlas","Birch"]
    Then the home receives "post" kind "meeting" in the main line whose body has that title and topic, the member ids of "Atlas" and "Birch" as attendees and the member id of "Alex" as requester, and which mentions "Alex"
    And when the requirement row with that card in its cards has num 4 the tool answers {"id":"<the post's n>","req":"REQ-4"}
    When the secretary calls offer_meeting with topic "Why the acceptance failed", attendees ["Atlas"] and req "REQ-3"
    Then the body carries the id of REQ-3 and the tool answers with "req":"REQ-3"
    And offer_meeting with attendees ["Atlas","Secretary"] fails with "bad_request" and nothing is sent
    And offer_meeting without title and without req fails with "bad_request" and nothing is sent
    And a text argument that holds a secret pattern fails with "secret" and nothing is sent

  Scenario: propose_brief, add_task and archive_requirement name requirements, tasks and entries by label (A12.54)
    Given the secretary's host holds REQ-3, its task T-12 and the entries E-640 and E-825
    When the secretary calls propose_brief with req "REQ-3", agreements [{"text":"Path events use fields path, rtt_ms.","to":["Atlas"]},{"entry":"E-640"}], a task with after ["T-12"] and a last task with accept true
    Then the brief's body has the id of REQ-3 as req, the first agreement with to [the member id of "Atlas"], the second with the id of E-640 as entry, the id of T-12 in after of that task, and accept true on the last task
    When the secretary calls add_task with req "REQ-3", title "Fix the event order", plan "Order by since.", assignee "Atlas", reviewer "Birch" and fixes "T-12"
    Then the home receives "task add" with those ids, after [] and foundation false, and when the home answers num 19 the tool answers {"task":"T-19"}
    When the secretary calls archive_requirement with req "REQ-3" and keep ["E-825"]
    Then the home receives "req archive" with the id of REQ-3 and keep [the id of E-825], and the tool answers {"ok":true}
    And a working AI is listed none of the three tools
