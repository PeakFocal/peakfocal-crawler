// SPDX-License-Identifier: Apache-2.0

// Package assess runs the optional inferred assessments (handoff section
// 10, PRD F8): entity clarity, citation and evidence readiness, and
// content usefulness, judged by a language model from a page's
// main-content Markdown. They are opinions, not crawl facts: they are
// stored as findings of kind inferred, reported in their own section and
// never counted in the score (ADR 0014).
//
// Safeguards:
//
//   - Sampling is bounded (pages, characters per page and a token
//     budget that also caps retries); NewPlan computes exactly what would
//     be sent, so a dry run can print it without sending anything.
//   - Page text is untrusted: it is sent only inside a boundary that
//     depends on its own hash (so it cannot contain the closing line),
//     the system prompt says to treat it as data, and metadata lines are
//     flattened to one line each.
//   - Answers are decoded strictly (unknown fields refused) and
//     validated against the schema locally; a malformed answer is asked
//     for again a bounded number of times.
//   - Every quoted passage must be a verbatim substring of the Markdown
//     that was sent; a passage that is not is dropped, and an assessment
//     left with none is rejected, not stored.
//   - Nothing in an answer is executed or followed: it is data that the
//     report prints escaped.
package assess

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"github.com/PeakFocal/peakfocal-crawler/internal/llm"
	"github.com/PeakFocal/peakfocal-crawler/internal/markdown"
)

// PromptVersion names the prompt files in prompts/<version>. A change to
// any prompt or to the schema is a new version, so stored assessments
// always say which prompt produced them.
const PromptVersion = "v1"

//go:embed prompts
var promptFS embed.FS

// Prompts are the versioned prompt templates and output schema.
type Prompts struct {
	Version string
	System  string
	User    *template.Template
	Schema  json.RawMessage
}

// LoadPrompts reads the prompt files of a version.
func LoadPrompts(version string) (*Prompts, error) {
	dir := "prompts/" + version + "/"
	sys, err := promptFS.ReadFile(dir + "system.txt")
	if err != nil {
		return nil, fmt.Errorf("prompt version %q: %w", version, err)
	}
	usr, err := promptFS.ReadFile(dir + "user.txt")
	if err != nil {
		return nil, fmt.Errorf("prompt version %q: %w", version, err)
	}
	sch, err := promptFS.ReadFile(dir + "schema.json")
	if err != nil {
		return nil, fmt.Errorf("prompt version %q: %w", version, err)
	}
	if !json.Valid(sch) {
		return nil, fmt.Errorf("prompt version %q: schema.json is not JSON", version)
	}
	tpl, err := template.New("user").Option("missingkey=error").Parse(string(usr))
	if err != nil {
		return nil, fmt.Errorf("prompt version %q: user template: %w", version, err)
	}
	return &Prompts{Version: version, System: string(sys), User: tpl, Schema: json.RawMessage(bytes.TrimSpace(sch))}, nil
}

// Limits bound what a run sends.
type Limits struct {
	// MaxPages is the most pages sent; default 10, at most 500.
	MaxPages int `json:"max_pages"`
	// MaxCharsPerPage cuts each page's Markdown; default 12,000, at most
	// 100,000.
	MaxCharsPerPage int `json:"max_chars_per_page"`
	// MinChars skips pages with less Markdown than this; default 200.
	MinChars int `json:"min_chars"`
	// TokenBudget is the cost cap in tokens: a call is made only when
	// the tokens already reported plus the call's conservative input
	// estimate and output cap fit, retries included. An input that
	// tokenizes above its estimate can take the last call past it.
	// Default 100,000, at most 10,000,000.
	TokenBudget int64 `json:"token_budget"`
	// MaxOutputTokens caps each answer; default 4,096.
	MaxOutputTokens int `json:"max_output_tokens"`
	// MaxAttempts is how often a page is asked for when the answer is
	// malformed; default 3, at most 5.
	MaxAttempts int `json:"max_attempts"`
}

// Defaults of Limits.
const (
	DefaultMaxPages        = 10
	DefaultMaxChars        = 12000
	DefaultMinChars        = 200
	DefaultTokenBudget     = 100000
	DefaultMaxOutputTokens = 4096
	DefaultMaxAttempts     = 3
)

