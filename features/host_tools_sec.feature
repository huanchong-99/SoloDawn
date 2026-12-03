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
    When the secretary calls offer_meeting with title "Show the connection path", topic "Where the path is read", attendees ["Atlas","Birch"], recommend "start" and reason "Two parts meet at the path."
    Then the home receives "post" kind "meeting" in the main line whose body has that title, topic, recommendation and reason, the member ids of "Atlas" and "Birch" as attendees and the member id of "Alex" as requester, and which mentions "Alex"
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

  Scenario: The secretary's choice for a task travels as given, and its reason is one line (rc.16)
    Given the secretary of a group with the person "Alex" and working AIs "Atlas" and "Birch"
    When secretary "Secretary" invokes "add_task" with '{"req":"REQ-3","title":"Order events","plan":"Order by since.","assignee":"Atlas","reviewer":"Birch","model":"gpt-5.4","effort":"high","check":"test","why":"Protocol work: its tests decide."}'
    Then the home received "task add" with model "gpt-5.4", effort "high", check "test" and why "Protocol work: its tests decide."
    When secretary "Secretary" invokes "add_task" with '{"req":"REQ-3","title":"Fix a label","plan":"Rename it.","assignee":"Atlas","reviewer":"Birch","model":"","why":"Small."}'
    Then the home received "task add" with model "", effort "", check "" and why "Small."
    When secretary "Secretary" invokes "add_task" with '{"req":"REQ-3","title":"T","plan":"P","assignee":"Atlas","reviewer":"Birch","why":"one\ntwo"}'
    Then the secretary tool call fails with "bad_request: why must be one line of at most 200 characters (it has 7)"
    And the home received no commands
    When secretary "Secretary" invokes "propose_brief" with '{"title":"Path","goal":"Show it.","criteria":["Works"],"scope_in":[],"scope_out":[],"requester":"Alex","tasks":[{"title":"Show the path","assignee":"Atlas","reviewer":"Birch","model":"gpt-5.4-mini","check":"browser","why":"A small view."}],"lookup":{"online":true,"date":"2026-12-03"}}'
    Then the home received a brief whose task has model "gpt-5.4-mini", effort "", check "browser" and why "A small view.", looked up online at 1796256000000
    When secretary "Secretary" invokes "propose_brief" with '{"title":"Path","goal":"Show it.","criteria":["Works"],"scope_in":[],"scope_out":[],"requester":"Alex","tasks":[{"title":"Show the path","assignee":"Atlas","reviewer":"Birch"}],"lookup":{"online":false,"date":"2026-12-03"}}'
    Then the secretary tool call fails with "bad_request: lookup.date is given only with online true"
    And the home received no commands

  Scenario: answer_decision settles an asked card or hands it on with an opinion (rc.16)
    Given a host group with secretary "Secretary", AIs "Claude Code" and "Codex", owner "owner", and task "T-12"
    And the host holds the asked decision card "hq411Ypqo7V0LflO-dcWIg" of "Codex" with options A and B
    When secretary "Secretary" invokes "answer_decision" with '{"decision":"hq411Ypqo7V0LflO-dcWIg","opinion":"The header is where people look.","choice":"A"}'
    Then the secretary tool call answers '{"status":"decided"}'
    And the home received a signed act "settle" on "hq411Ypqo7V0LflO-dcWIg" with arg "A" and text "The header is where people look."
    When secretary "Secretary" invokes "answer_decision" with '{"decision":"hq411Ypqo7V0LflO-dcWIg","opinion":"The header is full on a phone. I would take B."}'
    Then the secretary tool call answers '{"status":"pending"}'
    And the home received a signed act "refer" on "hq411Ypqo7V0LflO-dcWIg" with arg "" and text "The header is full on a phone. I would take B."
    When secretary "Secretary" invokes "answer_decision" with '{"decision":"hq411Ypqo7V0LflO-dcWIg","opinion":"x","choice":"C"}'
    Then the secretary tool call fails with 'bad_request: choice "C" is no option of the card (options: A, B)'
    And the home received no commands
    When secretary "Secretary" invokes "answer_decision" with '{"decision":"hq411Ypqo7V0LflO-dcWIg","opinion":""}'
    Then the secretary tool call fails with "bad_request: answer_decision requires an opinion"
    When secretary "Secretary" invokes "answer_decision" with '{"decision":"Ka5LviRG2Vx9E7IYkwi2iw","opinion":"x"}'
    Then the secretary tool call fails with 'not_found: unknown decision card "Ka5LviRG2Vx9E7IYkwi2iw"'
    And the home received no commands
    And working AI "Claude Code" is not listed "answer_decision"
