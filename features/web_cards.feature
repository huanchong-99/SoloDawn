@web
Feature: Brief, decision and summary cards of the web client
  The secretary proposes a brief with its goal, acceptance criteria, scope and task split, and
  posts a summary card once a task is done; AIs ask for a decision with options and a free-text
  answer field. Each card renders every wire state and sends signed act commands to the group home
  (planning/contracts/messages.md sections 2.1, 2.4, 2.5, 3.1, 3.3; planning/contracts/commands.md
  section 1.4; acceptance test A5.1).

  Background:
    Given the chat of "Website" open with its secretary, working AIs and task "T-12"

  Scenario: Confirming a pending brief sends act confirm and folds the confirmed brief
    Given the secretary has posted a pending brief
    Then the brief card stands folded, marked "Needs you", with its goal, criteria, scope and split inside
    When the owner presses "Confirm & start" on the brief card
    Then the home receives a signed "confirm" act on the brief with no extra fields
    And the brief card shows "Alex confirmed" and folds its details

  Scenario: Sending a brief back with changes checks the 1 KB note limit and shows superseded state
    Given the secretary has posted a pending brief
    When the owner presses "Change it" on the brief card
    And the owner types a note of 1023 letters on the brief card
    Then the brief card warns that the note is too long and keeps "Send changes" disabled
    When the owner types "Include the relay path." and sends the changes
    Then the home receives a signed "revise" act on the brief with text "Include the relay path."
    And the brief card shows "Alex asked for changes" with the note "Include the relay path."
    When the home marks the brief superseded
    Then the brief card shows "Superseded" and keeps the note "Include the relay path."

  Scenario: Picking an option on a decision card sends act choose, alone or with a note
    Given an AI has posted a pending decision with four options recommending "B"
    Then the decision card shows all four options, marks "B" as "Recommended", and offers a free-text field
    When the owner picks option "A" without typing a note
    Then the home receives a signed "choose" act with arg "A" and no text
    And the decision card shows "Alex decided" and marks option "A" as "Chosen"
    Given an AI has posted a second pending decision with options "A" and "B"
    When the owner types "Quiet indicator." in the decision field and picks option "B"
    Then the home receives a signed "choose" act with arg "B" and text "Quiet indicator."
    And the second decision card marks option "B" as "Chosen" and shows "Quiet indicator."

  Scenario: Answering a decision card in free text works both with options and without options
    Given an AI has posted a pending decision with four options recommending "B"
    When the owner types a free-text answer of 1023 letters on the decision card
    Then the decision card warns that the answer is too long and disables its options and send button
    When the owner types "Put a subtle dot in the footer instead." and submits the free-text answer
    Then the home receives a signed "choose" act with text "Put a subtle dot in the footer instead." and no arg
    And the decision card shows "Alex decided" and "Put a subtle dot in the footer instead." with no option marked "Chosen"
    Given an AI has posted a pending free-text decision with no options
    When the owner types "Keep logs for 30 days." and submits the free-text answer
    Then the home receives a signed "choose" act with text "Keep logs for 30 days." and no arg

  Scenario: Cards waiting on another person, expired decisions, offline state and refused actions stay clear
    Given "Mina" is a non-admin member of "Website"
    And an AI has posted a pending decision addressed only to "Mina", and an expired decision
    And the home also holds the golden confirmed brief, revise brief and decided decision
    Then the decision for "Mina" says "Waiting on Mina" and does not count as waiting on the owner
    And the expired decision shows "Expired"
    And the golden confirmed brief, revise brief and decided decision show their acted states
    Given the secretary has posted a pending brief for the owner, and the home refuses acts with "conflict"
    When the owner presses "Confirm & start" on the brief card
    Then the brief card reports the refusal "conflict"
    When the connection to the home is lost
    Then the pending brief disables its action buttons while offline

  Scenario: An admin may answer a decision that waits on another person, a plain member may not
    Given "Mina" is a non-admin member of "Website"
    And an AI has posted a pending decision addressed only to "Mina", with the options "feat/x" and "fix/x"
    When the reader is a plain member of "Website"
    Then the decision for "Mina" disables its options and hides the answer form
    When the reader is an admin of "Website"
    Then the decision for "Mina" says "This is up to Mina. As an admin, you can decide too."
    When the reader picks option "A" on the decision for "Mina"
    Then the home receives a signed "choose" act with arg "A" on the decision for "Mina"

  Scenario: A decision the secretary has first reminds no one, and the person may still answer it (rc.16)
    Given an AI has posted a decision for the owner that the secretary has first
    Then the decision card says "With the secretary" in a neutral pill and that the owner is not reminded yet
    And the chat shows no waiting strip and the card is not marked as waiting
    When the owner picks option "B" on the card the secretary has first
    Then the home receives a signed "choose" act with arg "B" on that card
    And that decision card shows "Alex decided" and marks option "B" as "Chosen"
    Given an AI has posted a second decision for the owner that the secretary has first
    When the secretary refers it to the owner with the opinion "You know the users."
    Then the waiting strip reads "Waiting on you · 1" and the card says "Needs you" under the secretary's opinion

  Scenario: Summary cards show the done task and formatted duration
    Given the secretary has posted the golden summary for "T-12" with text "All criteria passed."
    And the secretary has posted summaries of 45 minutes and of 2 hours for a task the browser does not hold
    Then the first summary card shows "Done", "T-12", "Show connection path" and "1h 12m"
    And the second summary card shows "45m" without a title, and the third "2h"

  Scenario: The requester ticks attendees and starts the meeting; another member only reads the card (A12.66)
    Given a group "Website" open in a browser of Alex in English, with the secretary and working AIs "Atlas", "Birch" and "Cedar"
    And a pending meeting card for REQ-3 "Show the connection path" with topic "Where the path is read" that proposes "Atlas" and "Birch"
    Then the card reads "Design meeting", "REQ-3", "Waiting for you", the topic and "at most 3"
    And the attendees are "Secretary" marked "host" and not a button, "Atlas" and "Birch" pressed, "Cedar" not pressed
    When Alex presses "Cedar" and "Birch"
    And Alex presses "Start the meeting"
    Then the home receives a signed "act" "start" on the card with arg naming "Atlas" and "Cedar"
    When the home writes the card started with those attendees and REQ-3 in round 2 with "Cedar" speaking
    Then the card reads "Round 2 of 3" and "Speaking: Cedar" and offers "End the meeting" and the link "Open board"
    When the same card is open in a browser of Bob, who is neither requester nor admin
    Then it reads "Waiting for Alex" and has no button
    When the home writes the card ended with end "ready" and rounds 2
    Then the card reads "2 rounds · the plan follows" and has no button
    And a skipped card reads "Not held"

  Scenario: A brief of a requirement shows its agreements and its order (A12.67)
    Given a pending brief for REQ-3 with the agreement "Path events use fields path, rtt_ms." that binds "Atlas" and a task after T-12
    Then the brief card's head reads "REQ-3"
    And its part "Agreements" lists that text with the picture of "Atlas"
    And the task after T-12 reads "after T-12"
    And a brief without a requirement shows neither

  Scenario: The summary of a requirement, the cost reminder and the shared repository (A12.68)
    Given a summary message of REQ-3 with tasks 4, wakes 57 and minutes 212
    Then its card reads "REQ-3 done" with the figures "4", "57" and "3 h 32 min"
    Given a system row "req_over" for REQ-3 with n 200 and cap 200 that mentions Alex
    Then it shows "@Alex" and reads "REQ-3 has used 200 of 200 wake-ups" with a link to the board section of REQ-3
    When Alex, an admin, opens the group's details
    Then "Shared repository" reads "Not set" with "Change"
    When Alex saves "git@example.com:team/site.git"
    Then the home receives a signed "group set" with repo "git@example.com:team/site.git"
    And a member who is no admin sees the line without "Change"
    And the notification settings list "Design meeting" among the kinds

  Scenario: Brief summary line, split toggle buttons, and direct-started meeting card
    Given the secretary has posted a pending brief with 3 tasks for "Codex" and "Claude Code"
    Then the brief card shows "Split into 3 tasks, 2 AIs work on it", its reason, and keeps details folded
    When the owner presses "Don't split" on the brief card
    Then the home receives a signed "revise" act with text "Don't split; make it one task."
    When the secretary replaces it with a single-task pending brief for "Codex"
    Then the first brief card is "Superseded" with no action buttons and the replacement shows "Not split: goes straight to Codex"
    When the owner presses "Split it" on the replacement brief card
    Then the home receives a signed "revise" act with text "Split this into separate tasks."
    Given a direct-started meeting card for REQ-3 "Show the connection path"
    Then the meeting card shows "Started directly by Secretary" and "End the meeting"
