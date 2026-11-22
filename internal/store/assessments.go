// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Inferred assessments (Phase 4b, schema 6). Every run that sent page
// content is appended to the send log (llm_runs, llm_inputs), which is
// never pruned, so the report can disclose everything sent. A run that
// kept assessments also replaces every stored inferred finding, in the
// same transaction. Deterministic findings are never touched here, and
// the rule operations (ClearFindings, RefreshFindings, page results)
// never touch inferred ones.

// AssessmentRun is one run of the inferred assessments.
type AssessmentRun struct {
	Provider      string
	Model         string
	PromptVersion string
	// StartedAt and EndedAt are Unix milliseconds.
	StartedAt int64
	EndedAt   int64
	// Settings is a JSON object with the run's limits.
	Settings     string
	InputTokens  int64
	OutputTokens int64
	// Status is complete, interrupted or failed.
	Status string
	// FindingsKept is set on the run whose findings are the stored ones.
	FindingsKept bool
}

func (r AssessmentRun) validate() error {
	switch {
	case r.Provider == "" || r.Model == "" || r.PromptVersion == "":
		return errors.New("assessment run: provider, model and prompt version are required")
	case r.StartedAt <= 0 || r.EndedAt < r.StartedAt:
		return errors.New("assessment run: start and end times are required")
	case r.Settings != "" && !json.Valid([]byte(r.Settings)):
		return errors.New("assessment run: settings are not JSON")
	case r.Status != "" && r.Status != "complete" && r.Status != "interrupted" && r.Status != "failed":
		return fmt.Errorf("assessment run: status %q", r.Status)
	}
	return nil
}

// AssessmentInput records the content of one page sent to the provider.
type AssessmentInput struct {
	URLID int64
	// What describes the content sent, for the report's disclosure.
	What      string
	Chars     int
	Truncated bool
	// InputHash is the SHA-256 (hex) of the exact request sent.
	InputHash string
	SentAt    int64
	// Model is the model that answered, as the provider reported it.
	Model   string
	Outcome string
}

func (in AssessmentInput) validate() error {
	if in.URLID <= 0 || in.What == "" || in.Chars < 0 || len(in.InputHash) != 64 || in.SentAt <= 0 || in.Outcome == "" {
		return fmt.Errorf("assessment input for url %d: url, what, characters, a SHA-256 input hash, time and outcome are required", in.URLID)
	}
	return nil
}

// InferredFinding is one inferred assessment of one URL.
type InferredFinding struct {
	Spec       FindingSpec
	URLID      int64
	Source     string
	Observed   string
	Evidence   string // JSON array of evidence objects
	Confidence float64
	// Provenance is a JSON object: run, provider, model, prompt version,
	// input hash and time.
	Provenance string
}

func (f InferredFinding) validate() error {
	s := f.Spec
	switch {
	case s.Kind != "inferred":
		return fmt.Errorf("inferred finding %s: kind %q", s.RuleID, s.Kind)
	case s.RuleID == "" || s.Title == "" || s.Category == "" || s.Why == "" || s.Fix == "" || s.Validate == "":
		return fmt.Errorf("inferred finding %q: rule id, title, category, why, fix and validate are required", s.RuleID)
	case s.Severity != "error" && s.Severity != "warning" && s.Severity != "notice":
		return fmt.Errorf("inferred finding %s: severity %q", s.RuleID, s.Severity)
	case !json.Valid([]byte(s.Rationale)):
		return fmt.Errorf("inferred finding %s: rationale is not JSON", s.RuleID)
	case !(f.Confidence >= 0 && f.Confidence <= 1): // NaN fails too
		return fmt.Errorf("inferred finding %s: confidence %v is not between 0 and 1", s.RuleID, f.Confidence)
	case f.URLID <= 0 || f.Observed == "":
		return fmt.Errorf("inferred finding %s: url and observation are required", s.RuleID)
	case !json.Valid([]byte(f.Evidence)) || !strings.HasPrefix(strings.TrimSpace(f.Evidence), "["):
		return fmt.Errorf("inferred finding %s: evidence is not a JSON array", s.RuleID)
	case !json.Valid([]byte(f.Provenance)) || !strings.HasPrefix(strings.TrimSpace(f.Provenance), "{"):
		return fmt.Errorf("inferred finding %s: provenance is not a JSON object", s.RuleID)
	}
	return nil
}

