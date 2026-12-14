// SPDX-License-Identifier: Apache-2.0

package llm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/llm"
	"github.com/PeakFocal/peakfocal-crawler/internal/llm/llmtest"
)

const fakeKey = "sk-ant-test-0123456789abcdef"

var schema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)

type waits struct{ d []time.Duration }

func (w *waits) sleep(_ context.Context, d time.Duration) error { w.d = append(w.d, d); return nil }

func newAdapter(t *testing.T, url string, w *waits, mod func(*llm.AnthropicOptions)) *llm.Anthropic {
	t.Helper()
	o := llm.AnthropicOptions{Key: llm.NewSecret(fakeKey), BaseURL: url, Retry: llm.Retry{Sleep: w.sleep}}
	if mod != nil {
		mod(&o)
	}
	a, err := llm.NewAnthropic(o)
	require.NoError(t, err)
	return a
}

func TestRequestShape(t *testing.T) {
	srv := llmtest.New(t, llmtest.Always("claude-sonnet-5-5", `{"ok":true}`))
	a := newAdapter(t, srv.URL, &waits{}, nil)
	assert.Equal(t, "anthropic", a.Name())
	assert.Equal(t, llm.DefaultAnthropicModel, a.Model())
	res, err := a.Complete(t.Context(), llm.Request{System: "sys", User: "hello", Schema: schema, MaxOutputTokens: 500})
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, res.Text, "only text blocks form the answer; thinking is ignored")
	assert.Equal(t, "claude-sonnet-5-5", res.Model)
	assert.Equal(t, "end_turn", res.StopReason)
	assert.Equal(t, "req_fake", res.RequestID)
	assert.EqualValues(t, 1200, res.InputTokens)
	assert.EqualValues(t, 300, res.OutputTokens)

	reqs := srv.Requests()
	require.Len(t, reqs, 1)
	r := reqs[0]
	assert.Equal(t, http.MethodPost, r.Method)
	assert.Equal(t, "/v1/messages", r.Path)
	assert.Equal(t, fakeKey, r.Header.Get("x-api-key"))
	assert.Equal(t, "2026-10-21", r.Header.Get("anthropic-version"))
	assert.Equal(t, "application/json", r.Header.Get("content-type"))
	assert.Empty(t, r.Header.Get("authorization"))
	require.NotNil(t, r.Decoded)
	assert.Equal(t, "claude-sonnet-5-5", r.Decoded["model"])
	assert.EqualValues(t, 500, r.Decoded["max_tokens"])
	assert.Equal(t, "sys", r.System())
	assert.Equal(t, "hello", r.User())
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		OutputConfig struct {
			Format struct {
				Type   string `json:"type"`
				Schema struct {
					Type string `json:"type"`
				} `json:"schema"`
			} `json:"format"`
		} `json:"output_config"`
	}
	require.NoError(t, json.Unmarshal(r.Body, &body))
	require.Len(t, body.Messages, 1)
	assert.Equal(t, "user", body.Messages[0].Role)
	assert.Equal(t, "json_schema", body.OutputConfig.Format.Type)
	assert.Equal(t, "object", body.OutputConfig.Format.Schema.Type)
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking", "stream"} {
		assert.NotContains(t, r.Decoded, k, "version 2026-10-21 refuses sampling parameters; thinking is left to the model default")
	}
	keys := make([]string, 0, len(r.Decoded))
	for k := range r.Decoded {
		keys = append(keys, k)
	}
	assert.ElementsMatch(t, []string{"model", "max_tokens", "system", "messages", "output_config"}, keys)
}

func TestDefaultsAndModel(t *testing.T) {
	srv := llmtest.New(t, llmtest.Always("m", `{}`))
	a := newAdapter(t, srv.URL+"/", &waits{}, func(o *llm.AnthropicOptions) { o.Model = "claude-opus-5-5" })
	_, err := a.Complete(t.Context(), llm.Request{User: "x"})
	require.NoError(t, err)
	r := srv.Requests()[0]
	assert.Equal(t, "/v1/messages", r.Path, "a trailing slash on the base URL is dropped")
	assert.Equal(t, "claude-opus-5-5", r.Decoded["model"])
	assert.EqualValues(t, llm.DefaultMaxOutputTokens, r.Decoded["max_tokens"])
	assert.NotContains(t, r.Decoded, "output_config", "no schema, no output_config")
	assert.NotContains(t, r.Decoded, "system")
}

