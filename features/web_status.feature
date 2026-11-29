@web
Feature: The page of an inactive tab
  While another tab of this browser holds the device Web Lock, this tab holds no connection and
  reads nothing, so the shell draws one page in place of the client: the SoloDawn mark, "SoloDawn
  is open in another tab.", a line saying that only one tab can use SoloDawn at a time, and "Use
  here" (planning/flows/connect.md section F; acceptance test A1.12). It draws no navigation, page,
  connection indicator, banner or notification, so nothing says that a group or a computer cannot
  be reached (R33). "Use here" brings the client back in place.

  Scenario: An inactive tab shows only the other-tab page, and "Use here" brings the client back
    Given an online computer "workstation" with no selected candidate pair while another tab holds the lock
    When the browser opens "#/groups"
    Then the page shows only "SoloDawn is open in another tab." with "Use here", and no navigation, connection indicator or group list
    When the person chooses "Use here"
    Then the other-tab page is gone and the indicator has state "linking" reading "Reconnecting"

  Scenario: An inactive tab says nothing of a group or a computer it does not reach
    Given a group "Website" read before another tab took the lock
    When the browser opens the chat of "Website" and then the Computers page
    Then both show only the other-tab page, and no text says that the group or a computer is unread, unreachable or offline
    When the person chooses "Use here"
    Then the Computers page is drawn in place of the other-tab page
