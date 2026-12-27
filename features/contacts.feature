Feature: Saved contacts
  As a sender who shares secrets with the same people more than once
  I want to save a receiver's public key under a name
  So that next time they don't have to send me their key again

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario: The sender saves the receiver's key while sending
    When the sender sends the secret "hunter2", saving the key as "thakku"
    Then the sender is told the key was saved as "thakku"
    When the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: Next time, the sender sends by name and the key isn't shared again
    Given the sender saved the receiver's key as "thakku"
    When the sender sends the secret "second one" to "thakku"
    Then the sender is shown the receiver's fingerprint
    When the receiver opens the message
    Then the receiver sees the secret "second one"

  Scenario: A saved name can be typed when cred-share asks for the key
    Given the sender saved the receiver's key as "thakku"
    When the sender sends the secret "hunter2", typing "thakku" for the key
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: The sender lists saved contacts with their fingerprints
    Given the sender saved the receiver's key as "thakku"
    When the sender runs "contacts"
    Then the sender sees "thakku" with the receiver's fingerprint

  Scenario: A name that isn't saved is refused
    When the sender sends the secret "hunter2" to "makku"
    Then it fails with "no saved contact"

  Scenario: A saved name never silently points at a different key
    Given the sender saved the receiver's key as "thakku"
    And someone else has their own key
    When the sender sends the secret "hunter2" to someone else, saving the key as "thakku"
    Then it fails with "already saved"
    When the sender sends the secret "still thakku" to "thakku"
    And the receiver opens the message
    Then the receiver sees the secret "still thakku"

  Scenario: The sender removes a contact
    Given the sender saved the receiver's key as "thakku"
    When the sender runs "contacts rm thakku"
    And the sender sends the secret "hunter2" to "thakku"
    Then it fails with "no saved contact"

  Scenario: A name that looks like a key is refused
    When the sender sends the secret "hunter2", saving the key as "age1thakku"
    Then it fails with "name"

  Scenario: Saved contacts are readable only by the sender
    Given the sender saved the receiver's key as "thakku"
    Then the sender's contacts are readable only by them
