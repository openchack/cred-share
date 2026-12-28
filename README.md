<h1><a href="https://openchack.com/projects/cred-share/"><img src="docs/cred-share-logo-auto.svg" height="48" alt="cred-share"></a></h1>

[![CI](https://github.com/openchack/cred-share/actions/workflows/ci.yml/badge.svg)](https://github.com/openchack/cred-share/actions/workflows/ci.yml)
[![Release](https://github.com/openchack/cred-share/actions/workflows/release.yml/badge.svg)](https://github.com/openchack/cred-share/actions/workflows/release.yml)
[![Coverage](https://raw.githubusercontent.com/openchack/cred-share/badges/coverage.svg)](https://github.com/openchack/cred-share/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://raw.githubusercontent.com/openchack/cred-share/badges/scorecard.svg)](https://scorecard.dev/viewer/?uri=github.com/openchack/cred-share)
[![Go Reference](https://pkg.go.dev/badge/github.com/openchack/cred-share/v2.svg)](https://pkg.go.dev/github.com/openchack/cred-share/v2)
[![golangci-lint](https://img.shields.io/badge/golangci--lint-enabled-brightgreen.svg)](https://github.com/openchack/cred-share/actions/workflows/ci.yml)
[![Latest release](https://raw.githubusercontent.com/openchack/cred-share/badges/release.svg)](https://github.com/openchack/cred-share/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**A safer way to share a secret over chat or email.** It's not a secrets
manager or a vault. But when someone needs a password, an API token or a
`.env` file and the only channel you share is Slack or email, it beats
pasting the secret straight in: the chat only ever holds a public key and an
encrypted message. There is no server and no account.

Thakku asks Makku for a password. The first time, Thakku sends a public key
and Makku saves it. The next day only the encrypted message crosses the chat.

<img src="docs/demo.svg" width="880" alt="A chat between Thakku and Makku above their two terminals. Thakku asks Makku for the staging DB password, and Makku suggests cred-share. Thakku runs cred-share receive and posts the public key in the chat; Makku says they're encrypting it so only Thakku's private key can open it, runs cred-share send --save thakku, types the password, and posts the encrypted message, which Thakku pastes into the waiting terminal to see the password. The next day Thakku asks for the orders service's staging .env file: Makku runs cred-share send thakku -f, with no key to ask for since it was saved, and Thakku saves the file with cred-share receive. Only a public key and encrypted messages ever cross the chat.">

- **Text or files, any size:** typed secrets are hidden as you type, and
  `-f` sends a file. Received files are readable only by you and never
  overwrite anything.
- **Built on [age](https://age-encryption.org), post-quantum by default:**
  keys are age's hybrid ML-KEM-768 + X25519, and messages ChaCha20-Poly1305.
  The secret, its type and the file name are encrypted and authenticated
  together, so a damaged or altered message is rejected. See
  [a post-quantum key](#a-post-quantum-key).
- **Saved contacts:** `--save thakku` keeps the receiver's key, so next time
  `cred-share send thakku` is enough and they don't send their key again.
  A saved name never switches to a different key.
- **GitHub and GitLab keys:** `cred-share send gh:thakku` encrypts to the SSH keys
  Thakku already publishes on GitHub, so they don't have to send a key first.
  See [contact stores](#contact-stores).

cred-share is by [openchack](https://openchack.com/), a sack of open-source
tools. Its page: [openchack.com/projects/cred-share](https://openchack.com/projects/cred-share/).

## Install

**macOS** (or Linux), with [Homebrew](https://brew.sh):

```sh
brew install openchack/tap/cred-share
```

**Ubuntu, Debian:**

```sh
curl -LO https://github.com/openchack/cred-share/releases/latest/download/cred-share_linux_amd64.deb
sudo apt install ./cred-share_linux_amd64.deb
```

**Red Hat, Fedora, Rocky, AlmaLinux:**

```sh
sudo dnf install https://github.com/openchack/cred-share/releases/latest/download/cred-share_linux_amd64.rpm
```

On an ARM machine, use `arm64` in place of `amd64`. To upgrade, run the
same commands again.

**Windows**, with [Scoop](https://scoop.sh):

```powershell
scoop bucket add openchack https://github.com/openchack/scoop-bucket
scoop install cred-share
```

Upgrade with `scoop update cred-share`.

**With Go**, anywhere:

```sh
go install github.com/openchack/cred-share/v2@latest
```

Or download a signed build for macOS, Linux or Windows from the
[releases page](https://github.com/openchack/cred-share/releases/latest).
Update a downloaded build with `cred-share update`.

Installed from the old `openchack/cred-share` Homebrew tap? It's gone; switch
with `brew untap openchack/cred-share`, then the install command above.
Already on 1.x? Upgrade the same way you installed. Version 2 can't read 1.x
keys or messages, so both of you need it.

### Tab completion

Press Tab to complete commands, flags, saved contacts, aliases, key stores
and templates: `cred-share send th<Tab>` becomes `cred-share send thakku`. Homebrew and the .deb and .rpm packages set it up for you. Otherwise,
add it to your shell:

```sh
eval "$(cred-share completion bash)"     # bash: add to ~/.bashrc
source <(cred-share completion zsh)      # zsh: add to ~/.zshrc, after compinit
cred-share completion fish > ~/.config/fish/completions/cred-share.fish   # fish: run once
```

### Verify a download

Each release's checksums file is signed with [cosign](https://docs.sigstore.dev)
(keyless, by the release workflow), and every archive has SLSA build
provenance in `cred-share.intoto.jsonl`:

```sh
cosign verify-blob cred-share_<version>_checksums.txt \
  --bundle cred-share_<version>_checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/openchack/cred-share/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c cred-share_<version>_checksums.txt

slsa-verifier verify-artifact cred-share_<version>_linux_amd64.tar.gz \
  --provenance-path cred-share.intoto.jsonl \
  --source-uri github.com/openchack/cred-share --source-tag v<version>
```

## Use

**Receiver**

```sh
cred-share receive
```

The first run creates your key pair in `~/.cred-share`. It prints your public
key (`age1…`), then waits. Send the key to the sender and
paste back the message they return. You can also decrypt later:

```sh
cred-share receive cs1.YWdl…            # text is printed
cred-share receive cs1.… -o creds.json  # a file, or text, is saved here
pbpaste | cred-share receive > secret    # piped in: only the secret is printed
```

A received file is saved under the sender's file name in the current
directory (or the `-o` path), readable only by you, and never over an
existing file.

When cred-share's output goes to another program through a pipe, as when an
AI coding agent runs it, a text secret is not printed: whatever reads the
output (the agent's model, its transcript, a log) would see it. Save it with
`-o PATH` instead, or add `--print` if the program really should get it.

**Sender**

```sh
cred-share send                          # paste the key, type the secret (hidden)
cred-share send age1… -f .env            # send a file
pbpaste | cred-share send age1…          # secret from a pipe, multi-line is fine
```

It prints a single-line message starting with `cs1.`. Send that to the
receiver. If a chat client wraps it across lines, it still works.

**A one-time key**

Encrypted messages live on in chat history and AI agents' transcripts. A
one-time key opens one message and is then deleted, so those can't be opened
later, even if your files leak:

```sh
cred-share receive --once   # a new key for this one message; your everyday key is untouched
```

At a terminal it waits for the message. Otherwise, the key is kept until
`cred-share receive MESSAGE` opens a message to it, for up to 7 days.

<a id="a-post-quantum-key"></a>
**A post-quantum key**

A chat log keeps both your public key and the encrypted message, often for
years. A large enough quantum computer could one day break classic X25519
keys and read such a log. So every new key is post-quantum: age's hybrid
ML-KEM-768 + X25519, which an attacker would have to break both halves of.

The public key is 1,959 characters (`age1pq1…`) instead of 62, which is fine
for chat and email. If the chat wraps it across lines, cred-share joins it
back up. The message format is the same, and anyone on cred-share 2.3 or
later can send to either kind of key.

```sh
cred-share keygen --force          # a key made before 2.7 is classic: this replaces it with a post-quantum one
cred-share keygen --classic        # a short classic key, if you need one
cred-share receive --once --classic   # or a short classic one-time key
```

**Sending a database login, an API key or similar**

`-t` (`--template`) asks for the fields of a common kind of secret one by one and
sends them together, labelled. Every field is optional; press Enter to skip
one. Passwords, keys and tokens are hidden as you type them.

```sh
cred-share send thakku -t db   # DB URL, host, port, database, username, password
cred-share templates           # db, userpass, api, aws, oauth, ssh, with their fields
```

The receiver sees one line per field, such as `Password: …`.

**Using a secret without seeing it**

`run` opens a message and hands the secret straight to a command, in its
environment, without printing it or keeping it. That suits AI agents and
scripts:

```sh
cred-share run cs1.… -e DB_PASSWORD -- ./migrate      # a text secret, in a variable
cred-share run --file-env CREDS cs1.… -- ./deploy        # a file, as a temporary file's path
```

A file secret is written to a temporary file readable only by you, and
removed when the command ends. cred-share exits with the command's status.

**As tools for an AI agent (MCP)**

`cred-share mcp` is an [MCP](https://modelcontextprotocol.io) server whose
tools never return a secret: `public_key` gives a key to share (`one_time`
for a one-time key), `receive` saves a message's secret to a file and returns
its path and size, and `send` encrypts a file and returns the `cs1.` message.
Add it to Claude Code with:

```sh
claude mcp add cred-share -- cred-share mcp
```

### Contact stores

A contact store is where cred-share finds a receiver's public key
(`cred-share config` calls them key stores). By default it uses your local
filesystem. You can also use your Git hosting (GitHub, GitLab) instead of
passing public keys around in the chat.

#### Local (default)

Everything is kept on your computer, in `~/.cred-share`, readable only by you:

| File in `~/.cred-share` | What it holds |
| --- | --- |
| `identity` | your key pair: the private key, and the public key you share. Made on your first `cred-share receive`. |
| `contacts` | the public keys you've saved, by name |
| `once/` | one-time keys (`receive --once`), deleted once used, or after 7 days |

The receiver shares their public key once. The sender saves it under a name
and sends by that name from then on:

```sh
cred-share send age1… --save thakku       # save it while sending
cred-share contacts add thakku age1…      # or save it without sending
cred-share send thakku                    # from then on
cred-share contacts                       # list saved contacts, with fingerprints
cred-share contacts rm thakku             # forget one
```

A saved name never switches to a different key. If someone's key really
changed, replace it with `cred-share contacts add thakku NEW-KEY --force`.

#### Git (GitHub, GitLab and self-hosted)

GitHub and GitLab already publish each user's SSH public keys. cred-share can
encrypt to those, so the receiver doesn't have to send you a key at all.

| Pros | Cons |
| --- | --- |
| No public keys to pass around or manage: they're already on GitHub or GitLab | Not post-quantum: SSH keys only ([what that means](#a-post-quantum-key)) |

```sh
cred-share send gh:thakku                   # https://github.com/thakku.keys
cred-share send gl:thakku                   # https://gitlab.com/thakku.keys
cred-share send gl:thakku@git.example.com   # a self-hosted GitLab
cred-share contacts add thakku gh:thakku    # save them, then: cred-share send thakku
```

The receiver opens it with their SSH private key (`~/.ssh/id_ed25519` or
`~/.ssh/id_rsa`), and enters its passphrase if it has one. `ssh-ed25519` and
`ssh-rsa` keys work; hardware (`sk-`) and ECDSA keys don't.

cred-share remembers the keys it got the first time, in
`~/.cred-share/known_keys`. If they change later, it warns you and asks
before sending; `--accept-new-keys` says yes in advance.

#### Your own stores, the default store and aliases

Stores are set in `~/.cred-share/config`. Run `cred-share config init` to
write the defaults, then edit them:

```toml
default_store = "local"

[stores]
gh = "https://github.com/{user}.keys"
gl = "https://gitlab.com/{user}.keys"
work = "https://git.example.com/{user}.keys"   # your own: send work:thakku

[aliases]
lead = "gh:thakku-dev"                         # send lead
```

A store is any `https` URL with `{user}` in it that returns SSH public keys,
one per line. `local` is built in and can't be changed. `cred-share config`
prints the settings in use.

For `cred-share send X`, cred-share looks for X in this order:

1. `STORE:USER`, such as `gh:thakku`, `work:thakku` or `local:thakku`
2. an alias
3. a saved contact
4. the default store, as `default_store:X`

The default store is `local`, so a mistyped name fails instead of encrypting
to a stranger's GitHub keys.

### Commands

| Command | Options |
| --- | --- |
| `receive [MESSAGE]` | `-o`, `--output PATH` where to save a received file or text secret; `--print` print a text secret even into a pipe; `--once` use a one-time key; `--classic` with `--once`, a short classic key; `--fingerprint` show the key's fingerprint |
| `send [RECEIVER]` | RECEIVER is a public key, a saved name, an alias, or `gh:USER`/`gl:USER` for the SSH keys they publish; `-f`, `--file PATH` send a file; `-t`, `--template NAME` ask for a common secret's fields; `--save NAME` save the key; `--accept-new-keys` use published keys that changed; `--fingerprint` show the key's fingerprint |
| `templates` | list the templates for `send -t`, with their fields |
| `run [MESSAGE] -- COMMAND` | `-e`, `--env NAME` pass a text secret in a variable; `--file-env NAME` pass a file as a temporary file's path |
| `mcp` | run as an MCP server for AI agents: tools `public_key`, `receive`, `send`, which never return a secret |
| `contacts [list \| add NAME KEY \| rm NAME]` | list saved contacts, save one (KEY is a public key or `gh:USER`/`gl:USER`; `--force` replaces a saved key), or remove one |
| `config [view \| init]` | print the key stores, default store and aliases in use; `init` writes the defaults to `~/.cred-share/config` |
| `keygen` | `-f`, `--force` replace your key pair (messages sent to the old key become unreadable); `--classic` a short classic key, not post-quantum; `--fingerprint` |
| `update` | update to the latest release (a package manager's install is told its command) |
| `completion bash\|zsh\|fish` | print a Tab completion script for your shell |
| `version`, `help` | |

Flags work before or after arguments, long flags take two dashes
(`--file`), and `--flag=value` works too. Every command has `--help`. The
single-dash forms from before (`-to`, `-file`, `-template`, `-save`) still
work, so old scripts keep running.

## With AI agents

An AI coding agent (Claude Code, Codex, Cursor and others) reads the output of
every command it runs, and that output goes into the model's context, the
transcript and the provider's logs. cred-share can hand a secret to an agent,
or take one from it, without the secret ever being in that output:

```sh
# A one-time key to give the sender
cred-share receive --once
# The secret goes to a file, not the output
cred-share receive cs1.… -o db-password.txt
# Or straight into a command's environment
cred-share run cs1.… -e DB_PASSWORD -- ./migrate
# Make a secret without seeing it, and send it
openssl rand -base64 32 > token.txt
cred-share send thakku -f token.txt
```

With output to a pipe, as an agent reads it, `receive` won't print a text
secret unless you add `--print`. For agents that use MCP, `cred-share mcp`
gives the same through tools that never return a secret.

**What it protects, and what it doesn't.** The chat, the agent's transcript
and its logs only ever hold public keys and encrypted messages. A one-time key
is deleted once it has opened its message, so those messages can't be opened
later. But anything on the agent's computer that can read `~/.cred-share`, or
the saved file, can read the secret, and that includes the agent: it's the
instructions below that keep it from looking.

**Instructions for your agent.** Copy this into your project's `AGENTS.md` or
`CLAUDE.md` (it's also in [docs/agent-instructions.md](docs/agent-instructions.md)):

```markdown
## Secrets: cred-share

To get or give a secret (a password, token, key or credentials file), use
cred-share. Never print a secret, `cat` a file holding one, or paste one into
the chat: whatever you print goes into your context and the transcript.

- Receive: run `cred-share receive --once` and give the user the public key
  it prints, to pass to the sender. When the `cs1.` message comes back, run
  `cred-share receive MESSAGE -o PATH` to save the secret to a file readable
  only by the user, or `cred-share run MESSAGE -e NAME -- COMMAND` to hand
  it straight to the command that needs it. Pass the path or the variable on;
  don't read the secret.
- Send: write the secret to a file without printing it, then run
  `cred-share send NAME -f PATH` (or `cred-share send NAME < PATH` to send
  its contents as text), and give the user the `cs1.` message.
  `cred-share send gh:USER` or `gl:USER` sends to the SSH keys someone
  publishes on GitHub or GitLab.
- Use these non-interactive forms; don't run bare `cred-share receive` or
  `cred-share send`, which wait for input you can't type.
```

## How it works

cred-share uses [age](https://age-encryption.org) (hybrid ML-KEM-768 +
X25519 key agreement, post-quantum, and ChaCha20-Poly1305). The secret, its type, and any file name are all encrypted
and authenticated together, so a damaged or altered message is rejected rather
than decrypted wrong. There is no size limit.

What it does not do: it does not prove who sent a message, since anyone with
your public key can encrypt to you. Your private key in `~/.cred-share` is not
protected by a passphrase, so anyone who can read your home directory can
read it.

### Good to know

- For secrets you keep or share often, use your team's secrets manager or
  password manager (Vault, 1Password, Bitwarden) if you have one. cred-share
  is for a one-off handover.
- The secret is only as safe as the two computers at either end. Anyone with
  access to the receiver's computer can read the saved file or the screen.
- Someone with access to the chat could swap in their own key. If that
  matters, add `--fingerprint` to `receive` and `send` and check on a call
  that both show the same one.
- Rotate the secret after sharing it, if you can.
- Once a week, cred-share asks GitHub for the latest version when you run it
  in a terminal, and tells you if there's a newer one. Nothing about you or
  your secrets is sent. Set `CRED_SHARE_NO_UPDATE_CHECK=1` to turn it off.

### Upgrading from 1.0

Version 1.0 used RSA keys and a `t:…,d:…` message format. This version cannot
read those. Receivers get a new key automatically on the next
`cred-share receive`. The old `~/.cred-share/private_key` and `public_key`
files are no longer used and can be deleted.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md), and the
[cred-share kanban](https://github.com/orgs/openchack/projects/3) for what's
planned and in progress. To report a vulnerability, see
[SECURITY.md](SECURITY.md).

## License

Apache-2.0
