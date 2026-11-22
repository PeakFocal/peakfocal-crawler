// SPDX-License-Identifier: Apache-2.0

package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Anthropic Messages API settings, checked against the official
// documentation on 22 Nov 2026 (docs/DECISIONS.md, Phase 4b):
// POST /v1/messages with the x-api-key, anthropic-version and
// content-type headers; structured output in output_config.format with
// type json_schema; the answer in the text content blocks; stop_reason
// end_turn for a complete answer.
const (
	AnthropicName = "anthropic"
	// DefaultAnthropicModel is the model used when the operator names
	// none (owner's choice for Phase 4b).
	DefaultAnthropicModel = "claude-sonnet-5-5"
	// DefaultAnthropicURL is the API's base URL.
	DefaultAnthropicURL = "https://api.anthropic.com"
	// AnthropicVersion is the anthropic-version header: the latest
	// version, which the documentation recommends. It removes the
	// temperature, top_p and top_k parameters, which this adapter never
	// sends.
	AnthropicVersion = "2026-10-21"
	// AnthropicKeyEnv is the environment variable the key is read from.
	AnthropicKeyEnv = "ANTHROPIC_API_KEY"
	// AnthropicKeyAccount is the keychain account the key is stored
	// under.
	AnthropicKeyAccount = "anthropic"
)

// AnthropicOptions configure the Anthropic adapter.
type AnthropicOptions struct {
	Key Secret
	// Model defaults to DefaultAnthropicModel.
	Model string
	// BaseURL defaults to DefaultAnthropicURL. It must be https, or
	// http on a loopback address (a local gateway or a test fake), so the
	// key never crosses a network in clear text.
	BaseURL string
	// Version defaults to AnthropicVersion.
	Version string
	// Client defaults to a client with no redirects.
	Client *http.Client `json:"-"`
	// Timeout bounds one attempt; default 120 s.
	Timeout time.Duration
	Retry   Retry
	Limits  Limits
}

// Anthropic is the Messages API adapter. It is safe for concurrent use.
type Anthropic struct {
	key      Secret
	model    string
	endpoint string
	version  string
	client   *http.Client
	timeout  time.Duration
	retry    Retry
	limits   Limits
}

