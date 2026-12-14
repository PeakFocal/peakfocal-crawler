# Contributing to PeakFocal Crawler

Thank you for helping. This file covers the build, the checks a change must pass and how releases are made. The working rules behind them are in [CLAUDE.md](CLAUDE.md) and the design in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/adr/](docs/adr/).

## Ground rules

- **Core isolation.** Only `internal/desktop` and the root `main.go` import Wails. Everything else builds with `CGO_ENABLED=0`.
- **SQL lives in `internal/store` only.** The CLI, the MCP server and the desktop app call `internal/service` and nothing below it.
- **Tests ship with the code.** Every rule has positive and negative cases. Rendering tests sit behind the `chrome` build tag. Tests never contact third-party sites: use the fixture site in `internal/fixturesite`.
- **No invented rules.** Each SEO rule links to a search engine's documentation or a published standard. No finding may claim that a robots.txt setting guarantees inclusion, exclusion, training behaviour or AI citation.
- **Deterministic facts.** Crawl facts never come from an LLM; inferred assessments are stored and reported apart and never affect the score.
- **Polite and local.** robots.txt respected by default, rate limits on, no telemetry, no calls home. Secrets never enter a crawl file, a profile or source control.
- **Go style.** `gofmt`, golangci-lint clean, `context.Context` first, errors wrapped with `%w`, `log/slog`, no global mutable state.
- **Front end.** TypeScript strict, no `any`, Biome for lint and format.
- **Licence header.** Every source file starts with `// SPDX-License-Identifier: Apache-2.0` (`#` in shell scripts); `internal/archtest` checks the Go files.
- **The product name** lives in `internal/brand` only.
- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), one logical change each.

## Build and test

Pinned versions are in docs/HANDOFF.md section 6: Go 1.27, golangci-lint v2.15.0, Node 26 with pnpm 12.21.0, Wails CLI v3.1.0. On a small machine keep `GOFLAGS=-p=4` (the Makefile sets it).

| Task | Command |
| --- | --- |
| Format, vet, lint, test | `make all` |
| Tests | `make test` (`CGO_ENABLED=0 go test ./...`) |
| Rendering tests | `make test-chrome` (needs Chrome, Chromium or Edge; `PEAKFOCAL_BROWSER` overrides discovery) |
| Import and licence-header guard | `make archtest` |
| Regenerate generated docs | `make rules-doc`, `make rubric-doc`, `go generate ./internal/config` (tests fail when they are stale) |
| Front end | `make frontend` (type-check, Biome, Vitest, build) |
| Desktop app | `make desktop` (Linux with only GTK 3: `DESKTOP_TAGS=desktop,gtk3`) |
| Desktop bindings and brand module | `make bindings`, `make brand-ts` (CI fails when committed bindings are stale) |
| CLI release archives | `make release-cli` |
| Desktop installers for this system | `make package-desktop` |

## Pull requests

CI (`.github/workflows/ci.yml`) runs gofmt, vet for all three target operating systems, golangci-lint, the import guard, tests on Linux, macOS and Windows, the race detector, rendering tests, cross-compilation of the six CLI targets, the release archive script, the front end checks and the Linux desktop build and packaging. Please run `make all` and, if you touched the front end, `make frontend` before opening one.

## Icons and the disk image

The app icon comes from `build/brand/peakfocal-mark-tile.svg`. After changing it, rebuild `build/appicon.png` (1024 px, tile at 896 px, transparent margin) and the `.icns` and `.ico` with `wails3 generate icons -input appicon.png -macfilename darwin/icons.icns -windowsfilename windows/icon.ico` in `build/`, copy the png to `build/darwin/dmg-file-icon.png` and make its `.icns` the same way. The disk image background is `build/brand/dmg-background.svg`: run `rsvg-convert dmg-background.svg -o ../darwin/dmg-background.png` in `build/brand/`. `build/darwin/Assets.car` is made on macOS only (the release job does it); do not commit a copy.

## Releases

1. Update `CHANGELOG.md` (move entries into the new version with its date).
2. Set the version in `build/config.yml` (`info.version`) and `build/linux/nfpm/nfpm.yaml` (`version`), then run `wails3 task common:update:build-assets` and check that it kept the file association and the other edits in `build/` (or edit `build/darwin/Info.plist`, `build/windows/info.json` and `build/windows/nsis/wails_tools.nsh` by hand). The release workflow refuses a tag that does not match.
3. Commit, then tag and push: `git tag -a v0.1.0 -m "PeakFocal v0.1.0" && git push origin v0.1.0`.

The release workflow (`.github/workflows/release.yml`) builds the CLI archives, the macOS universal `.dmg`, the Windows NSIS installers (x64 and arm64), the Linux AppImage, `.deb` and `.rpm` (amd64 and arm64), and publishes them with one SHA-256 checksums file. Tags with a pre-release suffix (`v0.2.0-rc1`) make a pre-release. The package maintainer is srini@peakfocal.com (`PACKAGE_MAINTAINER` in the workflow and the Makefile). Signing switches on when these repository secrets exist; until then the macOS and Windows installers are published unsigned and users need the extra steps in docs/user/install.md:

| Secret | Use |
| --- | --- |
| `MACOS_CERTIFICATE_P12`, `MACOS_CERTIFICATE_PASSWORD`, `MACOS_SIGNING_IDENTITY` | Sign the macOS app and disk image with a Developer ID Application certificate (base64 of the .p12) |
| `APPLE_API_KEY_P8`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID` | Notarise and staple the disk image with an App Store Connect API key (base64 of the .p8) |
| `WINDOWS_CERTIFICATE_PFX`, `WINDOWS_CERTIFICATE_PASSWORD` | Sign the Windows app and installers (base64 of the .pfx) |

The release builds set the desktop update check's address to the releases of the repository they run in. `ReleaseRepo` in `internal/brand` names the repository. `ReleaseRepoConfirmed` is true since v0.1.0 was published, so local builds check it too; a repository without a release would answer 404.
