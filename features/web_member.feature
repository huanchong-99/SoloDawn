@web
Feature: Member panel and adding an AI to a group
  The side panel of a group's chat shows its AI members, each as a summary that opens in place,
  its human members, and a dialog for adding a registered AI from one of the owner's connected
  computers, each AI in a folder of its computer; the dialog that creates a group adds people
  and AIs the same way
  (planning/contracts/rows.md section 2, planning/contracts/commands.md sections 1.1 and 2;
  acceptance tests A2.1, A2.10, A3.1 and A3.4 as seen in the client).

  Background:
    Given a group "Website" homed on "workstation", open in a browser of its owner in English

  Scenario: AI member cards show secretary, working, waiting, sleeping, limited and offline states
    Given the group has a secretary, a working AI on T-12, a waiting AI on T-13, Mina's AI on T-11, and a dormant AI
    Then the AI section header reads "AI · 5" and places the secretary first with the secretary mark
    And the cards show "Waiting · 2 items waiting on you", "Working · T-12 Fix review remarks", "Waiting · T-13 waiting for your approval", "Waiting · T-11 waiting for Mina's approval" and "Sleeping · wakes when @mentioned"
    And the computers read "workstation · group home", "laptop · direct" and "windows · relayed, limited"
    And the accounts read "Personal subscription · takes orders from owner", "Team plan · takes orders from owner" and "API key"
    And owned AI cards link to "Open terminal" when direct and disable "Open terminal" when relayed or offline, while Mina's AI shows none
    And the cards show a window usage bar where reported
    When the dormant AI wakes to work and two other AIs go offline and hit a limit
    Then those cards update to "Working", "Offline" on a computer that is still reached, reading "windows · relayed, limited", and "Limited"

  Scenario: An AI card is its summary until its owner opens it
    Given the group has "Claude Code" on the model "Opus" with 18 percent of its quota used, "Night Codex" on "gpt-5.4" with 3 turns today, and "Codex" on the default model of its CLI
    Then each card has a button named for its details that is not expanded and controls details that are hidden
    And the summaries read "Opus" with "Quota used 18%", "Codex · gpt-5.4" with "Turns today: 3" (the whole "All Codex turns today 3" as its title), and "CLI default model"
    When the owner presses "Details of Claude Code"
    Then the details of "Claude Code" are shown, its button is expanded and its summary leaves the quota to the details, and "Night Codex" stays closed
    When the owner presses "Details of Claude Code" again
    Then the details of "Claude Code" are hidden, its button is not expanded and its summary shows the quota again

  Scenario: The card of an AI that its owner drives is open, for the hand-back
    Given the owner drives "Claude Code", and Mina drives "Mina Claude"
    Then the card of "Claude Code" is open without a press, with "Hand back" and "Messages to it are queued until you hand back"
    And the card of "Mina Claude", which is not the owner's, is closed
    When the owner presses "Details of Claude Code"
    Then the card of "Claude Code" is closed, and stays closed while the owner drives

  Scenario: A closed card says what needs its owner
    Given "Codex" of "workstation" is limited with its sign-in expired, and "Claude Code" is limited with all of its quota used
    Then both cards are closed
    And the card of "Codex" reads "Limited · no working sign-in or API key" and shows "Codex has no working sign-in or API key." with the button "Done — check"
    And the card of "Claude Code" reads "Limited" and its summary shows "100%" in the danger tone

  Scenario: The head of the AI section leads to the group's details
    Then the head of the AI section offers "Group details" and then "Add AI"
    When the group's details lie 448 px under the top of the side panel and the owner presses "Group details"
    Then the side panel scrolls down by 448 px, smoothly, focus is on the group's details and a tint fades away over them

  Scenario: In a browser a card opens in place, from the keyboard too, and nothing moves under reduced motion
    Given the client runs in Chromium at 1440 by 900 px with a group of three AIs
    Then the three cards are closed and the heading of the group's details is in view without scrolling
    When the owner tabs from "Add AI" to the way to the first AI's work and the card's button and presses Enter
    Then the first card is open, and each part under it starts where it was and slides to its place by transform alone
    And the next Tab stop is inside the open card
    When the owner goes back to the first card's button and presses Space
    Then the first card is closed, the parts under it slide up as what leaves does, and after the way to its work the next Tab stop is the second card's button
    When the system asks for reduced motion and the owner presses the first card's button and "Group details"
    Then the first card is open, nothing was animated, the side panel scrolled at once and focus is on the group's details
    And the next Tab stop is inside the group's details
    And at 1920, 1440, 820 and 375 px no part of the side panel reaches past its edges

  Scenario: The people list shows names and roles, and nothing about being online
    Given the group also has "Mina" as an admin and "Sam" as a member
    Then the people section reads "People · 3"
    And the people list shows "Alex · You · Owner", "Mina · Admin" and "Sam" with no state

  Scenario: Below 1024 px the member panel opens and closes from the chat header
    Given the chat is reopened on a screen 820 px wide
    When the owner opens "People and details"
    Then the side panel is open with the member list and the chat behind it is inert
    When the owner opens "Add AI" and presses Escape in the dialog
    Then the dialog closes and the side panel stays open
    When the owner presses "Close the panel"
    Then the side panel closes and focus returns to "People and details"

  Scenario: Adding an AI reads connected computers, suggests a free name and sends host.join
    Given the group has no secretary yet and a second computer "laptop" is connected
    When the owner opens "Add AI"
    Then "Claude Code · workstation" says "In this group · adds another member" and is selectable again and "Codex · workstation" is disabled as "Choose an account type on the Computers page first"
    And "Claude Code · workstation" is initially chosen with name "Claude Code 2" and the owner chooses "Codex · laptop"
    When the owner sets the work share to "Less", toggles "Make this AI the group's secretary" on and off, then checks it and names the AI "Lead Secretary"
    Then the work share is offered only while the AI is not the secretary, and keeps "Less"
    When the owner submits the add-AI dialog
    Then "laptop" receives a signed "host.join" for "codex" named "Lead Secretary" with secretary true and the work share kept
    And the dialog closes and the new AI card "Lead Secretary" appears in the panel

  Scenario: The folder list says which AI of the group has a folder, and a folder of another group cannot be chosen
    Given on "workstation" Claude Code of this group works in "/home/dev/website" and an AI of the group "Docs" in "/home/dev/notes"
    When the owner opens "Add AI" with "Claude Code · workstation" chosen
    Then the folder shows "/home/dev/website" with "Change", "Add AI" is enabled, and the dialog says the folder is shared with Claude Code and takes one task at a time
    When the owner opens its folder list
    Then "/home/dev/website" is pre-highlighted and says "Claude Code works here too", and "/home/dev/notes" cannot be chosen and says "Taken by the group Docs"
    When the owner closes the list without confirming
    Then the folder still shows "/home/dev/website" with "Change"
    When the owner reopens its folder list, types "/home/dev/notes" as another folder and takes it
    Then the list says "This folder belongs to the group Docs. Choose another one." and the folder stays "/home/dev/website"
    When the owner clears the typed folder and presses "Use this folder"
    Then the folder list closes and the folder stays "/home/dev/website" with "Change"

  Scenario: A group is created with a person and two AIs, each in its folder, the first AI the secretary
    Given "Mina" is in the group "Website" on "workstation", and a second computer "laptop" is connected
    When the owner opens "New group" from the group list
    Then the dialog offers "Mina" and the four AIs, with "Codex · workstation" and "Claude Code · laptop" disabled and their computers before their reasons
    When the owner ticks "Mina", "Claude Code · workstation" and "Codex · laptop"
    Then each AI shows "No folder chosen" with "Choose", "Create group" is disabled, "Claude Code" is the secretary, "Codex" is not, and each secretary choice is named for its AI
    When the owner confirms the pre-highlighted folder for each AI
    Then each AI has the newest folder that no other group has, with "Change", and "Create group" is enabled
    And only "Codex", not the secretary, offers a work share, at "Normal"
    When the owner chooses "GPT-5.4" with the level "high" for "Codex"
    Then the work share of "Codex" becomes the model's suggestion "More"
    When the owner makes "Codex" the secretary
    Then "Codex" offers no work share and "Claude Code" offers its own again, at "Normal"
    When the owner names the group "Studio" and themself "Alex", and creates it
    Then the home makes "Studio", adds Mina, and each computer receives a signed "host.join" with the AI's folder, model, level and work share, "Codex" as the secretary
    And the chat of "Studio" opens with Mina and the two AIs

  Scenario: A folder that is another group's, refused by the AI's computer, is reported with that group
    Given a second computer "laptop" is connected
    When "laptop" refuses "host.join" with "conflict" naming the group "Docs" and the owner submits "Codex · laptop"
    Then the dialog stays open and says the folder is the workspace of another group, in the words of the computer that name "Docs"

  Scenario: A name that a member of the group has is refused by the dialog, and nothing is sent
    Given a second computer "laptop" is connected
    When the owner opens "Add AI", chooses "Codex · laptop", names the AI "Claude Code" and submits
    Then the dialog stays open and says "That name is already used in this group." and "laptop" receives no "host.join"
    When the owner names the AI "Helper" and submits
    Then "laptop" receives a signed "host.join" for "codex" named "Helper" and the dialog closes

  Scenario: Two members of a new group cannot have one name, and nothing is sent
    Given the owner is on the group list
    When the owner opens "New group", ticks "Claude Code · workstation", names the group "Studio" and themself "Claude Code", and creates it
    Then the dialog stays open and says "Two members cannot have one name: change one of the names." and the home receives no command
    When the owner names themself "Alex" and creates it
    Then the home makes "Studio" and the chat of "Studio" opens

  Scenario: A group whose second person is refused says where it stopped, and opens all the same
    Given "Mina" and "Sam" are in the group "Website" on "workstation", and the home no longer has a log of "Sam"
    When the owner opens "New group", ticks "Mina", "Sam" and "Claude Code · workstation", names the group "Studio" and themself "Alex", and creates it
    Then the dialog stays open and says "Mina" was "Added", "Sam" was refused with "Not in any of your groups on this computer any more: invite them by code or link." and "Claude Code" is "Not sent: an earlier step was refused"
    And the dialog says "The group exists, but not everyone could be added. Add them again from its member panel." and its button reads "Open the group" with no "Cancel"
    And the home made "Studio" and added Mina and tried Sam, and "workstation" received no "host.join"
    When the owner presses "Open the group"
    Then the chat of "Studio" opens with Mina and without Sam

  Scenario: A group whose second AI is refused for its folder says so beside it, and the earlier ones stay added
    Given "Mina" is in the group "Website" on "workstation", and "laptop" is connected and refuses "host.join" with "not_found"
    When the owner opens "New group", ticks "Mina", "Claude Code · workstation" and "Codex · laptop", names the group "Studio" and themself "Alex", and creates it
    Then Mina and "Claude Code" are "Added" and "Codex" says "There is no such folder on that computer."
    And both computers received "host.join" and the button reads "Open the group"

  Scenario: An unreachable group home from the AI's computer is reported clearly
    Given a second computer "laptop" is connected
    When "laptop" refuses "host.join" with "home_unreachable" and the owner submits "Codex · laptop"
    Then the dialog stays open and says "The AI's computer cannot reach this group's home right now. Try again when both are online."

  Scenario: A lost AI computer and disabled Add AI states explain why
    Given a second computer "laptop" is connected
    When the owner opens "Add AI" and "laptop" disconnects before the owner submits
    Then no command is sent to "workstation" and the dialog says "Not sent: the AI's computer cannot be reached."
    When the owner closes the dialog and becomes a non-admin member
    Then the member adds an AI from their connected computer
    When the group home disconnects
    Then the "Add AI" button is disabled with reason "Cannot reach the group home."

  Scenario: A new AI follows the computer's defaults
    Given on "workstation" Claude Code has defaults "Opus", "high", More and "Go backend" and is not in the group yet
    When the owner opens "Add AI", sees "No folder chosen" on "Claude Code · workstation", and confirms its folder
    Then the switch "Use this computer's defaults" is on, with "Model: Opus · Thinking: high · Work share More · Go backend" under it
    And no model, level or work share field is shown
    When the owner submits the add-AI dialog
    Then "workstation" receives a signed "host.join" with follow and no model, effort, tier or skills

  Scenario: A second Claude Code in the group starts with its own setting
    Given on "workstation" Claude Code has defaults "Opus", "high", More and "Go backend" and the group already has a Claude Code member from "workstation"
    When the owner opens "Add AI" and chooses "Claude Code · workstation"
    Then the switch is off, with the note that a second one usually runs another model
    And the model field shows "Opus" and the work share More
    When the owner chooses model "Haiku" and submits the add-AI dialog
    Then "workstation" receives a signed "host.join" with model "haiku" and no follow
