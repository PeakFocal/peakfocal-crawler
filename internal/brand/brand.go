// SPDX-License-Identifier: Apache-2.0

// Package brand is the one place the product name lives. A rename is a
// change to this file only (handoff sections 4 and 17, PRD S5).
package brand

const (
	// Name is the product name.
	Name = "Sitewise"
	// ProductName is the name of this open-source tool.
	ProductName = "Sitewise Crawler"
	// Binary is the CLI binary name.
	Binary = "sitewise"
	// FileExt is the crawl file extension, including the dot.
	FileExt = ".sitewise"
	// Domain is the product domain.
	Domain = "sitewise.tools"
	// BotInfoURL explains the crawler to site owners; it is part of the
	// default user agent (handoff section 12).
	BotInfoURL = "https://sitewise.tools/bot"
	// UserAgentToken is the product token robots.txt groups can address.
	UserAgentToken = "Sitewise"
	// EnvPrefix prefixes every environment variable the tool reads.
	EnvPrefix = "SITEWISE_"
)

// Build information, set at link time:
//
//	go build -ldflags "-X github.com/cnu/sitewise/internal/brand.Version=v1.2.3 \
//	  -X github.com/cnu/sitewise/internal/brand.Commit=abc123 \
//	  -X github.com/cnu/sitewise/internal/brand.Date=2026-11-22T00:00:00Z"
//
// These are the only package-level variables in the module that are not
// constants, and only the linker writes them.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
	// UpdateURL is where the desktop app's update check reads the latest
	// release (a small JSON document, see service.CheckUpdate). No
	// release endpoint exists yet, so this is a placeholder on the
	// reserved .invalid domain (RFC 2606), which the check treats as "not
	// configured" and never contacts; a release build sets the real one
	// with -X. The CLI never checks for updates.
	UpdateURL = "https://updates.invalid/sitewise/latest.json"
)

// UserAgent returns the default crawler user agent for the given version.
// It names the product and links to a page that explains the crawler.
func UserAgent(version string) string {
	if version == "" {
		version = "dev"
	}
	return "Mozilla/5.0 (compatible; " + UserAgentToken + "/" + version + "; +" + BotInfoURL + ")"
}

// DefaultUserAgent returns the user agent for the running build.
func DefaultUserAgent() string { return UserAgent(Version) }
