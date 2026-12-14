// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// harness is a server over an in-memory transport and a client session.
type harness struct {
	srv  *Server
	svc  *service.Local
	cs   *sdk.ClientSession
	done chan error
}

func newHarness(t *testing.T, policy config.NetworkPolicy, opts Options) *harness {
	t.Helper()
	if opts.DataDir == "" {
		opts.DataDir = t.TempDir()
	}
	opts.Version = "test"
	svc := service.New(service.Options{DataDir: opts.DataDir, ProfileDir: t.TempDir(), Defaults: func() config.CrawlConfig {
		c := config.MCPDefaults()
		c.Network = policy
		return c
	}})
	srv, err := New(svc, opts)
	require.NoError(t, err)
	st, ct := sdk.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.MCP().Connect(ctx, st, nil)
	require.NoError(t, err)
	h := &harness{srv: srv, svc: svc, done: make(chan error, 1)}
	go func() {
		err := ss.Wait()
		h.done <- errorsJoin(err, srv.Shutdown(ctx))
	}()
	client := sdk.NewClient(&sdk.Implementation{Name: "test-agent", Version: "0"}, nil)
	h.cs, err = client.Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { h.close(t) })
	return h
}

func errorsJoin(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// close ends the client session, which ends the server's, and waits for
// the shutdown.
func (h *harness) close(t *testing.T) {
	t.Helper()
	if h.cs == nil {
		return
	}
	_ = h.cs.Close()
	h.cs = nil
	select {
	case err := <-h.done:
		if err != nil {
			t.Logf("session ended: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the server did not shut down")
	}
}

// call calls a tool and returns its JSON answer, or the error text.
func (h *harness) call(t *testing.T, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := h.cs.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, "a tool problem is a tool error, never a protocol error")
	require.Len(t, res.Content, 1)
	text := jText(res.Content[0])
	if res.IsError {
		return nil, text
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &out), text)
	return out, ""
}

// ok calls a tool that must succeed.
func (h *harness) ok(t *testing.T, name string, args map[string]any) map[string]any {
	t.Helper()
	out, errText := h.call(t, name, args)
	require.Empty(t, errText, "%s %v", name, args)
	return out
}

// fails calls a tool that must fail with a tool error containing want.
func (h *harness) fails(t *testing.T, name string, args map[string]any, want string) {
	t.Helper()
	out, errText := h.call(t, name, args)
	require.NotEmpty(t, errText, "%s %v must fail, got %v", name, args, out)
	assert.Contains(t, errText, want)
}

func fixture(t *testing.T) *fixturesite.Site {
	return fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, HangDelay: 200 * time.Millisecond,
		OversizeBytes: 300 << 10, GeneratedPages: 10})
}

// waitComplete polls crawl_status as an agent would.
func (h *harness) waitComplete(t *testing.T, id string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		st := h.ok(t, "crawl_status", map[string]any{"crawl_id": id})
		if st["state"] == "complete" {
			return st
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the crawl did not complete")
	return nil
}

func (h *harness) startFixtureCrawl(t *testing.T, site *fixturesite.Site, extra map[string]any) string {
	t.Helper()
	args := map[string]any{"url": site.URL + "/", "max_depth": 2, "exclude": []string{"/ratelimit/"}}
	for k, v := range extra {
		args[k] = v
	}
	out := h.ok(t, "crawl_start", args)
	id, _ := out["crawl_id"].(string)
	require.NotEmpty(t, id)
	return id
}

func TestSixTools(t *testing.T) {
	h := newHarness(t, config.PolicyLocal, Options{})
	info := h.cs.InitializeResult()
	require.Equal(t, brand.Binary, info.ServerInfo.Name)
	require.Equal(t, "test", info.ServerInfo.Version)
	assert.NotEmpty(t, info.Instructions)
	res, err := h.cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
		assert.Greater(t, len(tl.Description), 200, "%s: descriptions are written for agents", tl.Name)
		schema, _ := json.Marshal(tl.InputSchema)
		assert.Contains(t, string(schema), `"type":"object"`, tl.Name)
		assert.Contains(t, string(schema), `"additionalProperties":false`, "%s refuses unknown arguments", tl.Name)
		for _, banned := range []string{"network_policy", "agents_file", "path", "proxy", "browser_path", "robots", "header"} {
			assert.NotContains(t, string(schema), `"`+banned+`"`, "%s must not take %s", tl.Name, banned)
		}
	}
	slices.Sort(names)
	assert.Equal(t, []string{"crawl_start", "crawl_status", "export_report", "get_findings", "get_page", "query"}, names)
}

