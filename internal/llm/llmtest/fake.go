// SPDX-License-Identifier: Apache-2.0

// Package llmtest is a fake of the Anthropic Messages API for tests: an
// httptest server that records every request and answers with whatever
// the test decides. No test ever calls a real provider.
package llmtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Captured is one request the fake received.
type Captured struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
	// Decoded is the JSON body, nil if it did not parse.
	Decoded map[string]any
}

// System returns the request's system prompt.
func (c Captured) System() string { s, _ := c.Decoded["system"].(string); return s }

// User returns the first user message's text.
func (c Captured) User() string {
	msgs, _ := c.Decoded["messages"].([]any)
	if len(msgs) == 0 {
		return ""
	}
	m, _ := msgs[0].(map[string]any)
	s, _ := m["content"].(string)
	return s
}

// Answer decides the fake's reply: status code, headers and body.
type Answer func(n int, c Captured) (status int, header http.Header, body string)

// Server is a running fake.
type Server struct {
	URL string

	mu       sync.Mutex
	requests []Captured
	answer   Answer
}

// New starts a fake that answers with a; it stops when the test ends.
func New(t testing.TB, a Answer) *Server {
	t.Helper()
	s := &Server{answer: a}
	ts := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(ts.Close)
	s.URL = ts.URL
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c := Captured{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body}
	var m map[string]any
	if json.Unmarshal(body, &m) == nil {
		c.Decoded = m
	}
	s.mu.Lock()
	n := len(s.requests)
	s.requests = append(s.requests, c)
	a := s.answer
	s.mu.Unlock()
	status, h, out := a(n, c)
	for k, vs := range h {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("content-type", "application/json")
	w.Header().Set("request-id", "req_fake")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, out)
}

// SetAnswer replaces the answer function.
func (s *Server) SetAnswer(a Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = a
}

// Requests returns the requests received so far.
func (s *Server) Requests() []Captured {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Captured(nil), s.requests...)
}

// Message is a successful Messages API body whose text block is text.
// A thinking block comes first, as with adaptive thinking, to show it is
// ignored.
func Message(model, text, stopReason string) string {
	b, _ := json.Marshal(map[string]any{
		"id": "msg_fake", "type": "message", "role": "assistant", "model": model,
		"content": []any{
			map[string]any{"type": "thinking", "thinking": "not part of the answer", "signature": "sig"},
			map[string]any{"type": "text", "text": text, "citations": nil},
		},
		"stop_reason": stopReason, "stop_sequence": nil, "stop_details": nil,
		"usage": map[string]any{"input_tokens": 1200, "output_tokens": 300},
	})
	return string(b)
}

// Error is a Messages API error body.
func Error(typ, message string) string {
	b, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]any{"type": typ, "message": message}, "request_id": "req_fake"})
	return string(b)
}

// Always answers every request with the same text and end_turn.
func Always(model, text string) Answer {
	return func(int, Captured) (int, http.Header, string) {
		return http.StatusOK, nil, Message(model, text, "end_turn")
	}
}
