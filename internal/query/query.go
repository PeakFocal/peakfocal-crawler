// SPDX-License-Identifier: Apache-2.0

// Package query defines the windowed-query contract shared by the store,
// the service layer and every interface (ADR 0007, ADR 0020).
//
// A caller names a View, a Filter, a Sort, the Fields it wants and an
// offset and limit. Field names are the public API: they come from the
// per-view catalogue in Fields, never from SQL, so nothing a user or agent
// types reaches the database as SQL. internal/store maps each field to a
// column and binds every value as a parameter.
//
// The package is a leaf: it imports only the standard library, so the CLI,
// MCP server and desktop app can build requests without importing the
// store.
package query

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// ErrInvalid wraps every validation error, so callers can map it to a
// usage error (CLI exit code 2, MCP invalid-params).
var ErrInvalid = errors.New("invalid query")

// Limits on a window. A request with Limit 0 gets DefaultLimit.
const (
	DefaultLimit = 100
	MaxLimit     = 1000
	// MaxInValues caps the values of an "in" condition.
	MaxInValues = 100
	// MaxConds caps the conditions of one filter.
	MaxConds = 20
	// MaxSorts caps the sort keys of one request.
	MaxSorts = 4
	// MaxCountFilters caps the filters of one multi-count request.
	MaxCountFilters = 64
)

// Op is a filter operator.
type Op string

// Operators. Not every operator applies to every type; see Op.allows.
const (
	OpEq          Op = "eq"
	OpNe          Op = "ne"
	OpLt          Op = "lt"
	OpLe          Op = "le"
	OpGt          Op = "gt"
	OpGe          Op = "ge"
	OpContains    Op = "contains"
	OpNotContains Op = "not_contains"
	OpPrefix      Op = "prefix"
	OpIn          Op = "in"
	OpIsNull      Op = "is_null"
	OpNotNull     Op = "not_null"
)

// Ops lists every operator.
func Ops() []Op {
	return []Op{OpEq, OpNe, OpLt, OpLe, OpGt, OpGe, OpContains, OpNotContains, OpPrefix, OpIn, OpIsNull, OpNotNull}
}

func (o Op) allows(t Type) bool {
	switch o {
	case OpEq, OpNe, OpIn, OpIsNull, OpNotNull:
		return true
	case OpLt, OpLe, OpGt, OpGe:
		return t == TypeInt || t == TypeFloat || t == TypeTime || t == TypeString
	case OpContains, OpNotContains, OpPrefix:
		return t == TypeString
	}
	return false
}

// Cond is one filter condition. Value holds the operand for single-value
// operators and Values for OpIn. JSON numbers decode as float64; Validate
// converts them to the field's type.
type Cond struct {
	Field  string `json:"field"`
	Op     Op     `json:"op"`
	Value  any    `json:"value,omitempty"`
	Values []any  `json:"values,omitempty"`
}

// Filter is a conjunction of conditions: a row matches when every
// condition holds.
type Filter struct {
	Conds []Cond `json:"conds,omitempty"`
}

// Sort is one sort key. The store always appends the view's row id as a
// final key, so windows are stable.
type Sort struct {
	Field string `json:"field"`
	Desc  bool   `json:"desc,omitempty"`
}

// Request asks for one window of rows from a view.
type Request struct {
	View   View     `json:"view"`
	Filter Filter   `json:"filter"`
	Sort   []Sort   `json:"sort,omitempty"`
	Fields []string `json:"fields,omitempty"`
	Offset int      `json:"offset,omitempty"`
	Limit  int      `json:"limit,omitempty"`
	// CountTotal asks for the number of matching rows. It costs a second
	// query, so the grid asks once per filter change, not per scroll.
	CountTotal bool `json:"count_total,omitempty"`
}

// Column describes one column of a Result.
type Column struct {
	Name string `json:"name"`
	Type Type   `json:"type"`
}