// Normalise fills defaults and refuses values outside the ceilings.
func (l Limits) Normalise() (Limits, error) {
	def := func(v *int, d int) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&l.MaxPages, DefaultMaxPages)
	def(&l.MaxCharsPerPage, DefaultMaxChars)
	def(&l.MinChars, DefaultMinChars)
	def(&l.MaxOutputTokens, DefaultMaxOutputTokens)
	def(&l.MaxAttempts, DefaultMaxAttempts)
	if l.TokenBudget <= 0 {
		l.TokenBudget = DefaultTokenBudget
	}
	switch {
	case l.MaxPages > 500:
		return l, fmt.Errorf("max pages %d is over the ceiling of 500", l.MaxPages)
	case l.MaxCharsPerPage > 100000:
		return l, fmt.Errorf("max characters per page %d is over the ceiling of 100000", l.MaxCharsPerPage)
	case l.TokenBudget > 10000000:
		return l, fmt.Errorf("token budget %d is over the ceiling of 10000000", l.TokenBudget)
	case l.MaxOutputTokens > 64000:
		return l, fmt.Errorf("max output tokens %d is over the ceiling of 64000", l.MaxOutputTokens)
	case l.MaxAttempts > 5:
		return l, fmt.Errorf("max attempts %d is over the ceiling of 5", l.MaxAttempts)
	case l.MinChars > l.MaxCharsPerPage:
		return l, fmt.Errorf("min characters %d is over max characters per page %d", l.MinChars, l.MaxCharsPerPage)
	}
	return l, nil
}

// Page is a candidate page: an indexable HTML page that answered 200,
// with its stored main-content Markdown.
type Page struct {
	URLID    int64
	URL      string
	Title    string
	Markdown string
}

// Prepared is one page as it would be sent.
type Prepared struct {
	Page
	// Content is the exact Markdown sent (cut to the limit); quotes are
	// checked against it.
	Content   string
	Chars     int
	Truncated bool
	Request   llm.Request
	// InputHash is the SHA-256 of the system prompt, user message and
	// schema, which identifies the exact input.
	InputHash string
	// EstimatedTokens estimates the input (a heuristic, not the
	// provider's tokenizer).
	EstimatedTokens int64
}

// What describes the content sent for one page, for the report.
func (p Prepared) What() string {
	s := "main-content Markdown"
	if p.Truncated {
		s += fmt.Sprintf(", first %d characters", p.Chars)
	} else {
		s += fmt.Sprintf(", all %d characters", p.Chars)
	}
	return s + ", with the page URL and title"
}

// Skip is a candidate page that is not sent, and why.
type Skip struct {
	URL    string `json:"url"`
	Reason string `json:"reason"`
}

// Plan is what a run sends, in the order of the pages given.
type Plan struct {
	Prompts *Prompts
	Limits  Limits
	Pages   []Prepared
	Skipped []Skip
	// SkippedTotal counts every skipped page; Skipped may list fewer
	// (MaxListedSkips).
	SkippedTotal int
	// Reserved is the budget the planned calls reserve (estimated input
	// plus the output cap, one attempt each).
	Reserved int64
}

// NewPlan selects and prepares pages within the limits. Pages are taken
// in the order given (the service passes URL order), so the same crawl
// file and limits always give the same plan.
func NewPlan(p *Prompts, pages []Page, lim Limits) (*Plan, error) {
	lim, err := lim.Normalise()
	if err != nil {
		return nil, err
	}
	plan := &Plan{Prompts: p, Limits: lim, Pages: []Prepared{}, Skipped: []Skip{}}
	for _, pg := range pages {
		md := strings.TrimSpace(pg.Markdown)
		switch {
		case utf8.RuneCountInString(md) < lim.MinChars:
			plan.Skipped = append(plan.Skipped, Skip{URL: pg.URL, Reason: fmt.Sprintf("less than %d characters of main content", lim.MinChars)})
			plan.SkippedTotal++
			continue
		case len(plan.Pages) >= lim.MaxPages:
			plan.Skipped = append(plan.Skipped, Skip{URL: pg.URL, Reason: fmt.Sprintf("page limit (%d) reached", lim.MaxPages)})
			plan.SkippedTotal++
			continue
		}
		pr, err := prepare(p, pg, md, lim)
		if err != nil {
			return nil, err
		}
		cost := pr.EstimatedTokens + int64(lim.MaxOutputTokens)
		if plan.Reserved+cost > lim.TokenBudget {
			plan.Skipped = append(plan.Skipped, Skip{URL: pg.URL, Reason: fmt.Sprintf("token budget (%d) reached", lim.TokenBudget)})
			plan.SkippedTotal++
			continue
		}
		plan.Reserved += cost
		plan.Pages = append(plan.Pages, pr)
	}
	return plan, nil
}

type userData struct {
	URL, Title, Begin, End, Content string
	Chars                           int
	Truncated                       bool
}

