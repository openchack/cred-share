Feature: Send a secret from a template
  As a sender
  I want cred-share to ask for the fields of a common kind of secret
  So that the receiver gets every value labelled, without me typing the layout

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario: A database template asks for each field
    When the sender sends with the "db" template, filling in:
      | DB URL   | postgres://app@db.internal:5432/orders |
      | Password | s3cret                                 |
    Then the sender was asked in turn for "DB URL, Host, Port, Database, Username, Password"
    And the sender gets a message that starts with "cs1."
    And the message does not contain "s3cret"

  Scenario: The receiver sees labelled fields, and no empty ones
    Given the sender sent with the "db" template, filling in:
      | DB URL   | postgres://app@db.internal:5432/orders |
      | Password | s3cret                                 |
    When the receiver opens the message
    Then the receiver sees the secret:
      """
      DB URL: postgres://app@db.internal:5432/orders
      Password: s3cret
      """
    And they do not see "Host:"

  Scenario: At least one field must be filled in
    When the sender sends with the "userpass" template, filling in nothing
    Then it fails with "no fields were filled in"
    And the sender gets no message

  Scenario: A key file is sent as its contents
    Given the sender has a file "id_ed25519" containing:
      """
      the first line of a test key
      the second line of a test key
      """
    And the sender sent with the "ssh" template, filling in:
      | Host             | bastion.example.com |
      | Private key file | id_ed25519          |
    When the receiver opens the message
    Then the receiver sees the secret:
      """
      Host: bastion.example.com
      Private key:
      the first line of a test key
      the second line of a test key
      """

  Scenario: The templates can be listed
    When the sender runs "templates"
    Then the sender sees "db" with "DB URL, Host, Port, Database, Username, Password"
    And the sender sees "userpass" with "URL, Username, Password"
    And the sender sees "api" with "URL, API key, API secret"
    And the sender sees "aws" with "Access key ID, Secret access key, Region"
    And the sender sees "oauth" with "Client ID, Client secret, Token URL, Scopes"
    And the sender sees "ssh" with "Host, Username, Private key file, Passphrase"

  Scenario: An unknown template is refused
    When the sender sends with the "nosuch" template, filling in nothing
    Then it fails with "unknown template"
    And it fails with "nosuch"
    And it fails with "db, userpass, api, aws, oauth, ssh"