// Result is one window of rows. Each row holds one value per column, in
// column order: int64, float64, string, bool or nil.
type Result struct {
	View    View     `json:"view"`
	Columns []Column `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Offset  int      `json:"offset"`
	Limit   int      `json:"limit"`
	// Total is the number of matching rows, or -1 when not counted.
	Total   int64 `json:"total"`
	HasMore bool  `json:"has_more"`
}

// Window is a typed page of items, used by service methods that return Go
// structs rather than generic rows.
type Window[T any] struct {
	Items  []T `json:"items"`
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	// Total is the number of matching items, or -1 when not counted.
	Total   int64 `json:"total"`
	HasMore bool  `json:"has_more"`
}

// Page normalises an offset and limit for typed windows.
func Page(offset, limit int) (int, int, error) {
	if offset < 0 {
		return 0, 0, fmt.Errorf("%w: offset %d is negative", ErrInvalid, offset)
	}
	switch {
	case limit == 0:
		limit = DefaultLimit
	case limit < 0 || limit > MaxLimit:
		return 0, 0, fmt.Errorf("%w: limit %d outside 1..%d", ErrInvalid, limit, MaxLimit)
	}
	return offset, limit, nil
}

// Validate checks a request against the view's catalogue and returns a
// normalised copy: default fields and limit filled in, values converted to
// the field types. Every error wraps ErrInvalid.
func (r Request) Validate() (Request, error) {
	cat, err := Fields(r.View)
	if err != nil {
		return Request{}, err
	}
	byName := make(map[string]Field, len(cat))
	for _, f := range cat {
		byName[f.Name] = f
	}
	out := r
	if out.Offset, out.Limit, err = Page(r.Offset, r.Limit); err != nil {
		return Request{}, err
	}

	if len(r.Fields) == 0 {
		out.Fields = DefaultFields(cat)
	} else {
		out.Fields = make([]string, 0, len(r.Fields))
		seen := map[string]bool{}
		for _, name := range r.Fields {
			if _, ok := byName[name]; !ok {
				return Request{}, fmt.Errorf("%w: view %s has no field %q", ErrInvalid, r.View, name)
			}
			if !seen[name] {
				seen[name] = true
				out.Fields = append(out.Fields, name)
			}
		}
	}

	if len(r.Sort) > MaxSorts {
		return Request{}, fmt.Errorf("%w: at most %d sort keys", ErrInvalid, MaxSorts)
	}
	out.Sort = slices.Clone(r.Sort)
	for _, s := range r.Sort {
		f, ok := byName[s.Field]
		if !ok {
			return Request{}, fmt.Errorf("%w: view %s has no field %q", ErrInvalid, r.View, s.Field)
		}
		if !f.Sortable {
			return Request{}, fmt.Errorf("%w: field %q is not sortable", ErrInvalid, s.Field)
		}
	}

	if len(r.Filter.Conds) > MaxConds {
		return Request{}, fmt.Errorf("%w: at most %d filter conditions", ErrInvalid, MaxConds)
	}
	out.Filter.Conds = make([]Cond, 0, len(r.Filter.Conds))
	for _, c := range r.Filter.Conds {
		f, ok := byName[c.Field]
		if !ok {
			return Request{}, fmt.Errorf("%w: view %s has no field %q", ErrInvalid, r.View, c.Field)
		}
		nc, err := c.normalise(f)
		if err != nil {
			return Request{}, err
		}
		out.Filter.Conds = append(out.Filter.Conds, nc)
	}
	return out, nil
}

func (c Cond) normalise(f Field) (Cond, error) {
	if !f.Filterable {
		return Cond{}, fmt.Errorf("%w: field %q is not filterable", ErrInvalid, f.Name)
	}
	if !slices.Contains(Ops(), c.Op) {
		return Cond{}, fmt.Errorf("%w: unknown operator %q", ErrInvalid, c.Op)
	}
	if !c.Op.allows(f.Type) {
		return Cond{}, fmt.Errorf("%w: operator %s does not apply to %s field %q", ErrInvalid, c.Op, f.Type, f.Name)
	}
	out := Cond{Field: c.Field, Op: c.Op}
	switch c.Op {
	case OpIsNull, OpNotNull:
		if c.Value != nil || len(c.Values) > 0 {
			return Cond{}, fmt.Errorf("%w: %s takes no value", ErrInvalid, c.Op)
		}
		return out, nil
	case OpIn:
		if len(c.Values) == 0 || len(c.Values) > MaxInValues {
			return Cond{}, fmt.Errorf("%w: in takes 1 to %d values", ErrInvalid, MaxInValues)
		}
		for _, v := range c.Values {
			cv, err := convert(f, v)
			if err != nil {
				return Cond{}, err
			}
			out.Values = append(out.Values, cv)
		}
		return out, nil
	default:
		if len(c.Values) > 0 {
			return Cond{}, fmt.Errorf("%w: %s takes one value", ErrInvalid, c.Op)
		}
		cv, err := convert(f, c.Value)
		if err != nil {
			return Cond{}, err
		}
		if (c.Op == OpContains || c.Op == OpNotContains || c.Op == OpPrefix) && cv == "" {
			return Cond{}, fmt.Errorf("%w: %s needs a non-empty value", ErrInvalid, c.Op)
		}
		out.Value = cv
		return out, nil
	}
}

// convert turns a decoded or parsed value into the field's Go type:
// int64, float64, string or bool.
func convert(f Field, v any) (any, error) {
	bad := func() error {
		return fmt.Errorf("%w: value %v (%T) does not fit %s field %q", ErrInvalid, v, v, f.Type, f.Name)
	}
	switch f.Type {
	case TypeString:
		s, ok := v.(string)
		if !ok {
			return nil, bad()
		}
		return s, nil
	case TypeInt, TypeTime:
		switch n := v.(type) {
		case int:
			return int64(n), nil
		case int64:
			return n, nil
		case float64:
			if n != math.Trunc(n) || math.Abs(n) > 1<<53 {
				return nil, bad()
			}
			return int64(n), nil
		case string:
			i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			if err != nil {
				return nil, bad()
			}
			return i, nil
		}
	case TypeFloat:
		switch n := v.(type) {
		case int:
			return float64(n), nil
		case int64:
			return float64(n), nil
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, bad()
			}
			return n, nil
		case string:
			x, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, bad()
			}
			return x, nil
		}
	case TypeBool:
		switch b := v.(type) {
		case bool:
			return b, nil
		case string:
			switch strings.ToLower(strings.TrimSpace(b)) {
			case "true", "1", "yes":
				return true, nil
			case "false", "0", "no":
				return false, nil
			}
		case float64:
			if b == 0 || b == 1 {
				return b == 1, nil
			}
		case int:
			if b == 0 || b == 1 {
				return b == 1, nil
			}
		case int64:
			if b == 0 || b == 1 {
				return b == 1, nil
			}
		}
	}
	return nil, bad()
}
