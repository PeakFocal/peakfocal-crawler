// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
)

// AgentAccess is what one origin's robots.txt says to one user agent.
type AgentAccess struct {
	Agent
	// Group is the user-agent line that selected the rules: the token
	// itself, "*", or empty when no group applies.
	Group string `json:"group"`
	// OwnGroup is set when a group names the token.
	OwnGroup bool `json:"own_group"`
	// RootAllowed and RootRule are the verdict for the origin's root
	// path "/".
	RootAllowed bool   `json:"root_allowed"`
	RootRule    string `json:"root_rule"`
	// PathsChecked counts the crawled paths evaluated besides the root,
	// PathsBlocked those disallowed, BlockedSample the first few.
	PathsChecked  int      `json:"paths_checked"`
	PathsBlocked  int      `json:"paths_blocked"`
	BlockedSample []string `json:"blocked_sample,omitempty"`
}

// Flag kinds: blocks that look accidental. Each is worded "may be
// unintended"; none is a claim about what a provider will do.
const (
	// FlagSearchBlockedTrainingAllowed: a vendor's AI search crawler is
	// disallowed from the root while the same vendor's training crawler
	// is allowed, the reverse of the usual intent.
	FlagSearchBlockedTrainingAllowed = "ai_search_blocked_training_allowed"
	// FlagAISearchBlockedSearchAllowed: a vendor's search engine crawler
	// is allowed at the root while the same vendor's AI search crawler is
	// disallowed there (the handoff's example of an accidental block).
	FlagAISearchBlockedSearchAllowed = "ai_search_blocked_search_allowed"
	// FlagBlockedByWildcard: an AI search or user-triggered agent has no
	// group of its own and the "*" group disallows the root, while the
	// file gives other named crawlers groups that allow it.
	FlagBlockedByWildcard = "blocked_by_wildcard"
)

// Flag is one apparently accidental block.
type Flag struct {
	Kind    string   `json:"kind"`
	Tokens  []string `json:"tokens"`
	Message string   `json:"message"`
	// Lines are the robots.txt rules that decided it.
	Lines []string `json:"lines,omitempty"`
}

// Matrix is the AI bot access matrix of one origin.
type Matrix struct {
	Origin       string        `json:"origin"`
	RobotsURL    string        `json:"robots_url"`
	Availability string        `json:"availability"`
	StatusCode   int           `json:"status_code,omitempty"`
	Agents       []AgentAccess `json:"agents"`
	Flags        []Flag        `json:"flags,omitempty"`
}

// maxSample bounds BlockedSample.
const maxSample = 5

// Evaluate builds the matrix for an origin's robots.txt: each agent's
// verdict for the root and for paths (crawled URL paths with their query,
// each starting with "/"), using the RFC 9309 matcher of internal/robots,
// then the flags.
func Evaluate(f *robots.File, origin string, list List, paths []string) Matrix {
	m := Matrix{Origin: origin, RobotsURL: origin + "/robots.txt", Availability: string(f.Availability), StatusCode: f.StatusCode}
	root := &url.URL{Path: "/"}
	parsed := make([]*url.URL, 0, len(paths))
	for _, p := range paths {
		if u, err := url.Parse(p); err == nil {
			parsed = append(parsed, &url.URL{Path: u.Path, RawPath: u.RawPath, RawQuery: u.RawQuery})
		}
	}
	for _, a := range list.Agents {
		v := f.Match(a.Token, root)
		acc := AgentAccess{Agent: a, Group: v.Group, OwnGroup: v.Group != "" && v.Group != "*", RootAllowed: v.Allowed,
			RootRule: v.String()}
		for _, u := range parsed {
			acc.PathsChecked++
			if !f.Match(a.Token, u).Allowed {
				acc.PathsBlocked++
				if len(acc.BlockedSample) < maxSample {
					acc.BlockedSample = append(acc.BlockedSample, u.RequestURI())
				}
			}
		}
		m.Agents = append(m.Agents, acc)
	}
	if f.Availability == robots.Available {
		m.Flags = flags(f, m.Agents)
	}
	return m
}

