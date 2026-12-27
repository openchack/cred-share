Feature: Tab completion
  So that people don't have to remember cred-share's commands, flags,
  saved contacts and templates, pressing Tab completes them in bash, zsh
  and fish. "cred-share completion SHELL" prints the script; on Tab it
  asks the hidden "cred-share __complete WORDS..." for the candidates.

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario Outline: Print the script for a shell
    When the sender runs "completion <shell>"
    Then the script is printed for <shell>, calling "cred-share __complete"

    Examples:
      | shell |
      | bash  |
      | zsh   |
      | fish  |

  Scenario: An unknown shell
    When the sender runs "completion tcsh"
    Then the sender is told the shells it knows: bash, zsh and fish

  Scenario: Complete the command
    When the sender completes "cred-share re"
    Then the candidates are "receive"

  Scenario: Every command is offered
    When the sender completes "cred-share "
    Then the candidates include "receive, send, contacts, config, templates, run, keygen, mcp, update, completion, version, help"

  Scenario: Complete a command's flags
    When the sender completes "cred-share send --te"
    Then the candidates are "--template"

  Scenario: One dash offers the one-letter flags and the long ones
    When the sender completes "cred-share send thakku -"
    Then the candidates include "-f, --file, -t, --template, --save"

  Scenario: Flags kept for old scripts aren't offered
    When the sender completes "cred-share send --t"
    Then the candidates are "--template"

  Scenario: Flags come with their descriptions
    When the sender completes "cred-share receive --"
    Then the candidate "--once" is described as "make a one-time key: it opens one message, then is deleted"

  Scenario: The receiver argument offers saved contacts, aliases and stores
    Given the sender saved the receiver's key as "thakku"
    And the config has the alias "team-lead" for "gh:octo"
    And the config sets the store "work" to "https://code.example.com/{user}.keys"
    When the sender completes "cred-share send "
    Then the candidates include "thakku, team-lead, gh:, gl:, work:"

  Scenario: The receiver completes what's typed, after flags too
    Given the sender saved the receiver's key as "thakku"
    When the sender completes "cred-share send th"
    Then the candidates are "thakku"
    When the sender completes "cred-share send -f app.env th"
    Then the candidates are "thakku"

  Scenario: Only one receiver is offered
    Given the sender saved the receiver's key as "thakku"
    When the sender completes "cred-share send thakku "
    Then the candidates are ""

  Scenario: --to and the old -to still complete
    Given the sender saved the receiver's key as "thakku"
    When the sender completes "cred-share send --to th"
    Then the candidates are "thakku"
    When the sender completes "cred-share send -to th"
    Then the candidates are "thakku"

  Scenario: --to= works too
    Given the sender saved the receiver's key as "thakku"
    When the sender completes "cred-share send --to=th"
    Then the candidates are "--to=thakku"

  Scenario: contacts rm offers saved contacts
    Given the sender saved the receiver's key as "thakku"
    When the sender completes "cred-share contacts rm "
    Then the candidates are "thakku"

  Scenario: -t and --template offer the templates
    When the sender completes "cred-share send thakku -t "
    Then the candidates include "db, userpass, api, aws, oauth, ssh"
    When the sender completes "cred-share send thakku --template "
    Then the candidates include "db, userpass, api, aws, oauth, ssh"

  Scenario Outline: Paths complete as files
    When the sender completes "<line>"
    Then the shell is told to complete file names

    Examples:
      | line                               |
      | cred-share send -f ./              |
      | cred-share send --file ./          |
      | cred-share receive -o ./           |
      | cred-share receive --output ./     |
      | cred-share run cs1.x -e X -- ./    |

  Scenario: Subcommands of contacts, config and completion
    When the sender completes "cred-share contacts "
    Then the candidates are "add, list, rm"
    When the sender completes "cred-share config "
    Then the candidates are "view, init"
    When the sender completes "cred-share completion "
    Then the candidates are "bash, zsh, fish"

  Scenario: Completing never checks for updates or touches the network
    Given an update check is due
    When the sender completes "cred-share "
    Then no update check ran

  Scenario: A damaged contacts file offers nothing rather than an error
    Given the sender's contacts file is damaged
    When the sender completes "cred-share send "
    Then the candidates include "gh:, gl:"
    And nothing is written to stderr