func TestStopReasons(t *testing.T) {
	for _, tc := range []struct {
		stop string
		want error
	}{{"refusal", llm.ErrRefused}, {"max_tokens", llm.ErrIncomplete}, {"model_context_window_exceeded", llm.ErrIncomplete},
		{"pause_turn", llm.ErrIncomplete}, {"tool_use", llm.ErrIncomplete}} {
		t.Run(tc.stop, func(t *testing.T) {
			srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) {
				return 200, nil, llmtest.Message("m", "{", tc.stop)
			})
			res, err := newAdapter(t, srv.URL, &waits{}, nil).Complete(t.Context(), llm.Request{User: "x"})
			require.ErrorIs(t, err, tc.want)
			assert.Len(t, srv.Requests(), 1, "a stop reason is not retried")
			assert.EqualValues(t, 1200, res.InputTokens, "the spend of a failed answer is reported")
			assert.Equal(t, "m", res.Model)
		})
	}
}

func TestRetries(t *testing.T) {
	t.Run("retryable statuses then success, honouring retry-after", func(t *testing.T) {
		srv := llmtest.New(t, func(n int, _ llmtest.Captured) (int, http.Header, string) {
			switch n {
			case 0:
				return 529, nil, llmtest.Error("overloaded_error", "Overloaded")
			case 1:
				return 429, http.Header{"Retry-After": {"7"}}, llmtest.Error("rate_limit_error", "slow down")
			}
			return 200, nil, llmtest.Message("m", `{"ok":true}`, "end_turn")
		})
		w := &waits{}
		res, err := newAdapter(t, srv.URL, w, nil).Complete(t.Context(), llm.Request{User: "x"})
		require.NoError(t, err)
		assert.Equal(t, `{"ok":true}`, res.Text)
		assert.Equal(t, []time.Duration{time.Second, 7 * time.Second}, w.d)
	})
	t.Run("bounded", func(t *testing.T) {
		srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) {
			return 500, http.Header{"Retry-After": {"3600"}}, llmtest.Error("api_error", "boom")
		})
		w := &waits{}
		_, err := newAdapter(t, srv.URL, w, nil).Complete(t.Context(), llm.Request{User: "x"})
		var se *llm.StatusError
		require.ErrorAs(t, err, &se)
		assert.Equal(t, 500, se.Status)
		assert.Equal(t, "api_error", se.Type)
		assert.Len(t, srv.Requests(), 3, "first attempt plus two retries")
		assert.Equal(t, []time.Duration{30 * time.Second, 30 * time.Second}, w.d, "retry-after capped at the maximum back-off")
	})
	t.Run("exponential without a hint", func(t *testing.T) {
		srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) { return 503, nil, "not json" })
		w := &waits{}
		_, err := newAdapter(t, srv.URL, w, func(o *llm.AnthropicOptions) {
			o.Retry.MaxRetries, o.Retry.Base, o.Retry.Max = 4, 100*time.Millisecond, 500*time.Millisecond
		}).Complete(t.Context(), llm.Request{User: "x"})
		require.Error(t, err)
		assert.Equal(t, []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 500 * time.Millisecond}, w.d)
	})
	for _, status := range []int{400, 401, 403, 404, 413} {
		t.Run(fmt.Sprintf("no retry on %d", status), func(t *testing.T) {
			srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) {
				return status, nil, llmtest.Error("invalid_request_error", "bad")
			})
			_, err := newAdapter(t, srv.URL, &waits{}, nil).Complete(t.Context(), llm.Request{User: "x"})
			var se *llm.StatusError
			require.ErrorAs(t, err, &se)
			assert.False(t, se.Retryable())
			assert.Len(t, srv.Requests(), 1)
		})
	}
	t.Run("disabled", func(t *testing.T) {
		srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) { return 529, nil, "{}" })
		_, err := newAdapter(t, srv.URL, &waits{}, func(o *llm.AnthropicOptions) { o.Retry.MaxRetries = -1 }).
			Complete(t.Context(), llm.Request{User: "x"})
		require.Error(t, err)
		assert.Len(t, srv.Requests(), 1)
	})
	t.Run("context cancelled stops retrying", func(t *testing.T) {
		srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) { return 529, nil, "{}" })
		ctx, cancel := context.WithCancel(t.Context())
		a := newAdapter(t, srv.URL, nil, func(o *llm.AnthropicOptions) {
			o.Retry.Sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
		})
		_, err := a.Complete(ctx, llm.Request{User: "x"})
		require.ErrorIs(t, err, context.Canceled)
		assert.Len(t, srv.Requests(), 1)
	})
}

