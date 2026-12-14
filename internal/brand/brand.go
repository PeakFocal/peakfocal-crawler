// SPDX-License-Identifier: Apache-2.0

// Package brand is the one place the product name lives. A rename is a
// change to this file only (handoff sections 4 and 17, PRD S5).
package brand

const (
	// Name is the product name.
	Name = "PeakFocal"
	// ProductName is the name of this open-source tool.
	ProductName = "PeakFocal Crawler"
	// Binary is the CLI binary name.
	Binary = "peakfocal"
	// FileExt is the crawl file extension, including the dot.
	FileExt = ".peakfocal"
	// Domain is the product domain.
	Domain = "peakfocal.com"
	// BotInfoURL explains the crawler to site owners; it is part of the
	// default user agent (handoff section 12).
	BotInfoURL = "https://peakfocal.com/bot"
	// UserAgentToken is the product token robots.txt groups can address.
	UserAgentToken = "PeakFocal"
	// EnvPrefix prefixes every environment variable the tool reads.
	EnvPrefix = "PEAKFOCAL_"
	// ReleaseRepo is the GitHub repository ("owner/repo") whose releases
	// the desktop app's update check reads (GitHub Releases API,
	// ReleasesLatestURL). The repository is public but has no release
	// until v0.1.0 is published, so ReleaseRepoConfirmed stays false until
	// then: a build that does not set UpdateURL contacts nothing. The release workflow sets UpdateURL
	// from the repository it runs in, so a published build checks its
	// own releases.
	ReleaseRepo = "PeakFocal/peakfocal-crawler"
	// ReleaseRepoConfirmed is false until the repository has a release;
	// a repository with none answers 404 to the check.
	ReleaseRepoConfirmed = false
)

// Build information, set at link time:
//
//	go build -ldflags "-X github.com/PeakFocal/peakfocal-crawler/internal/brand.Version=v1.2.3 \
//	  -X github.com/PeakFocal/peakfocal-crawler/internal/brand.Commit=abc123 \
//	  -X github.com/PeakFocal/peakfocal-crawler/internal/brand.Date=2026-11-22T00:00:00Z"
//
// These are the only package-level variables in the module that are not
// constants, and only the linker writes them.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
	// UpdateURL overrides where the desktop app's update check reads the
	// latest release (see UpdateEndpoint and service.CheckUpdate). The
	// release workflow sets it with -X to ReleasesLatestURL of the
	// repository the release is built in. Empty in other builds. The CLI
	// never checks for updates.
	UpdateURL = ""
)

// ReleasesLatestURL returns the GitHub Releases API address of a
// repository's latest published release (not a draft or pre-release):
// https://docs.github.com/en/rest/releases/releases#get-the-latest-release
func ReleasesLatestURL(repo string) string {
	return "https://api.github.com/repos/" + repo + "/releases/latest"
}

// UpdateEndpoint returns the address the desktop update check reads:
// UpdateURL when the build set one, else ReleaseRepo's latest release
// once ReleaseRepoConfirmed is true, else "" (not configured: nothing is
// contacted).
func UpdateEndpoint() string {
	return updateEndpoint(UpdateURL, ReleaseRepo, ReleaseRepoConfirmed)
}

func updateEndpoint(override, repo string, confirmed bool) string {
	switch {
	case override != "":
		return override
	case confirmed && repo != "":
		return ReleasesLatestURL(repo)
	default:
		return ""
	}
}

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
