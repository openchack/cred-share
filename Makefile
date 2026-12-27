.PHONY: fmt
fmt:
	@fmt_out="$$(gofmt -l .)"; \
	if [ -n "$$fmt_out" ]; then \
		echo "not gofmt'd:"; echo "$$fmt_out"; exit 1; \
	fi

.PHONY: vet
vet:
	go vet ./...

.PHONY: build
build:
	go build ./...

.PHONY: test
test:
	go test -race -count=1 ./...

# Built with `go run pkg@version` in its own module rather than as a go.mod
# `tool`: golangci-lint and gosec pull in many dependencies (gosec's autofix
# even brings in LLM and cloud SDKs), which would bloat cred-share's go.sum.
# Same versions as xscan.
GOLANGCI_LINT_VERSION := v2.16.0
GOSEC_VERSION := v2.31.0

.PHONY: lint
lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

.PHONY: vulncheck
vulncheck:
	go tool govulncheck ./...

.PHONY: sast
sast:
	go run github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION) ./...

# Fuzzes each target for FUZZTIME (default 30s). Plain `make test` already
# runs their seed corpus. Each is PACKAGE:TARGET, for a package in internal/.
FUZZTIME ?= 30s
.PHONY: fuzz
fuzz:
	for t in message:FuzzOpen message:FuzzSealOpen safefile:FuzzSafeFileName; do \
		go test -run '^$$' -fuzz "^$${t#*:}$$" -fuzztime $(FUZZTIME) "./internal/$${t%%:*}" || exit 1; \
	done

# Everything CI checks, in one command.
.PHONY: check
check: fmt vet build test lint vulncheck sast

# Re-render docs/demo.svg from a real exchange (see hack/demos/main.go).
.PHONY: demo
demo:
	go run ./hack/demos

# Re-render docs/cred-share-social-card.png, the repository's social preview
# (Settings > General > Social preview), from its SVG with headless Chrome.
# GitHub has no API for it: upload the PNG there by hand after changing it.
CHROME ?= /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
.PHONY: social-card
social-card:
	"$(CHROME)" --headless --disable-gpu --hide-scrollbars --window-size=1200,630 --virtual-time-budget=5000 \
		--screenshot=docs/cred-share-social-card.png "file://$(CURDIR)/docs/cred-share-social-card.svg"
