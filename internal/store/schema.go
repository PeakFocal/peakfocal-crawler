// SPDX-License-Identifier: Apache-2.0

package store

// migration is one schema step. Version N brings PRAGMA user_version from
// N-1 to N. Migrations are append-only: never edit a released one.
type migration struct {
	version int
	name    string
	sql     string
}

// migrations returns every schema step in order. It is a function, not a
// package variable, so the package holds no mutable state.
func migrations() []migration {
	return []migration{
		{version: 1, name: "initial schema", sql: schemaV1},
		{version: 2, name: "rendering and analysis", sql: schemaV2},
		{version: 3, name: "findings", sql: schemaV3},
		{version: 4, name: "agent-native checks", sql: schemaV4},
		{version: 5, name: "mixed content", sql: schemaV5},
		{version: 6, name: "inferred assessments", sql: schemaV6},
		{version: 7, name: "body canonicals and sitemap limits", sql: schemaV7},
	}
}

// SchemaVersion is the user_version a fully migrated crawl file has.
func SchemaVersion() int { return len(migrations()) }

// schemaV1 is the Phase 0 schema (docs/ARCHITECTURE.md, "Crawl file").
// Conventions: times are Unix milliseconds (INTEGER); booleans are 0 or 1;
// "source" columns hold raw or rendered (plus header or sitemap where a
// value can come from there); every column the grid sorts or filters on
// has an index, and SQLite appends the rowid to every index so ORDER BY
// col, id is served by it.
const schemaV1 = `
CREATE TABLE crawl_meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE urls (
	id                  INTEGER PRIMARY KEY,
	url                 TEXT    NOT NULL,
	url_hash            INTEGER NOT NULL,
	host                TEXT    NOT NULL,
	is_internal         INTEGER NOT NULL DEFAULT 1,
	state               TEXT    NOT NULL DEFAULT 'queued'
	                    CHECK (state IN ('queued', 'fetching', 'done', 'failed', 'skipped')),
	skip_reason         TEXT,
	discovered_via      TEXT    NOT NULL DEFAULT 'link',
	discovered_from     INTEGER REFERENCES urls(id),
	depth               INTEGER NOT NULL DEFAULT 0,
	attempts            INTEGER NOT NULL DEFAULT 0,
	not_before          INTEGER,
	status_code         INTEGER,
	content_type        TEXT,
	content_length      INTEGER,
	transfer_size       INTEGER,
	response_ms         INTEGER,
	fetched_at          INTEGER,
	final_url           TEXT,
	redirect_count      INTEGER NOT NULL DEFAULT 0,
	redirect_target_id  INTEGER REFERENCES urls(id),
	robots_allowed      INTEGER,
	robots_line         TEXT,
	indexable           INTEGER,
	indexability_reason TEXT,
	error               TEXT,
	in_sitemap          INTEGER NOT NULL DEFAULT 0,
	inlinks             INTEGER NOT NULL DEFAULT 0,
	unique_inlinks      INTEGER NOT NULL DEFAULT 0,
	outlinks            INTEGER NOT NULL DEFAULT 0,
	render_state        TEXT    NOT NULL DEFAULT 'none'
	                    CHECK (render_state IN ('none', 'rendered', 'failed')),
	-- Copies of the raw page_fields row, written in the same transaction,
	-- so the URL grid can sort on them through an index (a LEFT JOIN
	-- cannot drive ORDER BY from the joined table).
	title               TEXT,
	title_length        INTEGER,
	meta_description    TEXT,
	description_length  INTEGER,
	h1                  TEXT,
	h1_count            INTEGER,
	canonical           TEXT,
	canonical_header    TEXT,
	meta_robots         TEXT,
	x_robots_tag        TEXT,
	word_count          INTEGER,
	content_hash        TEXT,
	lang                TEXT
);
CREATE UNIQUE INDEX urls_url_hash ON urls(url_hash);
CREATE INDEX urls_frontier ON urls(state, depth, id);
CREATE INDEX urls_state ON urls(state);
CREATE INDEX urls_url ON urls(url);
CREATE INDEX urls_host ON urls(host);
CREATE INDEX urls_is_internal ON urls(is_internal);
CREATE INDEX urls_skip_reason ON urls(skip_reason);
CREATE INDEX urls_discovered_via ON urls(discovered_via);
CREATE INDEX urls_depth ON urls(depth);
CREATE INDEX urls_status_code ON urls(status_code);
CREATE INDEX urls_content_type ON urls(content_type);
CREATE INDEX urls_content_length ON urls(content_length);
CREATE INDEX urls_response_ms ON urls(response_ms);
CREATE INDEX urls_fetched_at ON urls(fetched_at);
CREATE INDEX urls_final_url ON urls(final_url);
CREATE INDEX urls_redirect_count ON urls(redirect_count);
CREATE INDEX urls_robots_allowed ON urls(robots_allowed);
CREATE INDEX urls_indexable ON urls(indexable);
CREATE INDEX urls_indexability_reason ON urls(indexability_reason);
CREATE INDEX urls_error ON urls(error);
CREATE INDEX urls_in_sitemap ON urls(in_sitemap);
CREATE INDEX urls_inlinks ON urls(inlinks);
CREATE INDEX urls_unique_inlinks ON urls(unique_inlinks);
CREATE INDEX urls_outlinks ON urls(outlinks);
CREATE INDEX urls_render_state ON urls(render_state);
CREATE INDEX urls_title ON urls(title);
CREATE INDEX urls_title_length ON urls(title_length);
CREATE INDEX urls_meta_description ON urls(meta_description);
CREATE INDEX urls_description_length ON urls(description_length);
CREATE INDEX urls_h1 ON urls(h1);
CREATE INDEX urls_h1_count ON urls(h1_count);
CREATE INDEX urls_canonical ON urls(canonical);
CREATE INDEX urls_canonical_header ON urls(canonical_header);
CREATE INDEX urls_meta_robots ON urls(meta_robots);
CREATE INDEX urls_x_robots_tag ON urls(x_robots_tag);
CREATE INDEX urls_word_count ON urls(word_count);
CREATE INDEX urls_content_hash ON urls(content_hash);
CREATE INDEX urls_lang ON urls(lang);

CREATE TABLE page_fields (
	url_id             INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	source             TEXT    NOT NULL CHECK (source IN ('raw', 'rendered')),
	title              TEXT,
	title_length       INTEGER,
	title_count        INTEGER NOT NULL DEFAULT 0,
	meta_description   TEXT,
	description_length INTEGER,
	description_count  INTEGER NOT NULL DEFAULT 0,
	h1                 TEXT,
	h1_count           INTEGER NOT NULL DEFAULT 0,
	h2_count           INTEGER NOT NULL DEFAULT 0,
	canonical          TEXT,
	canonical_header   TEXT,
	canonical_count    INTEGER NOT NULL DEFAULT 0,
	meta_robots        TEXT,
	x_robots_tag       TEXT,
	noindex            INTEGER NOT NULL DEFAULT 0,
	nofollow           INTEGER NOT NULL DEFAULT 0,
	lang               TEXT,
	charset            TEXT,
	word_count         INTEGER,
	content_hash       TEXT,
	rel_next           TEXT,
	rel_prev           TEXT,
	meta_refresh       TEXT,
	internal_links     INTEGER NOT NULL DEFAULT 0,
	external_links     INTEGER NOT NULL DEFAULT 0,
	image_count        INTEGER NOT NULL DEFAULT 0,
	structured_blocks  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (url_id, source)
) WITHOUT ROWID;
CREATE INDEX page_fields_title ON page_fields(source, title);
CREATE INDEX page_fields_title_length ON page_fields(source, title_length);
CREATE INDEX page_fields_description ON page_fields(source, meta_description);
CREATE INDEX page_fields_description_length ON page_fields(source, description_length);
CREATE INDEX page_fields_h1 ON page_fields(source, h1);
CREATE INDEX page_fields_h1_count ON page_fields(source, h1_count);
CREATE INDEX page_fields_canonical ON page_fields(source, canonical);
CREATE INDEX page_fields_canonical_header ON page_fields(source, canonical_header);
CREATE INDEX page_fields_meta_robots ON page_fields(source, meta_robots);
CREATE INDEX page_fields_x_robots_tag ON page_fields(source, x_robots_tag);
CREATE INDEX page_fields_word_count ON page_fields(source, word_count);
CREATE INDEX page_fields_content_hash ON page_fields(source, content_hash);
CREATE INDEX page_fields_lang ON page_fields(source, lang);

CREATE TABLE headings (
	id      INTEGER PRIMARY KEY,
	url_id  INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	source  TEXT    NOT NULL CHECK (source IN ('raw', 'rendered')),
	level   INTEGER NOT NULL CHECK (level BETWEEN 1 AND 6),
	ordinal INTEGER NOT NULL,
	text    TEXT    NOT NULL
);
CREATE INDEX headings_url ON headings(url_id, source, ordinal);
CREATE INDEX headings_level ON headings(level);
CREATE INDEX headings_ordinal ON headings(ordinal);
CREATE INDEX headings_text ON headings(text);
CREATE INDEX headings_source ON headings(source);

CREATE TABLE links (
	id          INTEGER PRIMARY KEY,
	source_id   INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	target_id   INTEGER REFERENCES urls(id),
	target_url  TEXT    NOT NULL,
	source      TEXT    NOT NULL CHECK (source IN ('raw', 'rendered')),
	element     TEXT    NOT NULL DEFAULT 'a',
	anchor      TEXT,
	alt         TEXT,
	rel         TEXT,
	nofollow    INTEGER NOT NULL DEFAULT 0,
	position    TEXT,
	is_internal INTEGER NOT NULL,
	ordinal     INTEGER NOT NULL
);
CREATE INDEX links_source ON links(source_id, ordinal);
CREATE INDEX links_target ON links(target_id);
CREATE INDEX links_target_url ON links(target_url);
CREATE INDEX links_anchor ON links(anchor);
CREATE INDEX links_rel ON links(rel);
CREATE INDEX links_nofollow ON links(nofollow);
CREATE INDEX links_position ON links(position);
CREATE INDEX links_is_internal ON links(is_internal);
CREATE INDEX links_element ON links(element);
CREATE INDEX links_source_flag ON links(source);

CREATE TABLE redirect_hops (
	url_id      INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	hop         INTEGER NOT NULL,
	from_url    TEXT    NOT NULL,
	to_url      TEXT    NOT NULL,
	status_code INTEGER NOT NULL,
	PRIMARY KEY (url_id, hop)
) WITHOUT ROWID;
CREATE INDEX redirect_hops_status ON redirect_hops(status_code);
CREATE INDEX redirect_hops_to ON redirect_hops(to_url);
CREATE INDEX redirect_hops_from ON redirect_hops(from_url);
CREATE INDEX redirect_hops_hop ON redirect_hops(hop);

CREATE TABLE images (
	id         INTEGER PRIMARY KEY,
	url_id     INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	src_id     INTEGER REFERENCES urls(id),
	src        TEXT    NOT NULL,
	source     TEXT    NOT NULL CHECK (source IN ('raw', 'rendered')),
	alt        TEXT,
	has_alt    INTEGER NOT NULL,
	alt_length INTEGER,
	width      INTEGER,
	height     INTEGER,
	in_link    INTEGER NOT NULL DEFAULT 0,
	loading    TEXT,
	ordinal    INTEGER NOT NULL
);
CREATE INDEX images_url ON images(url_id, ordinal);
CREATE INDEX images_src_id ON images(src_id);
CREATE INDEX images_src ON images(src);
CREATE INDEX images_alt ON images(alt);
CREATE INDEX images_has_alt ON images(has_alt);
CREATE INDEX images_alt_length ON images(alt_length);
CREATE INDEX images_width ON images(width);
CREATE INDEX images_height ON images(height);
CREATE INDEX images_in_link ON images(in_link);
CREATE INDEX images_source ON images(source);

CREATE TABLE hreflang (
	id         INTEGER PRIMARY KEY,
	url_id     INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	source     TEXT    NOT NULL CHECK (source IN ('raw', 'rendered', 'header', 'sitemap')),
	lang       TEXT    NOT NULL,
	href       TEXT    NOT NULL,
	target_id  INTEGER REFERENCES urls(id),
	lang_valid INTEGER NOT NULL,
	has_return INTEGER
);
CREATE INDEX hreflang_url ON hreflang(url_id);
CREATE INDEX hreflang_target ON hreflang(target_id);
CREATE INDEX hreflang_lang ON hreflang(lang);
CREATE INDEX hreflang_href ON hreflang(href);
CREATE INDEX hreflang_lang_valid ON hreflang(lang_valid);
CREATE INDEX hreflang_has_return ON hreflang(has_return);
CREATE INDEX hreflang_source ON hreflang(source);

CREATE TABLE structured_data (
	id          INTEGER PRIMARY KEY,
	url_id      INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	source      TEXT    NOT NULL CHECK (source IN ('raw', 'rendered')),
	format      TEXT    NOT NULL CHECK (format IN ('json-ld', 'microdata', 'rdfa')),
	types       TEXT,
	parse_ok    INTEGER NOT NULL,
	parse_error TEXT,
	raw         TEXT,
	ordinal     INTEGER NOT NULL
);
CREATE INDEX structured_data_url ON structured_data(url_id, ordinal);
CREATE INDEX structured_data_format ON structured_data(format);
CREATE INDEX structured_data_types ON structured_data(types);
CREATE INDEX structured_data_parse_ok ON structured_data(parse_ok);
CREATE INDEX structured_data_parse_error ON structured_data(parse_error);
CREATE INDEX structured_data_source ON structured_data(source);

CREATE TABLE sitemaps (
	id          INTEGER PRIMARY KEY,
	url         TEXT    NOT NULL UNIQUE,
	kind        TEXT    NOT NULL DEFAULT 'unknown' CHECK (kind IN ('index', 'urlset', 'unknown')),
	parent_id   INTEGER REFERENCES sitemaps(id),
	status_code INTEGER,
	error       TEXT,
	entries     INTEGER NOT NULL DEFAULT 0,
	fetched_at  INTEGER
);

CREATE TABLE sitemap_entries (
	id         INTEGER PRIMARY KEY,
	sitemap_id INTEGER NOT NULL REFERENCES sitemaps(id) ON DELETE CASCADE,
	loc        TEXT    NOT NULL,
	url_id     INTEGER REFERENCES urls(id),
	lastmod    TEXT,
	changefreq TEXT,
	priority   REAL
);
CREATE INDEX sitemap_entries_sitemap ON sitemap_entries(sitemap_id);
CREATE INDEX sitemap_entries_url ON sitemap_entries(url_id);
CREATE INDEX sitemap_entries_loc ON sitemap_entries(loc);
CREATE INDEX sitemap_entries_lastmod ON sitemap_entries(lastmod);
CREATE INDEX sitemap_entries_changefreq ON sitemap_entries(changefreq);
CREATE INDEX sitemap_entries_priority ON sitemap_entries(priority);

CREATE TABLE bodies (
	id       INTEGER PRIMARY KEY,
	url_id   INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	kind     TEXT    NOT NULL CHECK (kind IN ('raw_html', 'rendered_html', 'markdown', 'served_markdown')),
	encoding TEXT    NOT NULL DEFAULT 'zstd' CHECK (encoding IN ('zstd', 'identity')),
	size     INTEGER NOT NULL,
	data     BLOB    NOT NULL
);
CREATE UNIQUE INDEX bodies_url_kind ON bodies(url_id, kind);

CREATE TABLE extractions (
	url_id         INTEGER PRIMARY KEY REFERENCES urls(id) ON DELETE CASCADE,
	method         TEXT    NOT NULL,
	version        TEXT    NOT NULL,
	low_confidence INTEGER NOT NULL DEFAULT 0,
	warnings       TEXT
);

CREATE TABLE render_diag (
	url_id           INTEGER PRIMARY KEY REFERENCES urls(id) ON DELETE CASCADE,
	status           TEXT    NOT NULL CHECK (status IN ('ok', 'failed', 'timeout')),
	error            TEXT,
	final_url        TEXT,
	started_at       INTEGER,
	load_ms          INTEGER,
	total_ms         INTEGER,
	console_errors   INTEGER NOT NULL DEFAULT 0,
	failed_requests  INTEGER NOT NULL DEFAULT 0,
	blocked_requests INTEGER NOT NULL DEFAULT 0,
	console          TEXT,
	requests         TEXT,
	ax_tree          BLOB
);
CREATE INDEX render_diag_status ON render_diag(status);
CREATE INDEX render_diag_error ON render_diag(error);
CREATE INDEX render_diag_load_ms ON render_diag(load_ms);
CREATE INDEX render_diag_total_ms ON render_diag(total_ms);
CREATE INDEX render_diag_console_errors ON render_diag(console_errors);
CREATE INDEX render_diag_failed_requests ON render_diag(failed_requests);
CREATE INDEX render_diag_blocked_requests ON render_diag(blocked_requests);

CREATE TABLE duplicate_groups (
	id         INTEGER PRIMARY KEY,
	kind       TEXT    NOT NULL CHECK (kind IN ('title', 'description', 'h1', 'content', 'near_content')),
	value_hash TEXT    NOT NULL,
	value      TEXT,
	size       INTEGER NOT NULL
);
CREATE UNIQUE INDEX duplicate_groups_kind_hash ON duplicate_groups(kind, value_hash);
CREATE INDEX duplicate_groups_size ON duplicate_groups(size);
CREATE INDEX duplicate_groups_value ON duplicate_groups(value);

CREATE TABLE duplicate_members (
	group_id INTEGER NOT NULL REFERENCES duplicate_groups(id) ON DELETE CASCADE,
	url_id   INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	PRIMARY KEY (group_id, url_id)
) WITHOUT ROWID;
CREATE INDEX duplicate_members_url ON duplicate_members(url_id);

CREATE TABLE findings (
	id             INTEGER PRIMARY KEY,
	rule_id        TEXT    NOT NULL,
	category       TEXT    NOT NULL,
	severity       TEXT    NOT NULL CHECK (severity IN ('error', 'warning', 'notice')),
	kind           TEXT    NOT NULL CHECK (kind IN ('deterministic', 'inferred')),
	observed       TEXT    NOT NULL,
	evidence       TEXT    NOT NULL DEFAULT '[]',
	rule_threshold TEXT,
	rationale      TEXT    NOT NULL DEFAULT '[]',
	why            TEXT    NOT NULL,
	fix            TEXT    NOT NULL,
	validate       TEXT    NOT NULL,
	confidence     REAL,
	url_count      INTEGER NOT NULL DEFAULT 0,
	created_at     INTEGER NOT NULL,
	CHECK ((kind = 'inferred') = (confidence IS NOT NULL))
);
CREATE INDEX findings_rule ON findings(rule_id);
CREATE INDEX findings_category ON findings(category);
CREATE INDEX findings_severity ON findings(severity);
CREATE INDEX findings_kind ON findings(kind);
CREATE INDEX findings_url_count ON findings(url_count);
CREATE INDEX findings_confidence ON findings(confidence);

CREATE TABLE finding_urls (
	finding_id INTEGER NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
	url_id     INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	source     TEXT,
	evidence   TEXT,
	PRIMARY KEY (finding_id, url_id)
) WITHOUT ROWID;
CREATE INDEX finding_urls_url ON finding_urls(url_id);
CREATE INDEX finding_urls_source ON finding_urls(source);
`

