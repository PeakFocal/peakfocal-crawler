// SPDX-License-Identifier: Apache-2.0

package analyze_test

import (
	"net/url"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// findingMap returns rule id -> request paths of the URLs it names (full
// URLs for other hosts), plus the stored source and evidence of every
// (rule, URL) pair and each finding's row, for comparing runs.
func (c *crawled) findingMap(t *testing.T) (map[string][]string, map[string]string) {
	t.Helper()
	rows, total, err := c.st.Findings(c.ctx, store.FindingQuery{Limit: 1000})
	require.NoError(t, err)
	require.Len(t, rows, int(total))
	start, err := url.Parse(c.cfg.StartURL)
	require.NoError(t, err)
	out, ev := map[string][]string{}, map[string]string{}
	for _, f := range rows {
		ev[f.RuleID] = f.Observed + " " + f.Evidence + " " + deref(f.RuleThreshold)
		us, n, err := c.st.FindingURLs(c.ctx, f.ID, 0, 100000)
		require.NoError(t, err)
		require.EqualValues(t, f.URLCount, n, f.RuleID)
		for _, u := range us {
			p, err := url.Parse(u.URL)
			require.NoError(t, err)
			key := u.URL
			if p.Host == start.Host {
				key = p.RequestURI()
			}
			out[f.RuleID] = append(out[f.RuleID], key)
			ev[f.RuleID+" "+u.URL] = deref(u.Source) + " " + deref(u.Evidence)
		}
		sort.Strings(out[f.RuleID])
	}
	return out, ev
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// TestFixtureFindings crawls the fixture site and checks that the rules
// fire where the fixture plants each case and stay quiet on its
// look-alikes, then that re-running the rules on the file gives the same
// findings, twice.
func TestFixtureFindings(t *testing.T) {
	c, _ := crawlFixture(t, func(cfg *config.CrawlConfig) { cfg.Filters.CheckImages = true })
	got, ev := c.findingMap(t)

	// The score's page populations: an http site, rendering off.
	pc, err := c.st.PageCounts(c.ctx)
	require.NoError(t, err)
	assert.Positive(t, pc.HTML)
	assert.Greater(t, pc.Pages, pc.HTML, "failed and non-HTML pages count in pages only")
	assert.Greater(t, pc.HTML, pc.Indexable)
	assert.Positive(t, pc.Markdown, "the fixture serves Markdown")
	assert.Zero(t, pc.HTTPS)
	assert.Zero(t, pc.Rendered)
	assert.Zero(t, pc.Accessibility)

	fires := map[string][]string{
		"BROKEN_INTERNAL_LINK":        {"/links/broken"},
		"BROKEN_EXTERNAL_LINK":        {"/links/broken"},
		"CLIENT_ERROR_4XX":            {"/status/404", "/status/410", "/does-not-exist"},
		"SERVER_ERROR_5XX":            {"/status/500", "/status/503", "/ratelimit/always"},
		"REDIRECT_CHAIN":              {"/redirect/chain-1", "/redirect/too-many"},
		"REDIRECT_LOOP":               {"/redirect/loop-a", "/redirect/loop-b", "/redirect/self"},
		"REDIRECT_TO_ERROR":           {"/redirect/to-404", "/redirect/too-many", "/redirect/no-location"},
		"NOINDEX":                     {"/noindex/meta", "/noindex/none", "/noindex/googlebot", "/noindex/header", "/noindex/in-body"},
		"BLOCKED_BY_ROBOTS":           {"/private/secret", "/blog/drafts/secret"},
		"CANONICALISED":               {"/canonical/to-target", "/canonical/header"},
		"CANONICAL_TO_NON_200":        {"/canonical/to-404", "/canonical/to-redirect"},
		"CONFLICTING_CANONICALS":      {"/canonical/multiple", "/canonical/conflict-header"},
		"TITLE_MISSING":               {"/onpage/no-title", "/onpage/empty-title", "/onpage/whitespace-title"},
		"TITLE_DUPLICATE":             {"/dup/same-title", "/dup/page-1", "/dup/page-2"},
		"TITLE_TOO_LONG":              {"/onpage/long-title"},
		"TITLE_TOO_SHORT":             {"/onpage/short-title"},
		"DESCRIPTION_MISSING":         {"/onpage/no-description", "/onpage/empty-description"},
		"DESCRIPTION_DUPLICATE":       {"/dup/same-description"},
		"DESCRIPTION_TOO_LONG":        {"/onpage/long-description"},
		"H1_MISSING":                  {"/onpage/no-h1", "/onpage/empty-h1"},
		"H1_MULTIPLE":                 {"/onpage/multiple-h1"},
		"LOW_WORD_COUNT":              {"/onpage/thin"},
		"CONTENT_DUPLICATE":           {"/dup/page-1", "/dup/page-2", "/dup/page-1?sort=asc"},
		"CANONICAL_CHAIN":             {"/canonical/chain-a"},
		"HREFLANG_NO_RETURN":          {"/intl/de/"},
		"HREFLANG_INVALID_LANG":       {"/intl/invalid"},
		"HREFLANG_MISSING_SELF":       {"/intl/invalid"},
		"IMAGE_MISSING_ALT":           {"/images/gallery"},
		"IMAGE_OVERSIZED":             {"/images/gallery"},
		"IMAGE_BROKEN":                {"/images/gallery"},
		"STRUCTURED_DATA_PARSE_ERROR": {"/structured/invalid-json"},
		"SITEMAP_NON_200":             {"/status/404", "/redirect/301"},
		"SITEMAP_NON_INDEXABLE":       {"/noindex/meta", "/canonical/to-target"},
		"ORPHAN_PAGE":                 {"/canonical/target"},
		"NOT_IN_SITEMAP":              {"/onpage/thin"},
		// AI access (Phase 3): Claude-SearchBot blocked while ClaudeBot is
		// allowed; Applebot-Extended's ai-train=maybe; CCBot's preference
		// on a site it may not crawl; the llms.txt links to a 404, a
		// redirect and a noindex page; the Markdown pages.
		"AI_SEARCH_BLOCKED_TRAINING_ALLOWED": {"/"},
		"USAGE_PREF_UNRECOGNISED":            {"/"},
		"USAGE_PREF_CONFLICT":                {"/"},
		"USAGE_PREF_HEADER_UNRECOGNISED":     {"/ai/content-usage-invalid"},
		"LLMS_TXT_LINK_ERROR":                {"/status/404", "/redirect/301"},
		"LLMS_TXT_LINK_NOT_INDEXABLE":        {"/noindex/meta"},
		"MARKDOWN_NO_VARY":                   {"/markdown/no-vary"},
		"MARKDOWN_PARITY_GAP":                {"/markdown/mismatch"},
		// Phase 4.
		"STRUCTURED_DATA_MISSING": {"/structured/none", "/about"},
	}
	quiet := map[string][]string{
		"BROKEN_INTERNAL_LINK":   {"/about", "/links/external"},
		"CLIENT_ERROR_4XX":       {"/", "/status/500", "/ratelimit/always"},
		"SERVER_ERROR_5XX":       {"/status/404", "/"},
		"REDIRECT_CHAIN":         {"/redirect/301", "/redirect/loop-a"},
		"REDIRECT_TO_ERROR":      {"/redirect/301", "/redirect/chain-1", "/redirect/loop-a"},
		"NOINDEX":                {"/noindex/header-other-bot", "/noindex/index-follow", "/"},
		"BLOCKED_BY_ROBOTS":      {"/private/allowed-page", "/blog/drafts/public"},
		"CANONICALISED":          {"/canonical/self", "/canonical/multiple", "/canonical/in-body"},
		"CANONICAL_TO_NON_200":   {"/canonical/to-target", "/canonical/self"},
		"CONFLICTING_CANONICALS": {"/canonical/self", "/canonical/to-target"},
		"TITLE_MISSING":          {"/", "/onpage/two-titles", "/onpage/long-title"},
		"TITLE_TOO_LONG":         {"/", "/onpage/short-title"},
		"TITLE_TOO_SHORT":        {"/onpage/long-title", "/onpage/no-title"},
		"DESCRIPTION_MISSING":    {"/", "/onpage/two-descriptions"},
		"H1_MISSING":             {"/", "/onpage/multiple-h1"},
		"H1_MULTIPLE":            {"/", "/onpage/no-h1"},
		"CONTENT_DUPLICATE":      {"/dup/near", "/canonical/to-target"},
		"HREFLANG_NO_RETURN":     {"/intl/en/", "/intl/fr/"},
		"HREFLANG_INVALID_LANG":  {"/intl/en/", "/intl/de/"},
		"IMAGE_MISSING_ALT":      {"/"},
		"ORPHAN_PAGE":            {"/", "/orphan/in-sitemap-only", "/redirect/final"},
		"NOT_IN_SITEMAP":         {"/noindex/meta", "/status/404"},
		"SITEMAP_NON_200":        {"/"},

		"USAGE_PREF_HEADER_UNRECOGNISED": {"/ai/content-usage", "/"},
		"MARKDOWN_NO_VARY":               {"/markdown/negotiated", "/markdown/html-only"},
		"MARKDOWN_PARITY_GAP":            {"/markdown/negotiated", "/markdown/no-vary"},
		"LLMS_TXT_LINK_ERROR":            {"/about", "/markdown/negotiated.md", "/noindex/meta"},
		"LLMS_TXT_LINK_NOT_INDEXABLE":    {"/about", "/status/404"},
		"STRUCTURED_DATA_MISSING":        {"/structured/invalid-json", "/structured/microdata", "/structured/rdfa", "/noindex/meta", "/status/404"},
		"HTML_LANG_MISSING":              {"/", "/about"},
	}
	// The fixture's llms.txt is well formed, its Markdown alternate works,
	// no allow-list robots.txt blocks AI agents through "*", and with
	// rendering off no accessibility check runs.
	// The main host is http, so mixed content does not apply.
	for _, id := range []string{"LLMS_TXT_MALFORMED", "MARKDOWN_ALTERNATE_BROKEN", "AI_BOT_BLOCKED_BY_WILDCARD", "AI_SEARCH_BLOCKED_SEARCH_ALLOWED",
		"AX_UNNAMED_CONTROL", "AX_UNLABELLED_FIELD", "AX_CLICK_NON_INTERACTIVE", "MIXED_CONTENT"} {
		assert.Empty(t, got[id], id)
	}
	for id, paths := range fires {
		for _, p := range paths {
			assert.Contains(t, got[id], p, "%s should name %s", id, p)
		}
	}
	for id, paths := range quiet {
		for _, p := range paths {
			assert.NotContains(t, got[id], p, "%s should not name %s", id, p)
		}
	}
	// Soft 404: the one fixture page that answers 200 with a "not found"
	// title and H1 and a short main content; both signals are measured,
	// so no confidence label. Thin pages and real 404s stay out.
	assert.Equal(t, []string{"/onpage/soft-404"}, got["SOFT_404"])
	assert.Contains(t, ev["SOFT_404"], `its title reads "Page not found", and its main content has`)
	assert.NotContains(t, ev["SOFT_404"], rules.EvidenceConfidence)
	for _, p := range []string{"/", "/onpage/thin", "/status/404", "/does-not-exist"} {
		assert.NotContains(t, got["SOFT_404"], p)
	}
	// Rendering is off: no JavaScript rule can fire.
	for _, id := range []string{"TITLE_CHANGED_BY_JS", "CANONICAL_CHANGED_BY_JS", "ROBOTS_CHANGED_BY_JS", "H1_CHANGED_BY_JS",
		"LINKS_ONLY_AFTER_JS", "JS_CONSOLE_ERRORS", "BLOCKED_RESOURCES"} {
		assert.Empty(t, got[id], id)
	}
	// External URLs and image checks are never pages.
	for id, urls := range got {
		for _, u := range urls {
			assert.NotContains(t, u, "/static/img/", id)
		}
	}

	// Every stored finding is a complete twelve-field finding.
	rows, _, err := c.st.Findings(c.ctx, store.FindingQuery{Limit: 1000})
	require.NoError(t, err)
	for _, r := range rows {
		sample, _, err := c.st.FindingURLs(c.ctx, r.ID, 0, rules.MaxSampleURLs)
		require.NoError(t, err)
		f, err := rules.FromStored(r, sample)
		require.NoError(t, err)
		require.NoError(t, f.Check(), r.RuleID)
	}

	// Re-running on the file gives the same findings, URLs and evidence.
	run, err := rules.NewRunner(c.cfg.Rules)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, run.Rerun(c.ctx, c.st, c.w))
		again, ev2 := c.findingMap(t)
		assert.Equal(t, got, again)
		assert.Equal(t, ev, ev2)
	}

	// Thresholds come from the crawl's settings; a disabled rule's
	// findings go away on a re-run.
	run, err = rules.NewRunner(config.RulesConfig{Disabled: []string{"LOW_WORD_COUNT"},
		Thresholds: map[string]float64{"TITLE_TOO_LONG.max_chars": 1000}})
	require.NoError(t, err)
	require.NoError(t, run.Rerun(c.ctx, c.st, c.w))
	changed, _ := c.findingMap(t)
	assert.Empty(t, changed["LOW_WORD_COUNT"])
	assert.Empty(t, changed["TITLE_TOO_LONG"])
	assert.Equal(t, got["NOINDEX"], changed["NOINDEX"])
}
