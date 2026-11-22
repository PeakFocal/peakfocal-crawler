// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRowTypesMatchTables keeps the Go row types in step with the schema:
// each struct has one field per column of its table.
func TestRowTypesMatchTables(t *testing.T) {
	s, _, _ := newStore(t)
	for table, row := range map[string]any{
		"urls": URLRow{}, "page_fields": PageFieldsRow{}, "headings": HeadingRow{}, "links": LinkRow{},
		"redirect_hops": RedirectHop{}, "images": ImageRow{}, "hreflang": HreflangRow{},
		"structured_data": StructuredDataRow{}, "sitemaps": SitemapRow{}, "sitemap_entries": SitemapEntryRow{},
		"bodies": BodyRow{}, "extractions": ExtractionRow{}, "render_diag": RenderDiagRow{},
		"duplicate_groups": DuplicateGroupRow{}, "findings": FindingRow{}, "finding_urls": FindingURLRow{},
		"render_diff": RenderDiffRow{}, "chains": ChainRow{}, "sitemap_alternates": SitemapAlternateRow{},
		"agent_pages": AgentPageRow{}, "markdown_probes": MarkdownProbeRow{}, "robots_files": RobotsFileRow{},
	} {
		var n int
		require.NoError(t, s.rdb.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pragma_table_info(?)", table).Scan(&n))
		require.Positive(t, n, table)
		require.Equal(t, n, reflect.TypeOf(row).NumField(), "%s: row type and table disagree", table)
	}
}
