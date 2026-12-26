Feature: Send a file
  As someone who has to hand over a .env file or a key file
  I want it saved on the receiver's computer under its own name
  Without the sender being able to choose where it goes or replace anything

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario: A file arrives with its name and content, readable only by the receiver
    Given the sender has a file "creds.json" containing:
      """
      {"token": "abc123"}
      """
    When the sender sends the file "creds.json"
    And the receiver opens the message
    Then the receiver has a file "creds.json" containing:
      """
      {"token": "abc123"}
      """
    And only the receiver can read "creds.json"

  Scenario Outline: The file name in a message can't place the file elsewhere
    When a sender's message names the file "<sent name>"
    And the receiver opens the message
    Then the receiver has a file "<saved as>"
    And nothing was written outside the receiver's folder

    Examples:
      | sent name                  | saved as        |
      | ../../.ssh/authorized_keys | authorized_keys |
      | /etc/passwd                | passwd          |
      | ..\..\windows\evil.dll     | evil.dll        |
      | ..                         | received_file   |

  Scenario: A file already there is never overwritten
    Given the receiver already has a file "creds.json" containing "old"
    And the sender has a file "creds.json" containing "new"
    When the sender sends the file "creds.json"
    And the receiver opens the message
    Then it fails with "already exists; not overwriting it"
    And the receiver's file "creds.json" still contains "old"

  Scenario: The receiver chooses where to save it
    Given the sender has a file "creds.json" containing "abc"
    When the sender sends the file "creds.json"
    And the receiver opens the message, saving it as "prod-creds.json"
    Then the receiver has a file "prod-creds.json" containing "abc"