// TestAgentWorkflow is the Phase 3 exit criterion over the in-memory
// transport: using only MCP, an agent starts a crawl of the fixture site,
// polls it, inspects a page in every representation, reads findings,
// queries views and exports results.
func TestAgentWorkflow(t *testing.T) {
	site := fixture(t)
	h := newHarness(t, config.PolicyLocal, Options{})
	id := h.startFixtureCrawl(t, site, nil)
	st := h.waitComplete(t, id)
	counters := jObj(st["counters"])
	assert.Positive(t, counters["done"])
	assert.Positive(t, counters["findings"])
	assert.InDelta(t, 1.0, jObj(st["progress"])["fraction"], 0.001)
	assert.EqualValues(t, 200, st["start_url_status"])

	list := h.ok(t, "crawl_status", nil)
	require.Len(t, list["crawls"], 1)
	assert.Equal(t, id, jObj(jArr(list["crawls"])[0])["crawl_id"])

	t.Run("get_page", func(t *testing.T) {
		page := site.URL + "/"
		for _, rep := range service.Representations() {
			out := h.ok(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": string(rep)})
			assert.Equal(t, string(rep), out["representation"])
			switch rep {
			case service.RepMetadata:
				rec := jObj(out["record"])
				assert.EqualValues(t, 200, rec["status_code"])
				assert.NotNil(t, rec["agent"], "the agent view is part of the record")
			case service.RepMarkdown, service.RepRaw:
				assert.NotEmpty(t, out["content"], rep)
			case service.RepLinks:
				assert.NotEmpty(t, out["links"])
			default:
				assert.Contains(t, out["unavailable"], "rendering was off", rep)
			}
		}
		in := h.ok(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": "links", "direction": "in", "limit": 1})
		assert.Len(t, in["links"], 1)
		// Raw HTML paged in small pieces joins into the whole document.
		whole := jStr(h.ok(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": "raw"})["content"])
		var b strings.Builder
		off := 0.0
		for i := 0; i < 1000; i++ {
			part := h.ok(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": "raw", "max_bytes": 1024, "offset": off})
			b.WriteString(jStr(part["content"]))
			next, more := part["next_offset"].(float64)
			if !more {
				break
			}
			require.Greater(t, next, off, "paging always moves forward")
			off = next
		}
		assert.Equal(t, whole, b.String())
		h.fails(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/never-crawled"}, "not found")
		h.fails(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": "screenshot"}, "")
		h.fails(t, "get_page", map[string]any{"crawl_id": id, "url": page, "representation": "raw", "limit": 5}, "links representation only")
	})

	t.Run("get_findings", func(t *testing.T) {
		all := h.ok(t, "get_findings", map[string]any{"crawl_id": id, "limit": 1000})
		fs := jArr(all["findings"])
		require.NotEmpty(t, fs)
		assert.Equal(t, "complete", all["crawl_state"])
		first := jObj(fs[0])
		for _, k := range []string{"rule", "why", "fix", "validate", "observed", "severity", "category"} {
			assert.Contains(t, first, k)
		}
		errs := h.ok(t, "get_findings", map[string]any{"crawl_id": id, "min_severity": "error"})
		for _, f := range jArr(errs["findings"]) {
			assert.Equal(t, "error", jObj(f)["severity"])
		}
		one := h.ok(t, "get_findings", map[string]any{"crawl_id": id, "rule_id": "CLIENT_ERROR_4XX"})
		require.Len(t, one["findings"], 1)
		fid := jObj(jArr(one["findings"])[0])["finding_id"]
		urls := h.ok(t, "get_findings", map[string]any{"crawl_id": id, "finding_id": fid, "limit": 2})
		assert.Len(t, urls["urls"], 2)
		assert.Equal(t, "CLIENT_ERROR_4XX", jObj(urls["finding"])["id"])
		byURL := h.ok(t, "get_findings", map[string]any{"crawl_id": id, "url": site.URL + "/status/404", "categories": []string{"response_links"}})
		assert.NotEmpty(t, byURL["findings"])
		h.fails(t, "get_findings", map[string]any{"crawl_id": id, "min_severity": "fatal"}, "")
		h.fails(t, "get_findings", map[string]any{"crawl_id": id, "finding_id": 999999}, "not found")
	})

	t.Run("query", func(t *testing.T) {
		res := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "urls", "fields": []string{"url", "status_code"},
			"filter": []map[string]any{{"field": "status_code", "op": "ge", "value": 500}}, "sort": []map[string]any{{"field": "url"}},
			"count_total": true})
		assert.Contains(t, mustJSON(t, res["rows"]), site.URL+"/status/500")
		assert.Positive(t, res["total"])
		desc := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "agent", "describe": true})
		assert.NotEmpty(t, desc["fields"])
		for _, view := range []string{"links", "images", "redirects", "duplicates", "hreflang", "structured_data", "sitemap",
			"findings", "finding_urls", "headings", "chains", "agent", "llms_links", "ai_access"} {
			out := h.ok(t, "query", map[string]any{"crawl_id": id, "view": view, "limit": 3})
			assert.Equal(t, view, out["view"])
		}
		md := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "agent", "fields": []string{"url"},
			"filter": []map[string]any{{"field": "negotiates_markdown", "op": "eq", "value": true}}})
		assert.Contains(t, mustJSON(t, md["rows"]), "/markdown/negotiated")
		ai := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "ai_access", "limit": 100})
		assert.Contains(t, mustJSON(t, ai["items"]), "ClaudeBot")
		assert.NotNil(t, ai["summary"])
		page := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "links", "limit": 2})
		assert.Len(t, page["rows"], 2)
		assert.EqualValues(t, 2, page["next_offset"])
		h.fails(t, "query", map[string]any{"crawl_id": id, "view": "urls", "fields": []string{"password"}}, "invalid request")
		h.fails(t, "query", map[string]any{"crawl_id": id, "view": "urls", "filter": []map[string]any{{"field": "url", "op": "regex", "value": "."}}}, "")
		h.fails(t, "query", map[string]any{"crawl_id": id, "view": "sqlite_master"}, "")
		h.fails(t, "query", map[string]any{"crawl_id": id, "view": "urls", "filter": []map[string]any{{"field": "url", "op": "eq", "value": "x' OR 1=1 --"}}, "limit": 5000}, "")
		h.fails(t, "query", map[string]any{"crawl_id": id, "view": "ai_access", "sort": []map[string]any{{"field": "token"}}}, "offset and limit")
	})

	t.Run("export_report", func(t *testing.T) {
		for _, c := range []struct{ format, name, want string }{
			{"csv", "urls", "urls.csv"}, {"ndjson", "links.ndjson", "links.ndjson"}, {"xlsx", "urls", "urls.xlsx"},
			{"markdown_corpus", "corpus", "corpus"}, {"page_records_ndjson", "pages", "pages.ndjson"},
			{"findings_markdown", "findings", "findings.md"},
			{"report_markdown", "audit", "audit.md"}, {"report_html", "audit", "audit.html"},
		} {
			args := map[string]any{"crawl_id": id, "format": c.format, "file_name": c.name}
			if c.format == "ndjson" {
				args["view"] = "links"
			}
			out := h.ok(t, "export_report", args)
			assert.Equal(t, c.want, out["file_name"])
			p := jStr(out["path"])
			assert.Equal(t, filepath.Join(h.srv.ExportDir(), c.want), p)
			fi, err := os.Stat(p)
			require.NoError(t, err)
			assert.True(t, fi.IsDir() || fi.Size() > 0)
			if strings.HasPrefix(c.format, "report_") {
				// The answer carries the score; the file holds the report.
				sc, ok := out["score"].(map[string]any)
				require.True(t, ok, c.format)
				assert.Equal(t, "approved", sc["rubric_status"])
				assert.Len(t, sc["categories"], 4)
				assert.NotNil(t, sc["score"])
				continue
			}
			assert.Positive(t, out["items"], c.format)
		}
		// A rubric file is operator-only: the tool refuses the argument.
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "report_html", "file_name": "r2", "rubric_file": "/tmp/x.json"}, "")
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "urls"}, "overwrite")
		h.ok(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "urls", "overwrite": true})
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "report_pdf", "file_name": "r"}, "")
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "findings_markdown", "file_name": "f", "view": "urls"}, "csv, ndjson and xlsx only")
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "u2", "fields": []string{"nope"}}, "invalid request")
	})
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

