// SPDX-License-Identifier: Apache-2.0

package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/export"
	"github.com/PeakFocal/peakfocal-crawler/internal/markdown"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Caps on the lists a page record carries.
const (
	maxRecordImages     = 200
	maxRecordStructured = 50
	// MaxStructuredRaw caps the JSON-LD text of one block in a record.
	MaxStructuredRaw = 8 << 10
)

// markdownView serves the markdown representation: the stored Markdown
// of the page's main content, with how it was extracted.
func (l *Local) markdownView(ctx context.Context, h *handle, row store.URLRow, v *PageView, offset, maxBytes int) error {
	ex, err := h.st.ExtractionOf(ctx, row.ID)
	if errors.Is(err, store.ErrNotFound) {
		h.mu.Lock()
		on := h.cfg.Store.Markdown
		h.mu.Unlock()
		v.Unavailable = "no Markdown was extracted for this page (only internal HTML pages that answer 2xx are)"
		if !on {
			v.Unavailable = "Markdown extraction was off for this crawl (store.markdown)"
		}
		return nil
	}
	if err != nil {
		return err
	}
	v.Extraction = markdownInfo(ex)
	b, err := h.st.BodyOf(ctx, row.ID, store.BodyMarkdown)
	if errors.Is(err, store.ErrNotFound) {
		v.Unavailable = "the extraction found no main content in the raw HTML; see the extraction warnings"
		return nil
	}
	if err != nil {
		return err
	}
	data, err := decodeBody(b.Encoding, b.Data)
	if err != nil {
		return err
	}
	v.ContentType = "text/markdown; charset=utf-8"
	v.setContent(data, offset, maxBytes)
	return nil
}

func markdownInfo(ex *store.ExtractionRow) *MarkdownInfo {
	m := &MarkdownInfo{Method: ex.Method, Version: ex.Version, LowConfidence: ex.LowConfidence, Source: deref(ex.Source)}
	if ex.Words != nil {
		m.Words = *ex.Words
	}
	if ex.Warnings != nil {
		_ = json.Unmarshal([]byte(*ex.Warnings), &m.Warnings) // written by the crawler as a JSON array
	}
	return m
}

// provenance compares a raw and a rendered value.
func provenance(raw, rendered string, wasRendered bool) string {
	switch {
	case !wasRendered || (raw == "" && rendered == ""):
		return ProvenanceRaw
	case raw == rendered:
		return ProvenanceBoth
	case raw == "":
		return ProvenanceRendered
	case rendered == "":
		return ProvenanceRemoved
	}
	return ProvenanceDiffers
}

