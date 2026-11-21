// SPDX-License-Identifier: Apache-2.0

package brand

import (
	"strings"
	"testing"
)

func TestUserAgent(t *testing.T) {
	ua := UserAgent("v1.0.0")
	if !strings.Contains(ua, "Sitewise/v1.0.0") {
		t.Fatalf("user agent %q lacks product token and version", ua)
	}
	if !strings.Contains(ua, BotInfoURL) {
		t.Fatalf("user agent %q lacks the bot info URL", ua)
	}
	if got := UserAgent(""); !strings.Contains(got, "Sitewise/dev") {
		t.Fatalf("empty version should fall back to dev, got %q", got)
	}
}

func TestFileExt(t *testing.T) {
	if !strings.HasPrefix(FileExt, ".") || strings.ContainsAny(FileExt, "/\\ ") {
		t.Fatalf("bad file extension %q", FileExt)
	}
}