// TestPathsStayInside: no tool argument reaches a file outside the data
// or export directory, through traversal or symbolic links.
func TestPathsStayInside(t *testing.T) {
	site := fixture(t)
	h := newHarness(t, config.PolicyLocal, Options{})
	id := h.startFixtureCrawl(t, site, map[string]any{"max_depth": 0, "mode": "list"})
	h.waitComplete(t, id)
	outside := t.TempDir()

	for _, bad := range []string{"../" + id, "..", ".", "/etc/passwd", "a/b", "a\\b", ".hidden", "x..y", strings.Repeat("a", 300)} {
		h.fails(t, "crawl_status", map[string]any{"crawl_id": bad}, "")
		h.fails(t, "query", map[string]any{"crawl_id": bad, "view": "urls"}, "")
	}
	h.fails(t, "query", map[string]any{"crawl_id": "", "view": "urls"}, "")
	h.fails(t, "crawl_status", map[string]any{"crawl_id": "no-such-crawl"}, "not found")

	// A crawl file outside the data directory, linked into it, is refused.
	other := filepath.Join(outside, "secret"+brand.FileExt)
	require.NoError(t, os.WriteFile(other, []byte("x"), 0o600))
	require.NoError(t, os.Symlink(other, filepath.Join(h.srv.DataDir(), "linked"+brand.FileExt)))
	h.fails(t, "query", map[string]any{"crawl_id": "linked", "view": "urls"}, "symbolic links are refused")
	// A directory named like a crawl file is not a crawl.
	require.NoError(t, os.Mkdir(filepath.Join(h.srv.DataDir(), "dir"+brand.FileExt), 0o750))
	h.fails(t, "query", map[string]any{"crawl_id": "dir", "view": "urls"}, "not a regular file")

	for _, bad := range []string{"../escape.csv", "/tmp/x.csv", "sub/x.csv", "..", ".csv", "x\x00.csv", "C:\\x.csv"} {
		h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": bad}, "")
	}
	target := filepath.Join(outside, "victim.csv")
	require.NoError(t, os.WriteFile(target, []byte("keep"), 0o600))
	require.NoError(t, os.Symlink(target, filepath.Join(h.srv.ExportDir(), "link.csv")))
	h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "link.csv", "overwrite": true}, "symbolic link")
	require.NoError(t, os.Symlink(outside, filepath.Join(h.srv.ExportDir(), "corpus-link")))
	h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "markdown_corpus", "file_name": "corpus-link", "overwrite": true}, "symbolic link")
	b, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(b), "the file behind the link is untouched")
	entries, err := os.ReadDir(outside)
	require.NoError(t, err)
	assert.Len(t, entries, 2, "nothing was written outside the export directory")

	// Unknown arguments, such as an operator setting, are refused.
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "network_policy": "local"}, "")
	h.fails(t, "query", map[string]any{"crawl_id": id, "view": "ai_access", "agents_file": "/etc/passwd"}, "")
	h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "x", "path": "/tmp/x.csv"}, "")
}

