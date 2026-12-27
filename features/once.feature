Feature: One-time receive keys
  As a receiver, person or AI agent
  I want a key that works for a single message
  So that old messages in chats and transcripts can't be opened later

  Background:
    Given a receiver and a sender on different computers

  Scenario: A one-time key opens one message and is then deleted
    Given the receiver shares a one-time key with the sender
    And the sender sends the secret "hunter2"
    When the receiver opens the message
    Then the receiver sees the secret "hunter2"
    And the receiver is told "Opened with a one-time key, now deleted"
    And the receiver has no one-time keys left

  Scenario: A second message to a used one-time key can't be opened
    Given the receiver shares a one-time key with the sender
    And the sender sends the secret "first"
    And the receiver opens the message
    When the sender sends the secret "second"
    And the receiver opens the message
    Then it fails with "that key was for one message only"
    And they do not see "second"

  Scenario: The everyday key pair is untouched
    Given the receiver has shared their public key with the sender
    When the receiver shares a one-time key with the sender
    Then the one-time key is not the receiver's everyday key
    And the sender sends the secret "hunter2"
    And the receiver opens the message
    And the receiver's everyday key is unchanged

  Scenario: An unused one-time key expires after a week
    Given the receiver shares a one-time key with the sender
    And the sender sends the secret "hunter2"
    And the one-time key is 8 days old
    When the receiver opens the message
    Then it fails with "expired after 7 days"
    And the receiver has no one-time keys left

  Scenario: A one-time key can't be asked for with a message
    When the receiver runs "receive --once cs1.abc"
    Then it fails with "--once"

  Scenario: A one-time key isn't used up by a secret that wasn't delivered
    Given the receiver shares a one-time key with the sender
    And the sender sends the secret "hunter2"
    And the receiver's output goes to a program
    When the receiver opens the message
    Then it fails with "not printed"
    When the receiver opens the message, saving it as "secret.txt"
    Then the receiver has a file "secret.txt" containing "hunter2"
    And the receiver has no one-time keys left
