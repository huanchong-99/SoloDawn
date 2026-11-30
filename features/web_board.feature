@web
Feature: The board of a group

  Background:
    Given a group "Website" open in a browser of Alex, its owner, in English, at the address of its board
    And the home holds REQ-3 "Show the connection path" at stage "working" with a confirmed brief of 4 agreements and 6 criteria, cap 200 and cost "Atlas work 20, Birch work 17"
    And tasks T-11 (done, 94 of 90, branch "t11-proto", commit "9f2c1ab", "Atlas"), T-12 (active, work, sent back 62 of 90 round 2, "Atlas", review "Birch"), T-13 (queued, depends on T-12, "Birch") and T-14 (active, wait approval for Bob, "Cedar")
    And entries E-812 (claim of "Atlas" on "internal/conn/switch.go"), E-820 (blocked, "Birch", refs E-812), E-822 (question, "Birch" to "Atlas"), E-825 (agreement approved by Alex, 3 versions) and E-830 (decision by "Secretary", no person)

  Scenario: One section shows tasks and entries in the owner's groups (A12.71)
    Then the section "REQ-3 Show the connection path" is open with the pill "Working" and "37 wake-ups"
    And its groups are, in this order, "Blocked 3", "Questions 1", "Decisions 1", "Claims 2", "Agreements 1" and "Done 1"
    And "Blocked" lists "T-13 … waits for T-12", 'T-14 … waits for "Bob" (approval)' and E-820 with the chip "E-812"
    And "Claims" lists "T-12 … sent back · 62 of 90 · round 2 of 5" and E-812 with the chip "internal/conn/switch.go"
    And "Done" lists "T-11 … passed 94 of 90" with the chip "t11-proto · 9f2c1ab"
    And "Decisions" says "1 without a person"
    When the home writes T-13 active at work
    Then "T-13" stands under "Claims" as "working" and "Blocked" counts 2

  Scenario: A task is opened and moved on the board (A12.72)
    When Alex presses the row of T-12
    Then the task card of T-12 is shown under the row with its steps, "Sent back · round 2", its menu "Actions on T-12" and its thread
    And the row's button has aria-expanded "true"
    When Alex chooses "Pause" in the menu
    Then the home receives a signed "task" "pause" for T-12
    When the home writes T-12 paused by Alex
    Then "T-12" stands under "Blocked" as 'paused by "Alex"'

  Scenario: Cards are decided on the board (A12.73)
    Given the home also holds REQ-4 "Export as CSV" at stage "offered" with a pending meeting card, and a pending decision card of T-12 for Alex
    Then the head's "Board" has a dot that counts 2, and the overview row of REQ-4 says "1 needs you"
    And the overview row of REQ-3 shows the pictures of "Atlas", "Waits for Bob" and "1 needs you"
    When Alex opens the section of REQ-4
    Then the plan shows the meeting card with "Start the meeting" and under it "Nothing here yet. Start the meeting, or skip it and the secretary writes the plan."
    When Alex presses "No meeting, go to the plan"
    Then the home receives a signed "act" "skip" on that card
    When the home writes REQ-4 at stage "planning" with its meeting card skipped
    Then the track of REQ-4 reads "Meeting · not held"
    And in the section of REQ-3 the decision card of T-12 stands under "Decisions" with its options

  Scenario: A person writes, edits, approves and vetoes (A12.74)
    When Alex presses "Write on the board", chooses "Question", types "Does it cover relays?", asks "Birch" and presses "Write"
    Then the home receives a signed "board" "put" with kind "question", that text, to "Birch" and the id of REQ-3
    When the home answers "conflict" with the message "Birch takes no part in this requirement: use ask"
    Then the form stays open with its text and says in the reader's words that the board does not allow it now, as an alert
    When Alex switches to "Blocked", types "Waiting on the path claim", picks "E-812" and presses "Write"
    Then the home receives a signed "board" "put" with kind "blocked", that text, refs E-812, no named AIs and the id of REQ-3
    When Alex opens the menu of E-830
    Then it offers "Edit", "Close", "Veto", "Approve", "History" and "Add to project memory"
    When Alex presses "Approve" on E-830
    Then the home receives a signed "board" "ok" for E-830
    When the same board is open in a browser of Bob, a member
    Then the menu of E-830 offers "Veto", "Approve", "History" and "Add to project memory" and nothing else
    When Bob chooses "Veto", types "Too hidden" and confirms
    Then the home receives a signed "board" "veto" for E-830 with the text "Too hidden"

  Scenario: The history shows every version and restores one (A12.75)
    When Alex presses "v3" on E-825
    Then the dialog reads "Loading the board…" until the fetch of kind "rev" for E-825 answers
    And it then lists "v3", "v2" and "v1" with their writers, times and texts
    And between v2 and v3 the word that came is underlined, and the word that went has a line through it
    When Alex presses "Restore this version" on v1
    Then the home receives a signed "board" "put" for E-825 with the text of v1
    When the fetch fails
    Then the dialog shows the failure block with "Try again"

  Scenario: The cost table, the reminder and the archive (A12.76)
    When Alex presses "37 wake-ups"
    Then the table lists "Atlas" with work 20 and "Birch" with work 17, the total 37 and "Remind at 200"
    When Alex changes the reminder to 30
    Then the home receives a signed "req" "set" with cap 30
    When the home writes REQ-3 over with cap 30
    Then the head's button reads "Over 30"
    Then the menu of REQ-3 offers "Rename" and "Remind at", and no "Archive" while its tasks run
    Given the home holds an archived REQ-1 "Dark icons" whose entries this browser does not hold
    When Alex opens "Archived (1)" and then REQ-1
    Then the browser sends a fetch of kind "board" for REQ-1 and shows its entries without "Write on the board" and with no menu but "History" and "Add to project memory"

  Scenario: Without a connection the board is read only (A12.77)
    When the connection to the group's home is lost
    Then the sections and their lines stay
    And "Write on the board", the menus of the entries, the buttons of the cards and the actions of the task card are disabled
    And the line "Not connected to this group's computer. You can read; changes wait until it is back." stands under the section head
    When the connection is back
    Then they are enabled and the line is gone

  Scenario: On a phone, and for the keyboard and a screen reader (A12.78)
    Given the same board at 375 px
    Then the overview is not drawn for one requirement and the section head scrolls with the page
    And the actions of an entry open in a bottom sheet
    And "Chat" and "Board" are links in a navigation, "Board" with aria-current "page"
    When Alex presses the chip "E-812" on E-820
    Then the row of E-812 is in view and has the focus
    When Alex presses the chip "t11-proto · 9f2c1ab"
    Then the polite live region says "Copied"
    And the contrast scenario of web_a11y.feature passes on the board in both themes
