# Security policy

cred-share exists to keep a secret out of a chat log, so a bug that leaks one is the most serious kind we can have.

## Reporting a vulnerability

Please **do not** open a public issue. Use GitHub's private vulnerability reporting instead:

1. Go to the [Security tab](https://github.com/openchack/cred-share/security) of this repository.
2. Click **Report a vulnerability**.

That opens a private thread with the maintainers until a fix is out. If you'd rather not use it, open an issue asking a maintainer to contact you, with no details of the problem in it.

## Supported versions

Fixes land on `main` and in the next release. Only the latest release is supported. 1.x (RSA keys) is not: please upgrade.

## Scope

In scope: the `cred-share` CLI, its message and key formats, how it stores your key in `~/.cred-share`, how it saves received files, and the published release archives with their signatures and provenance.

Known limits, documented in the [README](README.md#how-it-works): a message doesn't prove who sent it, and the private key has no passphrase. Reports that make these worse are welcome; the limits themselves are not vulnerabilities.

## What CI checks on every change

- Tests on Linux, macOS and Windows, with the race detector: unit tests, the Gherkin scenarios in `features/`, and short fuzzing of the message decoder and the file-name handling.
- **govulncheck:** known vulnerabilities in dependencies that cred-share's code can reach.
- **gosec** (`make sast`) and **golangci-lint** (`make lint`): static analysis.
- **CodeQL:** data-flow analysis, results in code scanning.
- **gitleaks:** committed secrets.
- **OpenSSF Scorecard:** weekly supply-chain checks, shown on [scorecard.dev](https://scorecard.dev/viewer/?uri=github.com/openchack/cred-share).
