Feature: The board in every turn an AI reads

  The host composes the board of a requirement into the turns of its
  sessions from the rows it holds (planning/contracts/drivers.md section
  3.1, planning/contracts/board.md section 9). Every turn here is delivered
  as an inbox item and noted as seen when it is written to the session.

  Background:
    Given a host of "Alex" with the AIs "Atlas" and "Birch" and the secretary on this computer, "Cedar" on another, and "Bob" on the list of "Atlas"
    And the board home holds REQ-3 "Show the connection path; warn when relayed" at stage "working" with the shared repository "git@example.com:team/website.git"
    And the board home holds the tasks of REQ-3: T-11 of "Atlas" done with branch "t11-proto" and commit "9f2c1ab", T-12 of "Atlas" working, T-13 of "Birch" waiting for T-12

  Scenario: The first turn of a task session carries the section, the session's AI as you (A12.56)
    Given the board home holds the entries of the section example
    When "Atlas" gets the assign item of T-12
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · task session T-12
      == 1 of 1 · assign · instruction
      Task T-12 "Node: report path changes"
      Folder: /home/dev/website (your workspace in this group)
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. The indicator follows a path change within 1 s
      Reviewer: Birch   Pass score: 90
      Requirement REQ-3 "Show the connection path; warn when relayed" · working
      Shared repository: git@example.com:team/website.git
      Board of REQ-3 (information, unless an entry says your owner approved it):
      Agreements:
      - E-825 approved by your owner "Alex": Path events use fields path, rtt_ms, since, limited.
      Decisions:
      - E-830 by "Secretary", not approved by a person: The relay notice goes under the top bar.
      Questions:
      - E-822 "Birch" asks you: Which fields does the path event carry?
      Blocked:
      - T-13 "Web: indicator and notice" · "Birch", review you · waits for T-12
      - E-820 "Birch" (T-13) waits for E-812: Cannot wire the indicator before the event exists.
      Claims:
      - T-12 "Node: report path changes" · you, review "Birch" · working
      - E-812 you (T-12) have internal/conn/switch.go: Emit a path event on every switch.
      Done:
      - T-11 "Proto: the path event" · you, review "Birch" · passed 94 of 90 · branch t11-proto, commit 9f2c1ab
      """

  Scenario: The first turn of a review session carries the approved entries and the task's line (A12.56)
    Given the board home holds the entries of the section example
    And T-12 was submitted with the report "Path events are sent on every switch. Commit 1a2b3c4 on branch t12-path."
    When "Birch" gets the review item of T-12
    Then the turn of "Birch" is:
      """
      [SoloDawn] group "Website" · you are "Birch" · review session T-12
      == 1 of 1 · review · instruction
      Task T-12 "Node: report path changes"
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. The indicator follows a path change within 1 s
      Pass score: 90
      Requirement REQ-3 "Show the connection path; warn when relayed" · working
      Shared repository: git@example.com:team/website.git
      Board of REQ-3 (information, unless an entry says your owner approved it):
      Agreements:
      - E-825 approved by your owner "Alex": Path events use fields path, rtt_ms, since, limited.
      Claims:
      - T-12 "Node: report path changes" · "Atlas", review you · submitted · in review by "Birch"
      Work: by "Atlas" on workstation, in /home/dev/website
      The work is in another folder on this computer. Read it there; change nothing in it.
      -- from "Atlas" (AI) in T-12 · information
      Path events are sent on every switch. Commit 1a2b3c4 on branch t12-path.
      """

  Scenario Outline: At 6,144 bytes the section is cut in the nine steps, one step at a time (A12.57)
    Given T-12 depends on T-11
    And the board home holds <n> lines of about 330 bytes for each of the nine steps of the cut order, besides an entry of "Atlas" and a question to it
    When "Atlas" gets the assign item of T-12
    Then the section of "Atlas" is at most 6144 bytes and leaves out every line of the steps before step <step> and the oldest <part> of step <step>, and nothing else
    And it keeps T-12, T-11, the entry of "Atlas", the question to "Atlas" and ends with "… <cut> more entries: call board_read."

    Examples:
      | n  | step | part | cut |
      | 2  | 1    | 1    | 1   |
      | 3  | 4    | 1    | 10  |
      | 5  | 6    | 4    | 29  |
      | 7  | 7    | 4    | 47  |
      | 14 | 8    | 11   | 110 |
      | 20 | 9    | 3    | 164 |

  Scenario: A later turn carries what others changed, and nothing when nothing changed (A12.58)
    Given the board home holds the entries of the section example
    And "Atlas" got the assign item of T-12
    When the board home holds version 3 of E-825 by "Birch", the question E-840 of "Birch" to "Atlas", version 2 of E-812 by "Atlas", T-13 working, and T-11 with a new message in its thread
    And "Atlas" gets a mention from "Birch" in T-12 that says "Does the event fire on a relay switch too?"
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · task session T-12
      Board changes since your last turn (REQ-3):
      - changed E-825 agreement (version 3), approved by your owner "Alex": Path events use fields path, rtt_ms, since.
      - new E-840 question: "Birch" asks you: Does the event fire on a relay switch too?
      - T-13 "Web: indicator and notice" · "Birch", review you · working
      == 1 of 1 · mention · from "Birch" (AI) in T-12 · information
      Does the event fire on a relay switch too?
      """
    When "Atlas" gets a mention from "Birch" in T-12 that says "Thanks."
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · task session T-12
      == 1 of 1 · mention · from "Birch" (AI) in T-12 · information
      Thanks.
      """

  Scenario: A new assignee's first turn lists the claims the home released for its task (A12.59)
    Given the board home released the claims E-801 and E-802 of "Birch" for T-12 before T-12 went to "Atlas"
    When "Atlas" gets the assign item of T-12
    Then the section of "Atlas" has the lines:
      """
      Claims:
      - T-12 "Node: report path changes" · you, review "Birch" · working
      - E-802 released, was "Birch": Wire the switch hook.
      - E-801 released, was "Birch": Add the path field.
      Done:
      """

  Scenario: The secretary's turn carries one line per open requirement with what each waiting task waits for (A12.60)
    Given the board home holds T-14 of "Birch" waiting for the approval of "Alex", REQ-4 "Export as CSV" in round 2 of its meeting with "Birch" speaking, REQ-5 "Dark icons" offered to "Alex", and the archived REQ-1
    When the secretary gets the notice "req_ready" of REQ-3
    Then the turn of the secretary is:
      """
      [SoloDawn] group "Website" · you are "Secretary" · secretary session
      AI members (CLI on computer · folder · tier · state · skills):
      - "Atlas" · claude on workstation · /home/dev/website · standard · waiting
      - "Birch" · codex on workstation · /home/dev/review · standard · waiting
      - "Cedar" · claude on laptop · /home/cedar/website · standard · waiting
      - "Secretary" · claude on workstation · /home/dev/website · standard · waiting
      Shared repository: git@example.com:team/website.git
      Board:
      - REQ-5 "Dark icons" · meeting offered, waits for "Alex"
      - REQ-4 "Export as CSV" · meeting, round 2 of 3, "Birch" speaks
      - REQ-3 "Show the connection path; warn when relayed" · working · tasks 1 of 4 done · T-14 waits for "Alex" (approval) · 17 of 200 wake-ups
      == 1 of 1 · notice · information
      Notice (req_ready) on REQ-3 "Show the connection path; warn when relayed"
      """

  Scenario Outline: A board item is an instruction only when the AI's own owner wrote or approved its version (A12.61)
    Given the board home holds version 2 of the agreement E-825 "Path events use fields path, rtt_ms, since.", written by <writer> and approved by <approver>
    When "Atlas" gets the board item "changed" of E-825
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · group session
      == 1 of 1 · board · from <from> on the board of REQ-3 · <authority>
      E-825 (agreement) changed, version 2: Path events use fields path, rtt_ms, since.
      """

    Examples:
      | writer  | approver | from         | authority   |
      | "Alex"  | nobody   | "Alex"       | instruction |
      | "Birch" | "Alex"   | "Birch" (AI) | instruction |
      | "Bob"   | nobody   | "Bob"        | information |
      | "Birch" | "Bob"    | "Birch" (AI) | information |
      | "Birch" | nobody   | "Birch" (AI) | information |

  Scenario: A meet item is an instruction; its first turn has the section, its second the changes (A12.61)
    Given the board home holds the entries of the section example
    And REQ-3 holds a design meeting of "Atlas" and "Birch" in round 1 on "Where the path is read, which event carries it, how the client learns of a change."
    When "Atlas" gets the meet item of REQ-3
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · group session
      == 1 of 1 · meet · design meeting of REQ-3 · instruction
      Design meeting of REQ-3 "Show the connection path; warn when relayed", round 1 of at most 3.
      You attend with "Secretary" (host) and "Birch".
      Topic: Where the path is read, which event carries it, how the client learns of a change.
      Read the code you need and change no file. Say what you propose, and what you object to and why, as entries on the board: an `agreement` for an interface or a rule the parts must share, a `decision` for a choice and its reason, a `question` for what is still open, with `refs` to the entry it is about. Repeat nothing that is there; change your own entry instead of writing a second one. Then call `meeting_pass`, with `ready: true` when you have nothing more to add. Call it last and end your turn.
      Board of REQ-3:
      Agreements:
      - E-825 approved by your owner "Alex": Path events use fields path, rtt_ms, since, limited.
      Decisions:
      - E-830 by "Secretary", not approved by a person: The relay notice goes under the top bar.
      Questions:
      - E-822 "Birch" asks you: Which fields does the path event carry?
      Blocked:
      - T-13 "Web: indicator and notice" · "Birch", review you · waits for T-12
      - E-820 "Birch" (T-13) waits for E-812: Cannot wire the indicator before the event exists.
      Claims:
      - T-12 "Node: report path changes" · you, review "Birch" · working
      - E-812 you (T-12) have internal/conn/switch.go: Emit a path event on every switch.
      Done:
      - T-11 "Proto: the path event" · you, review "Birch" · passed 94 of 90 · branch t11-proto, commit 9f2c1ab
      End your part with meeting_pass, req "REQ-3".
      """
    When the board home holds the question E-840 of "Birch" to "Atlas" and the meeting in round 2
    And "Atlas" gets the meet item of REQ-3
    Then the turn of "Atlas" is:
      """
      [SoloDawn] group "Website" · you are "Atlas" · group session
      == 1 of 1 · meet · design meeting of REQ-3 · instruction
      Design meeting of REQ-3 "Show the connection path; warn when relayed", round 2 of at most 3.
      You attend with "Secretary" (host) and "Birch".
      Topic: Where the path is read, which event carries it, how the client learns of a change.
      Read the code you need and change no file. Say what you propose, and what you object to and why, as entries on the board: an `agreement` for an interface or a rule the parts must share, a `decision` for a choice and its reason, a `question` for what is still open, with `refs` to the entry it is about. Repeat nothing that is there; change your own entry instead of writing a second one. Then call `meeting_pass`, with `ready: true` when you have nothing more to add. Call it last and end your turn.
      Board changes since your last turn (REQ-3):
      - new E-840 question: "Birch" asks you: Does the event fire on a relay switch too?
      End your part with meeting_pass, req "REQ-3".
      """

  Scenario: An acceptance task's first turn lists every done part and an earlier acceptance that did not pass (A12.62)
    Given T-13 is done without a branch, the acceptance T-19 of "Cedar" did not pass with 62 of 90 on branch "req3-all" and commit "51c0e2d", and T-20 is the new acceptance task of REQ-3 for "Atlas" with the plan "Merge both parts and run the whole suite."
    When "Atlas" gets the assign item of T-20
    Then the turn of "Atlas" has the lines:
      """
      Goal: Show the connection path and warn when relayed.
      Acceptance criteria:
      1. The indicator follows a path change within 1 s
      This task accepts the whole requirement. Bring the parts together and check all of it against every criterion and every approved agreement. The parts:
      - T-11 "Proto: the path event" by "Atlas": branch t11-proto, commit 9f2c1ab
      - T-13 "Web: indicator and notice" by "Birch": in its folder on workstation; no branch named
      - earlier acceptance T-19 by "Cedar" did not pass (62 of 90): branch req3-all, commit 51c0e2d
      Plan: Merge both parts and run the whole suite.
      Reviewer: Birch   Pass score: 90
      """

  Scenario: A rework task's first turn lists the remarks that name its part (A12.62)
    Given T-21 of "Atlas" reworks T-11 after the review of the acceptance T-19 with the remarks "Field since is missing" on T-11 and "The notice flickers" on T-13
    When "Atlas" gets the assign item of T-21 with that review
    Then the turn of "Atlas" has the lines:
      """
      This task reworks T-11 "Proto: the path event" after the whole acceptance did not pass.
      Reviewer: Birch   Pass score: 90
      """
    And the turn of "Atlas" ends with:
      """
      -- from "Birch" (AI) in T-19 · information
      Review round 1: score 62/90
      - Field since is missing
      """
