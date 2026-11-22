// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Findings persistence (Phase 2, handoff section 10). A deterministic
// finding is one row per rule in findings, naming its URLs in
// finding_urls with the evidence and source flag of each URL. Page rules
// write their hits with each Result (inline, so findings appear during a
// crawl); site rules replace their findings in the analysis pass. The
// rules package owns the JSON shape of evidence and rationale.

// MaxFindingSample is the number of URLs, sorted by URL, whose evidence a
// findings row keeps as its sample (rules.MaxSampleURLs).
const MaxFindingSample = 20

// FindingSpec is the rule data a findings row carries.
type FindingSpec struct {
	RuleID    string
	Title     string
	Category  string
	Severity  string
	Kind      string
	Threshold string // empty: none
	Rationale string // JSON array
	Why       string
	Fix       string
	Validate  string
}

func (s FindingSpec) validate() error {
	switch {
	case s.RuleID == "" || s.Title == "" || s.Category == "" || s.Why == "" || s.Fix == "" || s.Validate == "":
		return fmt.Errorf("finding spec %q: rule id, title, category, why, fix and validate are required", s.RuleID)
	case s.Severity != "error" && s.Severity != "warning" && s.Severity != "notice":
		return fmt.Errorf("finding spec %s: severity %q", s.RuleID, s.Severity)
	case s.Kind != "deterministic":
		// Inferred assessments (Phase 4) carry a confidence and are
		// stored by their own operation.
		return fmt.Errorf("finding spec %s: kind %q: only deterministic findings are stored here", s.RuleID, s.Kind)
	case !json.Valid([]byte(s.Rationale)):
		return fmt.Errorf("finding spec %s: rationale is not JSON", s.RuleID)
	}
	return nil
}

// FindingHit is one URL a finding names.
type FindingHit struct {
	URLID int64
	// Source is the source flag of the evidence: raw, rendered, header,
	// robots, sitemap or response.
	Source   string
	Observed string
	// Evidence is a JSON array of evidence objects.
	Evidence string
}

func (h FindingHit) validate(rule string) error {
	if h.URLID <= 0 || h.Observed == "" || !json.Valid([]byte(h.Evidence)) || !strings.HasPrefix(strings.TrimSpace(h.Evidence), "[") {
		return fmt.Errorf("finding %s: hit for url %d needs an observation and a JSON evidence array", rule, h.URLID)
	}
	return nil
}

// RuleHits is one rule's hits with the data its findings row needs.
type RuleHits struct {
	Spec FindingSpec
	Hits []FindingHit
}

func (r RuleHits) validate() error {
	if err := r.Spec.validate(); err != nil {
		return err
	}
	for _, h := range r.Hits {
		if err := h.validate(r.Spec.RuleID); err != nil {
			return err
		}
	}
	return nil
}

// PageFindings is what the page rules found on one URL.
type PageFindings struct {
	// Rules are the ids of every page rule that ran; what they recorded
	// for this URL before is replaced.
	Rules []string
	Hits  []RuleHits
}

func (p *PageFindings) validate(urlID int64) error {
	if p == nil {
		return nil
	}
	for _, r := range p.Hits {
		if err := r.validate(); err != nil {
			return err
		}
		for _, h := range r.Hits {
			if h.URLID != urlID {
				return fmt.Errorf("finding %s: page hit names url %d, not %d", r.Spec.RuleID, h.URLID, urlID)
			}
		}
	}
	return nil
}

// SavePageFindings records the page rules' outcome for one URL. Result
// does the same in its own transaction; this operation serves re-runs.
type SavePageFindings struct {
	URLID    int64
	Findings PageFindings
}

func (o SavePageFindings) apply(ctx context.Context, tx *sql.Tx) error {
	if err := o.Findings.validate(o.URLID); err != nil {
		return err
	}
	return savePageFindings(ctx, tx, o.URLID, &o.Findings)
}

func savePageFindings(ctx context.Context, tx *sql.Tx, urlID int64, p *PageFindings) error {
	if p == nil {
		return nil
	}
	if len(p.Rules) > 0 {
		if err := clearURLFindings(ctx, tx, urlID, p.Rules); err != nil {
			return err
		}
	}
	for _, r := range p.Hits {
		if len(r.Hits) == 0 {
			continue
		}
		if err := addHits(ctx, tx, r.Spec, r.Hits); err != nil {
			return err
		}
	}
	return nil
}

