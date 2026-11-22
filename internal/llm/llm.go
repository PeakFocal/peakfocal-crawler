// SPDX-License-Identifier: Apache-2.0

// Package llm is the provider interface for the optional inferred
// assessments (handoff section 10, PRD F8 and F9, ADR 0013) and its one
// adapter, the Anthropic Messages API (anthropic.go).
//
// Nothing in the deterministic crawl, rules, score or report depends on
// this package: it is called only when the operator asks for inferred
// assessments, explicitly, with their own API key.
//
// # Adding a provider
//
// A provider is a type with three methods: Name (a stable lower-case
// identifier such as "anthropic", recorded in the crawl file), Model (the
// model asked for) and Complete. Complete sends one request with a
// system prompt, one user message and a JSON schema for the answer, and
// returns the answer's text, which must be one JSON document. An adapter
// for OpenAI, Gemini or a local Ollama server needs:
//
//   - the request mapping: System and User to the provider's message
//     format, Schema to its structured-output option (OpenAI
//     response_format json_schema, Gemini responseSchema, Ollama format);
//   - the response mapping to Response, with a non-nil error for any stop
//     other than a normal end (ErrIncomplete, ErrRefused);
//   - its key from KeyLookup (a new environment variable and keychain
//     account name), held as a Secret and never printed;
//   - the shared retry policy (Retry) and the size caps in Limits.
//
// The caller (internal/assess) validates every answer against its own
// schema, so an adapter does not need to trust the provider's
// structured-output guarantees.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// Provider sends one structured-output request to a language model.
type Provider interface {
	// Name is the provider's stable identifier, recorded with every
	// assessment ("anthropic").
	Name() string
	// Model is the model the provider asks for.
	Model() string
	// Complete sends the request and returns the model's answer. The
	// context bounds the whole call, retries included.
	Complete(ctx context.Context, req Request) (Response, error)
}

// Request is one completion request.
type Request struct {
	// System is the system prompt: the instructions, never page content.
	System string
	// User is the user message: the task and the delimited, untrusted
	// page content.
	User string
	// Schema is the JSON schema the answer must follow.
	Schema json.RawMessage
	// MaxOutputTokens caps the answer.
	MaxOutputTokens int
}

// Response is a completed answer.
type Response struct {
	// Text is the answer: one JSON document when the request had a
	// schema.
	Text string
	// Model is the model that answered, as the provider reports it.
	Model string
	// StopReason is the provider's reason for ending the answer.
	StopReason string
	// RequestID is the provider's request identifier, for support.
	RequestID    string
	InputTokens  int64
	OutputTokens int64
}

// Errors.
var (
	// ErrNoKey means no API key was found in the environment or the OS
	// keychain.
	ErrNoKey = errors.New("no API key")
	// ErrIncomplete means the model stopped before a complete answer
	// (output limit, context window, a pause).
	ErrIncomplete = errors.New("incomplete answer")
	// ErrRefused means the model declined to answer.
	ErrRefused = errors.New("the model declined to answer")
	// ErrTooLarge means a request or response exceeded its size cap.
	ErrTooLarge = errors.New("size cap exceeded")
)

// StatusError is an HTTP error answer from a provider. Its message never
// contains the API key.
type StatusError struct {
	Provider  string
	Status    int
	Type      string
	Message   string
	RequestID string
}

func (e *StatusError) Error() string {
	s := fmt.Sprintf("%s: HTTP %d", e.Provider, e.Status)
	if e.Type != "" {
		s += " " + e.Type
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	if e.RequestID != "" {
		s += " (request " + e.RequestID + ")"
	}
	return s
}

// Retryable reports whether the request may succeed if sent again:
// rate limits, server errors, timeouts and overload.
func (e *StatusError) Retryable() bool {
	switch e.Status {
	case 408, 429, 500, 502, 503, 504, 529:
		return true
	}
	return false
}

// redacted replaces a secret wherever it appears.
const redacted = "[redacted]"

// Secret is an API key. It prints, logs and marshals as "[redacted]";
// only Reveal returns the value, and only an adapter calls it, to set
// the request header.
type Secret struct{ v string }

// NewSecret wraps a key, trimming surrounding white space.
func NewSecret(v string) Secret { return Secret{v: strings.TrimSpace(v)} }

// Reveal returns the key itself.
func (s Secret) Reveal() string { return s.v }

// Empty reports whether no key is set.
func (s Secret) Empty() bool { return s.v == "" }

// String implements fmt.Stringer.
func (s Secret) String() string { return redacted }

// GoString implements fmt.GoStringer.
func (s Secret) GoString() string { return redacted }

// MarshalJSON implements json.Marshaler.
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(redacted) }

// MarshalText implements encoding.TextMarshaler.
func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// Redact removes the secret from a text, for error messages that quote a
// provider's answer.
func (s Secret) Redact(text string) string {
	if len(s.v) < 4 {
		return text
	}
	return strings.ReplaceAll(text, s.v, redacted)
}