// TestResponseCap: with a small cap every answer fits, says it was cut
// and tells the agent where to continue.
func TestResponseCap(t *testing.T) {
	site := fixture(t)
	const limit = MinMaxResponseBytes
	h := newHarness(t, config.PolicyLocal, Options{MaxResponseBytes: limit})
	id := h.startFixtureCrawl(t, site, nil)
	h.waitComplete(t, id)
	size := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res, err := h.cs.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
		require.NoError(t, err)
		require.False(t, res.IsError, "%v", res.Content)
		text := jText(res.Content[0])
		require.LessOrEqual(t, len(text), limit, "%s answer over the cap", name)
		var out map[string]any
		require.NoError(t, json.Unmarshal([]byte(text), &out))
		return out
	}
	q := size("query", map[string]any{"crawl_id": id, "view": "urls", "limit": 1000,
		"fields": []string{"url", "title", "meta_description", "h1", "canonical", "content_type"}})
	assert.Equal(t, true, q["truncated"])
	assert.Equal(t, true, q["has_more"])
	n := len(jArr(q["rows"]))
	assert.EqualValues(t, n, q["next_offset"])
	q2 := size("query", map[string]any{"crawl_id": id, "view": "urls", "limit": 1000, "offset": n,
		"fields": []string{"url", "title", "meta_description", "h1", "canonical", "content_type"}})
	assert.NotEmpty(t, q2["rows"], "the next window continues")
	f := size("get_findings", map[string]any{"crawl_id": id, "limit": 1000})
	assert.Equal(t, true, f["truncated"])
	p := size("get_page", map[string]any{"crawl_id": id, "url": site.URL + "/", "representation": "raw"})
	assert.Equal(t, true, p["truncated"])
	assert.Positive(t, p["next_offset"])
	size("get_page", map[string]any{"crawl_id": id, "url": site.URL + "/", "representation": "metadata"})
	size("query", map[string]any{"crawl_id": id, "view": "ai_access", "limit": 1000})
	size("get_page", map[string]any{"crawl_id": id, "url": site.URL + "/", "representation": "links", "limit": 1000})
	size("query", map[string]any{"crawl_id": id, "view": "finding_urls", "limit": 1000, "fields": []string{"url", "evidence"}})
}