// SaveAssessmentRun appends a run and the pages it sent to the send log
// and, with ReplaceFindings, replaces every stored inferred finding with
// Findings (the run kept assessments). Without it the stored findings
// stay as they are.
type SaveAssessmentRun struct {
	Run             AssessmentRun
	Inputs          []AssessmentInput
	Findings        []InferredFinding
	ReplaceFindings bool
}

func (o SaveAssessmentRun) apply(ctx context.Context, tx *sql.Tx) error {
	if err := o.Run.validate(); err != nil {
		return err
	}
	for _, in := range o.Inputs {
		if err := in.validate(); err != nil {
			return err
		}
	}
	for _, f := range o.Findings {
		if err := f.validate(); err != nil {
			return err
		}
	}
	if len(o.Findings) > 0 && !o.ReplaceFindings {
		return errors.New("assessment run: findings are stored only with ReplaceFindings")
	}
	settings := o.Run.Settings
	if settings == "" {
		settings = "{}"
	}
	status := o.Run.Status
	if status == "" {
		status = "complete"
	}
	if o.ReplaceFindings {
		if err := clearInferred(ctx, tx); err != nil {
			return err
		}
	}
	var runID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO llm_runs(provider, model, prompt_version, started_at, ended_at, settings,
		input_tokens, output_tokens, status, findings_kept) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, o.Run.Provider, o.Run.Model,
		o.Run.PromptVersion, o.Run.StartedAt, o.Run.EndedAt, settings, o.Run.InputTokens, o.Run.OutputTokens, status,
		b2i(o.ReplaceFindings)).Scan(&runID); err != nil {
		return fmt.Errorf("assessment run: %w", err)
	}
	for _, in := range o.Inputs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO llm_inputs(run_id, url_id, what, chars, truncated, input_hash, sent_at, model, outcome)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, runID, in.URLID, in.What, in.Chars, b2i(in.Truncated), in.InputHash, in.SentAt,
			nullStr(in.Model), in.Outcome); err != nil {
			return fmt.Errorf("assessment input for url %d: %w", in.URLID, err)
		}
	}
	for _, f := range o.Findings {
		s := f.Spec
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO findings(rule_id, title, category, severity, kind, observed, evidence,
			rule_threshold, rationale, why, fix, validate, confidence, url_count, created_at, provenance)
			VALUES (?, ?, ?, ?, 'inferred', ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?) RETURNING id`, s.RuleID, s.Title, s.Category, s.Severity,
			f.Observed, f.Evidence, nullStr(s.Threshold), s.Rationale, s.Why, s.Fix, s.Validate, f.Confidence, o.Run.EndedAt,
			f.Provenance).Scan(&id); err != nil {
			return fmt.Errorf("inferred finding %s: %w", s.RuleID, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO finding_urls(finding_id, url_id, source, evidence)
			VALUES (?, ?, ?, json_object('observed', ?, 'evidence', json(?)))`, id, f.URLID, nullStr(f.Source), f.Observed, f.Evidence); err != nil {
			return fmt.Errorf("inferred finding %s: url %d: %w", s.RuleID, f.URLID, err)
		}
	}
	return nil
}

// ClearAssessments removes every inferred finding. The send log stays:
// what was sent to a provider remains on record.
type ClearAssessments struct{}

func (ClearAssessments) apply(ctx context.Context, tx *sql.Tx) error { return clearInferred(ctx, tx) }

