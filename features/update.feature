Feature: Know about and install new versions
  As a cred-share user
  I want to hear when a newer version is out, and update in one command
  So that I'm not stuck on a version with bugs that are already fixed

  Background:
    Given cred-share "2.1.2" is installed from a release download
    And "2.3.0" is the latest release

  Scenario: A newer version is reported once a week
    Given no update check has run for seven days
    When someone runs "contacts" on a terminal
    Then it succeeds
    And they are told "cred-share 2.3.0 is out (you have 2.1.2). Update: cred-share update"
    And the time of the check is saved

  Scenario: No check within a week of the last one
    Given an update check ran two days ago
    When someone runs "contacts" on a terminal
    Then no request is made for the latest release
    And nothing about updates is printed

  Scenario: The check never gets in the way
    Given no update check has run for seven days
    And the latest release can't be reached
    When someone runs "contacts" on a terminal
    Then it succeeds
    And nothing about updates is printed

  Scenario: Scripts and piped output aren't affected
    Given no update check has run for seven days
    When someone runs "contacts" with output to a program
    Then no request is made for the latest release
    And nothing about updates is printed

  Scenario: The check can be turned off
    Given no update check has run for seven days
    And the update check is turned off
    When someone runs "contacts" on a terminal
    Then no request is made for the latest release

  Scenario: A package manager's install is updated with the package manager
    Given cred-share was installed with Homebrew
    And no update check has run for seven days
    When someone runs "contacts" on a terminal
    Then they are told "cred-share 2.3.0 is out (you have 2.1.2). Update: brew upgrade cred-share"

  Scenario: update replaces a downloaded binary, after checking it
    When someone runs "update"
    Then it succeeds
    And the installed binary is the 2.3.0 release's
    And they are told "Updated cred-share 2.1.2 → 2.3.0"

  Scenario: update refuses a download that doesn't match its checksum
    Given the 2.3.0 archive has been tampered with
    When someone runs "update"
    Then it fails with "checksum"
    And the installed binary is unchanged

  Scenario: update leaves a package manager's install to the manager
    Given cred-share was installed with Homebrew
    When someone runs "update"
    Then it succeeds
    And the installed binary is unchanged
    And they are told "brew upgrade cred-share"

  Scenario: Nothing to update
    Given "2.1.2" is the latest release
    When someone runs "update"
    Then it succeeds
    And they are told "cred-share 2.1.2 is up to date"
