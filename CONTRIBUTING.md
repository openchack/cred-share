# Contributing to cred-share

Thanks for helping. cred-share is part of [openchack](https://openchack.com/contribute/), and new contributors are welcome: if you're not sure where to start, open an issue and ask.

The [cred-share kanban](https://github.com/orgs/openchack/projects/3) shows what's planned, in progress and done. Comment on an issue before you start, so two people don't do the same work.

## Set up

You need Go (the version in `go.mod`; `go` fetches the toolchain itself) and `make`.

```sh
git clone https://github.com/openchack/cred-share
cd cred-share
make check
```

`make check` runs what CI runs: gofmt, vet, build, the tests with the race detector, golangci-lint, govulncheck and gosec. `make fuzz` fuzzes the message decoder and file-name handling for 30 seconds each (`make fuzz FUZZTIME=5m` for longer).

## How we work

- **Test first.** For a bug fix or a feature, write the test or scenario that fails without it, check that it fails for the reason you expect, then make it pass. Anything that reads input from someone else (a pasted message, a file name) also gets a fuzz target in the `fuzz_test.go` of its package, added to the list in the Makefile's `fuzz` target.
- **Behaviour in Gherkin.** What a receiver or sender sees (what gets printed, saved, refused, and the error they're shown) is written as scenarios in `features/*.feature`, run by `TestFeatures` with [godog](https://github.com/cucumber/godog). Steps are in `internal/cli/features_steps_test.go` and drive the real CLI in-process, with the receiver and sender each on their own "computer" (a home and a working directory). Internals, such as the encoding or a helper's edge cases, stay as plain Go tests. Run only the scenarios with `go test -run TestFeatures -v ./internal/cli`.
- **Small pull requests** against `main`, with green CI. `main` is protected, so every change goes through a PR.
- **Compatibility.** The key and message formats are what lets two people on different versions talk. Changing them is a new major version, with a clear error for the old format, as `cs1.` does for 1.x messages.
- **Dependencies** stay few: the binary trusts only `filippo.io/age` and `golang.org/x/term`. godog is for tests only and isn't built into it. Dependabot proposes updates weekly.

## Security issues

Don't open a public issue: see [SECURITY.md](SECURITY.md).