// enrichRecord adds the provenance of each field, the non-rendering
// view, the Markdown and agent facts, images and structured data.
func (l *Local) enrichRecord(ctx context.Context, h *handle, row store.URLRow, rec *PageRecord) error {
	rendered := rec.Rendered != nil
	if rec.Raw != nil {
		raw, rend := rec.Raw, rec.Rendered
		for _, f := range []struct {
			name string
			get  func(*PageData) string
		}{
			{"title", func(p *PageData) string { return p.Title }},
			{"description", func(p *PageData) string { return p.MetaDescription }},
			{"canonical", func(p *PageData) string { return first(p.Canonicals) }},
			{"meta_robots", robotsText},
			{"h1", firstH1},
			{"lang", func(p *PageData) string { return p.Lang }},
			{"word_count", func(p *PageData) string { return fmt.Sprint(p.WordCount) }},
		} {
			rf := RecordField{Field: f.name, Raw: f.get(raw)}
			if rend != nil {
				rf.Rendered = f.get(rend)
			}
			rf.Provenance = provenance(rf.Raw, rf.Rendered, rendered)
			rec.Fields = append(rec.Fields, rf)
		}
	}
	nr := &NonRenderingView{Rendered: rendered, LinkedOnlyAfterJS: row.LinkedOnlyAfterJS}
	if rendered {
		diffs, err := h.st.RenderDiffOf(ctx, row.ID)
		if err != nil {
			return err
		}
		for _, d := range diffs {
			switch {
			case d.OnlyRendered:
				nr.OnlyAfterJS = append(nr.OnlyAfterJS, d.Field)
			case d.Changed:
				nr.ChangedByJS = append(nr.ChangedByJS, d.Field)
			}
			if d.Field == store.DiffLinks && d.Detail != nil {
				var det struct {
					AddedCount int `json:"added_count"`
				}
				if json.Unmarshal([]byte(*d.Detail), &det) == nil {
					nr.LinksOnlyAfterJS = det.AddedCount
				}
			}
		}
	} else {
		nr.Note = notRendered(h) + "; what JavaScript adds is unknown"
	}
	if rec.Raw != nil || row.LinkedOnlyAfterJS {
		rec.NonRendering = nr
	}
	ex, err := h.st.ExtractionOf(ctx, row.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if ex != nil {
		rec.Markdown = markdownInfo(ex)
	}
	a, err := h.st.AgentPageOf(ctx, row.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if a != nil {
		av := &AgentView{Tokens: TokenEstimates{Heuristic: markdown.TokenHeuristic, RawHTML: a.TokensRawHTML, RawText: a.TokensRawText,
			RenderedText: a.TokensRenderedText, Markdown: a.TokensMarkdown, MainStartBytes: a.MainStartBytes,
			MainStartTokens: a.MainStartTokens, MainStartRatio: a.MainStartRatio}}
		av.UsageSignals = aiaccess.HeaderSignals(deref(a.ContentUsage), deref(a.ContentSignal))
		if a.AXChecked {
			ax := &AccessibilityChecks{}
			if a.AXUnnamed != nil {
				ax.UnnamedControls = *a.AXUnnamed
			}
			if a.AXUnlabelled != nil {
				ax.UnlabelledFields = *a.AXUnlabelled
			}
			if a.AXClick != nil {
				ax.ClickNonInteractive = *a.AXClick
			}
			_ = json.Unmarshal([]byte(deref(a.AXIssues)), &ax.Issues) // written by the crawler
			av.Accessibility = ax
		}
		p, err := h.st.MarkdownProbeOf(ctx, row.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if p != nil {
			mp := &MarkdownProbe{StatusCode: p.StatusCode, ContentType: deref(p.ContentType), NegotiatesMD: p.IsMarkdown,
				VaryAccept: p.VaryAccept, TokenHeader: deref(p.TokenHeader), AlternateURL: deref(p.AlternateURL),
				AlternateStatus: p.AlternateStatus, AlternateType: deref(p.AlternateType), TwinURL: deref(p.TwinURL),
				TwinStatus: p.TwinStatus, TwinType: deref(p.TwinType), ServedFrom: deref(p.ServedFrom), ParityCoverage: p.ParityCoverage,
				ParityNote: deref(p.ParityNote), Notes: deref(p.Error)}
			if p.ParityMissing != nil {
				_ = json.Unmarshal([]byte(*p.ParityMissing), &mp.ParityMissing) // written by the crawler
			}
			av.MarkdownProbe = mp
		}
		rec.Agent = av
	}
	imgs, moreImgs, err := h.st.ImagesOf(ctx, row.ID, maxRecordImages)
	if err != nil {
		return err
	}
	for _, im := range imgs {
		rec.Images = append(rec.Images, RecordImage{Src: im.Src, Alt: im.Alt, Width: im.Width, Height: im.Height, Source: string(im.Source)})
	}
	if moreImgs {
		rec.Truncated = true
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("only the first %d images are listed; the images view has all", maxRecordImages))
	}
	sd, moreSD, err := h.st.StructuredDataOf(ctx, row.ID, maxRecordStructured)
	if err != nil {
		return err
	}
	for _, d := range sd {
		raw, cut := capText([]byte(deref(d.Raw)), MaxStructuredRaw)
		if cut {
			rec.Truncated = true
		}
		rec.StructuredData = append(rec.StructuredData, RecordStructuredData{Format: d.Format, Types: deref(d.Types), ParseOK: d.ParseOK,
			ParseError: deref(d.ParseError), Raw: raw, Source: string(d.Source)})
	}
	if moreSD {
		rec.Truncated = true
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("only the first %d structured data blocks are listed", maxRecordStructured))
	}
	return nil
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func firstH1(p *PageData) string {
	for _, h := range p.Headings {
		if h.Level == 1 {
			return h.Text
		}
	}
	return ""
}

func robotsText(p *PageData) string {
	parts := make([]string, 0, len(p.Robots))
	for _, r := range p.Robots {
		if r.Name == "robots" {
			parts = append(parts, r.Content)
		} else {
			parts = append(parts, r.Name+": "+r.Content)
		}
	}
	return strings.Join(parts, " | ")
}

// fitRecord trims a record's lists until its JSON fits maxBytes, so a
// metadata view never floods an agent's context.
func fitRecord(rec *PageRecord, maxBytes int) {
	size := func() int {
		b, _ := json.Marshal(rec) // plain data always marshals
		return len(b)
	}
	trimmed := false
trim:
	for size() > maxBytes {
		switch {
		case len(rec.StructuredData) > 0:
			rec.StructuredData = rec.StructuredData[:len(rec.StructuredData)/2]
		case len(rec.Images) > 0:
			rec.Images = rec.Images[:len(rec.Images)/2]
		case rec.Raw != nil && len(rec.Raw.Links) > 0:
			rec.Raw.Links = rec.Raw.Links[:len(rec.Raw.Links)/2]
		case rec.Rendered != nil && len(rec.Rendered.Links) > 0:
			rec.Rendered.Links = rec.Rendered.Links[:len(rec.Rendered.Links)/2]
		case rec.Raw != nil && len(rec.Raw.Headings) > 0:
			rec.Raw.Headings = rec.Raw.Headings[:len(rec.Raw.Headings)/2]
		case rec.Rendered != nil && len(rec.Rendered.Headings) > 0:
			rec.Rendered.Headings = rec.Rendered.Headings[:len(rec.Rendered.Headings)/2]
		case rec.Agent != nil && rec.Agent.Accessibility != nil && len(rec.Agent.Accessibility.Issues) > 0:
			rec.Agent.Accessibility.Issues = nil
		default:
			break trim
		}
		trimmed = true
	}
	switch {
	case size() > maxBytes:
		rec.Truncated = true
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("the record exceeds %d bytes even with its lists cut; ask for more bytes or use the views", maxBytes))
	case trimmed:
		rec.Truncated = true
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("lists were cut to keep the record under %d bytes; the views and the links representation have everything", maxBytes))
	}
}

