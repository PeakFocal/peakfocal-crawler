# Developer tasks. CI runs the same commands (.github/workflows/ci.yml).
# GOFLAGS=-p=4 keeps parallel compiles within a small machine's memory.

GO        ?= go
GOFLAGS   ?= -p=4
LINT      ?= golangci-lint
PKG       := github.com/PeakFocal/peakfocal-crawler
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT    ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE      ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BRAND_X   := -X $(PKG)/internal/brand.Version=$(VERSION) -X $(PKG)/internal/brand.Commit=$(COMMIT) -X $(PKG)/internal/brand.Date=$(DATE)
LDFLAGS   := -s -w $(BRAND_X)
TARGETS   := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64
# Build tags of the desktop app. Linux without webkitgtk-6.0 (GTK 4) builds
# against GTK 3 with DESKTOP_TAGS=desktop,gtk3.
DESKTOP_TAGS ?= desktop

export GOFLAGS

.PHONY: all build test test-chrome lint fmt vet archtest rules-doc rubric-doc cross release-cli fixture tidy clean frontend bindings desktop package-desktop lint-desktop brand-ts

all: fmt vet lint test

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/peakfocal ./cmd/peakfocal

test:
	CGO_ENABLED=0 $(GO) test ./...

# Rendering tests need a Chrome, Chromium or Edge binary (PEAKFOCAL_BROWSER
# overrides discovery).
test-chrome:
	CGO_ENABLED=0 $(GO) test -tags chrome -count=1 -p=1 ./internal/render/... ./internal/crawl/... ./cmd/peakfocal/...

lint:
	$(LINT) run ./...

fmt:
	gofmt -l -w $$(git ls-files -co --exclude-standard '*.go')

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
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o dist/peakfocal-$$os-$$arch$$ext ./cmd/peakfocal || exit 1; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build ./... || exit 1; \
	done

# CLI release archives (.tar.gz, .zip) and a SHA-256 checksums file for
# all six targets in dist/release (scripts/release-cli.sh; the release
# workflow runs the same script).
release-cli:
	scripts/release-cli.sh $(VERSION) dist/release

# Front end: install the pinned packages, type-check, lint (Biome), test
# (Vitest) and build frontend/dist.
frontend:
	cd frontend && pnpm install --frozen-lockfile && pnpm exec tsc && pnpm exec biome ci . && pnpm test && pnpm build

# The front end's brand module, generated from internal/brand.
brand-ts:
	CGO_ENABLED=0 $(GO) generate ./internal/desktop

# TypeScript bindings of internal/desktop (needs wails3 and the desktop
# toolchain: cgo and the webview's development files).
bindings:
	wails3 generate bindings -f '-tags $(DESKTOP_TAGS)' -clean=true -ts -i

# The desktop app (bin/peakfocal-desktop) through the Wails task runner.
desktop:
	wails3 build EXTRA_TAGS=$(DESKTOP_TAGS) LDFLAGS_X="$(BRAND_X)"

# Desktop installers for this operating system through the Wails task
# runner (Linux: AppImage, .deb, .rpm and an Arch package in bin/; macOS:
# use the release workflow's universal .dmg steps; Windows: NSIS).
# PACKAGE_MAINTAINER names the Linux packages' maintainer.
PACKAGE_MAINTAINER ?= PeakFocal maintainers <srini@peakfocal.com>
# nfpm takes the packages' architecture from GOARCH.
package-desktop:
	GOARCH=$$($(GO) env GOARCH) PACKAGE_MAINTAINER="$(PACKAGE_MAINTAINER)" wails3 task package EXTRA_TAGS=$(DESKTOP_TAGS) LDFLAGS_X="$(BRAND_X)"

# Lint the files behind the desktop tag (needs frontend/dist and cgo).
lint-desktop:
	$(LINT) run --build-tags $(DESKTOP_TAGS) ./internal/desktop/... .

# Run the fixture site standalone (used by CLI kill-and-resume tests).
fixture:
	$(GO) run ./cmd/fixture -addr 127.0.0.1:8080 -external-addr 127.0.0.1:8081

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin dist