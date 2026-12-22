@web
Feature: In-page notifications of the web client
  Live events that need or mention this browser's reader appear in the shell's overlay layer while
  the reader is outside that group's main line: approvals, decisions, briefs and confirmations
  waiting on the reader in dawn, and mentions and completed tasks in calm neutral (planning/product-rules.md R-34,
  planning/contracts/commands.md section 1.7). Opening a notification navigates to the group's chat
  and focuses its card or message; resolving a card, dismissing a notification, or waiting out a
  transient notice removes it cleanly.

  Background:
    Given the groups "Website" and "Docs" read in a browser of their owner, set to English

  Scenario: Blocking cards appear in dawn on other pages, jump to the card on Open, and clear when resolved
    Given the person opens the client at "#/nodes"
    Then the polite live region of notifications is in the page, empty, for the rows already held
    When "Codex" posts a pending approval in "Website" and a pending approval for "Mina"
    Then the notification layer shows one warm notification "Approval · Time the path change in a browser." for "Website · Codex"
    When "Secretary" posts a pending decision and a pending brief in "Website"
    Then the notification layer shows the approval, "Your call · Where should the path appear?" and "Confirm start · Show connection paths"
    When the approval card in "Website" is approved on another device
    Then the approval notification disappears, leaving the decision and the brief
    When the person clicks "Open" on the brief notification
    Then the chat of "Website" opens with focus on the "Confirm & start" button and no notifications remain

  Scenario: A blocking card posted while the person is on the board appears there and opens at its card
    Given the person opens the board of "Website"
    When "Codex" posts a pending approval for task 12 in "Website"
    Then the notification layer shows one warm notification "Approval · Time the path change in a browser." for "Website · Codex"
    When the person clicks "Open" on the approval notification
    Then the board of "Website" shows the approval with focus on its "Approve" button, and no notifications remain

  Scenario: A confirmation the home asks of the AI's owner appears in dawn and opens on its Confirm button
    Given the person opens the client at "#/nodes"
    When the home asks in "Website" whether "Mina" may direct "Codex", and whether she may direct an AI of her own
    Then the notification layer shows one warm notification "Confirm · Let Codex act on the request from Mina." for "Website · Codex"
    When the person clicks "Open" on the confirmation notification
    Then the chat of "Website" opens with focus on the "Confirm" button of that card

  Scenario: A notice of the home that mentions the reader says in its own words what happened
    Given the person opens the client at "#/settings"
    When task 12, which "Codex" does, stops after repeated failures, and the sign-in of "Claude Code" fails
    Then the notification layer shows two red notifications: "Task T-12 stopped after repeated failures." for "Website · Codex" and "Claude Code has no working sign-in or API key." for "Website · Claude Code"
    When the person clicks "Open" on the stopped task
    Then the board of "Website" opens with focus on task 12's card

  Scenario: Mentions and completed tasks pause under focus or pointer, auto-dismiss after leaving, and yield to blocking cards
    Given the person opens the client at "#/settings"
    When "Codex" mentions the owner in "Website" with "Check `path.go` first" and "Secretary" posts a summary for task 12
    Then the notification layer shows two calm notifications: "Mentioned you · Check `path.go` first" and "Task done · T-12 Show connection path"
    When the person clicks "Dismiss notification" on the mention notification
    Then only the task-done notification remains
    When keyboard focus lands on "Open" of the task-done notification and 8 seconds pass
    Then the task-done notification stays visible with focus on its "Open" link
    When the pointer enters the task-done notification, focus leaves it, and 8 seconds pass
    Then the task-done notification stays visible
    When the pointer leaves the task-done notification and 8 seconds pass
    Then no notification is shown and the empty live region stays
    When "Codex" posts a pending approval in "Website", mentions the owner with "Look here", and "Secretary" posts a pending decision and a pending brief
    Then the mention yields its place so the approval, the decision and the brief stay visible

  Scenario: Main-line arrivals in the open chat stay quiet while thread mentions and other groups notify
    Given the person opens the client at "#/groups/rZNvy-1jH6Z-BcPqA5U5BQ"
    When "Codex" posts a pending approval in "Website" and mentions the owner in the main line of "Website"
    Then no notification is shown
    When "Codex" mentions the owner inside task 12's thread in "Website" and "Mina" mentions the owner in "Docs"
    Then the notification layer shows the thread mention for "Website · Codex" and the mention for "Docs · Mina"
    When the person clicks "Open" on the thread mention notification
    Then the board of "Website" opens with focus on task 12's card, and the other notification stays

  Scenario: Main-line arrivals stay quiet beside the live work, where the chat of the group is in view
    Given the person opens the live work of "Website" on a screen that has the chat beside it
    When "Codex" posts a pending approval in "Website" and mentions the owner in the main line of "Website"
    Then no notification is shown
    When "Codex" mentions the owner inside task 12's thread in "Website"
    Then the notification layer shows the thread mention alone

  Scenario: On a phone the live work has the chat as a tab, and main-line arrivals notify until it is open
    Given the person opens the live work of "Website" on a phone
    When "Codex" mentions the owner in the main line of "Website"
    Then the notification layer shows that mention
    When the person chooses "Group chat" there
    Then no notification is shown
    When "Codex" mentions the owner in the main line of "Website" again
    Then still no notification is shown

  Scenario: A tab that another tab holds shows no notification until the person uses it here
    Given the client is open at "#/nodes" in a tab while another tab of this browser holds the connection
    When "Codex" posts a pending approval in "Website"
    Then no notification and no notification layer is drawn, only the other-tab page
    When the person chooses "Use here" and "Codex" then posts another pending approval in "Website"
    Then the notification layer shows that approval for "Website · Codex"

  Scenario: The states sheet lists notify at the shell's layer mounting point
    Given a development server
    When the person opens the states sheet
    Then the mounting points show "notify · 10" at "layer" and notifications translate to Chinese
