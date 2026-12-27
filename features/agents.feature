Feature: Secrets stay out of an AI agent's context
  As someone handing a secret to an AI coding agent
  I want cred-share to keep the secret out of the command's output
  So that it never reaches the model, its transcript or its logs

  AI coding agents read the output of the commands they run through a
  pipe. A text secret received with output to a pipe is saved to a file
  instead of printed, unless --print asks for it. At a terminal, or with
  output redirected to a file, it is printed as before.

  Background:
    Given a receiver and a sender on different computers
    And the receiver has shared their public key with the sender
    And the sender sends the secret "hunter2"

  Scenario: A text secret received by a program is saved, not printed
    Given the receiver's output goes to a program
    When the receiver opens the message, saving it as "secret.txt"
    Then the receiver has a file "secret.txt" containing "hunter2"
    And only the receiver can read "secret.txt"
    And they do not see "hunter2"
    And the receiver is told "Secret saved to secret.txt (7 bytes, readable only by you)"

  Scenario: Without -o, a program still doesn't get the secret
    Given the receiver's output goes to a program
    When the receiver opens the message
    Then it fails with "not printed"
    And it fails with "-o PATH"
    And it fails with "--print"
    And they do not see "hunter2"

  Scenario: Printing is still possible when asked for
    Given the receiver's output goes to a program
    When the receiver opens the message with --print
    Then the receiver sees the secret "hunter2"

  Scenario: At a terminal, the secret is printed as before
    When the receiver opens the message
    Then the receiver sees the secret "hunter2"

  Scenario: -o saves a text secret at a terminal too
    When the receiver opens the message, saving it as "secret.txt"
    Then the receiver has a file "secret.txt" containing "hunter2"
    And they do not see "hunter2"