func TestKeyNeverLeaks(t *testing.T) {
	// A hostile or buggy endpoint echoes the key back in its error.
	srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) {
		return 401, nil, llmtest.Error("authentication_error", "invalid x-api-key "+fakeKey)
	})
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	a := newAdapter(t, srv.URL, &waits{}, nil)
	_, err := a.Complete(t.Context(), llm.Request{User: "x"})
	require.Error(t, err)
	log.Error("call failed", "err", err, "key", llm.NewSecret(fakeKey))
	opts := llm.AnthropicOptions{Key: llm.NewSecret(fakeKey)}
	for _, s := range []string{err.Error(), logs.String(), fmt.Sprintf("%v %+v %#v %s %q", opts, opts, opts, opts.Key, opts.Key), mustJSON(t, opts)} {
		assert.NotContains(t, s, fakeKey)
	}
	assert.Contains(t, err.Error(), "[redacted]")
	assert.Equal(t, fakeKey, opts.Key.Reveal())
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func TestSizeCaps(t *testing.T) {
	srv := llmtest.New(t, llmtest.Always("m", strings.Repeat("x", 5000)))
	a := newAdapter(t, srv.URL, &waits{}, func(o *llm.AnthropicOptions) { o.Limits = llm.Limits{MaxRequestBytes: 400, MaxResponseBytes: 2000} })
	_, err := a.Complete(t.Context(), llm.Request{User: strings.Repeat("y", 500)})
	require.ErrorIs(t, err, llm.ErrTooLarge)
	assert.Empty(t, srv.Requests(), "an oversized request is never sent")
	_, err = a.Complete(t.Context(), llm.Request{User: "small"})
	require.ErrorIs(t, err, llm.ErrTooLarge)
	assert.Len(t, srv.Requests(), 1, "an oversized response is not retried")
}

func TestBadResponses(t *testing.T) {
	for name, body := range map[string]string{"not json": "<html>", "wrong type": `{"type":"completion"}`} {
		t.Run(name, func(t *testing.T) {
			srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) { return 200, nil, body })
			_, err := newAdapter(t, srv.URL, &waits{}, nil).Complete(t.Context(), llm.Request{User: "x"})
			require.Error(t, err)
			assert.Len(t, srv.Requests(), 1)
		})
	}
	t.Run("invalid schema", func(t *testing.T) {
		srv := llmtest.New(t, llmtest.Always("m", "{}"))
		_, err := newAdapter(t, srv.URL, &waits{}, nil).Complete(t.Context(), llm.Request{User: "x", Schema: json.RawMessage("{")})
		require.Error(t, err)
		assert.Empty(t, srv.Requests())
	})
	t.Run("redirects are not followed", func(t *testing.T) {
		srv := llmtest.New(t, func(int, llmtest.Captured) (int, http.Header, string) {
			return http.StatusTemporaryRedirect, http.Header{"Location": {"http://127.0.0.1:1/steal"}}, "{}"
		})
		_, err := newAdapter(t, srv.URL, &waits{}, nil).Complete(t.Context(), llm.Request{User: "x"})
		var se *llm.StatusError
		require.ErrorAs(t, err, &se)
		assert.Equal(t, http.StatusTemporaryRedirect, se.Status)
	})
}

