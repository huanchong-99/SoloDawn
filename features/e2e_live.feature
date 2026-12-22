Feature: The live work of an AI between two people's computers
  Pat's computer keeps the group and Alex's AI Nova runs on Alex's computer, both as real nodes
  that meet through a rendezvous. Nova's CLI is scripted. What Pat and Alex see is what their
  browsers are sent.

  Background:
    Given Pat's computer keeps a group with Alex, whose AI "Nova" runs on Alex's computer
    And Pat watches the live work of the group

  Scenario: Pat sees what the AI says, does and writes while it works, and whoever comes later reads the same
    When Alex has Nova start a task, in which it runs its program, writes down the rules and holds
    Then Pat was sent this work of the task, while Nova still works on it:
      | step                     |
      | run node bill.js         |
      | say I write the rules.   |
      | edit docs/rules.md +3 -0 |
      | doc docs/rules.md        |
    And Pat opens the document and reads "Split the total evenly.", and the program's output and reads "30 each"
    When Nova goes on and ends its task
    Then Pat was sent this work of the task:
      | step                     |
      | run node bill.js         |
      | say I write the rules.   |
      | edit docs/rules.md +3 -0 |
      | doc docs/rules.md        |
      | say The rules are ready. |
      | end completed, 1 edits   |
    And Pat reads the same steps back
    And Alex, whose browser opens the page only now, reads the same steps back

  Scenario: Pat's correction waits for Alex, and then changes the document before the task goes on
    Given Alex has Nova start a task, in which it writes the rules and works on until it is interrupted
    When Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    Then Alex is asked, and Nova has not been given the correction
    When Alex agrees
    Then the correction is done with 1 edit
    And Nova was given the correction in a turn that reads:
      """
      == 1 of 1 · mention · from "Pat" in T-1 · instruction
      About these words in "docs/rules.md": "Split the total evenly."
      No, by person: Kim had no wine.
      """
    And Nova ends its task
    And Pat was sent this work of the task:
      | step                              |
      | say I write the rules.            |
      | edit docs/rules.md +3 -0          |
      | doc docs/rules.md                 |
      | end interrupted, 1 edits          |
      | msg the correction                |
      | edit docs/rules.md +3 -3          |
      | doc docs/rules.md                 |
      | end completed, 1 edits            |
      | say I go on with the program.     |
      | end completed, 0 edits            |
    And Pat opens the document and reads "Split the total by person."

  Scenario: A second correction interrupts the first, and what Nova changed for the first still counts
    Given Alex has Nova start a task, in which it writes the rules, changes them for Pat and works on until it is interrupted again
    And Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    And Alex agrees
    When Nova has changed the document, and Alex corrects "Split the total by person." in it with "Say what a person owes."
    And Nova ends its task
    Then Pat was sent this work of the task:
      | step                          |
      | say I write the rules.        |
      | edit docs/rules.md +3 -0      |
      | doc docs/rules.md             |
      | end interrupted, 1 edits      |
      | msg the correction            |
      | edit docs/rules.md +3 -3      |
      | doc docs/rules.md             |
      | end interrupted, 1 edits      |
      | msg Alex's correction         |
      | say The rules say so already. |
      | end completed, 0 edits        |
      | say I go on with the program. |
      | end completed, 0 edits        |
    And the correction is done with 1 edit
    And Alex's correction is done with 0 edits

  Scenario: Nova finishes the task in the turn of a second correction, and the first is done as well
    Given Alex has Nova start a task, in which it writes the rules, changes them for Pat and, interrupted again, finishes the task at once
    And Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    And Alex agrees
    When Nova has changed the document, and Alex corrects "Split the total by person." in it with "Say what a person owes."
    And Nova ends its task
    Then Pat was sent this work of the task:
      | step                          |
      | say I write the rules.        |
      | edit docs/rules.md +3 -0      |
      | doc docs/rules.md             |
      | end interrupted, 1 edits      |
      | msg the correction            |
      | edit docs/rules.md +3 -3      |
      | doc docs/rules.md             |
      | end interrupted, 1 edits      |
      | msg Alex's correction         |
      | say The rules say so already. |
      | end completed, 0 edits        |
    And the correction is done with 1 edit
    And Alex's correction is done with 0 edits

  Scenario: Pat corrects the document of a finished task, and the correction is done when Nova has changed it in a new one
    Given Alex has Nova start a task, in which it writes the rules, and for Pat another one, in which it changes them and holds
    And Nova ends its task
    When Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    And Alex agrees
    Then Pat was sent this work of Nova's next task, and the correction is not done:
      | step                     |
      | edit docs/rules.md +3 -3 |
      | doc docs/rules.md        |
    When Nova goes on and ends its task
    Then the correction is done with 1 edit

  Scenario: Alex's correction comes before Nova has read the task for Pat's, and Pat's is still done as Pat said
    Given Alex has Nova start a task, in which it writes the rules, and for Pat another one, which it changes them in after an interruption at its very start
    And Nova ends its task
    And Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    And Alex agrees
    When Nova is given the task "Write: Split the total by person.", and Alex corrects "Split the total evenly." in the document with "Say what a person owes."
    And Nova ends its task
    Then Nova was told "Write: Split the total by person." again in the turn that goes on
    And Pat was sent this work of the task:
      | step                     |
      | end interrupted, 0 edits |
      | edit docs/rules.md +3 -3 |
      | doc docs/rules.md        |
      | end completed, 1 edits   |
    And the correction is done with 1 edit

  Scenario: Pat's correction that Alex refuses never reaches the AI
    Given Alex has Nova start a task, in which it runs its program, writes down the rules and holds
    When Pat corrects "Split the total evenly." in the document with "No, by person: Kim had no wine."
    And Alex refuses
    And Nova goes on and ends its task
    Then Nova was given nothing of the correction, and the correction says nothing of Nova

  Scenario: Pat has every step once and in order after the connection between the computers was gone
    Given Alex has Nova start a task, in which it counts to four
    And Pat was sent this work of the task:
      | step     |
      | say One. |
    When Pat's computer is off while Nova says two and three
    And Pat's computer is on again, and Pat's browser opens the page again and is sent what was said meanwhile
    And Nova goes on and ends its task
    Then Pat has this work of the task:
      | step                   |
      | say One.               |
      | say Two.               |
      | say Three.             |
      | say Four.              |
      | end completed, 0 edits |
