// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// mcpClient is an external agent: the real binary run as "mcp" over
// stdio with the SDK's client.
type mcpClient struct {
	cs  *sdk.ClientSession
	cmd *exec.Cmd
}

func startMCP(t *testing.T, bin string, env []string, args ...string) *mcpClient {
	t.Helper()
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), bin, append([]string{"mcp"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	client := sdk.NewClient(&sdk.Implementation{Name: "external-agent", Version: "0"}, nil)
	cs, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: cmd}, nil)
	require.NoError(t, err)
	c := &mcpClient{cs: cs, cmd: cmd}
	t.Cleanup(func() { c.close(t) })
	return c
}

// close closes stdin and waits for the server process to exit.
func (c *mcpClient) close(t *testing.T) {
	t.Helper()
	if c.cs == nil {
		return
	}
	_ = c.cs.Close()
	c.cs = nil
	require.NotNil(t, c.cmd.ProcessState, "the server exited when its stdin closed")
}

func (c *mcpClient) call(t *testing.T, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := c.cs.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	text := jText(res.Content[0])
	if res.IsError {
		return nil, text
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &out), text)
	return out, ""
}

func (c *mcpClient) ok(t *testing.T, name string, args map[string]any) map[string]any {
	t.Helper()
	out, errText := c.call(t, name, args)
	require.Empty(t, errText, "%s %v", name, args)
	return out
}

func (c *mcpClient) waitComplete(t *testing.T, id string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		st := c.ok(t, "crawl_status", map[string]any{"crawl_id": id})
		if st["state"] == "complete" {
			return st
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("the crawl did not complete")
	return nil
}

// TestMCPOverStdio is the Phase 3 exit criterion against the real binary:
// an external agent using only MCP starts a crawl of the fixture site,
// polls it, inspects a page in every representation, retrieves findings,
// queries views and exports results.
func TestMCPOverStdio(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := buildBinary(t, t.TempDir(), "github.com/PeakFocal/peakfocal-crawler/cmd/peakfocal", "peakfocal")
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, HangDelay: 200 * time.Millisecond,
		OversizeBytes: 300 << 10, GeneratedPages: 10})
	data := t.TempDir()
	c := startMCP(t, bin, nil, "--data-dir", data, "--network-policy", "local", "--max-response-bytes", "32768")

	tools, err := c.cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	assert.Len(t, tools.Tools, 6)

	start := c.ok(t, "crawl_start", map[string]any{"url": site.URL + "/", "max_depth": 2, "exclude": []string{"/ratelimit/"}})
	id := jStr(start["crawl_id"])
	assert.Equal(t, "local", start["network_policy"])
	assert.FileExists(t, filepath.Join(data, id+brand.FileExt), "the crawl ID names the file in the data directory")
	st := c.waitComplete(t, id)
	assert.Positive(t, jObj(st["counters"])["findings"])

	for _, rep := range service.Representations() {
		out := c.ok(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/", "representation": string(rep)})
		assert.True(t, out["record"] != nil || out["content"] != nil || out["links"] != nil || out["unavailable"] != nil, rep)
	}
	md := c.ok(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/markdown/negotiated", "representation": "markdown"})
	assert.NotEmpty(t, md["content"])

	f := c.ok(t, "get_findings", map[string]any{"crawl_id": id, "min_severity": "warning"})
	assert.NotEmpty(t, f["findings"])
	q := c.ok(t, "query", map[string]any{"crawl_id": id, "view": "redirects", "limit": 5})
	assert.NotEmpty(t, q["rows"])
	ai := c.ok(t, "query", map[string]any{"crawl_id": id, "view": "ai_access", "limit": 5})
	assert.NotEmpty(t, ai["items"])

	for _, format := range []string{"csv", "xlsx", "findings_markdown", "markdown_corpus", "page_records_ndjson"} {
		out := c.ok(t, "export_report", map[string]any{"crawl_id": id, "format": format, "file_name": "out-" + format})
		// Compare resolved paths: the temporary directory is a symbolic link
		// on macOS (/var is /private/var) and has a short 8.3 name on Windows.
		p, err := filepath.EvalSymlinks(jStr(out["path"]))
		require.NoError(t, err)
		exports, err := filepath.EvalSymlinks(filepath.Join(data, "exports"))
		require.NoError(t, err)
		assert.True(t, filepath.Dir(p) == exports || filepath.Dir(filepath.Dir(p)) == exports, p)
		_, err = os.Stat(p)
		assert.NoError(t, err)
	}
	_, errText := c.call(t, "export_report", map[string]any{"crawl_id": id, "format": "csv", "file_name": "../escape"})
	assert.Contains(t, errText, "invalid request")
	_, errText = c.call(t, "query", map[string]any{"crawl_id": "missing", "view": "urls"})
	assert.Contains(t, errText, "not found")
	c.close(t)
	assert.True(t, c.cmd.ProcessState.Success(), "a clean exit when stdin closes")
}

// TestMCPStrictByDefault: without --network-policy the server is strict
// and refuses the loopback fixture; the data directory can come from the
// environment.
func TestMCPStrictByDefault(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := buildBinary(t, t.TempDir(), "github.com/PeakFocal/peakfocal-crawler/cmd/peakfocal", "peakfocal")
	site := fixturesite.NewServer(t, nil)
	data := t.TempDir()
	c := startMCP(t, bin, []string{brand.EnvPrefix + "DATA_DIR=" + data})
	_, errText := c.call(t, "crawl_start", map[string]any{"url": site.URL + "/"})
	assert.Contains(t, errText, "strict network policy")
	_, errText = c.call(t, "crawl_start", map[string]any{"url": site.URL + "/", "network_policy": "local"})
	assert.NotEmpty(t, errText, "the policy is not a tool argument")
	assert.DirExists(t, filepath.Join(data, "exports"))
}

func TestMCPUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"mcp", "--network-policy", "open"},
		{"mcp", "--max-response-bytes", "10", "--data-dir", t.TempDir()},
		{"mcp", "extra"},
		{"mcp", "--log-level", "loud"},
	} {
		code, _, errOut := runCLI(t, args...)
		assert.Equal(t, exitUsage, code, "%v: %s", args, errOut)
	}
}

// JSON helpers: the answers decode into maps, slices, strings and
// float64s; a wrong shape fails the assertion that uses the zero value.
func jObj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func jStr(v any) string         { s, _ := v.(string); return s }
func jText(c sdk.Content) string {
	tc, _ := c.(*sdk.TextContent)
	if tc == nil {
		return ""
	}
	return tc.Text
}
