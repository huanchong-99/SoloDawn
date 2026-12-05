@web
Feature: Installing the client as an app
  The client installs as an app of its own, with its own window and icon (web/README.md,
  "Installed app"). The manifest gives Chromium what it installs from; on iPhone, iPad and Safari
  for macOS the browser's own menu installs it. Settings has an App card that offers the install
  the way this browser allows it, and the card is not shown in the installed app itself. An app
  installed from Safari keeps its own storage, apart from Safari, so it starts as a new browser:
  the card says so, and how it is brought in.

  Background:
    Given a browser set to English

  Scenario: The manifest names the app, its scope and its icons
    When the manifest and the page head are read
    Then the manifest has start URL and scope "./", omits id so subpaths get distinct app ids, and has display "standalone" and name "SoloDawn"
    And its icons are the SVG, PNGs of 192 and 512 pixels, and a maskable PNG of 512 pixels, each file of its size
    And the page head links an Apple touch icon of 180 pixels and names the app "SoloDawn"

  Scenario: Chromium's install prompt is shown from Settings
    Given a Chromium browser that has offered to install the app
    When the person opens the client at "#/settings"
    Then the App card reads "Install SoloDawn" with an "Install" button
    When the person presses "Install" and accepts the browser's dialog
    Then the browser's dialog was shown once
    And the App card reads "Installed"

  Scenario: A failed install prompt falls back to the browser menu
    Given a Chromium browser whose install prompt rejects
    When the person opens the client at "#/settings"
    And the person presses "Install"
    Then the App card reads "Install from the browser" with no button

  Scenario Outline: Without a prompt, the App card says how this browser installs it
    Given <browser> that has not offered to install the app
    When the person opens the client at "#/settings"
    Then the App card reads "<title>" and "<steps>" with no button
    And the App card's note is "<note>"

    Examples:
      | browser           | title                     | steps                                                                            | note                       |
      | a Chrome browser  | Install from the browser  | choose Install in the address bar                                                | none                       |
      | Safari on a Mac   | Add to Dock               | In Safari on macOS Sonoma 14 or later, choose File › Add to Dock.                | Safari's "Open in Web App" |
      | an iPhone browser | Add to Home Screen        | Tap Share, then Add to Home Screen.                                              | Safari's "Open in Web App" |
      | a Firefox browser | Not offered automatically | Firefox on Windows (143+, or 150+ from Microsoft Store, via Add tab to taskbar)  | none                       |

  Scenario: With accounts, the note says to sign in from the installed app
    Given an iPhone browser that has not offered to install the app
    And the service has accounts
    When the person opens the client at "#/settings"
    Then the App card's note is "sign in when asked and confirm it as a new device from one you already use."

  Scenario: The installed app shows no App card
    Given an iPhone Home Screen app
    When the person opens the client at "#/settings"
    Then there is no App card

  Scenario: The App card goes when the page moves into the app's window
    Given a Chromium browser that has offered to install the app
    When the person opens the client at "#/settings"
    And the page moves into the app's window, in the standalone display mode
    Then there is no App card
