# cred-share

Share a password, token, or file over chat or email without the chat or
email provider being able to read it. There is no server: you paste two
short messages back and forth, and only the receiver can decrypt the second.

cred-share is part of [openchack](https://openchack.com/projects/cred-share/),
a sack of open-source tools.

```
receiver                                  sender
────────                                  ──────
cred-share receive
  → prints  age1qz…  (public key)  ─────▶
                                          cred-share send
                                            paste the key, type the secret
                                   ◀─────   → prints  cs1.YWdl…  (message)
paste the message
  → secret printed, or file saved
```

## Install

```sh
go install github.com/openchack/cred-share/v2@latest
```

Or download a binary for Linux, macOS, or Windows from the
[releases page](https://github.com/openchack/cred-share/releases).

## Use

**Receiver**

```sh
cred-share receive
```

The first run creates your key pair in `~/.cred-share`. It prints your public
key (`age1…`) and a fingerprint, then waits. Send the key to the sender and
paste back the message they return. You can also decrypt later:

```sh
cred-share receive cs1.YWdl…            # text is printed
cred-share receive -o creds.json cs1.…  # a file is saved here
```

A received file is saved under the sender's file name in the current
directory (or the `-o` path), readable only by you, and never over an
existing file.

**Sender**

```sh
cred-share send                          # paste the key, type the secret (hidden)
cred-share send -to age1… -file .env     # send a file
pbpaste | cred-share send -to age1…      # secret from a pipe, multi-line is fine
```

It prints a single-line message starting with `cs1.`. Send that to the
receiver. If a chat client wraps it across lines, it still works.

**Check the fingerprint.** `send` shows the fingerprint of the key it
encrypts to, and `receive` shows the fingerprint of yours. Compare them over a
second channel (a call, in person). If someone in the chat swapped in their
own key, the fingerprints won't match.

### Commands

| Command | Options |
| --- | --- |
| `receive [MESSAGE]` | `-o PATH` where to save a received file |
| `send` | `-to KEY` receiver's public key; `-file PATH` send a file; `-type text\|file` |
| `keygen` | `-f`, `--force` replace your key pair (messages sent to the old key become unreadable) |
| `version`, `help` | |

## How it works

cred-share uses [age](https://age-encryption.org) (X25519 key agreement and
ChaCha20-Poly1305). The secret, its type, and any file name are all encrypted
and authenticated together, so a damaged or altered message is rejected rather
than decrypted wrong. There is no size limit.

What it does not do: it does not prove who sent a message, since anyone with
your public key can encrypt to you. Your private key in `~/.cred-share` is not
protected by a passphrase, so anyone who can read your home directory can
read it.

### Upgrading from 1.0

Version 1.0 used RSA keys and a `t:…,d:…` message format. This version cannot
read those. Receivers get a new key automatically on the next
`cred-share receive`. The old `~/.cred-share/private_key` and `public_key`
files are no longer used and can be deleted.

## License

Apache-2.0
