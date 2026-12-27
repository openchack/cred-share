Feature: Post-quantum keys, if you want them
  As a receiver of a secret that will still matter in years
  I want a post-quantum key
  So that a chat log kept for years can't be opened by a future quantum computer

  A post-quantum key is age's hybrid ML-KEM-768 + X25519 key. Its public
  key (age1pq1…) is 1,959 characters, against 62, so it is opt-in: an
  everyday key with keygen --pq, or a one-time key with receive --once --pq.
  Messages keep the cs1. format, and every sender on this version can send
  to either kind of key.

  Background:
    Given a receiver and a sender on different computers

  Scenario: An everyday post-quantum key
    When the receiver runs "keygen --pq"
    Then a public key starting with "age1pq1" is printed, and nothing else
    And the receiver's private key is readable only by them

  Scenario: A secret sent to a post-quantum key reaches the receiver
    Given the receiver has an everyday post-quantum key
    And the receiver has shared their public key with the sender
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: A one-time post-quantum key
    Given the receiver shares a one-time post-quantum key with the sender
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"
    And the receiver has no one-time keys left

  Scenario: A post-quantum key the chat wrapped across lines still works
    Given the receiver has an everyday post-quantum key
    And the receiver has shared their public key with the sender
    And the chat wrapped the key every 80 characters
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: A post-quantum key can be saved as a contact
    Given the receiver has an everyday post-quantum key
    And the receiver has shared their public key with the sender
    When the sender sends the secret "first", saving the key as "thakku"
    And the sender sends the secret "second" to "thakku"
    And the receiver opens the message
    Then the receiver sees the secret "second"

  Scenario: The everyday key isn't replaced without --force
    Given the receiver has shared their public key with the sender
    When the receiver runs "keygen --pq"
    Then it fails with "a key pair already exists"
    And it fails with "--force"