// schemaV2 adds what Phase 2 stores: the raw-versus-rendered field diff,
// redirect and canonical chains, sitemap hreflang alternates, the
// analysis flags on urls (rendered inlinks, linked only after
// JavaScript, orphan), the SimHash of each page's text and extra render
// diagnostics (viewport, browser version, screenshot).
const schemaV2 = `
ALTER TABLE urls ADD COLUMN rendered_inlinks INTEGER NOT NULL DEFAULT 0;
ALTER TABLE urls ADD COLUMN linked_only_after_js INTEGER NOT NULL DEFAULT 0;
ALTER TABLE urls ADD COLUMN orphan INTEGER NOT NULL DEFAULT 0;
CREATE INDEX urls_rendered_inlinks ON urls(rendered_inlinks);
CREATE INDEX urls_linked_only_after_js ON urls(linked_only_after_js);
CREATE INDEX urls_orphan ON urls(orphan);

ALTER TABLE page_fields ADD COLUMN simhash INTEGER;

ALTER TABLE render_diag ADD COLUMN viewport TEXT;
ALTER TABLE render_diag ADD COLUMN browser_version TEXT;
ALTER TABLE render_diag ADD COLUMN screenshot BLOB;
CREATE INDEX render_diag_final_url ON render_diag(final_url);

CREATE TABLE render_diff (
	url_id        INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	field         TEXT    NOT NULL CHECK (field IN ('title', 'description', 'canonical', 'meta_robots', 'h1', 'links', 'word_count')),
	raw           TEXT,
	rendered      TEXT,
	changed       INTEGER NOT NULL,
	only_rendered INTEGER NOT NULL DEFAULT 0,
	detail        TEXT,
	PRIMARY KEY (url_id, field)
) WITHOUT ROWID;
CREATE INDEX render_diff_field ON render_diff(field);
CREATE INDEX render_diff_changed ON render_diff(changed);
CREATE INDEX render_diff_only_rendered ON render_diff(only_rendered);
CREATE INDEX render_diff_raw ON render_diff(raw);
CREATE INDEX render_diff_rendered ON render_diff(rendered);

CREATE TABLE chains (
	id           INTEGER PRIMARY KEY,
	kind         TEXT    NOT NULL CHECK (kind IN ('redirect', 'canonical')),
	url_id       INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	length       INTEGER NOT NULL,
	final_url    TEXT,
	final_url_id INTEGER REFERENCES urls(id),
	final_status INTEGER,
	is_loop      INTEGER NOT NULL DEFAULT 0,
	path         TEXT    NOT NULL
);
CREATE INDEX chains_kind ON chains(kind);
CREATE INDEX chains_url ON chains(url_id);
CREATE INDEX chains_length ON chains(length);
CREATE INDEX chains_final_url ON chains(final_url);
CREATE INDEX chains_final_status ON chains(final_status);
CREATE INDEX chains_is_loop ON chains(is_loop);

CREATE TABLE sitemap_alternates (
	id       INTEGER PRIMARY KEY,
	entry_id INTEGER NOT NULL REFERENCES sitemap_entries(id) ON DELETE CASCADE,
	lang     TEXT    NOT NULL,
	href     TEXT    NOT NULL
);
CREATE INDEX sitemap_alternates_entry ON sitemap_alternates(entry_id);
`

