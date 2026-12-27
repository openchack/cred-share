Feature: kubectl-style flags and arguments
  So that cred-share reads like the command-line tools people already use,
  the receiver is an argument, long flags take two dashes, the common ones
  have a one-letter form, and flags can come before or after arguments.
  The single-dash forms from before keep working.

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender
    And the sender saved the receiver's key as "thakku"

  Scenario: The receiver is an argument
    When the sender runs "send thakku" with the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: A key works as the argument too
    When the sender runs "send KEY" with the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario Outline: Flags come before or after the receiver
    Given the sender has a file "app.env" containing "API_TOKEN=abc123"
    When the sender runs "<command>" with the secret ""
    And the receiver opens the message
    Then the receiver's file "app.env" still contains "API_TOKEN=abc123"

    Examples:
      | command                     |
      | send -f app.env thakku      |
      | send thakku -f app.env      |
      | send thakku --file app.env  |
      | send thakku --file=app.env  |

  Scenario Outline: The single-dash forms from before still work
    When the sender runs "<old>" with the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

    Examples:
      | old                           |
      | send -to thakku               |
      | send -to=thakku               |
      | send --to thakku              |
      | send -to KEY -save thakku     |

  Scenario: A template by its one-letter flag
    When the sender runs "send thakku -t api" with the secret "abc123"
    And the receiver opens the message
    Then the receiver's secret contains "abc123"

  Scenario: The receiver given twice is refused
    When the sender runs "send thakku --to thakku" with the secret "hunter2"
    Then it fails with "give the receiver once: as an argument or with --to"
    And the sender gets no message

  Scenario: Two receivers are refused
    When the sender runs "send thakku makku" with the secret "hunter2"
    Then it fails with "send takes one receiver"

  Scenario: The receiver saves to a path with -o, before or after the message
    When the sender runs "send thakku" with the secret "hunter2"
    And the receiver runs "receive MESSAGE -o secret.txt"
    Then the receiver's file "secret.txt" still contains "hunter2"

  Scenario Outline: Help shows the kubectl-style forms
    When the sender runs "<command>"
    Then it succeeds
    And the output shows "Usage:"
    And the output shows "Examples:"
    And the output shows "<flag>"
    And the output does not show "[=true|false]"
    And the output does not show "--to"

    Examples:
      | command          | flag            |
      | send --help      | -f, --file      |
      | send -h          | -t, --template  |
      | receive --help   | -o, --output    |
      | run --help       | -e, --env       |
      | keygen --help    | -f, --force     |
      | contacts --help  | --force         |

  Scenario: The help lists the commands, kubectl style
    When the sender runs "help"
    Then the output shows "Usage:"
    And the output shows "Available Commands:"
    And the output shows "Use \"cred-share <command> --help\""

  Scenario: An unknown flag says where the help is
    When the sender runs "send --nope"
    Then it fails with "unknown flag: --nope"
    And it fails with "See 'cred-share send --help'"

  Scenario: contacts list is the same as contacts
    When the sender runs "contacts list"
    Then the sender sees "thakku" with the receiver's fingerprint

  Scenario: Add a contact by key
    When the sender runs "contacts add makku KEY"
    Then it succeeds
    When the sender runs "contacts list"
    Then the sender sees "makku" with the receiver's fingerprint
    When the sender runs "send makku" with the secret "hunter2"
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: Adding a name that exists is refused
    Given someone else has their own key
    When the sender runs "contacts add thakku OTHER_KEY"
    Then it fails with "a contact named thakku already exists: remove it first, or use --force"
    When the sender runs "send thakku" with the secret "still thakku"
    And the receiver opens the message
    Then the receiver sees the secret "still thakku"

  Scenario: --force replaces a contact's key
    Given someone else has their own key
    When the sender runs "contacts add thakku OTHER_KEY --force"
    Then it succeeds
    When the sender runs "send thakku" with the secret "for someone"
    And someone else opens the message
    Then the receiver sees the secret "for someone"

  Scenario: Adding the same key again is fine
    When the sender runs "contacts add thakku KEY"
    Then it succeeds

  Scenario: An invalid key is refused
    When the sender runs "contacts add makku not-a-key"
    Then it fails with "invalid public key"
    When the sender runs "contacts list"
    Then the output does not show "makku"

  Scenario: An invalid name is refused
    When the sender runs "contacts add age1thakku KEY"
    Then it fails with "name"

  Scenario: config view is the same as config
    When the sender runs "config view"
    Then it succeeds
    And the output shows "[stores]"
