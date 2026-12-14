// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// EnvBrowser names the environment variable that overrides browser
// discovery with a binary path (provisioning step 1).
const EnvBrowser = brand.EnvPrefix + "BROWSER"

// EnvNoSandbox, when "1", adds --no-sandbox. It exists only for CI runners
// that cannot provide Chromium's sandbox (handoff section 8); never set it
// on a desktop.
const EnvNoSandbox = brand.EnvPrefix + "CHROME_NO_SANDBOX"

// ErrNoBrowser is returned when no Chrome, Chromium or Edge binary is found.
var ErrNoBrowser = errors.New("no Chrome, Chromium or Edge browser found")

// System abstracts the operating system for browser discovery, so the
// search order is testable without a browser.
type System struct {
	GOOS     string
	Getenv   func(string) string
	LookPath func(string) (string, error)
	// IsFile reports whether an absolute path is an existing regular file.
	IsFile func(string) bool
	// Version asks a browser binary for its version; nil reports none.
	Version func(ctx context.Context, path string) string
}

// HostSystem returns the System of the running process.
func HostSystem(goos string) System {
	return System{
		GOOS:     goos,
		Getenv:   os.Getenv,
		LookPath: exec.LookPath,
		IsFile: func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && fi.Mode().IsRegular()
		},
		Version: browserVersion,
	}
}

// Candidates returns the browser names and paths tried for goos, in order:
// Chrome, then Chromium, then Edge.
func Candidates(goos string, getenv func(string) string) []string {
	switch goos {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	case "windows":
		pf, pf86, local := getenv("ProgramFiles"), getenv("ProgramFiles(x86)"), getenv("LocalAppData")
		var out []string
		for _, base := range []string{pf, pf86, local} {
			if base != "" {
				out = append(out, filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
		if local != "" {
			out = append(out, filepath.Join(local, "Chromium", "Application", "chrome.exe"))
		}
		for _, base := range []string{pf86, pf} {
			if base != "" {
				out = append(out, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
			}
		}
		return append(out, "chrome.exe", "msedge.exe")
	default:
		return []string{
			"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
			"/usr/bin/chromium", "/snap/bin/chromium", "microsoft-edge", "microsoft-edge-stable",
		}
	}
}

// FindBrowser resolves the browser binary: a configured path first, then
// the EnvBrowser override, then installed browsers in Candidates order
// (provisioning steps 1 and 2; Provisioner adds steps 3 and 4).
func FindBrowser(ctx context.Context, sys System, configured string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("find browser: %w", err)
	}
	for _, explicit := range []string{configured, sys.Getenv(EnvBrowser)} {
		if explicit == "" {
			continue
		}
		if isPath(explicit) {
			if sys.IsFile(explicit) {
				return explicit, nil
			}
			return "", fmt.Errorf("configured browser %q: %w", explicit, ErrNoBrowser)
		}
		p, err := sys.LookPath(explicit)
		if err != nil {
			return "", fmt.Errorf("configured browser %q: %w", explicit, errors.Join(ErrNoBrowser, err))
		}
		return p, nil
	}
	for _, c := range Candidates(sys.GOOS, sys.Getenv) {
		if isPath(c) {
			if sys.IsFile(c) {
				return c, nil
			}
			continue
		}
		if p, err := sys.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", ErrNoBrowser
}

// isPath reports whether s is a path rather than a program name to look up
// on PATH. It is independent of the host OS so discovery for every OS can
// be tested on one machine.
func isPath(s string) bool { return strings.ContainsAny(s, "/\\") }
