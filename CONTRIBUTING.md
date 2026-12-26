# Contributing to cred-share

Thanks for helping. cred-share is part of [openchack](https://openchack.com/contribute/), and new contributors are welcome: if you're not sure where to start, open an issue and ask.

## Set up

You need Go (the version in `go.mod`; `go` fetches the toolchain itself) and `make`.

```sh
git clone https://github.com/openchack/cred-share
cd cred-share
make check
```

`make check` runs what CI runs: gofmt, vet, build, the tests with the race detector, golangci-lint, govulncheck and gosec. `make fuzz` fuzzes the message decoder and file-name handling for 30 seconds each (`make fuzz FUZZTIME=5m` for longer).

## How we work

- **Test first.** For a bug fix or a feature, write the test that fails without it, then make it pass. Anything that reads input from someone else (a pasted message, a file name) also gets a fuzz target in `fuzz_test.go`.
- **Small pull requests** against `main`, with green CI. `main` is protected, so every change goes through a PR.
- **Compatibility.** The key and message formats are what lets two people on different versions talk. Changing them is a new major version, with a clear error for the old format, as `cs1.` does for 1.x messages.
- **Dependencies** stay few: cred-share trusts `filippo.io/age` and `golang.org/x/term`. Dependabot proposes updates weekly.

## Security issues

Don't open a public issue: see [SECURITY.md](SECURITY.md).