// flags finds the apparently accidental blocks.
func flags(f *robots.File, agents []AgentAccess) []Flag {
	var out []Flag
	byVendor := map[string][]AgentAccess{}
	var vendors []string
	for _, a := range agents {
		if _, ok := byVendor[a.Vendor]; !ok {
			vendors = append(vendors, a.Vendor)
		}
		byVendor[a.Vendor] = append(byVendor[a.Vendor], a)
	}
	for _, v := range vendors {
		var blockedSearch, allowedTraining, allowedEngine []AgentAccess
		for _, a := range byVendor[v] {
			switch {
			case a.Purpose == PurposeAISearch && !a.RootAllowed:
				blockedSearch = append(blockedSearch, a)
			case a.Purpose == PurposeTraining && a.RootAllowed:
				allowedTraining = append(allowedTraining, a)
			case a.Purpose == PurposeSearch && a.RootAllowed:
				allowedEngine = append(allowedEngine, a)
			}
		}
		if len(blockedSearch) > 0 && len(allowedEngine) > 0 {
			fl := Flag{Kind: FlagAISearchBlockedSearchAllowed}
			for _, a := range append(slices.Clone(blockedSearch), allowedEngine...) {
				fl.Tokens = append(fl.Tokens, a.Token)
				fl.Lines = append(fl.Lines, a.Token+": "+a.RootRule)
			}
			fl.Message = fmt.Sprintf("robots.txt allows %s's search crawler %s at the site root (/) but disallows its AI search "+
				"crawler %s there; this may be unintended, so check that it is what you want", v, tokens(allowedEngine), tokens(blockedSearch))
			out = append(out, fl)
		}
		if len(blockedSearch) == 0 || len(allowedTraining) == 0 {
			continue
		}
		fl := Flag{Kind: FlagSearchBlockedTrainingAllowed}
		for _, a := range append(slices.Clone(blockedSearch), allowedTraining...) {
			fl.Tokens = append(fl.Tokens, a.Token)
			fl.Lines = append(fl.Lines, a.Token+": "+a.RootRule)
		}
		fl.Message = fmt.Sprintf("robots.txt disallows %s's AI search crawler %s at the site root (/) but allows its model-training "+
			"crawler %s there; this may be unintended, so check that it is what you want",
			v, tokens(blockedSearch), tokens(allowedTraining))
		out = append(out, fl)
	}
	named := namedAllowingGroups(f)
	if len(named) > 0 {
		var hit []AgentAccess
		for _, a := range agents {
			if (a.Purpose == PurposeAISearch || a.Purpose == PurposeUserTriggered) && a.Group == "*" && !a.RootAllowed && !a.SearchFallback {
				hit = append(hit, a)
			}
		}
		if len(hit) > 0 {
			fl := Flag{Kind: FlagBlockedByWildcard, Lines: []string{"*: " + hit[0].RootRule}}
			for _, a := range hit {
				fl.Tokens = append(fl.Tokens, a.Token)
			}
			fl.Message = fmt.Sprintf("%s have no group of their own, so the \"*\" group applies and disallows the site root (/), while "+
				"robots.txt gives %s groups that allow it; blocking these AI search and user-triggered agents may be unintended",
				tokens(hit), strings.Join(named, ", "))
			out = append(out, fl)
		}
	}
	return out
}

// namedAllowingGroups lists the user agents (other than "*") whose group
// allows the root path.
func namedAllowingGroups(f *robots.File) []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range f.Groups {
		for _, a := range g.Agents {
			name := strings.TrimSpace(a)
			if j := strings.IndexByte(name, '/'); j >= 0 {
				name = name[:j]
			}
			if name == "" || name == "*" || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			if f.Match(name, &url.URL{Path: "/"}).Allowed {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func tokens(list []AgentAccess) string {
	names := make([]string, len(list))
	for i, a := range list {
		names[i] = a.Token
	}
	return strings.Join(names, ", ")
}
