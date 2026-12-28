Feature: Post-quantum keys by default
  As a receiver of a secret that may still matter in years
  I want my keys to be post-quantum unless I ask otherwise
  So that a chat log kept for years can't be opened by a future quantum computer

  A post-quantum key is age's hybrid ML-KEM-768 + X25519 key. Its public
  key (age1pq1…) is 1,959 characters, against 62 for a classic X25519 key.
  Every new key is post-quantum; --classic makes a short classic one.
  Existing keys are left alone, and keygen --force upgrades one. Messages
  keep the cs1. format, and every sender on 2.3 or later can send to
  either kind of key.

  Background:
    Given a receiver and a sender on different computers

  Scenario: keygen makes a post-quantum key
    When the receiver runs "keygen"
    Then a public key starting with "age1pq1" is printed, and nothing else
    And the receiver's private key is readable only by them

  Scenario: The key made on first receive is post-quantum
    When the receiver asks for their public key
    Then the receiver's public key starts with "age1pq1"

  Scenario: A one-time key is post-quantum
    Given the receiver shares a one-time key with the sender
    Then the shared key starts with "age1pq1"

  Scenario: The MCP tool makes post-quantum one-time keys
    When the receiver's agent calls "public_key" for a one-time key
    Then the key in the result starts with "age1pq1"

  Scenario: A classic key with keygen, when a short key is needed
    When the receiver runs "keygen --classic"
    Then a public key starting with "age1" is printed, and nothing else
    And the printed key is a 62-character classic key

  Scenario: A classic one-time key
    Given the receiver shares a one-time classic key with the sender
    Then the shared key is a 62-character classic key
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: The MCP tool makes a classic one-time key on request
    When the receiver's agent calls "public_key" for a one-time classic key
    Then the key in the result is a 62-character classic key

  Scenario: --pq still works
    When the receiver runs "keygen --pq"
    Then a public key starting with "age1pq1" is printed, and nothing else

  Scenario: --pq and --classic together
    When the receiver runs "keygen --pq --classic"
    Then it fails with "choose one"

  Scenario: --classic without --once on receive
    When the receiver runs "receive --classic"
    Then it fails with "keygen --classic --force"

  Scenario: An existing classic key keeps working
    Given the receiver has an everyday classic key
    And the receiver has shared their public key with the sender
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"
    When the receiver asks for their public key again
    Then both public keys are the same

  Scenario: Upgrading an existing classic key
    Given the receiver has an everyday classic key
    When the receiver runs "keygen --force"
    Then a public key starting with "age1pq1" is printed, and nothing else

  Scenario: A secret sent to a post-quantum key reaches the receiver
    Given the receiver has shared their public key with the sender
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: A one-time key made with --pq, as old scripts do
    Given the receiver shares a one-time post-quantum key with the sender
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"
    And the receiver has no one-time keys left

  Scenario: A post-quantum key the chat wrapped across lines still works
    Given the receiver has shared their public key with the sender
    And the chat wrapped the key every 80 characters
    When the sender sends the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: A post-quantum key can be saved as a contact
    Given the receiver has shared their public key with the sender
    When the sender sends the secret "first", saving the key as "thakku"
    And the sender sends the secret "second" to "thakku"
    And the receiver opens the message
    Then the receiver sees the secret "second"

  Scenario: The everyday key isn't replaced without --force
    Given the receiver has shared their public key with the sender
    When the receiver runs "keygen"
    Then it fails with "a key pair already exists"
    And it fails with "--force"
