Feature: The receiver's key pair
  As a receiver
  I want a key pair made for me and kept private
  So that only I can open what is sent to me

  Scenario: The first receive makes a key pair
    Given a receiver who has never used cred-share
    When the receiver asks for their public key
    Then a public key starting with "age1" is printed, and nothing else
    And the receiver is told it was generated
    And the receiver's private key is readable only by them

  Scenario: Asking again gives the same key
    Given a receiver who has never used cred-share
    When the receiver asks for their public key
    And the receiver asks for their public key again
    Then both public keys are the same

  Scenario: keygen won't replace a key pair by accident
    Given a receiver who has never used cred-share
    And the receiver asks for their public key
    When the receiver runs "keygen"
    Then it fails with "already exists"

  Scenario: keygen --force replaces it, and old messages can no longer be opened
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender
    And the sender sends the secret "hunter2"
    When the receiver runs "keygen --force"
    And the receiver opens the message
    Then it fails with "cannot decrypt"

  Scenario Outline: What a command prints is never lost silently
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender
    And the sender sends the secret "hunter2"
    And the <who>'s output can't be written
    When the <who> runs "<command>"
    Then it fails with "writing output"

    Examples:
      | who      | command                 |
      | receiver | receive                 |
      | receiver | receive the message     |
      | sender   | send the secret hunter2 |
