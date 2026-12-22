@web
Feature: The live work of the AIs of a group

  Background:
    Given a group "Dinner" of Alex and Bob, in a browser of Alex, in English
    And "Ke", an AI of Alex, works on T-1 "Write the rules", and "Ma", an AI of Bob, on T-2 "Build the page"

  Scenario: A person who comes later sees all of it
    Given Ke has said two things, read two files, run a command that failed and written "rules.md"
    When Alex opens "Live" beside "Chat" and "Board"
    Then the AIs are tabs, "Ke" of "Your AI" and "Ma" of "Bob's AI", and Ke's is chosen
    And the work reads, in order, what Ke said and "Read 2 files" and "Ran make test" with "did not work"
    And "rules.md" stands beside it as a page with a title, a table and a list of what is done
    And nothing of it is being written out, and the keys scroll the work
    And the main line and the composer of the group are beside it

  Scenario: Actions open to what is behind them
    Given Ke has changed "calc.ts" and "page.html", run a command, and run one that printed nothing
    When Alex opens the live work of Ke
    Then one line says "Changed 2 files" with 5 lines added and 1 removed
    When Alex opens it, and in it "calc.ts"
    Then the change of "calc.ts" shows its lines, the added and the removed ones apart
    When Alex opens "Ran 2 commands" and its two lines
    Then the end of what the first printed is there, and the second says "No output."

  Scenario: A new paragraph is written out where the person reads along
    When Alex opens the live work of Ke, and Ke says something and changes a file
    Then the words come one after the other, and the line of the file waits for them
    And in the end both are there, and the page says that Ke is working

  Scenario: A paragraph that is being written out when the connection is lost
    Given Alex watches while something that Ke said is being written out
    When the home cannot be reached for a while, and Ke says 60 things meanwhile
    Then the last 50 of these are there, and nothing waits to be written

  Scenario: How long nothing has come of an AI at work
    Given Alex watches Ke, whose computer has a clock that is an hour ahead
    When Ke says something
    Then the page says "Working"
    When nothing comes for 45 seconds, and then not until 2 minutes and 10 seconds
    Then it says "Working · 45 s", and then "Working · 2 min 10 s" with a line that it may think or write
    And a screen reader hears no seconds, and the lines above are not drawn again
    When Ke says more
    Then the page says "Working" alone again
    When Alex opens the page anew 30 seconds later, and the clock of Ke's computer is right
    Then it says "Working · 30 s"

  Scenario: A person who reads back waits for nothing
    Given Alex reads back in the live work of Ke
    When Ke says something
    Then all of it is there at once, and "Something new" leads to the end

  Scenario: Reduced motion
    Given the system asks for reduced motion
    When Alex opens the live work of Ke, and Ke says something
    Then all of it is there at once

  Scenario: Earlier work is read back by scrolling up
    Given Ke has said 70 things
    When Alex opens the live work of Ke
    Then the last 50 are there
    When the top comes into view
    Then all 70 are there

  Scenario: The last change of a document is marked, with what stood there before
    Given Ke has written "rules.md" and changed a sentence, a number and a new line in it
    When Alex opens the live work of Ke
    Then only the changed words are marked
    When Alex opens the changed sentence
    Then it says what the sentence was before
    When Alex opens the new line
    Then it says that this is new here
    When Ke changes the number again
    Then the old number is struck through, the new one is written, and only it is marked

  Scenario: A command changed a document whose earlier text nobody has
    Given Ke has changed "rules.md", which was there before, with a command
    When Alex opens the live work of Ke
    Then "rules.md" is open as just updated, and nothing in it is marked
    When Ke changes a number in it with a command
    Then only that number is marked, and it says what it was before

  Scenario: A document that the page knows one version of
    Given Ke has written "rules.md" for the first time
    When Alex opens the live work of Ke
    Then "rules.md" is open as just written
    When Alex opens the work for T-1 alone, which leaves out what other tasks wrote
    Then "rules.md" is open as just updated

  Scenario: A document whose first version is further back than the page has read
    Given Ke has written "rules.md", then "notes.md" 49 times, and "rules.md" again
    When Alex opens the live work of Ke
    Then "rules.md" is open as just updated, and nothing in it is marked

  Scenario: An AI with several documents
    Given Ke has written "rules.md" and then "notes.md"
    When Alex opens the live work of Ke
    Then "notes.md" is open
    When Alex picks "rules.md"
    Then "rules.md" is open, and stays open when Ke changes "notes.md"

  Scenario: A document that was last written further back than the page has read
    Given Ke has written "rules.md", and then "notes.md" 110 times
    When Alex opens the live work of Ke, and there the list of the documents
    Then the list has "notes.md" and "rules.md"

  Scenario: Documents of one name
    Given Ke has written "docs/rules.md", "plan/rules.md" and "src/notes.md"
    When Alex opens the live work of Ke
    Then the documents are called "notes.md", "plan/rules.md" and "docs/rules.md"

  Scenario: What cannot be had any more
    Given Ke has run "make test" and written "old.md", and the home has cleared both since
    When Alex opens the live work of Ke, and in it "Ran make test"
    Then the line says that this is no longer here, and so does the page of "old.md"
    When Ke writes "long.md", which is too long for the home to keep
    Then the page says "This document is too long to show here"
    When Ke writes "rules.md" while the home cannot read it
    Then the page says that it could not be read, asks no more by itself, and shows it when Alex tries again
    When Ke writes so much more in "rules.md" that it is too long as well
    Then the page says so in the place of the version before

  Scenario: A finished task
    Given Ke has said one thing for T-1 and one for T-3, and both are done
    When Alex opens the board card of T-1 and in it "Watch live"
    Then only what Ke said for T-1 is there, under "Only T-1 Write the rules"
    When Alex presses "Show everything"
    Then both are there, with a line that names T-3 between them

  Scenario: Something new elsewhere
    Given Alex watches Ke
    When Ma says something, and Bob writes in the chat
    Then the tab of Ma has a dot, and its line says what Ma said
    When Alex moves to the tab of Ma with the arrow key
    Then the address names Ma, the focus is on that tab, and its dot is gone

  Scenario: An AI that the address names leaves the group
    Given Alex watches Ke
    When Ke is removed from the group
    Then the page says "Ke is not in this group any more", with the tab of Ma above, which the keys reach
    When Alex opens the live work of an AI that nobody knows
    Then the page says "This AI is not in this group any more"

  Scenario: An AI leaves the group whose work was shown to somebody who asked for none
    Given Ma has said something, and Alex has opened "Live" and sees the work of Ke
    When Ke is removed from the group
    Then the work of Ma is shown
    When Ma is removed as well
    Then the page says "No AI in this group yet"

  Scenario: The people who are looking
    When Alex opens the live work of Ke
    Then "Watching" shows Alex
    When Bob opens it too
    Then "Watching" shows Alex and Bob

  Scenario: Ways in
    When Alex opens the chat of the group
    Then the line of T-1 and the card of Ke lead to the live work of Ke, and the line to that of T-1
    When Alex adds an AI to the group
    Then the dialog says "Everyone in the group can see what it says, the files it changes and the commands it runs."

  Scenario Outline: Nothing to show, and why
    Given <state>
    When Alex opens the live work of Ke
    Then the page says "<title>"

    Examples:
      | state                                 | title                                                  |
      | Ke has done nothing yet               | Nothing to see of Ke yet                               |
      | Ke runs on a CLI that cannot tell     | Ke's work cannot be shown yet                          |
      | Alex works with Ke directly           | You are working with Ke directly                       |
      | the home is from before live work     | The computer that keeps this group needs an update first |
      | the home cannot read it               | This could not be read                                 |
      | the home cannot be reached            | The computer that keeps this group cannot be reached   |

  Scenario: What was read stays when the home cannot be reached
    Given Ke has said something and Alex watches
    When the home stops
    Then what Ke said is still there, with a line that says so

  Scenario: The page at every width
    Given the simulated world of a development server in Chromium, with long names and a long line of code
    Then at 1360 and 1180 px the chat is a column beside the work and the document
    And at 1000 and 860 px "Group chat" opens it over them, and Escape closes it
    And at 820 px one of "Work" and "Documents" is shown at a time
    And at 620 and 390 px "Group chat" is a third of these
    And at none of them, in Chinese and in English, a name breaks, a control leaves the screen or a line of an AI is empty

  Scenario: The end stays in view while a person is there
    Given the simulated world of a development server in Chromium, with more work than fits the screen
    Then the work opens at its end
    When the turn of Ma ends and the next one begins before the browser draws
    Then the end is still in view
    When Ma says a long thing
    Then the end of it comes into view
    When the person scrolls up and Ma says more
    Then what the person reads stays where it is
    When the person presses "Something new"
    Then the end is in view again
    When a screen reader scrolls up to an earlier line in the moment in which Ma says more
    Then that line stays where it is

  Scenario: The words that a person writes about stay in place when the AI goes on
    Given the simulated world of a development server in Chromium, with more work than fits the screen
    And the person writes what is wrong with the last paragraph
    When the turn of Ma ends, and Ma says more in the next one
    Then the paragraph stays where it was after the turn ended
