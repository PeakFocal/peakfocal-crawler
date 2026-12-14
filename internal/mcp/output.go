// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// errTooLarge reports an answer that cannot be brought under the cap.
var errTooLarge = errors.New("answer exceeds the response size cap")

// encode marshals v as compact JSON without HTML escaping (crawled HTML
// would grow by a third).
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode answer: %w", err)
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// fit encodes v; while the JSON is longer than limit it calls shrink with
// the encoded size, which drops or shortens something in v and reports
// whether it could.
func fit(v any, limit int, shrink func(size int) bool) ([]byte, error) {
	for {
		b, err := encode(v)
		if err != nil {
			return nil, err
		}
		if len(b) <= limit {
			return b, nil
		}
		if shrink == nil || !shrink(len(b)) {
			return nil, fmt.Errorf("%w (%d bytes, cap %d): ask for less, for example fewer fields or a smaller limit: %w", errTooLarge, len(b), limit, service.ErrInvalid)
		}
	}
}

// keep is how many of n items to keep when their answer is size bytes and
// may be limit: proportionally fewer (at least one fewer, at least one),
// so a big window is cut in a few steps rather than one item at a time.
func keep(n, size, limit int) int {
	k := n * limit / max(size, 1)
	return max(min(k, n-1), 1)
}

// cutString shortens s to at most n bytes on a UTF-8 boundary and marks
// the cut.
func cutString(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…[cut]", true
}

// toolError turns an error into the text of a tool error: what kind of
// problem it is, then the message, cut to limit bytes (messages can echo
// arguments).
func toolError(err error, limit int) *sdk.CallToolResult {
	kind := "error"
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		kind = "cancelled"
	case errors.Is(err, service.ErrNotFound):
		kind = "not found"
	case errors.Is(err, service.ErrInvalid):
		kind = "invalid request"
	case errors.Is(err, service.ErrState):
		kind = "not allowed now"
	case errors.Is(err, service.ErrNotImplemented):
		kind = "not available yet"
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, kind+":") {
		msg = kind + ": " + msg
	}
	msg, _ = cutString(msg, max(limit-64, 256))
	res := &sdk.CallToolResult{}
	res.SetError(errors.New(msg))
	return res
}

// handler is what each tool implements: decode nothing, return the JSON
// answer already fitted under the cap.
type handler[In any] func(ctx context.Context, in In) ([]byte, error)

// addTool registers a tool whose input schema is inferred from In and
// then adjusted by patch (enums, bounds). Answers are one JSON text block
// (no structured copy, which would double the size the agent reads);
// errors and panics become tool errors.
func addTool[In any](s *Server, t *sdk.Tool, patch func(*jsonschema.Schema), h handler[In]) error {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		return fmt.Errorf("mcp: schema of %s: %w", t.Name, err)
	}
	if patch != nil {
		patch(schema)
	}
	t.InputSchema = schema
	sdk.AddTool(s.srv, t, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (res *sdk.CallToolResult, _ any, _ error) {
		defer func() {
			if r := recover(); r != nil {
				s.log.Error("tool panicked", "tool", t.Name, "panic", r, "stack", string(debug.Stack()))
				res = toolError(fmt.Errorf("internal error in %s; the server keeps running", t.Name), s.opts.MaxResponseBytes)
			}
		}()
		out, err := h(ctx, in)
		if err != nil {
			return toolError(err, s.opts.MaxResponseBytes), nil, nil
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(out)}}}, nil, nil
	})
	return nil
}

// prop returns a property of an object schema, failing loudly when the
// struct and the patch disagree.
func prop(s *jsonschema.Schema, path ...string) *jsonschema.Schema {
	for _, p := range path {
		if s.Items != nil {
			s = s.Items
		}
		next, ok := s.Properties[p]
		if !ok {
			panic("mcp: schema has no property " + p)
		}
		s = next
	}
	return s
}

func enum[T ~string](vals ...T) []any {
	out := make([]any, len(vals))
	for i, v := range vals {
		out[i] = string(v)
	}
	return out
}

func bounds(s *jsonschema.Schema, lo, hi float64) {
	s.Minimum, s.Maximum = &lo, &hi
}

// maxLen caps a string property (or the items of an array of strings).
func maxLen(s *jsonschema.Schema, n int) {
	if s.Items != nil {
		s = s.Items
	}
	s.MaxLength = &n
}

// Length caps of string arguments.
const (
	maxURLLen  = 8192
	maxNameLen = 160
	maxTextLen = 1024
)

// cutLongestOf shortens the longest of the strings to half its length; it
// reports whether one was longer than minCell.
func cutLongestOf(ps ...*string) bool {
	var best *string
	for _, p := range ps {
		if len(*p) > minCell && (best == nil || len(*p) > len(*best)) {
			best = p
		}
	}
	if best == nil {
		return false
	}
	*best, _ = cutString(*best, len(*best)/2)
	return true
}