// TestStrictPolicy: under the default strict preset the loopback fixture
// is refused, and no tool argument can switch the preset.
func TestStrictPolicy(t *testing.T) {
	site := fixture(t)
	h := newHarness(t, config.PolicyStrict, Options{})
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/"}, "strict network policy")
	h.fails(t, "crawl_start", map[string]any{"url": "http://localhost:1/"}, "strict network policy")
	h.fails(t, "crawl_start", map[string]any{"url": "http://169.254.169.254/latest/meta-data/"}, "strict network policy")
	h.fails(t, "crawl_start", map[string]any{"url": "http://public.test/", "mode": "list", "urls": []string{"http://10.1.2.3/"}}, "strict network policy")
	list := h.ok(t, "crawl_status", nil)
	assert.Empty(t, list["crawls"], "no crawl file is created")
}

// TestCrawlStartArguments checks the limits and the argument errors.
func TestCrawlStartArguments(t *testing.T) {
	site := fixture(t)
	h := newHarness(t, config.PolicyLocal, Options{MaxURLs: 20, MaxDepth: 3})
	h.fails(t, "crawl_start", map[string]any{}, "url")
	h.fails(t, "crawl_start", map[string]any{"url": "ftp://example.test/"}, "invalid request")
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "mode": "everything"}, "")
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "urls": []string{site.URL + "/about"}}, "list mode")
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "max_urls": -1}, "")
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "exclude": []string{"("}}, "invalid request")
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/", "user_agent": "GPTBot"}, "")

	out := h.ok(t, "crawl_start", map[string]any{"url": site.URL + "/", "max_urls": 0, "max_depth": 1000})
	assert.EqualValues(t, 20, out["max_urls"], "0 means the default")
	assert.EqualValues(t, 3, out["max_depth"], "lowered to the ceiling")
	assert.Contains(t, mustJSON(t, out["notes"]), "lowered")
	assert.Equal(t, "local", out["network_policy"])
	id := jStr(out["crawl_id"])
	// A second crawl of the same host in the same second gets its own file.
	out2 := h.ok(t, "crawl_start", map[string]any{"url": site.URL + "/", "max_urls": 5})
	assert.NotEqual(t, id, out2["crawl_id"])
	assert.EqualValues(t, 5, out2["max_urls"])
	// The running cap (2 by default).
	h.fails(t, "crawl_start", map[string]any{"url": site.URL + "/about"}, "crawls are running")
	h.waitComplete(t, id)
	internal := h.ok(t, "query", map[string]any{"crawl_id": id, "view": "urls", "count_total": true, "filter": []map[string]any{
		{"field": "is_internal", "op": "eq", "value": true}, {"field": "status_code", "op": "not_null"}}})
	assert.LessOrEqual(t, internal["total"], 20.0, "max_urls bounds the pages fetched")
	h.waitComplete(t, jStr(out2["crawl_id"]))
}