// schemaV3 adds what the rules need (Phase 2, findings): every distinct
// canonical target of a page (HTML head and HTTP header, normalised, as
// a JSON array) so a re-run can see conflicting canonicals; the rule
// title on findings, used to word a finding that names several URLs; a
// severity rank to sort by (error 3, warning 2, notice 1); and one
// deterministic finding per rule.
const schemaV3 = `
ALTER TABLE page_fields ADD COLUMN canonicals TEXT;

ALTER TABLE findings ADD COLUMN title TEXT;
ALTER TABLE findings ADD COLUMN severity_rank INTEGER
	GENERATED ALWAYS AS (CASE severity WHEN 'error' THEN 3 WHEN 'warning' THEN 2 WHEN 'notice' THEN 1 ELSE 0 END) VIRTUAL;
CREATE UNIQUE INDEX findings_rule_deterministic ON findings(rule_id) WHERE kind = 'deterministic';
CREATE INDEX findings_severity_rank ON findings(severity_rank);
CREATE INDEX findings_title ON findings(title);
`

// schemaV4 adds what Phase 3 stores for the agent-native checks (handoff
// section 9): per-page facts (token estimates, where the main content
// starts, usage-preference response headers, accessibility-tree check
// results), the Markdown negotiation probe and parity result, the
// source and size of each Markdown extraction, and the robots.txt and
// llms.txt files of the crawled origins, so the AI access audit can be
// computed again from the crawl file alone.
const schemaV4 = `
ALTER TABLE extractions ADD COLUMN source TEXT;
ALTER TABLE extractions ADD COLUMN words INTEGER;

CREATE TABLE agent_pages (
	url_id               INTEGER PRIMARY KEY REFERENCES urls(id) ON DELETE CASCADE,
	tokens_raw_html      INTEGER,
	tokens_raw_text      INTEGER,
	tokens_rendered_text INTEGER,
	tokens_markdown      INTEGER,
	main_start_bytes     INTEGER,
	main_start_tokens    INTEGER,
	main_start_ratio     REAL,
	content_usage        TEXT,
	content_signal       TEXT,
	vary                 TEXT,
	link_markdown        TEXT,
	ax_checked           INTEGER NOT NULL DEFAULT 0,
	ax_unnamed           INTEGER,
	ax_unlabelled        INTEGER,
	ax_click             INTEGER,
	ax_issues            TEXT
);

CREATE TABLE markdown_probes (
	url_id           INTEGER PRIMARY KEY REFERENCES urls(id) ON DELETE CASCADE,
	status_code      INTEGER,
	content_type     TEXT,
	is_markdown      INTEGER NOT NULL DEFAULT 0,
	vary_accept      INTEGER NOT NULL DEFAULT 0,
	token_header     TEXT,
	alternate_url    TEXT,
	alternate_status INTEGER,
	alternate_type   TEXT,
	twin_url         TEXT,
	twin_status      INTEGER,
	twin_type        TEXT,
	served_from      TEXT CHECK (served_from IN ('negotiated', 'alternate', 'twin')),
	served_bytes     INTEGER,
	parity_coverage  REAL,
	parity_missing   TEXT,
	parity_note      TEXT,
	error            TEXT
);

CREATE TABLE robots_files (
	id           INTEGER PRIMARY KEY,
	origin       TEXT    NOT NULL UNIQUE,
	url          TEXT    NOT NULL,
	status_code  INTEGER,
	availability TEXT    NOT NULL CHECK (availability IN ('available', 'unavailable', 'unreachable')),
	body         TEXT,
	error        TEXT,
	fetched_at   INTEGER NOT NULL
);

CREATE TABLE llms_txt (
	id           INTEGER PRIMARY KEY,
	origin       TEXT    NOT NULL UNIQUE,
	url          TEXT    NOT NULL,
	status_code  INTEGER,
	content_type TEXT,
	body         TEXT,
	error        TEXT,
	fetched_at   INTEGER NOT NULL
);

CREATE TABLE llms_links (
	id       INTEGER PRIMARY KEY,
	llms_id  INTEGER NOT NULL REFERENCES llms_txt(id) ON DELETE CASCADE,
	ordinal  INTEGER NOT NULL,
	section  TEXT,
	title    TEXT,
	url      TEXT    NOT NULL,
	url_hash INTEGER,
	optional INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX llms_links_llms ON llms_links(llms_id, ordinal);
CREATE INDEX llms_links_hash ON llms_links(url_hash);
`