// clearURLFindings removes a URL from the findings of the given rules,
// fixing their counts and wording (a finding left without URLs is hidden
// until RefreshFindings deletes it).
func clearURLFindings(ctx context.Context, tx *sql.Tx, urlID int64, rules []string) error {
	args := []any{urlID}
	for _, r := range rules {
		args = append(args, r)
	}
	rows, err := tx.QueryContext(ctx, `SELECT fu.finding_id FROM finding_urls fu JOIN findings f ON f.id = fu.finding_id
		WHERE fu.url_id = ? AND f.kind = 'deterministic' AND f.rule_id IN (`+placeholders(len(rules))+")", args...)
	if err != nil {
		return fmt.Errorf("findings of url %d: %w", urlID, err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return fmt.Errorf("findings of url %d: %w", urlID, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("findings of url %d: %w", urlID, err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("findings of url %d: %w", urlID, err)
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "DELETE FROM finding_urls WHERE finding_id = ? AND url_id = ?", id, urlID); err != nil {
			return fmt.Errorf("clear finding %d of url %d: %w", id, urlID, err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE findings SET url_count = url_count - 1, evidence = '[]' WHERE id = ?", id); err != nil {
			return fmt.Errorf("clear finding %d of url %d: %w", id, urlID, err)
		}
		if err := fixFinding(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func placeholders(n int) string {
	if n <= 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// findingID returns the id of the rule's deterministic finding, creating
// it if needed. An existing row keeps its id (so ids stay stable across
// re-runs) and its rule data, which RefreshFindings brings up to date.
func findingID(ctx context.Context, tx *sql.Tx, s FindingSpec) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM findings WHERE rule_id = ? AND kind = 'deterministic'", s.RuleID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("finding %s: %w", s.RuleID, err)
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO findings(rule_id, title, category, severity, kind, observed, evidence,
		rule_threshold, rationale, why, fix, validate, url_count, created_at)
		VALUES (?, ?, ?, ?, ?, '', '[]', ?, ?, ?, ?, ?, 0, ?) RETURNING id`, s.RuleID, s.Title, s.Category, s.Severity, s.Kind,
		nullStr(s.Threshold), s.Rationale, s.Why, s.Fix, s.Validate, time.Now().UnixMilli()).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("finding %s: %w", s.RuleID, err)
	}
	return id, nil
}

// observedSQL words a finding from its count: the URL's own observation
// for one URL, the rule title with the count for several. The count is
// the expression given, so the same text serves before and after an
// update.
func observedSQL(count string) string {
	return `CASE WHEN ` + count + ` = 1
		THEN COALESCE((SELECT json_extract(evidence, '$.observed') FROM finding_urls WHERE finding_id = findings.id LIMIT 1), observed)
		ELSE COALESCE(title, rule_id) || ' (' || (` + count + `) || ' URLs)' END`
}

// addHits adds URLs to a rule's finding. A URL already named keeps its
// first evidence.
func addHits(ctx context.Context, tx *sql.Tx, s FindingSpec, hits []FindingHit) error {
	id, err := findingID(ctx, tx, s)
	if err != nil {
		return err
	}
	added := 0
	for _, h := range hits {
		res, err := tx.ExecContext(ctx, `INSERT INTO finding_urls(finding_id, url_id, source, evidence)
			VALUES (?, ?, ?, json_object('observed', ?, 'evidence', json(?))) ON CONFLICT DO NOTHING`,
			id, h.URLID, nullStr(h.Source), h.Observed, h.Evidence)
		if err != nil {
			return fmt.Errorf("finding %s: url %d: %w", s.RuleID, h.URLID, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("finding %s: %w", s.RuleID, err)
		}
		added += int(n)
	}
	if added == 0 {
		return nil
	}
	// One statement updates the count and the wording; SQLite evaluates
	// the right-hand sides with the old values.
	// The stored evidence sample no longer matches the URLs; it is empty
	// until the next refresh, and readers take the first URLs instead.
	if _, err := tx.ExecContext(ctx, "UPDATE findings SET url_count = url_count + ?, evidence = '[]', observed = "+observedSQL("url_count + ?")+" WHERE id = ?",
		added, added, added, id); err != nil {
		return fmt.Errorf("finding %s: count: %w", s.RuleID, err)
	}
	return nil
}

// fixFinding words a finding's observation after a URL left it: the
// URL's own for one URL, the rule title with the count for several. A
// finding left without URLs stays, hidden from readers, so it keeps its
// id if the rule fires again; RefreshFindings deletes it.
func fixFinding(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, "UPDATE findings SET observed = "+observedSQL("url_count")+" WHERE id = ?", id); err != nil {
		return fmt.Errorf("finding %d: observed: %w", id, err)
	}
	return nil
}

// ClearFindings empties the deterministic findings of the given rules,
// or of every rule when All is set (a re-run starts from nothing). The
// rows stay, with no URLs, so a rule that fires again keeps its finding
// id; RefreshFindings deletes the ones still empty.
type ClearFindings struct {
	Rules []string
	All   bool
}

func (o ClearFindings) apply(ctx context.Context, tx *sql.Tx) error {
	cond := "kind = 'deterministic'"
	var args []any
	if !o.All {
		if len(o.Rules) == 0 {
			return nil
		}
		cond += " AND rule_id IN (" + placeholders(len(o.Rules)) + ")"
		for _, r := range o.Rules {
			args = append(args, r)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM finding_urls WHERE finding_id IN (SELECT id FROM findings WHERE "+cond+")", args...); err != nil {
		return fmt.Errorf("clear findings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE findings SET url_count = 0, observed = '', evidence = '[]' WHERE "+cond, args...); err != nil {
		return fmt.Errorf("clear findings: %w", err)
	}
	return nil
}

// AddFindings adds hits to one rule's finding (site rules submit their
// hits in batches).
type AddFindings struct {
	RuleHits
}

func (o AddFindings) apply(ctx context.Context, tx *sql.Tx) error {
	if err := o.validate(); err != nil {
		return err
	}
	if len(o.Hits) == 0 {
		return nil
	}
	return addHits(ctx, tx, o.Spec, o.Hits)
}

// RefreshFindings deletes deterministic findings left without URLs,
// brings each finding's rule data up to date from Specs (the rules of the
// run; a rule not in Specs keeps what it has) and rewrites its evidence
// sample from its first MaxFindingSample URLs in URL order and its
// observation, so a finished crawl file reads the same however the crawl
// was scheduled.
type RefreshFindings struct {
	Specs []FindingSpec
}

func (o RefreshFindings) apply(ctx context.Context, tx *sql.Tx) error {
	for _, s := range o.Specs {
		if err := s.validate(); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM findings WHERE kind = 'deterministic' AND url_count <= 0"); err != nil {
		return fmt.Errorf("refresh findings: %w", err)
	}
	for _, s := range o.Specs {
		if _, err := tx.ExecContext(ctx, `UPDATE findings SET title = ?, category = ?, severity = ?, rule_threshold = ?,
			rationale = ?, why = ?, fix = ?, validate = ? WHERE rule_id = ? AND kind = 'deterministic'`, s.Title, s.Category, s.Severity,
			nullStr(s.Threshold), s.Rationale, s.Why, s.Fix, s.Validate, s.RuleID); err != nil {
			return fmt.Errorf("refresh finding %s: %w", s.RuleID, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE findings SET
		evidence = COALESCE((SELECT json_group_array(json(j.value)) FROM
			(SELECT fu.evidence AS e FROM finding_urls fu JOIN urls u ON u.id = fu.url_id
				WHERE fu.finding_id = findings.id ORDER BY u.url LIMIT `+fmt.Sprint(MaxFindingSample)+`) s,
			json_each(s.e, '$.evidence') j), '[]'),
		observed = `+observedSQL("url_count")+`
		WHERE kind = 'deterministic'`); err != nil {
		return fmt.Errorf("refresh findings: %w", err)
	}
	return nil
}

// FindingQuery selects findings.
type FindingQuery struct {
	// MinRank keeps severities ranked at or above it (error 3, warning 2,
	// notice 1); 0 keeps all.
	MinRank    int
	Categories []string
	Kind       string
	RuleID     string
	// URLID keeps findings naming this URL.
	URLID  *int64
	Offset int
	Limit  int
}

const findingColumns = `f.id, f.rule_id, f.category, f.severity, f.kind, f.observed, f.evidence, f.rule_threshold, f.rationale,
	f.why, f.fix, f.validate, f.confidence, f.url_count, f.created_at, f.title, f.provenance`

func scanFinding(sc interface{ Scan(...any) error }) (FindingRow, error) {
	var f FindingRow
	err := sc.Scan(&f.ID, &f.RuleID, &f.Category, &f.Severity, &f.Kind, &f.Observed, &f.Evidence, &f.RuleThreshold, &f.Rationale,
		&f.Why, &f.Fix, &f.Validate, &f.Confidence, &f.URLCount, &f.CreatedAt, &f.Title, &f.Provenance)
	return f, err
}

// Findings returns a window of findings, most severe first, then by rule
// id and finding id, with the total that match.
func (s *Store) Findings(ctx context.Context, q FindingQuery) ([]FindingRow, int64, error) {
	// A finding emptied by a re-run in progress is not listed.
	where := []string{"f.url_count > 0"}
	var args []any
	if q.MinRank > 0 {
		where, args = append(where, "f.severity_rank >= ?"), append(args, q.MinRank)
	}
	if len(q.Categories) > 0 {
		where = append(where, "f.category IN ("+placeholders(len(q.Categories))+")")
		for _, c := range q.Categories {
			args = append(args, c)
		}
	}
	if q.Kind != "" {
		where, args = append(where, "f.kind = ?"), append(args, q.Kind)
	}
	if q.RuleID != "" {
		where, args = append(where, "f.rule_id = ?"), append(args, q.RuleID)
	}
	if q.URLID != nil {
		where, args = append(where, "EXISTS (SELECT 1 FROM finding_urls fu WHERE fu.finding_id = f.id AND fu.url_id = ?)"),
			append(args, *q.URLID)
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := s.rdb.QueryRowContext(ctx, "SELECT count(*) FROM findings f"+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("findings: %w", err)
	}
	if q.Limit <= 0 {
		return nil, total, nil
	}
	rows, err := s.rdb.QueryContext(ctx, "SELECT "+findingColumns+" FROM findings f"+cond+
		" ORDER BY f.severity_rank DESC, f.rule_id, f.id LIMIT ? OFFSET ?", append(args, q.Limit, max(q.Offset, 0))...)
	if err != nil {
		return nil, 0, fmt.Errorf("findings: %w", err)
	}
	defer rows.Close()
	var out []FindingRow
	for rows.Next() {
		f, err := scanFinding(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("findings: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("findings: %w", err)
	}
	return out, total, nil
}

// FindingByID returns one finding, or ErrNotFound (also for a finding
// emptied by a re-run in progress).
func (s *Store) FindingByID(ctx context.Context, id int64) (FindingRow, error) {
	f, err := scanFinding(s.rdb.QueryRowContext(ctx, "SELECT "+findingColumns+" FROM findings f WHERE f.id = ? AND f.url_count > 0", id))
	if errors.Is(err, sql.ErrNoRows) {
		return FindingRow{}, fmt.Errorf("finding %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return FindingRow{}, fmt.Errorf("finding %d: %w", id, err)
	}
	return f, nil
}

// FindingURL is one URL a finding names, with its evidence: a JSON
// object {"observed": ..., "evidence": [...]}.
type FindingURL struct {
	URLID    int64
	URL      string
	Source   *string
	Evidence *string
}

// FindingURLs returns a window of a finding's URLs in URL order, with the
// total.
func (s *Store) FindingURLs(ctx context.Context, findingID int64, offset, limit int) ([]FindingURL, int64, error) {
	var total int64
	if err := s.rdb.QueryRowContext(ctx, "SELECT count(*) FROM finding_urls WHERE finding_id = ?", findingID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("finding %d urls: %w", findingID, err)
	}
	if limit <= 0 {
		return nil, total, nil
	}
	rows, err := s.rdb.QueryContext(ctx, `SELECT fu.url_id, u.url, fu.source, fu.evidence FROM finding_urls fu
		JOIN urls u ON u.id = fu.url_id WHERE fu.finding_id = ? ORDER BY u.url LIMIT ? OFFSET ?`, findingID, limit, max(offset, 0))
	if err != nil {
		return nil, 0, fmt.Errorf("finding %d urls: %w", findingID, err)
	}
	defer rows.Close()
	var out []FindingURL
	for rows.Next() {
		var f FindingURL
		if err := rows.Scan(&f.URLID, &f.URL, &f.Source, &f.Evidence); err != nil {
			return nil, 0, fmt.Errorf("finding %d urls: %w", findingID, err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("finding %d urls: %w", findingID, err)
	}
	return out, total, nil
}

// FindingSample returns a finding's first n URLs in URL order, without
// counting them.
func (s *Store) FindingSample(ctx context.Context, findingID int64, n int) ([]FindingURL, error) {
	var out []FindingURL
	err := s.eachRow(ctx, "finding sample", `SELECT fu.url_id, u.url, fu.source, fu.evidence FROM finding_urls fu
		JOIN urls u ON u.id = fu.url_id WHERE fu.finding_id = ? ORDER BY u.url LIMIT ?`, []any{findingID, n}, func(r *sql.Rows) error {
		var f FindingURL
		if err := r.Scan(&f.URLID, &f.URL, &f.Source, &f.Evidence); err != nil {
			return fmt.Errorf("finding sample: %w", err)
		}
		out = append(out, f)
		return nil
	})
	return out, err
}

// MetaRulesState is the crawl_meta key a re-run of the rules sets to
// "running" while it runs and to "done" when it ends, so an interrupted
// re-run (findings incomplete) can be told apart.
const MetaRulesState = "rules_state"

// MetaValue returns one crawl_meta value, or "" when the key is absent.
func (s *Store) MetaValue(ctx context.Context, key string) (string, error) {
	var v string
	err := s.rdb.QueryRowContext(ctx, "SELECT value FROM crawl_meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("meta %s: %w", key, err)
	}
	return v, nil
}
