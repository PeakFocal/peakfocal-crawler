# Install

Each release on the project's GitHub Releases page has the command-line tool for six platforms, the desktop app for macOS, Windows and Linux, and one checksums file. Releases are built by the repository's release workflow from a `v*` tag (`.github/workflows/release.yml`).

| File | What it is |
| --- | --- |
| `peakfocal_<version>_<os>_<arch>.tar.gz` or `.zip` | The CLI (`peakfocal`) for macOS (`darwin`), Linux and Windows on `amd64` and `arm64`, with the licence, README and changelog |
| `PeakFocal-Crawler_<version>_macos_universal.dmg` | The desktop app for Macs with Apple silicon or Intel (macOS 12 or later) |
| `PeakFocal-Crawler_<version>_windows_amd64_setup.exe`, `..._arm64_setup.exe` | The desktop app's installer for Windows on x64 or Arm |
| `PeakFocal-Crawler_<version>_linux_<arch>.AppImage`, `.deb`, `.rpm` | The desktop app for Linux |
| `peakfocal_<version>_checksums.txt` | SHA-256 checksums of every file above |

## Check the download

```sh
sha256sum -c --ignore-missing peakfocal_<version>_checksums.txt        # Linux
shasum -a 256 -c --ignore-missing peakfocal_<version>_checksums.txt    # macOS
```

On Windows, compare `Get-FileHash <file> -Algorithm SHA256` with the line in the checksums file.

## The command-line tool

The CLI is one static binary with no dependencies.

```sh
tar -xzf peakfocal_<version>_linux_amd64.tar.gz
sudo install peakfocal_<version>_linux_amd64/peakfocal /usr/local/bin/   # or anywhere on your PATH
peakfocal version
```

On Windows, unzip the archive and put `peakfocal.exe` in a folder on your `PATH`. On macOS, a binary downloaded with a browser is quarantined; remove the flag with `xattr -d com.apple.quarantine ./peakfocal` after checking the checksum.

JavaScript rendering is optional and needs a browser: an installed Chrome, Chromium or Edge is used, or `peakfocal browser install --yes` downloads Chrome for Testing's `chrome-headless-shell` into your cache folder. Nothing is downloaded without `--yes`. Linux on arm64 has no published `chrome-headless-shell`; install Chromium from your distribution instead.

## The desktop app

### macOS

Open the `.dmg` and drag the app to Applications. Until the project has an Apple Developer ID, builds are not signed or notarised, so macOS refuses to open the app. After checking the checksum, remove the quarantine flag: `xattr -dr com.apple.quarantine /Applications/PeakFocal\ Crawler.app`. (Older macOS versions also offer Control-click, Open in Finder; recent versions may instead need Open Anyway in System Settings, Privacy & Security. Neither path has been tested yet.) Signed and notarised builds will open normally once certificates exist; the release workflow already has the steps.

### Windows

Run the installer for your processor (x64 or Arm). It installs the app for all users and adds Start menu and desktop shortcuts. The app uses Microsoft Edge WebView2; if the WebView2 runtime is missing (it ships with Windows 11 and current Windows 10), the installer runs Microsoft's bootstrapper, which downloads it from Microsoft. Until a code-signing certificate exists, SmartScreen warns about an unknown publisher: choose More info, then Run anyway.

### Linux

The desktop app is built with Wails v3.1.0 on GTK 4 and WebKitGTK 6.0, so the `.deb` and `.rpm` need those libraries from your distribution. The package manager installs them:

| Distribution | Packages the app needs |
| --- | --- |
| Debian 13, Ubuntu 24.04 and later | `libgtk-4-1`, `libwebkitgtk-6.0-4` |
| Fedora, RHEL-compatible | `gtk4`, `webkitgtk6.0` |
| Arch Linux | `gtk4`, `webkitgtk-6.0` |

```sh
sudo apt install ./PeakFocal-Crawler_<version>_linux_amd64.deb    # Debian, Ubuntu
sudo dnf install ./PeakFocal-Crawler_<version>_linux_amd64.rpm    # Fedora
```

The packages install `/usr/bin/peakfocal-desktop`, a menu entry, an icon and the crawl-file type, so `.peakfocal` files open in the app.

The AppImage carries its own GTK and WebKitGTK libraries and runs on most distributions without installing anything: `chmod +x PeakFocal_*.AppImage` and run it. It is much larger than the packages (about 113 MB) for that reason. It is built on Ubuntu 24.04, so distributions older than that may not run it (not tested).

## Build from source

Needs Go 1.27 or later. The CLI and everything except the desktop app build without cgo:

```sh
git clone <repository URL> && cd peakfocal
make build        # bin/peakfocal
make release-cli  # all six CLI archives and the checksums file in dist/release
```

The desktop app also needs Node 26, pnpm 12, the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`), a C compiler and the webview's development files (`wails3 doctor` lists them). Then `make desktop` builds `bin/peakfocal-desktop` and `make package-desktop` builds this system's installers. On Linux with only GTK 3 and WebKitGTK 4.1, add `DESKTOP_TAGS=desktop,gtk3` (and install the Wails CLI with `-tags gtk3`). See [CONTRIBUTING.md](../../CONTRIBUTING.md).

## Uninstall

Remove the binary or the app (`sudo apt remove peakfocal-desktop`, the Windows "Installed apps" list, or drag the app to the Bin on macOS). Your crawl files stay where you saved them. Settings and profiles are in `<user config folder>/peakfocal/` and the managed browser in `<user cache folder>/peakfocal/browser` (`peakfocal browser remove` deletes it).
