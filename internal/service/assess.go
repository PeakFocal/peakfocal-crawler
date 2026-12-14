// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/assess"
	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/llm"
	"github.com/PeakFocal/peakfocal-crawler/internal/report"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Assessments run the optional inferred assessments (handoff section 10,
// PRD F8, ADR 0013): entity clarity, citation and evidence readiness and
// content usefulness, judged by a language model from stored page
// Markdown. They are off by default, need the operator's own API key,
// are stored apart from the deterministic findings and never change the
// score.
type Assessments interface {
	// Assess plans the pages to send within the limits and, unless the
	// request is a dry run, sends them to the provider, records every page
	// sent in the crawl file's send log and, when the run kept
	// assessments, stores them in place of the earlier ones. A request that
	// is not a dry run must set Enable.
	Assess(ctx context.Context, id CrawlID, req AssessRequest) (AssessResult, error)
	// AssessmentStatus says whether an API key is available (without
	// returning it) and which assessments the crawl file holds.
	AssessmentStatus(ctx context.Context, id CrawlID) (AssessmentStatus, error)
}

// LLMOptions configure the provider of the inferred assessments. They
// are Go options only, never read from a profile, flag, tool argument or
// crawl file.
type LLMOptions struct {
	// BaseURL replaces the provider's API address: a test fake or a
	// gateway on a loopback address (the adapter refuses plain http
	// elsewhere).
	BaseURL string
	// LookupKey replaces the key lookup (environment, then the OS
	// keychain); it returns the key and where it came from.
	LookupKey func(ctx context.Context) (key, source string, err error)
	// HTTPClient replaces the client that calls the provider.
	HTTPClient *http.Client
	// Retry replaces the retry policy (tests).
	Retry llm.Retry
	// Now replaces the clock of a run (tests).
	Now func() time.Time
}

// AssessRequest asks for the inferred assessments of a crawl.
type AssessRequest struct {
	// Enable is the explicit opt-in that lets page content leave the
	// machine (the CLI's --llm). Without it only a dry run is allowed.
	Enable bool `json:"enable"`
	// DryRun computes what would be sent and sends nothing; it needs no
	// key.
	DryRun bool `json:"dry_run"`
	// Model names the provider's model; empty uses the default.
	Model string `json:"model,omitempty"`
	// Limits bound what is sent; zero values take the defaults.
	Limits AssessLimits `json:"limits"`
	// IncludePrompts adds the exact request text of each page to a dry
	// run's result.
	IncludePrompts bool `json:"include_prompts,omitempty"`
}

// AssessLimits bound a run (assess.Limits).
type AssessLimits = assess.Limits

// AssessSkip is a page that is not sent, and why.
type AssessSkip = assess.Skip

// AssessPrompt is the exact request a page sends.
type AssessPrompt struct {
	System string          `json:"system"`
	User   string          `json:"user"`
	Schema json.RawMessage `json:"schema"`
}

// AssessPage is one page sent, or to be sent in a dry run.
type AssessPage struct {
	URL             string        `json:"url"`
	What            string        `json:"what"`
	Chars           int           `json:"chars"`
	Truncated       bool          `json:"truncated"`
	EstimatedTokens int64         `json:"estimated_tokens"`
	InputHash       string        `json:"input_hash"`
	Model           string        `json:"model,omitempty"`
	Attempts        int           `json:"attempts,omitempty"`
	Outcome         string        `json:"outcome,omitempty"`
	Assessed        int           `json:"assessed"`
	Rejected        int           `json:"rejected"`
	Prompt          *AssessPrompt `json:"prompt,omitempty"`
}

// AssessResult reports a run or a dry run.
type AssessResult struct {
	CrawlID       CrawlID      `json:"crawl_id"`
	DryRun        bool         `json:"dry_run"`
	Provider      string       `json:"provider"`
	Model         string       `json:"model"`
	PromptVersion string       `json:"prompt_version"`
	Limits        AssessLimits `json:"limits"`
	// KeySource says where the key came from (environment or keychain);
	// the key itself is never returned.
	KeySource string       `json:"key_source,omitempty"`
	Pages     []AssessPage `json:"pages"`
	// Skipped lists candidate pages not sent (at most 100);
	// SkippedTotal counts them all.
	Skipped      []AssessSkip `json:"skipped"`
	SkippedTotal int          `json:"skipped_total"`
	// NotSent are planned pages the run did not send (token budget).
	NotSent []AssessSkip `json:"not_sent"`
	// ReservedTokens is the budget the plan reserves (estimated input
	// plus the output cap of one attempt per page).
	ReservedTokens int64 `json:"reserved_tokens"`
	InputTokens    int64 `json:"input_tokens"`
	OutputTokens   int64 `json:"output_tokens"`
	Assessed       int   `json:"assessed"`
	Rejected       int   `json:"rejected"`
	// Stored says whether the run replaced the stored assessments; a
	// run that kept no assessment leaves the earlier ones in place.
	Stored bool   `json:"stored"`
	Note   string `json:"note,omitempty"`
}

// AssessmentStatus says whether inferred assessments can run and what is
// stored. It never returns the key.
type AssessmentStatus struct {
	// KeyPresent is set when an API key was found; KeySource says where
	// (environment or keychain) and KeyEnv names the variable to set.
	KeyPresent bool   `json:"key_present"`
	KeySource  string `json:"key_source,omitempty"`
	KeyEnv     string `json:"key_env"`
	// KeyProblem says why the key could not be read when looking it up
	// failed for another reason than its absence (a keychain error).
	KeyProblem string `json:"key_problem,omitempty"`
	// Stored is set when the crawl file holds assessments, from the run
	// of Provider and Model that ended at RunAt.
	Stored   bool      `json:"stored"`
	Provider string    `json:"provider,omitempty"`
	Model    string    `json:"model,omitempty"`
	RunAt    time.Time `json:"run_at,omitzero"`
}

// AssessmentStatus implements Assessments.
func (l *Local) AssessmentStatus(ctx context.Context, id CrawlID) (AssessmentStatus, error) {
	h, err := l.get(id)
	if err != nil {
		return AssessmentStatus{}, err
	}
	out := AssessmentStatus{KeyEnv: llm.AnthropicKeyEnv}
	switch _, src, err := l.lookupKey(ctx); {
	case err == nil:
		out.KeyPresent, out.KeySource = true, src
	case ctx.Err() != nil:
		return AssessmentStatus{}, fmt.Errorf("assessment status: %w", ctx.Err())
	case !errors.Is(err, llm.ErrNoKey):
		out.KeyProblem = err.Error()
	}
	run, err := h.st.Assessment(ctx)
	if err != nil {
		return AssessmentStatus{}, fmt.Errorf("assessment status: %w", err)
	}
	if run != nil {
		out.Stored, out.Provider, out.Model = true, run.Provider, run.Model
		out.RunAt = time.UnixMilli(run.EndedAt).UTC()
	}
	return out, nil
}

// ErrNoKey is wrapped in the error of a run without an API key.
var ErrNoKey = llm.ErrNoKey

func (l *Local) lookupKey(ctx context.Context) (llm.Secret, string, error) {
	if f := l.opts.LLM.LookupKey; f != nil {
		k, src, err := f(ctx)
		if errors.Is(err, llm.ErrNoKey) {
			return llm.Secret{}, "", fmt.Errorf("%w: set %s or store the key in the OS keychain", err, llm.AnthropicKeyEnv)
		}
		if err != nil {
			return llm.Secret{}, "", err
		}
		s := llm.NewSecret(k)
		if s.Empty() {
			return llm.Secret{}, "", fmt.Errorf("%w: set %s", llm.ErrNoKey, llm.AnthropicKeyEnv)
		}
		return s, src, nil
	}
	return llm.KeyLookup{Service: brand.Binary}.Find(ctx, llm.AnthropicKeyEnv, llm.AnthropicKeyAccount)
}

// Assess implements Assessments.
func (l *Local) Assess(ctx context.Context, id CrawlID, req AssessRequest) (AssessResult, error) {
	h, err := l.get(id)
	if err != nil {
		return AssessResult{}, err
	}
	if !req.DryRun && !req.Enable {
		return AssessResult{}, fmt.Errorf("%w: inferred assessments are off by default; enable them explicitly to send page content to an LLM provider, or ask for a dry run", ErrInvalid)
	}
	if !req.DryRun {
		h.mu.Lock()
		switch {
		case h.readOnly || h.w == nil:
			h.mu.Unlock()
			return AssessResult{}, fmt.Errorf("crawl %q is open read-only: %w", id, ErrState)
		case h.assessing:
			h.mu.Unlock()
			return AssessResult{}, fmt.Errorf("crawl %q is already being assessed: %w", id, ErrState)
		case h.running || h.closing || h.state == StateAnalysing:
			state := h.state
			h.mu.Unlock()
			return AssessResult{}, fmt.Errorf("crawl %q is %s; assess a crawl that is not running: %w", id, state, ErrState)
		}
		// The run holds the file: Resume, Stop and rule re-runs wait for
		// it, and Close cancels it.
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		h.assessing, h.cancelAssess = true, cancel
		h.busy.Add(1)
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			h.assessing, h.cancelAssess = false, nil
			h.mu.Unlock()
			cancel()
			h.busy.Done()
		}()
	}
	prompts, err := assess.LoadPrompts(assess.PromptVersion)
	if err != nil {
		return AssessResult{}, err
	}
	sel, err := assess.NewSelector(req.Limits)
	if err != nil {
		return AssessResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	candidates := 0
	err = h.st.EachAssessablePage(ctx, func(p store.AssessablePage) error {
		candidates++
		if sel.Full() {
			// Only the pages that can be sent are decoded and held.
			sel.SkipFull(p.URL)
			return nil
		}
		data, err := decodeBody(p.Body.Encoding, p.Body.Data)
		if err != nil {
			return err
		}
		sel.Add(assess.Page{URLID: p.URLID, URL: p.URL, Title: deref(p.Title), Markdown: string(data)})
		return nil
	})
	if err != nil {
		return AssessResult{}, err
	}
	if candidates == 0 {
		return AssessResult{}, fmt.Errorf("%w: the crawl file has no indexable page that answered 200 with stored main-content Markdown (Markdown storage is on by default)", ErrInvalid)
	}
	plan, err := sel.Plan(prompts)
	if err != nil {
		return AssessResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	model := req.Model
	if model == "" {
		model = llm.DefaultAnthropicModel
	}
	res := AssessResult{CrawlID: id, DryRun: req.DryRun, Provider: llm.AnthropicName, Model: model, PromptVersion: prompts.Version,
		Limits: plan.Limits, Pages: []AssessPage{}, Skipped: plan.Skipped, SkippedTotal: plan.SkippedTotal, NotSent: []AssessSkip{},
		ReservedTokens: plan.Reserved}
	if req.DryRun {
		for _, p := range plan.Pages {
			ap := planPage(p)
			if req.IncludePrompts {
				ap.Prompt = &AssessPrompt{System: p.Request.System, User: p.Request.User, Schema: p.Request.Schema}
			}
			res.Pages = append(res.Pages, ap)
		}
		if len(plan.Pages) == 0 {
			res.Note = "no page fits the limits: nothing would be sent"
		}
		return res, nil
	}
	if len(plan.Pages) == 0 {
		return AssessResult{}, fmt.Errorf("%w: no page fits the limits (see a dry run); nothing was sent and the stored assessments were kept", ErrInvalid)
	}
	key, src, err := l.lookupKey(ctx)
	if err != nil {
		if errors.Is(err, llm.ErrNoKey) {
			return AssessResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return AssessResult{}, err
	}
	res.KeySource = src
	prov, err := llm.NewAnthropic(llm.AnthropicOptions{Key: key, Model: model, BaseURL: l.opts.LLM.BaseURL,
		Client: l.opts.LLM.HTTPClient, Retry: l.opts.LLM.Retry})
	if err != nil {
		return AssessResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out, runErr := assess.Run(ctx, prov, plan, assess.RunOptions{Now: l.opts.LLM.Now, Logger: l.opts.Logger})
	if out == nil {
		return AssessResult{}, fmt.Errorf("assess: %w", runErr)
	}
	for _, p := range out.Pages {
		ap := planPage(p.Prepared)
		ap.Model, ap.Attempts, ap.Outcome, ap.Assessed, ap.Rejected = p.Model, p.Attempts, p.Outcome, len(p.Assessments), len(p.Rejected)
		res.Pages = append(res.Pages, ap)
	}
	res.NotSent = out.NotSent
	res.InputTokens, res.OutputTokens = out.InputTokens, out.OutputTokens
	res.Assessed, res.Rejected = out.Assessed(), out.Rejected()
	status := "complete"
	switch {
	case runErr != nil && ctx.Err() != nil:
		status = "interrupted"
	case runErr != nil:
		status = "failed"
	}
	if len(out.Pages) > 0 {
		// Every run that sent anything is logged, whatever it kept, so
		// the report can disclose it. Assessments replace the stored ones
		// only when the run kept some: a run that failed on every page
		// never wipes a good earlier run. An interrupted or failed run
		// that kept some does replace them (it is recorded as such).
		replace := res.Assessed > 0
		op, err := assessmentOp(out, status, replace)
		if err != nil {
			return res, err
		}
		if err := h.w.Exec(context.WithoutCancel(ctx), op); err != nil {
			return res, fmt.Errorf("assess: store: %w", err)
		}
		res.Stored = replace
	}
	switch {
	case res.Assessed == 0:
		res.Note = "no assessment was kept, so the stored assessments (if any) were left as they were; the pages sent are recorded"
	case runErr != nil:
		res.Note = fmt.Sprintf("the run was %s: the %d assessments answered before it ended were stored", status, res.Assessed)
	}
	if runErr != nil {
		return res, fmt.Errorf("assess: %w", runErr)
	}
	return res, nil
}

func planPage(p assess.Prepared) AssessPage {
	return AssessPage{URL: p.URL, What: p.What(), Chars: p.Chars, Truncated: p.Truncated, EstimatedTokens: p.EstimatedTokens, InputHash: p.InputHash}
}

type assessProvenance struct {
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	RequestedModel string `json:"requested_model"`
	PromptVersion  string `json:"prompt_version"`
	InputHash      string `json:"input_hash"`
	AssessedAt     string `json:"assessed_at"`
}

type runSettings struct {
	assess.Limits
	Model string `json:"model"`
}

// assessmentOp turns a finished run into the store operation that
// replaces the stored one.
func assessmentOp(out *assess.Result, status string, replace bool) (store.SaveAssessmentRun, error) {
	settings, err := json.Marshal(runSettings{Limits: out.Limits, Model: out.Model})
	if err != nil {
		return store.SaveAssessmentRun{}, fmt.Errorf("assess: %w", err)
	}
	op := store.SaveAssessmentRun{Run: store.AssessmentRun{Provider: out.Provider, Model: out.Model, PromptVersion: out.PromptVersion,
		StartedAt: out.StartedAt.UnixMilli(), EndedAt: max(out.EndedAt.UnixMilli(), out.StartedAt.UnixMilli()), Settings: string(settings),
		InputTokens: out.InputTokens, OutputTokens: out.OutputTokens, Status: status}, ReplaceFindings: replace}
	for _, p := range out.Pages {
		op.Inputs = append(op.Inputs, store.AssessmentInput{URLID: p.URLID, What: p.What(), Chars: p.Chars, Truncated: p.Truncated,
			InputHash: p.InputHash, SentAt: p.SentAt.UnixMilli(), Model: p.Model, Outcome: p.Outcome})
		answered := p.Model
		if answered == "" {
			answered = out.Model
		}
		prov, err := json.Marshal(assessProvenance{Provider: out.Provider, Model: answered, RequestedModel: out.Model, PromptVersion: out.PromptVersion,
			InputHash: p.InputHash, AssessedAt: p.SentAt.UTC().Format(time.RFC3339)})
		if err != nil {
			return op, fmt.Errorf("assess: %w", err)
		}
		if !replace {
			continue
		}
		for _, a := range p.Assessments {
			f := a.Finding(p.URL)
			if err := f.Check(); err != nil {
				return op, fmt.Errorf("assess: %w", err)
			}
			m := assess.MetaOf(a.Kind)
			rat, err := json.Marshal(f.Rule.Rationale)
			if err != nil {
				return op, fmt.Errorf("assess: %w", err)
			}
			ev, err := json.Marshal(f.Evidence)
			if err != nil {
				return op, fmt.Errorf("assess: %w", err)
			}
			op.Findings = append(op.Findings, store.InferredFinding{
				Spec: store.FindingSpec{RuleID: f.ID, Title: m.Title, Category: string(f.Category), Severity: string(f.Severity),
					Kind: string(rules.KindInferred), Rationale: string(rat), Why: f.Why, Fix: f.Fix, Validate: f.Validate},
				URLID: p.URLID, Source: assess.EvidenceSource, Observed: f.Observed, Evidence: string(ev), Confidence: a.Confidence,
				Provenance: string(prov)})
		}
	}
	return op, nil
}

// inferredSection reads the send log and the stored assessments for the
// report: the section when include is set, otherwise a note naming what
// the file records ("" when no run ever sent anything).
func inferredSection(ctx context.Context, st *store.Store, include bool) (*report.Inferred, string, error) {
	runs, err := st.AssessmentRuns(ctx)
	if err != nil || len(runs) == 0 {
		return nil, "", err
	}
	main := runs[len(runs)-1]
	for _, r := range runs {
		if r.FindingsKept {
			main = r
		}
	}
	providers := []string{}
	pages := 0
	for _, r := range runs {
		if !slices.Contains(providers, r.Provider) {
			providers = append(providers, r.Provider)
		}
		pages += len(r.Inputs)
	}
	slices.Sort(providers)
	if !include {
		return nil, fmt.Sprintf("%s that sent page content (%s) to %s; latest model %s, prompt version %s",
			countText(len(runs), "run", "runs"), countText(pages, "page request", "page requests"), strings.Join(providers, ", "),
			runs[len(runs)-1].Model, runs[len(runs)-1].PromptVersion), nil
	}
	inf := &report.Inferred{Provider: main.Provider, Model: main.Model, PromptVersion: main.PromptVersion,
		StartedAt: msRFC(main.StartedAt), EndedAt: msRFC(main.EndedAt), Findings: []rules.Finding{}, Sent: []report.ContentSent{},
		Runs: len(runs), KeptStatus: ""}
	if main.FindingsKept {
		inf.KeptStatus = main.Status
	}
	var settings map[string]any
	if json.Unmarshal([]byte(main.Settings), &settings) == nil {
		for k, v := range settings {
			s := fmt.Sprint(v)
			if f, ok := v.(float64); ok {
				s = strconv.FormatFloat(f, 'f', -1, 64)
			}
			inf.Settings = append(inf.Settings, k+" = "+s)
		}
		slices.Sort(inf.Settings)
	}
	for i, r := range runs {
		for _, in := range r.Inputs {
			inf.Sent = append(inf.Sent, report.ContentSent{Run: fmt.Sprintf("%d (%s)", i+1, r.Status), Provider: r.Provider, URL: in.URL,
				What: in.What, InputHash: in.InputHash, SentAt: msRFC(in.SentAt), Model: in.Model, Outcome: in.Outcome})
		}
	}
	for off := 0; ; {
		rows, total, err := st.Findings(ctx, store.FindingQuery{Kind: string(rules.KindInferred), Offset: off, Limit: 500})
		if err != nil {
			return nil, "", err
		}
		for _, row := range rows {
			sample, _, err := st.FindingURLs(ctx, row.ID, 0, 1)
			if err != nil {
				return nil, "", err
			}
			f, err := rules.FromStored(row, sample)
			if err != nil {
				return nil, "", err
			}
			inf.Findings = append(inf.Findings, f)
		}
		off += len(rows)
		if len(rows) == 0 || int64(off) >= total {
			break
		}
	}
	return inf, "", nil
}

func msRFC(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

func countText(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
