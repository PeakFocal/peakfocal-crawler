// SPDX-License-Identifier: Apache-2.0

package assess

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PeakFocal/peakfocal-crawler/internal/llm"
)

// Kind is one of the three assessments.
type Kind string

// Kinds of assessment (handoff section 10).
const (
	EntityClarity     Kind = "entity_clarity"
	CitationReadiness Kind = "citation_readiness"
	ContentUsefulness Kind = "content_usefulness"
)

// Kinds lists the assessments in report order.
func Kinds() []Kind { return []Kind{EntityClarity, CitationReadiness, ContentUsefulness} }

// Rating is the model's judgement.
type Rating string

// Ratings.
const (
	RatingStrong   Rating = "strong"
	RatingAdequate Rating = "adequate"
	RatingWeak     Rating = "weak"
)

// Passage is a quoted part of the page text.
type Passage struct {
	Quote   string `json:"quote"`
	Comment string `json:"comment"`
}

// Assessment is one validated assessment of one page.
type Assessment struct {
	Kind       Kind      `json:"kind"`
	Rating     Rating    `json:"rating"`
	Summary    string    `json:"summary"`
	Passages   []Passage `json:"passages"`
	Suggestion string    `json:"suggestion"`
	Confidence float64   `json:"confidence"`
	// Dropped counts quotes that were not verbatim and were removed.
	Dropped int `json:"dropped_passages,omitempty"`
}

// Rejection is an assessment that was not kept, and why.
type Rejection struct {
	Kind   Kind   `json:"kind"`
	Reason string `json:"reason"`
}

// Size limits on an answer's fields.
const (
	MaxQuoteChars      = 300
	MinQuoteChars      = 12
	maxSummaryChars    = 1000
	maxCommentChars    = 500
	maxSuggestionChars = 1000
	maxPassages        = 3
)

// ErrMalformed marks an answer that does not follow the schema; the page
// is asked for again, a bounded number of times.
var ErrMalformed = errors.New("malformed answer")

type rawPassage struct {
	Quote   *string `json:"quote"`
	Comment *string `json:"comment"`
}

type rawAssessment struct {
	Kind       *string       `json:"kind"`
	Rating     *string       `json:"rating"`
	Summary    *string       `json:"summary"`
	Passages   *[]rawPassage `json:"passages"`
	Suggestion *string       `json:"suggestion"`
	Confidence *float64      `json:"confidence"`
}

type rawAnswer struct {
	Assessments *[]rawAssessment `json:"assessments"`
}

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformed, fmt.Sprintf(format, args...))
}

// Validate checks an answer against the schema and the page text that was
// sent. A malformed answer is an error wrapping ErrMalformed. Quotes that
// are not verbatim substrings of content are dropped; an assessment left
// without a quote is returned as a rejection.
func Validate(text, content string) ([]Assessment, []Rejection, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	var a rawAnswer
	if err := dec.Decode(&a); err != nil {
		return nil, nil, malformed("not the JSON object the schema asks for: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, malformed("text after the JSON object")
	}
	if a.Assessments == nil {
		return nil, nil, malformed("assessments is missing")
	}
	if len(*a.Assessments) != len(Kinds()) {
		return nil, nil, malformed("%d assessments, want %d", len(*a.Assessments), len(Kinds()))
	}
	seen := map[Kind]bool{}
	var out []Assessment
	var rejected []Rejection
	for i, r := range *a.Assessments {
		if r.Kind == nil || r.Rating == nil || r.Summary == nil || r.Passages == nil || r.Suggestion == nil || r.Confidence == nil {
			return nil, nil, malformed("assessment %d lacks a required field", i)
		}
		k := Kind(*r.Kind)
		switch k {
		case EntityClarity, CitationReadiness, ContentUsefulness:
		default:
			return nil, nil, malformed("assessment %d: unknown kind %q", i, cutText(*r.Kind, 40))
		}
		if seen[k] {
			return nil, nil, malformed("kind %s appears twice", k)
		}
		seen[k] = true
		rt := Rating(*r.Rating)
		if rt != RatingStrong && rt != RatingAdequate && rt != RatingWeak {
			return nil, nil, malformed("%s: unknown rating %q", k, cutText(*r.Rating, 40))
		}
		c := *r.Confidence
		if math.IsNaN(c) || c < 0 || c > 1 {
			return nil, nil, malformed("%s: confidence %v is not between 0 and 1", k, c)
		}
		sum := strings.TrimSpace(*r.Summary)
		if sum == "" || utf8.RuneCountInString(sum) > maxSummaryChars {
			return nil, nil, malformed("%s: summary is empty or longer than %d characters", k, maxSummaryChars)
		}
		sug := strings.TrimSpace(*r.Suggestion)
		if utf8.RuneCountInString(sug) > maxSuggestionChars {
			return nil, nil, malformed("%s: suggestion longer than %d characters", k, maxSuggestionChars)
		}
		if len(*r.Passages) > maxPassages {
			return nil, nil, malformed("%s: %d passages, at most %d", k, len(*r.Passages), maxPassages)
		}
		as := Assessment{Kind: k, Rating: rt, Summary: sum, Suggestion: sug, Confidence: c, Passages: []Passage{}}
		for j, p := range *r.Passages {
			if p.Quote == nil || p.Comment == nil {
				return nil, nil, malformed("%s: passage %d lacks quote or comment", k, j)
			}
			cm := strings.TrimSpace(*p.Comment)
			if utf8.RuneCountInString(cm) > maxCommentChars {
				return nil, nil, malformed("%s: comment longer than %d characters", k, maxCommentChars)
			}
			q := strings.TrimSpace(*p.Quote)
			n := utf8.RuneCountInString(q)
			if n < MinQuoteChars || n > MaxQuoteChars || !strings.Contains(content, q) || slices.ContainsFunc(as.Passages, func(x Passage) bool { return x.Quote == q }) {
				as.Dropped++
				continue
			}
			as.Passages = append(as.Passages, Passage{Quote: q, Comment: cm})
		}
		if len(as.Passages) == 0 {
			rejected = append(rejected, Rejection{Kind: k,
				Reason: fmt.Sprintf("no quoted passage is a verbatim part of the page text sent (%d dropped)", as.Dropped)})
			continue
		}
		out = append(out, as)
	}
	return out, rejected, nil
}

func cutText(s string, n int) string {
	out, cut := cutRunes(s, n)
	if cut {
		out += "..."
	}
	return out
}

// RunOptions configure Run.
type RunOptions struct {
	// Now is the clock; nil uses time.Now.
	Now    func() time.Time
	Logger *slog.Logger
}

// PageResult is the outcome for one page that was sent.
type PageResult struct {
	Prepared
	SentAt time.Time
	// Model is the model that answered, as the provider reported it.
	Model       string
	Attempts    int
	Outcome     string
	Assessments []Assessment
	Rejected    []Rejection
}

// Result is a finished run.
type Result struct {
	Provider      string
	Model         string
	PromptVersion string
	Limits        Limits
	StartedAt     time.Time
	EndedAt       time.Time
	Pages         []PageResult
	// NotSent are planned pages the run did not send (token budget).
	NotSent      []Skip
	InputTokens  int64
	OutputTokens int64
}

// Assessed counts the assessments kept.
func (r *Result) Assessed() int {
	n := 0
	for _, p := range r.Pages {
		n += len(p.Assessments)
	}
	return n
}

// Rejected counts the assessments rejected.
func (r *Result) Rejected() int {
	n := 0
	for _, p := range r.Pages {
		n += len(p.Rejected)
	}
	return n
}

// fatal reports errors that would fail every page the same way, which end
// the run: no or a refused key, no permission, no credit.
func fatal(err error) bool {
	if errors.Is(err, llm.ErrNoKey) {
		return true
	}
	var se *llm.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case 401, 402, 403, 404:
			return true
		}
	}
	return false
}

