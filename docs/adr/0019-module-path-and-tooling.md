# ADR 0019: Module path, name constants and build tooling

Status: Accepted (Phase 0, 22 Nov 2026)

## Context

Handoff section 4 gives `github.com/cnu/sitewise` as the default module path, open until the owner names the repository. The owner asked for autonomous execution with recommended defaults. Section 17 wants the product name in one constants file.

## Decision

- Module path `github.com/cnu/sitewise`, `go 1.27` in `go.mod` (no `toolchain` line, so CI's setup-go resolves the newest 1.27.x).
- `internal/brand` holds the name (Sitewise), product name (Sitewise Crawler), binary (`sitewise`), crawl-file extension (`.sitewise`), domain, bot-info URL (`https://sitewise.tools/bot`), user-agent token, environment-variable prefix (`SITEWISE_`) and the build version, commit and date set with `-ldflags -X`. The default user agent is `Mozilla/5.0 (compatible; Sitewise/<version>; +https://sitewise.tools/bot)`. The import guard fails on the product name in any other non-test string literal.
- A `Makefile` (not a Taskfile) for developer tasks: `make` is everywhere, and Phase 5's Wails Taskfiles stay scoped to the desktop build that `wails3 init` generates.
- golangci-lint v2 configuration in `.golangci.yml`: the `standard` set plus bodyclose, copyloopvar, errorlint, gocritic, misspell, noctx, nolintlint, unconvert and usestdlibvars; gofmt and goimports as formatters; the `chrome` build tag is linted too.
- Package-level state is limited to the ldflags build variables, sentinel errors and compiled regular expressions, all read-only after start-up. Catalogues (query fields, rules, migrations, user-agent presets) are functions that build fresh values.

## Consequences

Changing the module path later is a mechanical rewrite of import paths. A rename of the product is a change to `internal/brand` plus documentation.
