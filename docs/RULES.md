# Rules

Generated from internal/rules/catalogue.go by `go test ./internal/rules -run TestRulesDoc -update`. Do not edit by hand.

Every rule links to the documentation or standard it is based on. Thresholds are configurable defaults, not facts.

## on_page

### TITLE_MISSING

Page has no title or an empty title.

- Severity: warning
- Kind: deterministic
- Scope: page
- Why: Google recommends that every page has a title in the &lt;title&gt; element; it is a main source of the title link shown in search results.
- Fix: Add one &lt;title&gt; element in &lt;head&gt; with a concise, descriptive title for this page.
- Validate: Re-crawl: the page has a non-empty &lt;title&gt; in the raw HTML.
- Rationale: [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)
