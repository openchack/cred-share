Feature: Send to a receiver's GitHub or GitLab SSH keys
  So that the receiver doesn't have to send a public key in the chat first,
  the sender can encrypt to the SSH keys the receiver already publishes.

  Background:
    Given Thakku has an ed25519 SSH key in ~/.ssh
    And its public key is published as Thakku's keys on the code host

  Scenario Outline: Encrypt to the published keys
    When Makku runs "cred-share send -to <target>" with the secret "correct-horse-battery-staple"
    Then Makku gets a cs1. message
    And cred-share read the keys from "<url>"

    Examples:
      | target                    | url                                 |
      | gh:thakku                 | https://github.com/thakku.keys      |
      | gl:thakku                 | https://gitlab.com/thakku.keys      |
      | gl:thakku@git.example.com | https://git.example.com/thakku.keys |

  Scenario: The receiver opens it with their SSH key
    Given Makku sent a message to "gh:thakku"
    When Thakku runs "cred-share receive" with that message
    Then Thakku sees "correct-horse-battery-staple"

  Scenario: A passphrase-protected SSH key
    Given Thakku's SSH key has a passphrase
    And Makku sent a message to "gh:thakku"
    When Thakku runs "cred-share receive" with that message
    Then cred-share asks for the passphrase without echoing it
    And Thakku sees the secret

  Scenario: Keys are pinned on first use
    When Makku runs "cred-share send -to gh:thakku -save thakku"
    Then Thakku's published keys are saved as the contact "thakku"
    And next time "cred-share send -to thakku" needs no network

  Scenario: The published keys changed
    Given Makku saved Thakku's GitHub keys as "thakku"
    And Thakku's keys on GitHub changed since
    When Makku runs "cred-share send -to gh:thakku"
    Then Makku is warned that Thakku's published keys changed
    And no message is made unless Makku confirms

  Scenario: No usable keys
    Given the user's published keys are only hardware keys (sk-ssh-ed25519)
    When Makku runs "cred-share send -to gh:thakku"
    Then Makku is told none of the keys can be used and to ask for a cred-share public key instead

  Scenario: Unknown user or no network
    When Makku runs "cred-share send -to gh:no-such-user"
    Then Makku sees a clear error and no message is made

  Scenario: The published keys as the receiver argument
    When Makku runs "cred-share send gh:thakku" with the secret "correct-horse-battery-staple"
    Then Makku gets a cs1. message
    And cred-share read the keys from "https://github.com/thakku.keys"

  Scenario: Add a contact from the published keys
    When Makku runs "cred-share contacts add thakku gh:thakku"
    Then Thakku's published keys are saved as the contact "thakku"
    And next time "cred-share send -to thakku" needs no network