// TestStopAndShutdown: action stop ends a crawl, and closing the client
// shuts the server down with every crawl closed.
func TestStopAndShutdown(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 400, SlowDelay: 50 * time.Millisecond})
	h := newHarness(t, config.PolicyLocal, Options{})
	a := jStr(h.ok(t, "crawl_start", map[string]any{"url": site.URL + "/gen/0", "include": []string{"/gen/"}})["crawl_id"])
	stopped := h.ok(t, "crawl_status", map[string]any{"crawl_id": a, "action": "stop"})
	assert.NotEmpty(t, stopped["next"])
	st := h.waitComplete(t, a)
	assert.Less(t, jObj(st["counters"])["done"], 400.0, "the crawl stopped early")
	h.fails(t, "crawl_status", map[string]any{"action": "stop"}, "needs a crawl_id")
	h.fails(t, "crawl_status", map[string]any{"crawl_id": a, "action": "delete"}, "")

	b := jStr(h.ok(t, "crawl_start", map[string]any{"url": site.URL + "/gen/0", "include": []string{"/gen/"}})["crawl_id"])
	require.NotEmpty(t, b)
	h.close(t)
	list, err := h.svc.List(context.Background())
	require.NoError(t, err)
	assert.Empty(t, list, "every crawl is closed when the client goes away")
	// The interrupted crawl stays resumable from its file.
	id, err := h.svc.Open(context.Background(), filepath.Join(h.srv.DataDir(), b+brand.FileExt), service.OpenReadOnly)
	require.NoError(t, err)
	sb, err := h.svc.Status(context.Background(), id)
	require.NoError(t, err)
	assert.NotEqual(t, service.StateComplete, sb.State)
	require.NoError(t, h.svc.Close(context.Background(), id))
}

// TestReadsCLICrawls: a crawl file another process wrote into the data
// directory can be read by its ID, also by many calls at once.
func TestReadsCLICrawls(t *testing.T) {
	site := fixture(t)
	dir := t.TempDir()
	cli := service.New(service.Options{DataDir: dir, ProfileDir: t.TempDir()})
	c := config.Default()
	c.StartURL = site.URL + "/"
	c.Limits.MaxDepth = 1
	id, err := cli.Start(t.Context(), service.StartRequest{Config: c, Path: filepath.Join(dir, "from-cli"+brand.FileExt)})
	require.NoError(t, err)

	h := newHarness(t, config.PolicyStrict, Options{DataDir: dir})
	// While the other process still has the file open read-write (and
	// may still be crawling), the server reads it read-only.
	live := h.ok(t, "query", map[string]any{"crawl_id": "from-cli", "view": "urls", "limit": 1, "fields": []string{"url"}})
	assert.NotNil(t, live["rows"])
	require.NoError(t, cli.Wait(t.Context(), id))
	require.NoError(t, cli.Close(t.Context(), id))

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := h.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "query",
				Arguments: map[string]any{"crawl_id": "from-cli", "view": "urls", "limit": 1}})
			assert.NoError(t, err)
			assert.False(t, res.IsError, "%v", res.Content)
		}()
	}
	wg.Wait()
	st := h.ok(t, "crawl_status", map[string]any{"crawl_id": "from-cli"})
	assert.Equal(t, "complete", st["state"])
	assert.Equal(t, true, st["read_only"])
	h.fails(t, "crawl_status", map[string]any{"crawl_id": "from-cli", "action": "stop"}, "not allowed now")
	raw := h.ok(t, "get_page", map[string]any{"crawl_id": "from-cli", "url": site.URL + "/", "representation": "raw"})
	assert.Contains(t, raw["unavailable"], "raw HTML was not stored", "the CLI keeps raw HTML only when asked")
}