// NewAnthropic checks the options and returns the adapter.
func NewAnthropic(o AnthropicOptions) (*Anthropic, error) {
	if o.Key.Empty() {
		return nil, fmt.Errorf("%s: %w", AnthropicName, ErrNoKey)
	}
	if o.Model == "" {
		o.Model = DefaultAnthropicModel
	}
	if o.BaseURL == "" {
		o.BaseURL = DefaultAnthropicURL
	}
	if o.Version == "" {
		o.Version = AnthropicVersion
	}
	u, err := url.Parse(o.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, fmt.Errorf("%s: base URL %q is not an absolute URL without credentials or query", AnthropicName, o.BaseURL)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return nil, fmt.Errorf("%s: base URL %q must be https (http only on a loopback address)", AnthropicName, o.BaseURL)
	}
	if o.Client == nil {
		o.Client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	if o.Timeout <= 0 {
		o.Timeout = 120 * time.Second
	}
	return &Anthropic{key: o.Key, model: o.Model, endpoint: strings.TrimSuffix(u.String(), "/") + "/v1/messages",
		version: o.Version, client: o.Client, timeout: o.Timeout, retry: o.Retry.withDefaults(), limits: o.Limits.withDefaults()}, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Name implements Provider.
func (a *Anthropic) Name() string { return AnthropicName }

// Model implements Provider.
func (a *Anthropic) Model() string { return a.model }

type anthropicRequest struct {
	Model        string             `json:"model"`
	MaxTokens    int                `json:"max_tokens"`
	System       string             `json:"system,omitempty"`
	Messages     []anthropicMessage `json:"messages"`
	OutputConfig *anthropicOutput   `json:"output_config,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicOutput struct {
	Format anthropicFormat `json:"format"`
}

type anthropicFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

type anthropicResponse struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens  int64 `json:"input_tokens"`
		OutputTokens int64 `json:"output_tokens"`
	} `json:"usage"`
}

type anthropicError struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

// DefaultMaxOutputTokens is used when a request sets no cap.
const DefaultMaxOutputTokens = 4096

// Complete implements Provider.
func (a *Anthropic) Complete(ctx context.Context, req Request) (Response, error) {
	body := anthropicRequest{Model: a.model, MaxTokens: req.MaxOutputTokens, System: req.System,
		Messages: []anthropicMessage{{Role: "user", Content: req.User}}}
	if body.MaxTokens <= 0 {
		body.MaxTokens = DefaultMaxOutputTokens
	}
	if len(req.Schema) > 0 {
		if !json.Valid(req.Schema) {
			return Response{}, fmt.Errorf("%s: the output schema is not valid JSON", AnthropicName)
		}
		body.OutputConfig = &anthropicOutput{Format: anthropicFormat{Type: "json_schema", Schema: req.Schema}}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, fmt.Errorf("%s: encode request: %w", AnthropicName, err)
	}
	if int64(len(data)) > a.limits.MaxRequestBytes {
		return Response{}, fmt.Errorf("%s: request of %d bytes over the %d-byte cap: %w", AnthropicName, len(data), a.limits.MaxRequestBytes, ErrTooLarge)
	}
	for attempt := 0; ; attempt++ {
		resp, hint, err := a.once(ctx, data)
		if err == nil {
			return resp, nil
		}
		if attempt >= a.retry.MaxRetries || !retryable(ctx, err) {
			// A refused or cut-off answer still reports its usage and
			// model, so the caller can account for the spend.
			return resp, err
		}
		if serr := a.retry.Sleep(ctx, a.retry.wait(attempt, hint)); serr != nil {
			return Response{}, fmt.Errorf("%s: %w (after: %w)", AnthropicName, serr, err)
		}
	}
}

// netError marks a transport failure, which is worth retrying. Its text
// is redacted; Unwrap keeps the cause for errors.Is (context errors).
type netError struct {
	msg   string
	cause error
}

func (e netError) Error() string { return e.msg }
func (e netError) Unwrap() error { return e.cause }

func retryable(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var se *StatusError
	if errors.As(err, &se) {
		return se.Retryable()
	}
	var ne netError
	return errors.As(err, &ne)
}

// once sends one attempt. It returns the provider's Retry-After hint
// with a retryable error.
func (a *Anthropic) once(ctx context.Context, data []byte) (Response, time.Duration, error) {
	actx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(actx, http.MethodPost, a.endpoint, bytes.NewReader(data))
	if err != nil {
		return Response{}, 0, fmt.Errorf("%s: %w", AnthropicName, err)
	}
	hr.Header.Set("x-api-key", a.key.Reveal())
	hr.Header.Set("anthropic-version", a.version)
	hr.Header.Set("content-type", "application/json")
	hr.Header.Set("accept", "application/json")
	res, err := a.client.Do(hr)
	if err != nil {
		// url.Error names the endpoint, never the header; redact anyway.
		return Response{}, 0, netError{msg: AnthropicName + ": " + a.key.Redact(err.Error()), cause: err}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, a.limits.MaxResponseBytes+1))
	if err != nil {
		return Response{}, 0, netError{msg: AnthropicName + ": read response: " + a.key.Redact(err.Error()), cause: err}
	}
	if int64(len(raw)) > a.limits.MaxResponseBytes {
		return Response{}, 0, fmt.Errorf("%s: response over the %d-byte cap: %w", AnthropicName, a.limits.MaxResponseBytes, ErrTooLarge)
	}
	reqID := res.Header.Get("request-id")
	if res.StatusCode != http.StatusOK {
		se := &StatusError{Provider: AnthropicName, Status: res.StatusCode, RequestID: reqID}
		var ae anthropicError
		if json.Unmarshal(raw, &ae) == nil {
			se.Type, se.Message = ae.Error.Type, ae.Error.Message
			if se.RequestID == "" {
				se.RequestID = ae.RequestID
			}
		}
		se.Message = cut(a.key.Redact(se.Message), 300)
		se.Type = cut(a.key.Redact(se.Type), 60)
		se.RequestID = cut(a.key.Redact(se.RequestID), 80)
		return Response{}, retryAfter(res.Header.Get("retry-after")), se
	}
	var ar anthropicResponse
	if err := json.Unmarshal(raw, &ar); err != nil {
		return Response{}, 0, fmt.Errorf("%s: decode response: %w", AnthropicName, err)
	}
	if ar.Type != "message" {
		return Response{}, 0, fmt.Errorf("%s: unexpected response type %q", AnthropicName, cut(ar.Type, 40))
	}
	if reqID == "" {
		reqID = ar.ID
	}
	out := Response{Model: ar.Model, StopReason: ar.StopReason, RequestID: cut(reqID, 80),
		InputTokens: ar.Usage.InputTokens, OutputTokens: ar.Usage.OutputTokens}
	var text strings.Builder
	for _, c := range ar.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	out.Text = text.String()
	switch ar.StopReason {
	case "end_turn":
		return out, 0, nil
	case "refusal":
		return out, 0, fmt.Errorf("%s: %w", AnthropicName, ErrRefused)
	default:
		return out, 0, fmt.Errorf("%s: stop reason %q: %w", AnthropicName, cut(ar.StopReason, 40), ErrIncomplete)
	}
}

// retryAfter reads a Retry-After header in seconds (the form the API
// sends); an HTTP date or anything else gives no hint.
func retryAfter(v string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