func clearInferred(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM finding_urls WHERE finding_id IN (SELECT id FROM findings WHERE kind = 'inferred')"); err != nil {
		return fmt.Errorf("clear inferred findings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM findings WHERE kind = 'inferred'"); err != nil {
		return fmt.Errorf("clear inferred findings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE llm_runs SET findings_kept = 0"); err != nil {
		return fmt.Errorf("clear inferred findings: %w", err)
	}
	return nil
}

// AssessmentInputRow is a stored AssessmentInput with its URL.
type AssessmentInputRow struct {
	AssessmentInput
	URL string
}

// AssessmentRunRow is the stored run with the pages sent, in URL order.
type AssessmentRunRow struct {
	ID int64
	AssessmentRun
	Inputs []AssessmentInputRow
}

// Assessment returns the run whose findings are stored, or nil when
// none is.
func (s *Store) Assessment(ctx context.Context) (*AssessmentRunRow, error) {
	runs, err := s.assessmentRuns(ctx, "WHERE findings_kept = 1")
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[len(runs)-1], nil
}

// AssessmentRuns returns the whole send log: every run, oldest first,
// with the pages it sent in URL order.
func (s *Store) AssessmentRuns(ctx context.Context) ([]AssessmentRunRow, error) {
	return s.assessmentRuns(ctx, "")
}

func (s *Store) assessmentRuns(ctx context.Context, where string) ([]AssessmentRunRow, error) {
	var runs []AssessmentRunRow
	err := s.eachRow(ctx, "assessment runs", "SELECT id, provider, model, prompt_version, started_at, ended_at, settings, input_tokens, "+
		"output_tokens, status, findings_kept FROM llm_runs "+where+" ORDER BY id", nil, func(rows *sql.Rows) error {
		var r AssessmentRunRow
		var kept int
		if err := rows.Scan(&r.ID, &r.Provider, &r.Model, &r.PromptVersion, &r.StartedAt, &r.EndedAt, &r.Settings, &r.InputTokens,
			&r.OutputTokens, &r.Status, &kept); err != nil {
			return fmt.Errorf("assessment runs: %w", err)
		}
		r.FindingsKept = kept != 0
		runs = append(runs, r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range runs {
		runs[i].Inputs = []AssessmentInputRow{}
		err := s.eachRow(ctx, "assessment inputs", `SELECT i.url_id, u.url, i.what, i.chars, i.truncated, i.input_hash, i.sent_at,
			COALESCE(i.model, ''), i.outcome FROM llm_inputs i JOIN urls u ON u.id = i.url_id WHERE i.run_id = ? ORDER BY u.url`,
			[]any{runs[i].ID}, func(rows *sql.Rows) error {
				var in AssessmentInputRow
				var trunc int
				if err := rows.Scan(&in.URLID, &in.URL, &in.What, &in.Chars, &trunc, &in.InputHash, &in.SentAt, &in.Model, &in.Outcome); err != nil {
					return fmt.Errorf("assessment inputs: %w", err)
				}
				in.Truncated = trunc != 0
				runs[i].Inputs = append(runs[i].Inputs, in)
				return nil
			})
		if err != nil {
			return nil, err
		}
	}
	return runs, nil
}

// AssessablePage is a candidate page for the inferred assessments: an
// internal, indexable HTML page that answered 200, with its stored
// main-content Markdown.
type AssessablePage struct {
	URLID int64
	URL   string
	Title *string
	Body  BodyRow
}

// EachAssessablePage streams the candidate pages in URL order, so the
// same crawl file and limits always select the same pages.
func (s *Store) EachAssessablePage(ctx context.Context, fn func(AssessablePage) error) error {
	last := ""
	for {
		var batch []AssessablePage
		err := s.eachRow(ctx, "assessable pages", `SELECT u.id, u.url, u.title, b.encoding, b.size, b.data
			FROM bodies b JOIN urls u ON u.id = b.url_id
			WHERE b.kind = 'markdown' AND u.is_internal = 1 AND u.status_code = 200 AND u.indexable = 1 AND u.url > ?
			ORDER BY u.url LIMIT 200`, []any{last}, func(r *sql.Rows) error {
			var p AssessablePage
			if err := r.Scan(&p.URLID, &p.URL, &p.Title, &p.Body.Encoding, &p.Body.Size, &p.Body.Data); err != nil {
				return fmt.Errorf("assessable pages: %w", err)
			}
			p.Body.URLID, p.Body.Kind = p.URLID, BodyMarkdown
			batch = append(batch, p)
			return nil
		})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, p := range batch {
			if err := fn(p); err != nil {
				return err
			}
		}
		last = batch[len(batch)-1].URL
	}
}
