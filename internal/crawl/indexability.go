// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"net/http"
	"slices"
)

// Indexability reasons stored in urls.indexability_reason (handoff
// section 7, "Indexability and the reason"). Indexability models Google
// Search: robots meta tags and X-Robots-Tag values for all crawlers or for
// Googlebot apply, rules for other crawlers do not
// (https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag).
const (
	ReasonBlockedByRobots = "blocked_by_robots"
	ReasonFetchError      = "fetch_error"
	ReasonRedirected      = "redirected"
	ReasonClientError     = "client_error"
	ReasonServerError     = "server_error"
	ReasonOtherStatus     = "non_200_status"
	ReasonNoindex         = "noindex"
	ReasonCanonicalised   = "canonicalised"
)

// IndexAgents are the user-agent names whose robots rules decide
// indexability, besides rules for all crawlers.
func IndexAgents() []string { return []string{"googlebot"} }

// indexInput is what indexability needs to know about one internal URL.
type indexInput struct {
	URL            string
	RobotsBlocked  bool
	FetchFailed    bool
	Status         int
	Noindex        bool
	HeadCanonicals []string // normalised
	HTTPCanonicals []string // normalised
}

// indexability decides whether a URL is indexable and, if not, why. The
// first reason that applies wins, in this order: blocked by robots.txt,
// fetch error, redirect, client error, server error, other non-200 status,
// noindex, canonicalised. A page is canonicalised when its rel=canonical
// links (HTML head and HTTP header together; see
// https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)
// name exactly one URL and it is a different URL. When they name several
// URLs the page names no single preferred URL, and this tool's rule is to
// treat that as no canonical; Phase 2 rules report the conflict.
func indexability(in indexInput) (bool, string) {
	switch {
	case in.RobotsBlocked:
		return false, ReasonBlockedByRobots
	case in.FetchFailed:
		return false, ReasonFetchError
	case in.Status >= 300 && in.Status < 400:
		return false, ReasonRedirected
	case in.Status >= 400 && in.Status < 500:
		return false, ReasonClientError
	case in.Status >= 500:
		return false, ReasonServerError
	case in.Status != http.StatusOK:
		return false, ReasonOtherStatus
	case in.Noindex:
		return false, ReasonNoindex
	}
	var set []string
	for _, c := range append(append([]string{}, in.HeadCanonicals...), in.HTTPCanonicals...) {
		if !slices.Contains(set, c) {
			set = append(set, c)
		}
	}
	if len(set) == 1 && set[0] != in.URL {
		return false, ReasonCanonicalised
	}
	return true, ""
}
