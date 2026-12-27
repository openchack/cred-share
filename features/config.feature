Feature: Configure key stores, the default store and aliases
  So that teams can use their own GitHub or GitLab server and short names,
  the key stores, the default store and aliases live in a config file
  that starts from cred-share's defaults.

  Scenario: Built-in defaults with no config file
    Given there is no ~/.cred-share/config
    When Makku runs "cred-share config"
    Then Makku sees the store "gh" as "https://github.com/{user}.keys"
    And the store "gl" as "https://gitlab.com/{user}.keys"
    And the default store is "local"

  Scenario: Write the defaults for editing
    Given there is no ~/.cred-share/config
    When Makku runs "cred-share config init"
    Then ~/.cred-share/config holds the defaults, readable only by Makku
    And running "cred-share config init" again leaves the file unchanged and says it exists

  Scenario Outline: Point a store at a self-hosted server
    Given the config sets the store "<store>" to "<url>"
    When Makku runs "cred-share send -to <store>:thakku"
    Then cred-share read the keys from "<fetched>"

    Examples:
      | store | url                                    | fetched                                |
      | gh    | https://github.example.com/{user}.keys | https://github.example.com/thakku.keys |
      | gl    | https://git.example.com/{user}.keys    | https://git.example.com/thakku.keys    |
      | work  | https://code.example.com/{user}.keys   | https://code.example.com/thakku.keys   |

  Scenario: A bare name uses the default store when one is set
    Given the config sets the default store to "gh"
    And "thakku" is not a saved contact or an alias
    When Makku runs "cred-share send -to thakku"
    Then cred-share read the keys from "https://github.com/thakku.keys"

  Scenario: A bare name with the local default store
    Given the config's default store is "local"
    And "thakku" is not a saved contact or an alias
    When Makku runs "cred-share send -to thakku"
    Then Makku is told "thakku" is not a saved contact, and to use "gh:thakku", "gl:thakku" or set default_store

  Scenario: The local store by name
    Given "thakku" is a saved contact
    When Makku runs "cred-share send -to local:thakku"
    Then the saved key is used and nothing is fetched

  Scenario: local is reserved
    Given the config sets the store "local" to "https://keys.example.com/{user}.keys"
    When Makku runs "cred-share config"
    Then Makku is told "local" is built in and can't be changed

  Scenario: An alias points at a store user
    Given the config has the alias "thakku" for "gl:thakku-dev"
    When Makku runs "cred-share send -to thakku"
    Then cred-share read the keys from "https://gitlab.com/thakku-dev.keys"

  Scenario: Saved contacts come before the default store
    Given "thakku" is a saved contact
    And the config sets the default store to "gh"
    When Makku runs "cred-share send -to thakku"
    Then the saved key is used and nothing is fetched

  Scenario Outline: A broken config
    Given the config's line 2 is: <line>
    When Makku runs "cred-share send -to gh:thakku"
    Then Makku sees that line 2 is wrong and no message is made

    Examples:
      | line                                 |
      | gh = "https://github.com/keys"       |
      | gh = "http://github.com/{user}.keys" |
