@web
Feature: Correcting an AI in its live work

  Background:
    Given a group "Dinner" of Alex and Bob, in a browser of Alex, in English
    And "Ke", an AI of Alex, works on T-1 "Write the rules", and "Ma", an AI of Bob, on T-2 "Build the page"
    And Ke has said "I split by heads." and written "rules.md", and Ma has said "Nearly done."

  Scenario: A person says what is wrong with words of a document
    Given Alex has opened the live work of Ke
    When Alex selects "by heads" in the document
    Then "This is wrong" is offered
    When Alex presses it
    Then a box quotes the words, has the focus, and sends nothing while it is empty
    When Alex writes "By dishes." and presses Enter
    Then the message is in the thread of T-1 and names the task, the version, the document and the words
    And the box is gone, and the keys scroll the document again
    And the work shows "You corrected Ke" with the document, the words and "Sent to Ke"

  Scenario: Accepting a candidate of an input method in Safari
    Given Alex writes about "by heads" in the document of Ke
    When Alex presses the Enter that accepts a candidate, as Safari reports it
    Then nothing is sent
    When Alex presses Enter again
    Then the correction is sent

  Scenario: Leaving the box
    Given Alex writes about "by heads" in the document of Ke
    When Alex presses Enter while an input method composes
    Then nothing is sent
    When Alex presses beside the box
    Then what Alex wrote is still there
    When Alex presses Escape
    Then the box is gone, and nothing was sent
    When Alex opens it again and presses beside it before writing
    Then the box is gone as well

  Scenario: A home that does not take it
    Given Alex writes about "by heads" in the document of Ke
    When Alex sends it to a home that refuses
    Then the box says so and keeps what Alex wrote

  Scenario: The text changes while a person writes about it
    Given Alex writes about "by heads" in the document of Ke
    When Ke writes "rules.md" again and says more
    Then the document waits, and what Alex wrote is still there
    When Alex sends it
    Then the message names the version that Alex saw
    And the document is the new one

  Scenario Outline: How far the AI is with a correction
    Given Alex has corrected Ke
    When the home says "<fix>" with <edits> files changed
    Then the chat and the live work say "<words>", and a screen reader hears it
    And the way to the change is there: "<way>"

    Examples:
      | fix     | edits | words                             | way |
      | got     | 0     | Ke has it and is working on it    | no  |
      | done    | 1     | Ke made the change                | yes |
      | done    | 0     | Ke answered, no file change seen  | no  |

  Scenario: An AI that made the change and goes on with its task
    Given Alex has corrected "rules.md" of Ke, who has got it
    When Ke changes "notes.md"
    Then the chat and the live work say "Ke has it and is working on it"
    When Ke changes "rules.md" and goes on
    Then the chat and the live work say "Ke changed it, still working", with the way to the change
    When the turn of Ke ends
    Then the chat and the live work say "Ke made the change", with the way to the change

  Scenario: A second correction while the AI goes on after the first
    Given Alex has corrected "rules.md" of Ke, who has changed it and goes on
    When Alex corrects another line of it, which interrupts Ke, and Ke goes on at once
    Then the chat, the work and the signs beside the words say of the first "Ke changed it, still working", with the way to the change, and of the second "Ke has it and is working on it"
    When Alex opens the chat alone
    Then it says the same of both
    When Alex opens the work anew after Ke has said 48 things more
    Then the work begins after the first correction, and has the second where Ke got it
    When Ke is paused
    Then the chat says of the first "Ke did not finish this turn"

  Scenario: Two corrections of a finished document, for each of which the AI starts a task
    Given Alex has corrected two lines of "rules.md" of Ke, whose task is done, and Ke has a task for each of them
    When Ke changes the document in the first task
    Then the chat, the work and the signs beside the words say of both "Ke has it and is working on it"
    And the change gives no reason
    When the turn of the first task ends
    Then they say of the first "Ke made the change", with the way to it, and of the second still "Ke has it and is working on it"
    And the change gives "By dishes." as its reason
    When Ke changes the document in the second task
    Then the chat and the work say of the second "Ke changed it, still working", with the way to it
    And the change gives "Not the wine." as its reason
    When the turn of the second task ends
    Then the chat and the work say of both "Ke made the change"
    And the change still gives "Not the wine." as its reason

  Scenario: Where a correction stands in the work
    Given Alex has corrected Ke, by a clock that is an hour behind
    Then the correction stands at the end of the work
    When the words arrive that Ke wrote before it got the correction
    Then the same card makes room for them and slides to its place after them
    When Ke gets the correction, and says more
    Then the correction stands between the two
    When Alex opens the work anew
    Then the correction stands between the two there as well

  Scenario: A correction that the chat has not read back to
    Given Alex has corrected Ke, who has got it, and 60 messages came to the chat since
    When Alex opens the live work of Ke
    Then the correction stands where Ke got it

  Scenario: To a document that is further back than the page has read
    Given Alex has corrected "rules.md" of Ke, who has written "notes.md" 60 times since
    When Alex opens the live work of Ke and presses the quote in it
    Then "rules.md" is open

  Scenario: To what the AI changed
    Given Alex has corrected Ke, who wrote "rules.md" again and is done
    When Alex presses "See the change" in the chat
    Then the live work of Ke opens at the document, where the new words are marked
    When Alex opens the new words
    Then it says what stood there, and "You said: By dishes."
    When Alex presses the quote in the work
    Then the document is shown again

  Scenario: An AI of somebody else
    Given Alex has opened the live work of Ma
    When Alex writes "Is it?" about "Nearly done."
    Then the box says that Ma follows this once Bob agrees
    When Alex sends it, and the home asks Bob
    Then the chat shows one entry, "Waiting for Bob to agree", and does not offer to go first
    When Bob refuses
    Then it says "Bob did not agree"

  Scenario: An owner who does not answer in time
    Given Alex has corrected Ma, and the home has asked Bob
    When the time to answer is over
    Then the chat and the live work say "Nobody agreed in time, Ma was not given it"

  Scenario: Somebody wants to correct an AI of the reader
    Given Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex
    When Alex opens the live work of Ma
    Then a card over the work says "Bob wants to correct your Ke" with the document, the whole passage and all that Bob wrote
    And the tab of Ke says "Waiting for you to agree", and the strip over the chat does not ask as well
    When Alex presses "Let Ke do it"
    Then the card is confirmed and gone, and the focus is on the live work

  Scenario: The same question outside of the live work
    Given Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex
    When Alex opens the chat
    Then the strip says "Bob wants to correct Ke." with the document and the whole passage
    And the chat has one entry for it, with the document, the whole passage and all that Bob wrote
    When Alex follows the strip
    Then the focus is on "Let Ke do it"
    When Alex presses "No"
    Then the entry says "You said no, Ke was not given it"

  Scenario: What is waited for in all groups
    Given Bob has written 40 lines about a long passage of "docs/plans/rules.md", and the home asks Alex
    When Alex opens the group list
    Then what waits there has the document and the whole passage

  Scenario: With a mouse
    Given the simulated world of a development server in Chromium, with the live work of an AI of the reader
    When the person points at a paragraph
    Then "This is wrong" stands at its right edge, inside the page
    When the person points at a row of the table
    Then it covers no words of the row
    When the person drags over words that go on in the next paragraph
    Then it stands under the last of them
    When the person presses it
    Then the box stands beside the words and covers none of them, and these are marked
    When the page scrolls
    Then the box stays beside the words
    When the person sends "By dishes."
    Then a note beside the paragraph says "Sent to Ke" and covers no words

  Scenario: The signs beside the words
    Given the simulated world of a development server in Chromium, with the live work of an AI of the reader
    When there are one, two and three corrections of the paragraphs and rows of its document
    Then each has its sign, and no word stands elsewhere than before
    And at 1360, 1024, 768 and 375 px, in English and in Chinese, no sign covers a word or a sign beside other words, or leaves the page

  Scenario: On a phone
    Given the simulated world on a phone, with the live work of an AI of the reader
    When the person taps a paragraph
    Then "This is wrong" stands at its right edge, inside the page
    When the person selects words
    Then it stands well away from them, where the menu of the system does not come
    When somebody else asks to correct that AI, and the person goes to the chat
    Then the strip over the chat shows all of the words on the screen
