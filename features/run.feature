Feature: Use a received secret without seeing it
  As an AI agent, or a person scripting cred-share
  I want to run a command with the secret in its environment
  So that the secret is used but never printed or saved

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario: The secret is passed to a command through its environment
    Given the sender sends the secret "hunter2"
    When the receiver runs a command with the secret in "DB_PASSWORD"
    Then the command saw "DB_PASSWORD" set to "hunter2"
    And they do not see "hunter2"
    And "hunter2" wasn't saved to a file

  Scenario: The command's exit status is kept
    Given the sender sends the secret "hunter2"
    When the receiver runs a command that exits with 3, with the secret in "TOKEN"
    Then cred-share exits with 3

  Scenario: A file secret is passed as a temporary file
    Given the sender has a file "creds.json" containing "user=app"
    And the sender sends the file "creds.json"
    When the receiver runs a command with the file's path in "CREDS"
    Then the command read "user=app" from the file named by "CREDS"
    And that file was readable only by the receiver
    And that file is gone once the command has ended

  Scenario: A file secret isn't put in a variable
    Given the sender has a file "creds.json" containing "x"
    And the sender sends the file "creds.json"
    When the receiver runs a command with the secret in "CREDS"
    Then it fails with "--file-env"

  Scenario: The command comes after --
    Given the sender sends the secret "hunter2"
    When the receiver runs "run --env TOKEN"
    Then it fails with "usage: cred-share run"

  Scenario: A message to a one-time key works too
    Given the receiver shares a one-time key with the sender
    And the sender sends the secret "hunter2"
    When the receiver runs a command with the secret in "DB_PASSWORD"
    Then the command saw "DB_PASSWORD" set to "hunter2"
    And the receiver has no one-time keys left
