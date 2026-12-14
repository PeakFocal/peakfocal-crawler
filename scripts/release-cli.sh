#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Builds the CLI release archives (handoff section 14, "Packaging and
# release"): CGO_ENABLED=0 builds for macOS, Windows and Linux on amd64
# and arm64, with the version injected into internal/brand, packed as
# .tar.gz (macOS, Linux) or .zip (Windows) with LICENSE, README.md and
# CHANGELOG.md, and one SHA-256 checksums file.
#
#   scripts/release-cli.sh [version] [output directory]
#
# version defaults to `git describe --tags --always --dirty`; the output
# directory to dist/release. SOURCE_DATE_EPOCH (default: the last commit's
# time) fixes the build date and the archive timestamps, so two runs on
# one commit give identical archives. Needs GNU tar, gzip, zip and
# sha256sum (the release workflow runs it on Ubuntu).
set -euo pipefail
# zip stores local times; UTC keeps the archives identical on any machine.
export TZ=UTC

cd "$(dirname "$0")/.."

PKG=github.com/PeakFocal/peakfocal-crawler
BIN=peakfocal
VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
OUT="${2:-dist/release}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}"
export SOURCE_DATE_EPOCH
DATE="$(date -u -d "@$SOURCE_DATE_EPOCH" +%Y-%m-%dT%H:%M:%SZ)"
TARGETS="darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64"
LDFLAGS="-s -w -X $PKG/internal/brand.Version=$VERSION -X $PKG/internal/brand.Commit=$COMMIT -X $PKG/internal/brand.Date=$DATE"
# Archive names carry the version without a leading v.
NAME_VERSION="${VERSION#v}"

for tool in tar gzip zip sha256sum; do
	command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 1; }
done

rm -rf "$OUT"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

for t in $TARGETS; do
	os="${t%/*}"
	arch="${t#*/}"
	ext=""
	[ "$os" = windows ] && ext=".exe"
	name="${BIN}_${NAME_VERSION}_${os}_${arch}"
	dir="$stage/$name"
	mkdir -p "$dir"
	echo "build $os/$arch" >&2
	CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false \
		-ldflags "$LDFLAGS" -o "$dir/$BIN$ext" ./cmd/peakfocal
	cp LICENSE README.md CHANGELOG.md "$dir/"
	# Fixed timestamps and owners make the archives reproducible.
	find "$dir" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
	if [ "$os" = windows ]; then
		(cd "$stage" && find "$name" -print | LC_ALL=C sort | zip -q -X -@ "$OUT/$name.zip")
	else
		tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
			-C "$stage" -cf - "$name" | gzip -n -9 >"$OUT/$name.tar.gz"
	fi
done

(cd "$OUT" && sha256sum -- *.tar.gz *.zip >"${BIN}_${NAME_VERSION}_checksums.txt")
echo "wrote $OUT:" >&2
ls -l "$OUT" >&2
