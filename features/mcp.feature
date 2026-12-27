Feature: cred-share as tools for AI agents
  As an AI agent connected to cred-share over MCP
  I want tools that move secrets without returning them
  So that I can receive and send secrets without ever seeing one

  `cred-share mcp` is an MCP server on stdin and stdout. Its tools give
  the agent keys, messages, paths and sizes, and never a secret.

  Background:
    Given a receiver and a sender on different computers

  Scenario: The tools are listed
    When the receiver's agent lists the tools
    Then the tools are "public_key, receive, send"

  Scenario: The agent gets a public key to share
    When the receiver's agent calls "public_key"
    Then the result holds the receiver's public key and fingerprint

  Scenario: The agent gets a one-time key
    When the receiver's agent calls "public_key" for a one-time key
    Then the result holds a public key that isn't the receiver's everyday key

  Scenario: Receiving returns metadata, not the secret
    Given the receiver has shared their public key with the sender
    And the sender sends the secret "hunter2"
    When the receiver's agent calls "receive" with the message and the path "secret.txt"
    Then the receiver has a file "secret.txt" containing "hunter2"
    And only the receiver can read "secret.txt"
    And the result says "secret.txt", "text" and "7 bytes"
    And the result does not contain "hunter2"

  Scenario: Sending takes a file and returns only the message
    Given the receiver has shared their public key with the sender
    And the sender sends the secret "x", saving the key as "thakku"
    And the sender has a file "token.txt" containing "hunter2"
    When the sender's agent calls "send" to "thakku" with the file "token.txt"
    Then the result holds a "cs1." message and the receiver's fingerprint
    And the result does not contain "hunter2"
    When the receiver opens the message
    Then the receiver has a file "token.txt" containing "hunter2"

  Scenario: A failed call says why, without failing the server
    When the receiver's agent calls "receive" with the message "cs1.damaged" and the path "secret.txt"
    Then the result is an error saying "damaged"
    And the server is still running