// TestReviewFixes covers the second look at the server: names made from
// long hosts, the running cap under concurrent calls, export names that
// could clash with crawl files or Windows devices, and answers and errors
// that echo long arguments.
func TestReviewFixes(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 300, SlowDelay: 50 * time.Millisecond})
	h := newHarness(t, config.PolicyLocal, Options{MaxRunning: 1, MaxResponseBytes: MinMaxResponseBytes})

	t.Run("long host names give valid crawl IDs", func(t *testing.T) {
		cfg := config.MCPDefaults()
		cfg.StartURL = "http://" + strings.Repeat("a", 60) + "." + strings.Repeat("b", 60) + "." + strings.Repeat("c", 30) + ".test:8080/"
		p, err := h.srv.newCrawlPath(cfg)
		require.NoError(t, err)
		id := strings.TrimSuffix(filepath.Base(p), brand.FileExt)
		require.NoError(t, checkName("crawl_id", id), id)
		assert.True(t, strings.HasPrefix(id, "aaaa"))
	})

	t.Run("the running cap holds under concurrent calls", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		var started []string
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := h.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "crawl_start",
					Arguments: map[string]any{"url": site.URL + "/gen/0", "include": []string{"/gen/"}}})
				if assert.NoError(t, err) && !res.IsError {
					var out map[string]any
					assert.NoError(t, json.Unmarshal([]byte(jText(res.Content[0])), &out))
					mu.Lock()
					started = append(started, jStr(out["crawl_id"]))
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		require.Len(t, started, 1, "MaxRunning 1 admits one crawl")
		h.ok(t, "crawl_status", map[string]any{"crawl_id": started[0], "action": "stop"})
		h.waitComplete(t, started[0])
	})

	t.Run("export names", func(t *testing.T) {
		list := h.ok(t, "crawl_status", nil)
		id := jStr(jObj(jArr(list["crawls"])[0])["crawl_id"])
		for _, bad := range []string{id + brand.FileExt, "x" + brand.FileExt + "-wal", "x.lock", "NUL.csv", "con", "COM1.txt", "report."} {
			h.fails(t, "export_report", map[string]any{"crawl_id": id, "format": "markdown_corpus", "file_name": bad, "overwrite": true}, "")
		}
		out := h.ok(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "data.v1"})
		assert.Equal(t, "data.v1.csv", out["file_name"])
		out = h.ok(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "upper.CSV"})
		assert.Equal(t, "upper.CSV", out["file_name"])
	})

	t.Run("long arguments never make a long answer", func(t *testing.T) {
		huge := strings.Repeat("x", 200<<10)
		for _, c := range []struct {
			tool string
			args map[string]any
		}{
			{"crawl_status", map[string]any{"crawl_id": huge}},
			{"query", map[string]any{"crawl_id": "a", "view": "urls", "fields": []string{huge}}},
			{"crawl_start", map[string]any{"url": "http://" + huge + ".test/"}},
			{"get_page", map[string]any{"crawl_id": "a", "url": huge}},
		} {
			res, err := h.cs.CallTool(t.Context(), &sdk.CallToolParams{Name: c.tool, Arguments: c.args})
			require.NoError(t, err)
			require.True(t, res.IsError, c.tool)
			assert.LessOrEqual(t, len(jText(res.Content[0])), MinMaxResponseBytes, c.tool)
		}
		_, errText := h.call(t, "crawl_status", map[string]any{"crawl_id": "../x"})
		assert.NotContains(t, errText, "invalid request: invalid request")
	})

	t.Run("an unknown tool is a protocol error and the server keeps running", func(t *testing.T) {
		_, err := h.cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "delete_site"})
		require.Error(t, err)
		h.ok(t, "crawl_status", nil)
	})

	t.Run("crawl IDs that look like Windows device names stay readable", func(t *testing.T) {
		local := service.New(service.Options{DataDir: h.srv.DataDir(), ProfileDir: t.TempDir()})
		c := config.Default()
		c.StartURL = site.URL + "/gen/1"
		c.Limits.MaxDepth = 0
		id, err := local.Start(t.Context(), service.StartRequest{Config: c, Path: filepath.Join(h.srv.DataDir(), "con.example.com-1"+brand.FileExt)})
		require.NoError(t, err)
		require.NoError(t, local.Wait(t.Context(), id))
		require.NoError(t, local.Close(t.Context(), id))
		h.ok(t, "query", map[string]any{"crawl_id": "con.example.com-1", "view": "urls"})
		assert.Contains(t, mustJSON(t, h.ok(t, "crawl_status", nil)["crawls"]), "con.example.com-1")
	})

	t.Run("describe fits the smallest cap", func(t *testing.T) {
		list := h.ok(t, "crawl_status", nil)
		id := jStr(jObj(jArr(list["crawls"])[0])["crawl_id"])
		for _, view := range []string{"urls", "agent"} {
			d := h.ok(t, "query", map[string]any{"crawl_id": id, "view": view, "describe": true})
			assert.NotEmpty(t, d["fields"])
		}
	})
}