func prepare(p *Prompts, pg Page, md string, lim Limits) (Prepared, error) {
	content, truncated := cutRunes(md, lim.MaxCharsPerPage)
	chars := utf8.RuneCountInString(content)
	boundary := boundaryFor(content)
	var b strings.Builder
	if err := p.User.Execute(&b, userData{URL: oneLine(pg.URL, 2000), Title: oneLine(pg.Title, 300),
		Begin: "<<<BEGIN " + boundary + ">>>", End: "<<<END " + boundary + ">>>", Content: content,
		Chars: chars, Truncated: truncated}); err != nil {
		return Prepared{}, fmt.Errorf("user prompt: %w", err)
	}
	req := llm.Request{System: p.System, User: b.String(), Schema: p.Schema, MaxOutputTokens: lim.MaxOutputTokens}
	h := sha256.New()
	for _, part := range []string{req.System, req.User, string(req.Schema)} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return Prepared{Page: pg, Content: content, Chars: chars, Truncated: truncated, Request: req,
		InputHash: hex.EncodeToString(h.Sum(nil)), EstimatedTokens: estimate(req.System) + estimate(req.User) + estimate(string(req.Schema))}, nil
}

// estimate is a conservative token estimate for the budget: the larger
// of the tool's characters/4 heuristic and bytes/3, which also covers
// scripts whose characters each take several bytes and about a token
// (Chinese, Japanese). It is still an estimate, not the provider's
// tokenizer.
func estimate(s string) int64 {
	return max(markdown.EstimateTokens(s), int64(len(s)+2)/3)
}

// Selector picks the candidate pages a plan is made from while they
// stream from the crawl file, so only the pages that can be sent are held
// in memory: pages with too little Markdown are skipped, and once
// MaxPages pages are held the rest are only counted.
type Selector struct {
	lim     Limits
	pages   []Page
	skipped []Skip
	// SkippedTotal counts every skipped page; Skipped keeps the first
	// MaxListedSkips.
	SkippedTotal int
}

// MaxListedSkips caps the skipped pages a result lists.
const MaxListedSkips = 100

// NewSelector normalises the limits and returns an empty selector.
func NewSelector(lim Limits) (*Selector, error) {
	lim, err := lim.Normalise()
	if err != nil {
		return nil, err
	}
	return &Selector{lim: lim}, nil
}

// Full reports whether MaxPages pages are held.
func (s *Selector) Full() bool { return len(s.pages) >= s.lim.MaxPages }

// Skip records a page that is not a candidate.
func (s *Selector) Skip(url, reason string) {
	s.SkippedTotal++
	if len(s.skipped) < MaxListedSkips {
		s.skipped = append(s.skipped, Skip{URL: url, Reason: reason})
	}
}

// SkipFull records a page left out because the page limit is reached.
func (s *Selector) SkipFull(url string) {
	s.Skip(url, fmt.Sprintf("page limit (%d) reached", s.lim.MaxPages))
}

// Add offers a page; it is held unless its Markdown is too short or the
// selector is full.
func (s *Selector) Add(p Page) {
	switch {
	case s.Full():
		s.SkipFull(p.URL)
	case utf8.RuneCountInString(strings.TrimSpace(p.Markdown)) < s.lim.MinChars:
		s.Skip(p.URL, fmt.Sprintf("less than %d characters of main content", s.lim.MinChars))
	default:
		s.pages = append(s.pages, p)
	}
}

// Plan prepares the held pages. Its Skipped list starts with the
// selector's skips; SkippedTotal counts them all.
func (s *Selector) Plan(p *Prompts) (*Plan, error) {
	plan, err := NewPlan(p, s.pages, s.lim)
	if err != nil {
		return nil, err
	}
	plan.SkippedTotal += s.SkippedTotal
	all := append(slices.Clone(s.skipped), plan.Skipped...)
	plan.Skipped = all[:min(len(all), MaxListedSkips)]
	return plan, nil
}

// boundaryFor derives the delimiter from the content's own hash, so the
// content cannot contain it (it would have to contain its own hash).
func boundaryFor(content string) string {
	sum := sha256.Sum256([]byte(content))
	b := "PAGE-" + hex.EncodeToString(sum[:12])
	for strings.Contains(content, b) {
		b += "-X"
	}
	return b
}

// cutRunes cuts s to at most n runes, at the last line break in the final
// tenth when there is one, so a cut rarely splits a sentence.
func cutRunes(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	out := string([]rune(s)[:n])
	if i := strings.LastIndexByte(out, '\n'); i > 0 && utf8.RuneCountInString(out[:i]) >= n*9/10 {
		out = out[:i]
	}
	return strings.TrimRightFunc(out, unicode.IsSpace), true
}

// oneLine flattens a metadata value to one printable line.
func oneLine(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == 0x2028 || r == 0x2029 {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	out, cut := cutRunes(s, n)
	if cut {
		out += "..."
	}
	return out
}
