// SPDX-License-Identifier: Apache-2.0

// Package aiaccess holds the deterministic checks of the site-level AI
// access audit and the agent view (handoff section 9): the AI user-agent
// list and the robots.txt access matrix built from it, the usage-preference
// signals (Content-Signal and the IETF AI Preferences Content-Usage form),
// llms.txt parsing and a draft generator, and the accessibility-tree checks
// browsing agents depend on.
//
// Nothing here fetches anything: the crawl engine fetches robots.txt,
// llms.txt and the Markdown probes, stores them in the crawl file, and the
// functions here judge what was stored, so every result can be computed
// again from the crawl file alone.
//
// robots.txt and usage preferences are requests to crawlers. No result of
// this package claims that a setting guarantees inclusion, exclusion,
// training behaviour or citation by any AI provider; the vendor's own
// statement about robots.txt is quoted with each user agent.
package aiaccess

import (
	_ "embed" // the default user-agent list
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// Purpose groups user agents (handoff section 9: model training, AI search
// indexing, user-triggered fetching). Search engines' own crawlers are
// listed as search so accidental blocks can be told apart; other is for
// crawlers whose vendor states no AI purpose.
type Purpose string

// Purposes.
const (
	PurposeTraining      Purpose = "training"
	PurposeAISearch      Purpose = "ai_search"
	PurposeUserTriggered Purpose = "user_triggered"
	PurposeSearch        Purpose = "search"
	PurposeOther         Purpose = "other"
)

// Purposes lists the purposes in display order.
func Purposes() []Purpose {
	return []Purpose{PurposeTraining, PurposeAISearch, PurposeUserTriggered, PurposeSearch, PurposeOther}
}

// Label is a purpose's display name.
func (p Purpose) Label() string {
	switch p {
	case PurposeTraining:
		return "Model training"
	case PurposeAISearch:
		return "AI search indexing"
	case PurposeUserTriggered:
		return "User-triggered fetching"
	case PurposeSearch:
		return "Search engine crawling"
	case PurposeOther:
		return "Other"
	}
	return string(p)
}

// Agent is one entry of the user-agent data file.
type Agent struct {
	// Token is the robots.txt product token.
	Token   string  `json:"token"`
	Vendor  string  `json:"vendor"`
	Purpose Purpose `json:"purpose"`
	// Description says what the vendor says the agent does.
	Description string `json:"description"`
	// SourceURL is the vendor's documentation the entry was checked
	// against, on Checked (YYYY-MM-DD).
	SourceURL string `json:"source_url"`
	Checked   string `json:"checked"`
	// Robots quotes what the vendor says about robots.txt for this agent,
	// when it says something.
	Robots string `json:"robots,omitempty"`
	// UserAgent is the full user-agent string, when the vendor documents
	// one literally.
	UserAgent string `json:"user_agent,omitempty"`
	// ControlOnly marks a token that controls how another crawler's data
	// is used and has no crawler of its own.
	ControlOnly bool `json:"control_only,omitempty"`
	// SearchFallback marks an agent whose vendor says that, when no group
	// names it, it follows the rules robots.txt gives other search
	// crawlers; the "*" group then does not tell what it does.
	SearchFallback bool `json:"search_fallback,omitempty"`
}

// List is the user-agent data file.
type List struct {
	Version int     `json:"version"`
	Checked string  `json:"checked"`
	Note    string  `json:"note,omitempty"`
	Agents  []Agent `json:"agents"`
	// Source says where the list was loaded from: "embedded" or a path.
	Source string `json:"source"`
}

//go:embed agents.json
var defaultAgents []byte

// ErrInvalidList wraps every validation error of a user-agent file.
var ErrInvalidList = errors.New("invalid AI user-agent list")

// SourceEmbedded names the built-in list.
const SourceEmbedded = "embedded"

// DefaultList returns the list shipped with the binary.
func DefaultList() List {
	l, err := ParseList(defaultAgents)
	if err != nil {
		// The embedded file is checked by TestDefaultListIsValid.
		panic(fmt.Sprintf("embedded AI user-agent list: %v", err))
	}
	l.Source = SourceEmbedded
	return l
}

var tokenRE = regexp.MustCompile(`^[A-Za-z_-]+$`)

// ParseList reads and validates a user-agent data file.
func ParseList(b []byte) (List, error) {
	var l List
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return List{}, fmt.Errorf("%w: %w", ErrInvalidList, err)
	}
	if err := l.Validate(); err != nil {
		return List{}, err
	}
	return l, nil
}

// Validate checks every entry: a product token as RFC 9309 defines it
// (letters, "_" and "-"), a known purpose, an https source URL, a checked
// date, and no token listed twice.
func (l List) Validate() error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+format, append([]any{ErrInvalidList}, args...)...))
	}
	if len(l.Agents) == 0 {
		bad("no agents")
	}
	seen := map[string]bool{}
	for i, a := range l.Agents {
		if !tokenRE.MatchString(a.Token) {
			bad("agent %d: token %q is not a product token", i, a.Token)
		}
		key := strings.ToLower(a.Token)
		if seen[key] {
			bad("agent %q listed twice", a.Token)
		}
		seen[key] = true
		switch a.Purpose {
		case PurposeTraining, PurposeAISearch, PurposeUserTriggered, PurposeSearch, PurposeOther:
		default:
			bad("agent %q: unknown purpose %q", a.Token, a.Purpose)
		}
		if strings.TrimSpace(a.Vendor) == "" {
			bad("agent %q: no vendor", a.Token)
		}
		if !strings.HasPrefix(a.SourceURL, "https://") {
			bad("agent %q: source_url must be an https URL", a.Token)
		}
		if _, err := time.Parse(time.DateOnly, a.Checked); err != nil {
			bad("agent %q: checked must be a YYYY-MM-DD date", a.Token)
		}
	}
	return errors.Join(errs...)
}

// ByPurpose returns the agents of one purpose, in file order.
func (l List) ByPurpose(p Purpose) []Agent {
	var out []Agent
	for _, a := range l.Agents {
		if a.Purpose == p {
			out = append(out, a)
		}
	}
	return out
}

// EnvAgentsFile names the environment variable that points at a user
// override of the list.
const EnvAgentsFile = brand.EnvPrefix + "AI_AGENTS"

// UserListPath is where a user's edited copy of the list is looked for:
// <user config dir>/<binary>/ai-user-agents.json.
func UserListPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("ai user agents: %w", err)
	}
	return filepath.Join(dir, brand.Binary, "ai-user-agents.json"), nil
}

// LoadList reads a user-agent data file from path.
func LoadList(path string) (List, error) {
	b, err := os.ReadFile(path) //nolint:gosec // the operator names the file
	if err != nil {
		return List{}, fmt.Errorf("ai user agents: %w", err)
	}
	l, err := ParseList(b)
	if err != nil {
		return List{}, fmt.Errorf("%s: %w", path, err)
	}
	l.Source = path
	return l, nil
}

// ResolveList picks the list to use: path when given, else the file named
// by EnvAgentsFile, else the user's copy at UserListPath when it exists,
// else the embedded list. An explicit or environment path that cannot be
// read is an error; a missing user copy is not.
func ResolveList(path string) (List, error) {
	if path == "" {
		path = os.Getenv(EnvAgentsFile)
	}
	if path != "" {
		return LoadList(path)
	}
	if p, err := UserListPath(); err == nil {
		if _, err := os.Stat(p); err == nil {
			return LoadList(p)
		}
	}
	return DefaultList(), nil
}
