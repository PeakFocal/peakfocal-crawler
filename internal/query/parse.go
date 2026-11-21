// SPDX-License-Identifier: Apache-2.0

package query

import (
	"fmt"
	"strings"
)

// ParseCond parses the compact filter syntax the CLI and MCP accept:
//
//	status_code>=400      title~widget (contains)    url^=https://a/ (prefix)
//	indexable=false       title!~draft (not contains) canonical:null
//	status_code!=200      content_type:in:text/html,application/pdf
//	h1:notnull
//
// Values are strings; Request.Validate converts them to the field type.
func ParseCond(s string) (Cond, error) {
	s = strings.TrimSpace(s)
	for _, suffix := range []struct {
		text string
		op   Op
	}{{":null", OpIsNull}, {":notnull", OpNotNull}} {
		if f, ok := strings.CutSuffix(s, suffix.text); ok && isIdent(f) {
			return Cond{Field: f, Op: suffix.op}, nil
		}
	}
	if f, vals, ok := strings.Cut(s, ":in:"); ok && isIdent(f) {
		var vs []any
		for _, v := range strings.Split(vals, ",") {
			vs = append(vs, strings.TrimSpace(v))
		}
		return Cond{Field: f, Op: OpIn, Values: vs}, nil
	}
	// Longest operators first.
	for _, op := range []struct {
		text string
		op   Op
	}{{">=", OpGe}, {"<=", OpLe}, {"!=", OpNe}, {"!~", OpNotContains}, {"^=", OpPrefix}, {"=", OpEq}, {"<", OpLt}, {">", OpGt}, {"~", OpContains}} {
		if i := strings.Index(s, op.text); i > 0 {
			f := strings.TrimSpace(s[:i])
			if !isIdent(f) {
				continue
			}
			return Cond{Field: f, Op: op.op, Value: s[i+len(op.text):]}, nil
		}
	}
	return Cond{}, fmt.Errorf("%w: cannot parse filter %q", ErrInvalid, s)
}

// ParseSort parses "field" (ascending) or "-field" (descending).
func ParseSort(s string) (Sort, error) {
	s = strings.TrimSpace(s)
	desc := strings.HasPrefix(s, "-")
	f := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	if !isIdent(f) {
		return Sort{}, fmt.Errorf("%w: cannot parse sort %q", ErrInvalid, s)
	}
	return Sort{Field: f, Desc: desc}, nil
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}
