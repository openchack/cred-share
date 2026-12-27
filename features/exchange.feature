Feature: Share a secret over chat or email
  As someone who has to hand a password to a colleague over chat
  I want to send it so that only they can read it
  So that the chat never holds the secret itself

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender

  Scenario: A text secret reaches the receiver unchanged
    When the sender sends the secret "hunter2 with  spaces "
    Then the sender gets a message that starts with "cs1."
    And the message does not contain "hunter2"
    When the receiver opens the message
    Then the receiver sees the secret "hunter2 with  spaces "

  Scenario: A secret over several lines keeps its lines
    When the sender sends the secret:
      """
      DB_USER=app
      DB_PASSWORD=s3cret
      """
    And the receiver opens the message
    Then the receiver sees the secret:
      """
      DB_USER=app
      DB_PASSWORD=s3cret
      """

  Scenario: A message the chat client wrapped across lines still opens
    When the sender sends the secret "hunter2"
    And the chat wraps the message every 20 characters
    And the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: No fingerprints get in the way
    When the sender sends the secret "hunter2"
    Then neither side was shown a fingerprint

  Scenario: With --fingerprint, both sides see the same one, to compare on a call
    When the receiver asks for their public key with --fingerprint
    And the sender sends the secret "hunter2" with --fingerprint
    Then the sender is shown the receiver's fingerprint

  Scenario: Someone else who reads the chat cannot open the message
    When the sender sends the secret "hunter2"
    And someone else with their own key opens the message
    Then it fails with "cannot decrypt"
    And they do not see "hunter2"

  Scenario: A message changed in the chat is rejected
    When the sender sends the secret "hunter2"
    And one character of the message is changed
    And the receiver opens the message
    Then it fails with "cannot decrypt"

  Scenario: Text that isn't a cred-share message is refused
    When the receiver opens the message "hello, here is the password"
    Then it fails with "not a cred-share message"

  Scenario: A message from cred-share 1.x gets a clear explanation
    When the receiver opens the message "t:text,d:QUJD"
    Then it fails with "older version of cred-share"

  Scenario: The sender can't send an empty secret
    When the sender sends the secret ""
    Then it fails with "empty"
