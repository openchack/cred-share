## Secrets: cred-share

To get or give a secret (a password, token, key or credentials file), use
cred-share. Never print a secret, `cat` a file holding one, or paste one into
the chat: whatever you print goes into your context and the transcript.

- Receive: run `cred-share receive --once` and give the user the public key
  it prints, to pass to the sender. When the `cs1.` message comes back, run
  `cred-share receive -o PATH MESSAGE` to save the secret to a file readable
  only by the user, or `cred-share run --env NAME MESSAGE -- COMMAND` to hand
  it straight to the command that needs it. Pass the path or the variable on;
  don't read the secret.
- Send: write the secret to a file without printing it, then run
  `cred-share send -to NAME -file PATH` (or `cred-share send -to NAME < PATH`
  to send its contents as text), and give the user the `cs1.` message.
  `-to gh:USER` or `-to gl:USER` sends to the SSH keys someone publishes on
  GitHub or GitLab.
- Use these non-interactive forms; don't run bare `cred-share receive` or
  `cred-share send`, which wait for input you can't type.