// Run sends the planned pages one at a time. It stops at the first error
// that would fail every page and when ctx ends, returning the error with
// the pages sent so far (so the caller can record what was sent and keep
// what was answered); other failures are recorded per page.
func Run(ctx context.Context, p llm.Provider, plan *Plan, o RunOptions) (*Result, error) {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	res := &Result{Provider: p.Name(), Model: p.Model(), PromptVersion: plan.Prompts.Version, Limits: plan.Limits,
		StartedAt: now().UTC(), Pages: []PageResult{}, NotSent: []Skip{}}
	var used int64
	for i, pg := range plan.Pages {
		pr := PageResult{Prepared: pg, SentAt: now().UTC()}
		reserve := pg.EstimatedTokens + int64(plan.Limits.MaxOutputTokens)
		for pr.Attempts < plan.Limits.MaxAttempts {
			if used+reserve > plan.Limits.TokenBudget {
				break
			}
			if ctx.Err() != nil {
				// Stop before sending; a page already sent (a malformed
				// answer was being asked for again) is still recorded.
				if pr.Attempts > 0 {
					pr.Outcome = "interrupted after an answer that was not valid"
					res.Pages = append(res.Pages, pr)
				}
				res.EndedAt = now().UTC()
				return res, fmt.Errorf("assessments interrupted: %w", ctx.Err())
			}
			pr.Attempts++
			resp, err := p.Complete(ctx, pg.Request)
			if resp.InputTokens > 0 || resp.OutputTokens > 0 {
				used += resp.InputTokens + resp.OutputTokens
				res.InputTokens += resp.InputTokens
				res.OutputTokens += resp.OutputTokens
			} else {
				used += reserve
			}
			if resp.Model != "" {
				pr.Model = resp.Model
			}
			if err != nil {
				if ctx.Err() != nil {
					// The pages already answered are paid for, and this
					// request may have reached the provider: return them
					// all with the error so the caller can record them.
					pr.Outcome = "interrupted: the request may have reached the provider"
					res.Pages = append(res.Pages, pr)
					res.EndedAt = now().UTC()
					return res, fmt.Errorf("assessments interrupted: %w", ctx.Err())
				}
				if fatal(err) {
					// The request was sent: record the page, then stop.
					pr.Outcome = "error: " + cutText(err.Error(), 300)
					res.Pages = append(res.Pages, pr)
					res.EndedAt = now().UTC()
					return res, err
				}
				pr.Outcome = "error: " + cutText(err.Error(), 300)
				break
			}
			as, rej, err := Validate(resp.Text, pg.Content)
			if err != nil {
				pr.Outcome = fmt.Sprintf("rejected: %s (attempt %d of %d)", cutText(err.Error(), 300), pr.Attempts, plan.Limits.MaxAttempts)
				log.Warn("malformed assessment answer", "url", pg.URL, "attempt", pr.Attempts, "err", err)
				continue
			}
			pr.Assessments, pr.Rejected = as, rej
			pr.Outcome = fmt.Sprintf("assessed: %d kept, %d rejected", len(as), len(rej))
			break
		}
		if pr.Attempts == 0 {
			for _, rest := range plan.Pages[i:] {
				res.NotSent = append(res.NotSent, Skip{URL: rest.URL, Reason: fmt.Sprintf("token budget (%d) reached", plan.Limits.TokenBudget)})
			}
			break
		}
		if pr.Outcome == "" {
			pr.Outcome = "rejected: token budget reached before a valid answer"
		}
		res.Pages = append(res.Pages, pr)
	}
	res.EndedAt = now().UTC()
	return res, nil
}
