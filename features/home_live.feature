Feature: Live work in the home of a group
  The home keeps the steps that the host of an AI sends, passes them on to the
  people who watch the group, lets every member read them back, and writes on
  a person's correction how far the AI is with it (planning/contracts/live.md).

  Background:
    Given a live home of Alex and Kim, with the AI "Nova" on Kim's laptop and the AI "Rune" on Alex's laptop

  Scenario: Steps reach the people who watch, and who comes later reads them back
    Given Alex's browser watches the live work
    When Kim's laptop puts these steps of "Nova":
      | n | k    | text          | more             |
      | 1 | say  | I start here. |                  |
      | 2 | act  | go test ./... | 3 packages pass  |
      | 3 | doc  | docs/rules.md | # Rules          |
    Then Kim's laptop is answered that the steps are kept
    And Alex's browser is pushed the live steps "1 say, 2 act+, 3 doc+"
    When Kim's laptop leaves the live home
    And Kim's browser reads 2 steps of "Nova" before 0
    Then the page holds the live steps "3 doc+, 2 act+" with more true
    When Kim's browser reads 2 steps of "Nova" before 2
    Then the page holds the live steps "1 say" with more false
    When Kim's browser reads the one step 3 of "Nova"
    Then the page holds that step with the text "# Rules"

  Scenario: A step is kept once, only from the host of its AI, and only members read it
    Given Alex's browser watches the live work
    When Kim's laptop puts step 1 of "Nova" saying "first"
    And Kim's laptop puts step 1 of "Nova" saying "again"
    And Alex's laptop puts step 2 of "Nova" saying "from another host"
    Then Alex's browser is pushed the live steps "1 say" and nothing after it
    And the live home holds of "Nova" only the words "first"
    And a stranger's browser that puts, watches or reads live work is refused with "forbidden"

  Scenario: The people who watch see who else does
    When Alex's browser starts to watch, the answer names "Alex"
    And Kim's browser starts to watch, the answer names "Alex, Kim"
    Then Alex's browser is told that "Alex, Kim" watch
    When Kim's laptop starts to watch, the answer names "Alex, Kim"
    And Kim's browser leaves the live home
    Then Alex's browser is told nothing more about who watches
    When Kim's laptop leaves the live home
    Then Alex's browser is told that "Alex" watch

  Scenario: A correction says how far the AI is with it
    Given Alex's browser follows the messages, one of which corrects "Nova" at a place in its work
    When Kim's laptop says that "Nova" was given the correction, at step 11
    Then the correction's row is pushed with "got" at step 11
    When Kim's laptop says that the turn of "Nova" with the correction was interrupted after 1 edits, at step 12
    Then the correction's row is pushed with "stopped" at step 12 and 1 edits
    When Kim's laptop says that the turn of "Nova" with the correction was completed after 2 edits, at step 13
    Then the correction's row is pushed with "done" at step 13 and 3 edits
    And no AI was woken by the correction's rows

  Scenario: Live work goes when the messages of its time go, and with the group
    When Kim's laptop puts a step of "Nova" from 91 days ago saying "old"
    And Kim's laptop puts a step of "Nova" from 89 days ago saying "recent"
    And daily retention runs on the live home
    Then the live home holds of "Nova" only the words "recent"
    When Alex deletes the group of the live home
    Then the live home holds no step of any AI