// AIAccess implements AgentQueries.
func (l *Local) AIAccess(ctx context.Context, id CrawlID, req AIAccessRequest) (AIAccessReport, error) {
	h, err := l.get(id)
	if err != nil {
		return AIAccessReport{}, err
	}
	list, err := aiaccess.ResolveList(req.AgentsFile)
	if err != nil {
		return AIAccessReport{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	maxPaths := req.MaxPaths
	if maxPaths <= 0 {
		maxPaths = DefaultAIAccessPaths
	}
	rep := AIAccessReport{CrawlID: id, AgentList: AIAgentList{Source: list.Source, Checked: list.Checked, Agents: len(list.Agents)},
		Origins: []OriginAccess{}, LLMsTxt: []LLMsTxtStatus{}, Notes: aiAccessNotes(list)}
	files, err := h.st.RobotsFiles(ctx)
	if err != nil {
		return AIAccessReport{}, err
	}
	paths := map[string][]string{}
	err = h.st.EachInternalPage(ctx, func(u store.URLRow) error {
		pu, err := url.Parse(u.URL)
		if err != nil {
			return nil //nolint:nilerr // stored URLs parse; skip one that does not
		}
		origin := pu.Scheme + "://" + strings.ToLower(pu.Host)
		if len(paths[origin]) < maxPaths {
			paths[origin] = append(paths[origin], pu.RequestURI())
		}
		a, err := h.st.AgentPageOf(ctx, u.ID)
		if err == nil && (a.ContentUsage != nil || a.ContentSignal != nil) && len(rep.Headers) < MaxHeaderPages {
			rep.Headers = append(rep.Headers, PageUsageSignals{URL: u.URL, Signals: aiaccess.HeaderSignals(deref(a.ContentUsage), deref(a.ContentSignal))})
		}
		return nil
	})
	if err != nil {
		return AIAccessReport{}, err
	}
	for _, row := range files {
		f := rules.RobotsFileOf(row)
		m := aiaccess.Evaluate(f, row.Origin, list, paths[row.Origin])
		signals := aiaccess.RobotsSignals(f)
		rep.Origins = append(rep.Origins, OriginAccess{Origin: m.Origin, RobotsURL: row.URL, Availability: m.Availability,
			StatusCode: m.StatusCode, Agents: m.Agents, Flags: m.Flags, Signals: signals, Conflicts: aiaccess.Conflicts(f, signals)})
	}
	llms, err := h.st.LLMsTxtFiles(ctx)
	if err != nil {
		return AIAccessReport{}, err
	}
	facts := map[string]map[int]store.LLMsLinkFact{}
	if err := h.st.EachLLMsLink(ctx, func(f store.LLMsLinkFact) error {
		if facts[f.LLMsURL] == nil {
			facts[f.LLMsURL] = map[int]store.LLMsLinkFact{}
		}
		facts[f.LLMsURL][f.Ordinal] = f
		return nil
	}); err != nil {
		return AIAccessReport{}, err
	}
	for _, row := range llms {
		rep.LLMsTxt = append(rep.LLMsTxt, llmsStatus(row, facts[row.URL]))
	}
	return rep, nil
}

// aiAccessNotes are the caveats every AI access report carries.
func aiAccessNotes(list aiaccess.List) []string {
	return []string{
		"robots.txt and usage preferences are requests to crawlers. This report shows what the site's files ask of each user agent; it does not show, and no setting guarantees, what any provider crawls, indexes, trains on or cites.",
		"User-triggered fetchers act on a person's request; several vendors say robots.txt may not apply to them (see each agent's vendor note).",
		"Usage preferences follow Cloudflare's Content Signals Policy (Content-Signal) and the IETF AI Preferences drafts " + aiaccess.AIPrefDrafts + " (Content-Usage); the drafts may change.",
		"llms.txt is a proposal (" + aiaccess.LLMsTxtSpec + "); evidence that it affects how any system uses a site is weak.",
		fmt.Sprintf("AI user-agent list: %s, %d agents, checked %s against each vendor's documentation.", list.Source, len(list.Agents), list.Checked),
	}
}

func llmsStatus(row store.LLMsTxtRow, facts map[int]store.LLMsLinkFact) LLMsTxtStatus {
	st := LLMsTxtStatus{URL: row.URL, StatusCode: row.StatusCode, ContentType: deref(row.ContentType), Note: deref(row.Error)}
	if row.StatusCode == nil || *row.StatusCode < 200 || *row.StatusCode > 299 {
		if row.StatusCode != nil && st.Note == "" {
			st.Note = fmt.Sprintf("no llms.txt (status %d)", *row.StatusCode)
		}
		return st
	}
	st.Exists = true
	base, _ := url.Parse(row.URL)
	doc := aiaccess.ParseLLMsTxt(deref(row.Body), base, deref(row.ContentType))
	st.WellFormed, st.Title, st.Problems = doc.WellFormed(), doc.Title, doc.Problems
	for _, l := range row.Links {
		ls := LLMsTxtLink{Section: deref(l.Section), Title: deref(l.Title), URL: l.URL, Optional: l.Optional}
		f, ok := facts[l.Ordinal]
		switch {
		case !ok || f.URLID == nil:
			ls.Note = "not crawled (outside the crawl's scope or limits)"
		default:
			ls.Crawled, ls.StatusCode, ls.Indexable = true, f.Status, f.Indexable
			switch {
			case f.State != nil && *f.State == string(store.StateSkipped):
				ls.Crawled = false
				ls.Note = "not fetched: " + deref(f.SkipReason)
			case f.State != nil && *f.State == string(store.StateFailed):
				ls.Note = "fetch failed: " + deref(f.Error)
			case f.Status != nil && *f.Status != 200:
				ls.Note = fmt.Sprintf("answers %d, not 200", *f.Status)
			case f.Indexable != nil && !*f.Indexable:
				ls.Note = "not indexable: " + deref(f.IndexabilityReason)
			}
		}
		st.Links = append(st.Links, ls)
	}
	return st
}

// DraftLLMsTxt implements AgentQueries.
func (l *Local) DraftLLMsTxt(ctx context.Context, id CrawlID, req LLMsTxtRequest) (LLMsTxtDraft, error) {
	h, err := l.get(id)
	if err != nil {
		return LLMsTxtDraft{}, err
	}
	maxLinks := req.MaxLinks
	switch {
	case maxLinks < 0 || maxLinks > query.MaxLimit:
		return LLMsTxtDraft{}, fmt.Errorf("%w: max_links must be between 1 and %d", ErrInvalid, query.MaxLimit)
	case maxLinks == 0:
		maxLinks = DefaultLLMsLinks
	}
	h.mu.Lock()
	startURL := h.startURL
	h.mu.Unlock()
	site := aiaccess.DraftSite{}
	var pages []aiaccess.DraftPage
	var rootRow *store.URLRow
	err = h.st.EachInternalPage(ctx, func(u store.URLRow) error {
		if u.StatusCode == nil || *u.StatusCode != 200 || u.Indexable == nil || !*u.Indexable ||
			!strings.HasPrefix(strings.ToLower(deref(u.ContentType)), "text/html") {
			return nil
		}
		if u.URL == startURL || (rootRow == nil && u.Depth == 0) {
			r := u
			rootRow = &r
		}
		pages = append(pages, aiaccess.DraftPage{URL: u.URL, Title: deref(u.Title), Description: deref(u.MetaDescription), Depth: u.Depth})
		return nil
	})
	if err != nil {
		return LLMsTxtDraft{}, err
	}
	if len(pages) == 0 {
		return LLMsTxtDraft{}, fmt.Errorf("%w: the crawl has no indexable HTML page answering 200", ErrNotFound)
	}
	if rootRow != nil {
		site.Name, site.Summary = deref(rootRow.Title), deref(rootRow.MetaDescription)
		if rootRow.FetchedAt != nil {
			site.CrawledOn = time.UnixMilli(*rootRow.FetchedAt).UTC().Format(time.DateOnly)
		}
		if u, err := url.Parse(rootRow.URL); err == nil {
			site.Origin = u.Scheme + "://" + u.Host
		}
	} else if u, err := url.Parse(pages[0].URL); err == nil {
		site.Origin = u.Scheme + "://" + u.Host
	}
	d := aiaccess.GenerateLLMsTxt(site, pages, maxLinks)
	return LLMsTxtDraft{Text: d.Text, Links: d.Links, Omitted: d.Omitted}, nil
}

// exportPageRecords writes one page record per internal page as NDJSON.
func (l *Local) exportPageRecords(ctx context.Context, h *handle, path string, overwrite bool) (export.Result, error) {
	return export.ToFileWith(ctx, path, overwrite, func(ctx context.Context, w io.Writer) (int64, error) {
		bw := bufio.NewWriterSize(w, 64<<10)
		enc := json.NewEncoder(bw)
		enc.SetEscapeHTML(false)
		var n int64
		err := h.st.EachInternalPage(ctx, func(u store.URLRow) error {
			rec, err := l.record(ctx, h, u)
			if err != nil {
				return err
			}
			n++
			return enc.Encode(rec)
		})
		if err != nil {
			return n, err
		}
		return n, bw.Flush()
	})
}

// exportAgent writes the Markdown corpus or the page-record NDJSON (E3,
// G11).
func (l *Local) exportAgent(ctx context.Context, h *handle, req ExportRequest) (ExportResult, error) {
	if req.Path == "" {
		return ExportResult{}, fmt.Errorf("%w: export needs an output path", ErrInvalid)
	}
	var res export.Result
	var err error
	if req.Format == ExportMarkdownCorpus {
		res, err = export.MarkdownCorpus(ctx, h.st, req.Path, req.Overwrite)
	} else {
		res, err = l.exportPageRecords(ctx, h, req.Path, req.Overwrite)
	}
	if err != nil {
		if errors.Is(err, export.ErrExists) {
			return ExportResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return ExportResult{}, err
	}
	return ExportResult{Path: res.Path, Format: req.Format, Items: res.Rows, Bytes: res.Bytes}, nil
}
