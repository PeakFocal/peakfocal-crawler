# Developer tasks. CI runs the same commands (.github/workflows/ci.yml).
# GOFLAGS=-p=4 keeps parallel compiles within a small machine's memory.

GO        ?= go
GOFLAGS   ?= -p=4
LINT      ?= golangci-lint
PKG       := github.com/cnu/sitewise
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT    ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE      ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS   := -s -w -X $(PKG)/internal/brand.Version=$(VERSION) -X $(PKG)/internal/brand.Commit=$(COMMIT) -X $(PKG)/internal/brand.Date=$(DATE)
TARGETS   := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64

export GOFLAGS

.PHONY: all build test test-chrome lint fmt vet archtest rules-doc rubric-doc cross fixture tidy clean

all: fmt vet lint test

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/sitewise ./cmd/sitewise

test:
	CGO_ENABLED=0 $(GO) test ./...

# Rendering tests need a Chrome, Chromium or Edge binary (SITEWISE_BROWSER
# overrides discovery).
test-chrome:
	CGO_ENABLED=0 $(GO) test -tags chrome -count=1 -p=1 ./internal/render/... ./internal/crawl/... ./cmd/sitewise/...

lint:
	$(LINT) run ./...

fmt:
	gofmt -l -w .

vet:
	CGO_ENABLED=0 $(GO) vet ./...
	CGO_ENABLED=0 $(GO) vet -tags chrome ./...

archtest:
	CGO_ENABLED=0 $(GO) test -count=1 ./internal/archtest/...

# Regenerate docs/RULES.md from the rule catalogue (TestRulesDoc fails
# when it is stale).
rules-doc:
	CGO_ENABLED=0 $(GO) generate ./internal/rules

rubric-doc:
	CGO_ENABLED=0 $(GO) generate ./internal/score

# Cross-compile the CLI, and every core package, for all six targets with
# CGO disabled (ADR 0008).
cross:
	@for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "build $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o dist/sitewise-$$os-$$arch$$ext ./cmd/sitewise || exit 1; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build ./... || exit 1; \
	done

# Run the fixture site standalone (used by CLI kill-and-resume tests).
fixture:
	$(GO) run ./cmd/fixture -addr 127.0.0.1:8080 -external-addr 127.0.0.1:8081

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin dist