// upgradeSvc makes the first read-only open report a file from an older
// build, as the store does before a migration.
type upgradeSvc struct {
	*service.Local
	mu    sync.Mutex
	modes []service.OpenMode
}

func (u *upgradeSvc) Open(ctx context.Context, path string, mode service.OpenMode) (service.CrawlID, error) {
	u.mu.Lock()
	first := len(u.modes) == 0
	u.modes = append(u.modes, mode)
	u.mu.Unlock()
	if first && mode == service.OpenReadOnly {
		return "", fmt.Errorf("open %s: %w", path, service.ErrNeedsUpgrade)
	}
	return u.Local.Open(ctx, path, mode)
}

// TestOpenMigratesOlderFiles: a file that needs a migration is opened
// read-write once and then read read-only, so no write lock is kept.
func TestOpenMigratesOlderFiles(t *testing.T) {
	site := fixture(t)
	dir := t.TempDir()
	local := service.New(service.Options{DataDir: dir, ProfileDir: t.TempDir()})
	c := config.Default()
	c.StartURL = site.URL + "/about"
	c.Limits.MaxDepth = 0
	id, err := local.Start(t.Context(), service.StartRequest{Config: c, Path: filepath.Join(dir, "old"+brand.FileExt)})
	require.NoError(t, err)
	require.NoError(t, local.Wait(t.Context(), id))
	require.NoError(t, local.Close(t.Context(), id))

	svc := &upgradeSvc{Local: local}
	srv, err := New(svc, Options{DataDir: dir})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	cid, err := srv.open(t.Context(), "old")
	require.NoError(t, err)
	assert.Equal(t, []service.OpenMode{service.OpenReadOnly, service.OpenReadWrite, service.OpenReadOnly}, svc.modes)
	st, err := svc.Status(t.Context(), cid)
	require.NoError(t, err)
	assert.True(t, st.ReadOnly, "the migrated file is kept open read-only")
}

func TestNewValidatesOptions(t *testing.T) {
	svc := service.New(service.Options{Defaults: config.MCPDefaults})
	_, err := New(svc, Options{})
	require.Error(t, err)
	_, err = New(svc, Options{DataDir: t.TempDir(), MaxResponseBytes: 100})
	require.Error(t, err)
	_, err = New(nil, Options{DataDir: t.TempDir()})
	require.Error(t, err)
	same := t.TempDir()
	_, err = New(svc, Options{DataDir: same, ExportDir: same})
	require.Error(t, err, "exports must not land among crawl files")
	_, err = New(svc, Options{DataDir: filepath.Join(same, "crawls"), ExportDir: same})
	require.Error(t, err, "a corpus export must not be able to replace the data directory")
	s, err := New(svc, Options{DataDir: t.TempDir(), ExportDir: t.TempDir()})
	require.NoError(t, err)
	assert.DirExists(t, s.ExportDir())
}

// JSON helpers: the answers decode into maps, slices, strings and
// float64s; a wrong shape fails the assertion that uses the zero value.
func jObj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func jArr(v any) []any          { a, _ := v.([]any); return a }
func jStr(v any) string         { s, _ := v.(string); return s }
func jText(c sdk.Content) string {
	tc, _ := c.(*sdk.TextContent)
	if tc == nil {
		return ""
	}
	return tc.Text
}
