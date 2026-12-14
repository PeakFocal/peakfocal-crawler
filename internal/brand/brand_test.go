// SPDX-License-Identifier: Apache-2.0

package brand

import (
	"strings"
	"testing"
)

func TestUserAgent(t *testing.T) {
	ua := UserAgent("v1.0.0")
	if !strings.Contains(ua, "PeakFocal/v1.0.0") {
		t.Fatalf("user agent %q lacks product token and version", ua)
	}
	if !strings.Contains(ua, BotInfoURL) {
		t.Fatalf("user agent %q lacks the bot info URL", ua)
	}
	if got := UserAgent(""); !strings.Contains(got, "PeakFocal/dev") {
		t.Fatalf("empty version should fall back to dev, got %q", got)
	}
}

func TestUpdateEndpoint(t *testing.T) {
	// A placeholder repository contacts nothing unless a build sets the
	// address.
	if got := updateEndpoint("", "owner/repo", false); got != "" {
		t.Fatalf("placeholder repository gave %q, want empty", got)
	}
	if got := updateEndpoint("", "owner/repo", true); got != "https://api.github.com/repos/owner/repo/releases/latest" {
		t.Fatalf("confirmed repository gave %q", got)
	}
	if got := updateEndpoint("https://example.test/x", "owner/repo", false); got != "https://example.test/x" {
		t.Fatalf("override ignored: %q", got)
	}
	if got := updateEndpoint("", "", true); got != "" {
		t.Fatalf("empty repository gave %q", got)
	}
	if !ReleaseRepoConfirmed && UpdateURL == "" && UpdateEndpoint() != "" {
		t.Fatalf("this build has a placeholder repository but an endpoint %q", UpdateEndpoint())
	}
}

func TestFileExt(t *testing.T) {
	if !strings.HasPrefix(FileExt, ".") || strings.ContainsAny(FileExt, "/\\ ") {
		t.Fatalf("bad file extension %q", FileExt)
	}
}
