// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"fmt"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// Unimplemented satisfies Service and returns ErrNotImplemented from every
// operation not yet built, so interface code can compile and test against
// the contract before the engine exists. Embed it in a partial
// implementation to inherit the missing methods.
type Unimplemented struct{}

var _ Service = Unimplemented{}

func notYet(op string) error { return fmt.Errorf("%s: %w", op, ErrNotImplemented) }

// Start implements Lifecycle.
func (Unimplemented) Start(context.Context, StartRequest) (CrawlID, error) {
	return "", notYet("start")
}

// Open implements Lifecycle.
func (Unimplemented) Open(context.Context, string, OpenMode) (CrawlID, error) {
	return "", notYet("open")
}

// Resume implements Lifecycle.
func (Unimplemented) Resume(context.Context, CrawlID) error { return notYet("resume") }

// Pause implements Lifecycle.
func (Unimplemented) Pause(context.Context, CrawlID) error { return notYet("pause") }

// Stop implements Lifecycle.
func (Unimplemented) Stop(context.Context, CrawlID) error { return notYet("stop") }

// Close implements Lifecycle.
func (Unimplemented) Close(context.Context, CrawlID) error { return notYet("close") }

// Status implements Lifecycle.
func (Unimplemented) Status(context.Context, CrawlID) (Status, error) {
	return Status{}, notYet("status")
}

// Watch implements Lifecycle.
func (Unimplemented) Watch(context.Context, CrawlID) (<-chan Status, error) {
	return nil, notYet("watch")
}

// List implements Lifecycle.
func (Unimplemented) List(context.Context) ([]Status, error) { return nil, notYet("list") }

// Rows implements Queries.
func (Unimplemented) Rows(context.Context, CrawlID, query.Request) (query.Result, error) {
	return query.Result{}, notYet("rows")
}

// Page implements Queries.
func (Unimplemented) Page(context.Context, CrawlID, PageRequest) (PageView, error) {
	return PageView{}, notYet("page")
}

// SetSecrets implements Lifecycle.
func (Unimplemented) SetSecrets(CrawlID, Secrets) error { return notYet("set secrets") }

// RenderInfo implements Queries.
func (Unimplemented) RenderInfo(context.Context, CrawlID, string) (RenderInfo, error) {
	return RenderInfo{}, notYet("render info")
}

// Structure implements Queries.
func (Unimplemented) Structure(context.Context, CrawlID, StructureRequest) (query.Window[FolderNode], error) {
	return query.Window[FolderNode]{}, notYet("structure")
}

// AssessmentStatus implements Assessments.
func (Unimplemented) AssessmentStatus(context.Context, CrawlID) (AssessmentStatus, error) {
	return AssessmentStatus{}, notYet("assessment status")
}

// CheckUpdate implements Updates.
func (Unimplemented) CheckUpdate(context.Context, UpdateRequest) (UpdateInfo, error) {
	return UpdateInfo{}, notYet("update check")
}

// Counts implements Queries.
func (Unimplemented) Counts(context.Context, CrawlID, query.View, []query.Filter) ([]int64, error) {
	return nil, notYet("counts")
}

// Links implements Queries.
func (Unimplemented) Links(context.Context, CrawlID, LinksRequest) (query.Window[Link], error) {
	return query.Window[Link]{}, notYet("links")
}

// Findings implements FindingQueries.
func (Unimplemented) Findings(context.Context, CrawlID, FindingFilter) (query.Window[StoredFinding], error) {
	return query.Window[StoredFinding]{}, notYet("findings")
}

// Finding implements FindingQueries.
func (Unimplemented) Finding(context.Context, CrawlID, int64) (StoredFinding, error) {
	return StoredFinding{}, notYet("finding")
}

// FindingURLs implements FindingQueries.
func (Unimplemented) FindingURLs(context.Context, CrawlID, int64, int, int) (query.Window[string], error) {
	return query.Window[string]{}, notYet("finding urls")
}

// FindingURLEvidence implements FindingQueries.
func (Unimplemented) FindingURLEvidence(context.Context, CrawlID, int64, int, int) (query.Window[FindingURL], error) {
	return query.Window[FindingURL]{}, notYet("finding url evidence")
}

// FindingGroups implements FindingQueries.
func (Unimplemented) FindingGroups(context.Context, CrawlID, int64) (URLGroups, error) {
	return URLGroups{}, notYet("finding groups")
}

// RerunRules implements FindingQueries.
func (Unimplemented) RerunRules(context.Context, CrawlID, RulesRequest) (RulesResult, error) {
	return RulesResult{}, notYet("rerun rules")
}

// Export implements Exports.
func (Unimplemented) Export(context.Context, CrawlID, ExportRequest) (ExportResult, error) {
	return ExportResult{}, notYet("export")
}

// Overview implements Reports.
func (Unimplemented) Overview(context.Context, CrawlID) (Overview, error) {
	return Overview{}, notYet("overview")
}

// Report implements Reports.
func (Unimplemented) Report(context.Context, CrawlID, ReportRequest) (ReportResult, error) {
	return ReportResult{}, notYet("report")
}

// AIAccess implements AgentQueries.
func (Unimplemented) AIAccess(context.Context, CrawlID, AIAccessRequest) (AIAccessReport, error) {
	return AIAccessReport{}, notYet("ai access")
}

// DraftLLMsTxt implements AgentQueries.
func (Unimplemented) DraftLLMsTxt(context.Context, CrawlID, LLMsTxtRequest) (LLMsTxtDraft, error) {
	return LLMsTxtDraft{}, notYet("llms.txt draft")
}

// DetectBrowser implements Browsers.
func (Unimplemented) DetectBrowser(context.Context) (BrowserInfo, error) {
	return BrowserInfo{Source: BrowserNone}, notYet("detect browser")
}

// InstallBrowser implements Browsers.
func (Unimplemented) InstallBrowser(_ context.Context, req InstallRequest) (BrowserInfo, error) {
	if !req.Consent {
		return BrowserInfo{Source: BrowserNone}, fmt.Errorf("install browser: %w", ErrConsent)
	}
	return BrowserInfo{Source: BrowserNone}, notYet("install browser")
}

// RemoveBrowser implements Browsers.
func (Unimplemented) RemoveBrowser(context.Context) error { return notYet("remove browser") }

// DefaultConfig implements Profiles.
func (Unimplemented) DefaultConfig(context.Context) config.CrawlConfig { return config.Default() }

// ValidateConfig implements Profiles.
func (Unimplemented) ValidateConfig(_ context.Context, c config.CrawlConfig) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// ListProfiles implements Profiles.
func (Unimplemented) ListProfiles(context.Context) ([]string, error) {
	return nil, notYet("list profiles")
}

// LoadProfile implements Profiles.
func (Unimplemented) LoadProfile(context.Context, string) (config.CrawlConfig, error) {
	return config.CrawlConfig{}, notYet("load profile")
}

// SaveProfile implements Profiles.
func (Unimplemented) SaveProfile(context.Context, string, config.CrawlConfig) error {
	return notYet("save profile")
}

// DeleteProfile implements Profiles.
func (Unimplemented) DeleteProfile(context.Context, string) error { return notYet("delete profile") }

// Assess implements Assessments.
func (Unimplemented) Assess(context.Context, CrawlID, AssessRequest) (AssessResult, error) {
	return AssessResult{}, notYet("assess")
}

// Diff implements Diffs.
func (Unimplemented) Diff(context.Context, DiffRequest) (DiffResult, error) {
	return DiffResult{}, notYet("diff")
}
