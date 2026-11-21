// SPDX-License-Identifier: Apache-2.0

// Package fixturesite is the local test website every integration test
// crawls (handoff section 14). It never touches the network beyond
// loopback and serves deterministic content: two runs of the same
// version produce byte-identical responses apart from the host and port.
//
// The site runs on two hosts. The main host is the crawl target; the
// external host stands in for third-party sites, so tests can check
// external links, cross-host redirects and canonicals without leaving the
// machine.
//
// Every case in handoff section 14 has at least one route; Routes returns
// them grouped by case, and the package tests check each one.
//
// The package lives under internal/ rather than testdata/ because the go
// tool skips testdata directories in ./... patterns, so a package there
// would never be built, vetted or linted (ADR 0020).
package fixturesite