// schemaV5 (Phase 4) keeps, for each raw page fetched over https, the
// subresources it loads over plain http (a JSON array of objects with
// url, element and blockable, at most MaxInsecureSubresources), so the
// mixed-content rule reads the same facts inline and on a re-run. The
// column is "[]" for an https page with none and NULL for http pages and
// for pages stored before this schema, which the report counts as not
// assessed.
const schemaV5 = `
ALTER TABLE page_fields ADD COLUMN insecure_subresources TEXT;
`

// schemaV6 (Phase 4b) stores the optional inferred assessments (handoff
// section 10, PRD F8): one row per run in llm_runs (provider, model,
// prompt version, times, limits, token use, status, and whether its
// findings are the stored ones), one row per page sent in llm_inputs
// (what was sent, how many characters, whether it was cut, the SHA-256
// of the exact request, when, and the outcome), and the provenance of
// each inferred finding (a JSON object naming the provider, model,
// prompt version, input hash and time). llm_runs and llm_inputs are an
// append-only send log: every run that sent anything is kept, so the
// report can state all page content that went to which provider.
// Inferred findings live in findings with kind 'inferred' and a
// confidence, beside and never mixed with the deterministic ones.
const schemaV6 = `
CREATE TABLE llm_runs (
	id             INTEGER PRIMARY KEY,
	provider       TEXT    NOT NULL,
	model          TEXT    NOT NULL,
	prompt_version TEXT    NOT NULL,
	started_at     INTEGER NOT NULL,
	ended_at       INTEGER NOT NULL,
	settings       TEXT    NOT NULL DEFAULT '{}',
	input_tokens   INTEGER NOT NULL DEFAULT 0,
	output_tokens  INTEGER NOT NULL DEFAULT 0,
	status         TEXT    NOT NULL DEFAULT 'complete' CHECK (status IN ('complete', 'interrupted', 'failed')),
	findings_kept  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE llm_inputs (
	run_id     INTEGER NOT NULL REFERENCES llm_runs(id) ON DELETE CASCADE,
	url_id     INTEGER NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
	what       TEXT    NOT NULL,
	chars      INTEGER NOT NULL,
	truncated  INTEGER NOT NULL,
	input_hash TEXT    NOT NULL,
	sent_at    INTEGER NOT NULL,
	model      TEXT,
	outcome    TEXT    NOT NULL,
	PRIMARY KEY (run_id, url_id)
);

ALTER TABLE findings ADD COLUMN provenance TEXT;
`

// schemaV7 (v0.2.0) stores two facts the v0.2.0 rules read that earlier
// files dropped. page_fields.body_canonicals is a JSON array of the
// rel=canonical links found in <body>, which search engines ignore: "[]"
// for a raw page with none, NULL for pages stored before this schema,
// which the rule treats as not assessed. sitemaps.truncated names the
// limit that cut a sitemap file short when it was read, "entries" (more
// than 50,000) or "bytes" (more than 50 MB) for the protocol's limits and
// "fetch_limit" for the crawl's response size limit, and is the empty
// string for a file read whole; NULL for files stored before this schema.
const schemaV7 = `
ALTER TABLE page_fields ADD COLUMN body_canonicals TEXT;
ALTER TABLE sitemaps ADD COLUMN truncated TEXT;
`