func TestNewAnthropicValidation(t *testing.T) {
	_, err := llm.NewAnthropic(llm.AnthropicOptions{})
	require.ErrorIs(t, err, llm.ErrNoKey)
	k := llm.NewSecret("  " + fakeKey + "\n")
	assert.Equal(t, fakeKey, k.Reveal(), "white space around a key is trimmed")
	for _, u := range []string{"http://api.example.com", "ftp://x", "https://user:pw@api.example.com", "https://api.example.com?x=1", "not a url"} {
		_, err := llm.NewAnthropic(llm.AnthropicOptions{Key: k, BaseURL: u})
		assert.Error(t, err, u)
		if err != nil {
			assert.NotContains(t, err.Error(), fakeKey)
		}
	}
	for _, u := range []string{"https://api.anthropic.com", "http://127.0.0.1:8080", "http://localhost:9", "http://[::1]:9"} {
		_, err := llm.NewAnthropic(llm.AnthropicOptions{Key: k, BaseURL: u})
		assert.NoError(t, err, u)
	}
}

func TestKeyLookup(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	never := func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("the keychain is not read when the environment has the key")
		return nil, nil
	}
	ctx := t.Context()

	k, src, err := llm.KeyLookup{Service: "svc", Getenv: env(map[string]string{"ANTHROPIC_API_KEY": " " + fakeKey + " "}), Run: never}.
		Find(ctx, llm.AnthropicKeyEnv, llm.AnthropicKeyAccount)
	require.NoError(t, err)
	assert.Equal(t, fakeKey, k.Reveal())
	assert.Equal(t, llm.SourceEnvironment, src)

	var gotName string
	var gotArgs []string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		gotName, gotArgs = name, args
		return []byte(fakeKey + "\n"), nil
	}
	k, src, err = llm.KeyLookup{Service: "svc", Getenv: env(nil), Run: run, GOOS: "linux"}.Find(ctx, llm.AnthropicKeyEnv, "anthropic")
	require.NoError(t, err)
	assert.Equal(t, fakeKey, k.Reveal())
	assert.Equal(t, llm.SourceKeychain, src)
	assert.Equal(t, "secret-tool", gotName)
	assert.Equal(t, []string{"lookup", "service", "svc", "account", "anthropic"}, gotArgs)

	_, _, err = llm.KeyLookup{Service: "svc", Getenv: env(nil), Run: run, GOOS: "darwin"}.Find(ctx, llm.AnthropicKeyEnv, "anthropic")
	require.NoError(t, err)
	assert.Equal(t, "security", gotName)
	assert.Equal(t, []string{"find-generic-password", "-s", "svc", "-a", "anthropic", "-w"}, gotArgs)

	_, _, err = llm.KeyLookup{Service: "svc", Getenv: env(nil), Run: never, GOOS: "windows"}.Find(ctx, llm.AnthropicKeyEnv, "anthropic")
	require.ErrorIs(t, err, llm.ErrNoKey)
	assert.Contains(t, err.Error(), "ANTHROPIC_API_KEY")

	failing := func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("secret-tool: exit status 1: " + fakeKey)
	}
	_, _, err = llm.KeyLookup{Service: "svc", Getenv: env(nil), Run: failing, GOOS: "linux"}.Find(ctx, llm.AnthropicKeyEnv, "anthropic")
	require.ErrorIs(t, err, llm.ErrNoKey)
	assert.NotContains(t, err.Error(), fakeKey, "the tool's output is never passed on")

	empty := func(context.Context, string, ...string) ([]byte, error) { return []byte("\n"), nil }
	_, _, err = llm.KeyLookup{Service: "svc", Getenv: env(nil), Run: empty, GOOS: "linux"}.Find(ctx, llm.AnthropicKeyEnv, "anthropic")
	require.ErrorIs(t, err, llm.ErrNoKey)
}
