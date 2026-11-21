// SPDX-License-Identifier: Apache-2.0

package query

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEveryViewHasACatalogue(t *testing.T) {
	for _, v := range Views() {
		cat, err := Fields(v)
		require.NoError(t, err, v)
		require.NotEmpty(t, DefaultFields(cat), "view %s has no default fields", v)
		seen := map[string]bool{}
		for _, f := range cat {
			require.True(t, isIdent(f.Name), "field name %q must be snake_case", f.Name)
			require.False(t, seen[f.Name], "duplicate field %s.%s", v, f.Name)
			seen[f.Name] = true
			require.NotEmpty(t, f.Doc)
		}
	}
	_, err := Fields("nope")
	require.ErrorIs(t, err, ErrInvalid)
}

func TestValidateDefaults(t *testing.T) {
	r, err := Request{View: ViewURLs}.Validate()
	require.NoError(t, err)
	require.Equal(t, DefaultLimit, r.Limit)
	require.Contains(t, r.Fields, "url")
	require.Contains(t, r.Fields, "status_code")
}

func TestValidateConvertsValues(t *testing.T) {
	r, err := Request{View: ViewURLs, Filter: Filter{Conds: []Cond{
		{Field: "status_code", Op: OpGe, Value: float64(400)},
		{Field: "indexable", Op: OpEq, Value: "false"},
		{Field: "title", Op: OpContains, Value: "widget"},
		{Field: "depth", Op: OpIn, Values: []any{"1", 2, float64(3)}},
		{Field: "canonical", Op: OpIsNull},
		{Field: "in_sitemap", Op: OpEq, Value: 1},
	}}}.Validate()
	require.NoError(t, err)
	require.Equal(t, int64(400), r.Filter.Conds[0].Value)
	require.Equal(t, false, r.Filter.Conds[1].Value)
	require.Equal(t, "widget", r.Filter.Conds[2].Value)
	require.Equal(t, []any{int64(1), int64(2), int64(3)}, r.Filter.Conds[3].Values)
	require.Equal(t, true, r.Filter.Conds[5].Value)
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]Request{
		"unknown view":           {View: "users; DROP TABLE urls"},
		"unknown field":          {View: ViewURLs, Fields: []string{"url", "password"}},
		"sql in field":           {View: ViewURLs, Fields: []string{"url) FROM urls; --"}},
		"unknown sort field":     {View: ViewURLs, Sort: []Sort{{Field: "1; DROP TABLE urls"}}},
		"unsortable field":       {View: ViewLinks, Sort: []Sort{{Field: "alt"}}},
		"unknown filter field":   {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "secret", Op: OpEq, Value: "x"}}}},
		"unknown operator":       {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "url", Op: "LIKE", Value: "x"}}}},
		"contains on int":        {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "status_code", Op: OpContains, Value: "4"}}}},
		"string for int":         {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "status_code", Op: OpEq, Value: "abc"}}}},
		"fraction for int":       {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "status_code", Op: OpEq, Value: 200.5}}}},
		"bad bool":               {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "indexable", Op: OpEq, Value: "maybe"}}}},
		"int 2 for bool":         {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "indexable", Op: OpEq, Value: 2}}}},
		"NaN for float":          {View: ViewSitemap, Filter: Filter{Conds: []Cond{{Field: "priority", Op: OpGt, Value: math.NaN()}}}},
		"null with value":        {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "title", Op: OpIsNull, Value: "x"}}}},
		"empty in":               {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "depth", Op: OpIn}}}},
		"empty contains":         {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "title", Op: OpContains, Value: ""}}}},
		"negative offset":        {View: ViewURLs, Offset: -1},
		"limit too large":        {View: ViewURLs, Limit: MaxLimit + 1},
		"negative limit":         {View: ViewURLs, Limit: -5},
		"unfilterable field":     {View: ViewFindings, Filter: Filter{Conds: []Cond{{Field: "observed", Op: OpEq, Value: "x"}}}},
		"too many sort keys":     {View: ViewURLs, Sort: []Sort{{Field: "url"}, {Field: "depth"}, {Field: "title"}, {Field: "host"}, {Field: "id"}}},
		"value for single op in": {View: ViewURLs, Filter: Filter{Conds: []Cond{{Field: "depth", Op: OpEq, Values: []any{1}}}}},
	}
	for name, r := range cases {
		_, err := r.Validate()
		require.ErrorIs(t, err, ErrInvalid, name)
	}
}

func TestParseCond(t *testing.T) {
	cases := map[string]Cond{
		"status_code>=400":              {Field: "status_code", Op: OpGe, Value: "400"},
		"status_code<300":               {Field: "status_code", Op: OpLt, Value: "300"},
		"status_code!=200":              {Field: "status_code", Op: OpNe, Value: "200"},
		"title~a=b":                     {Field: "title", Op: OpContains, Value: "a=b"},
		"title!~draft":                  {Field: "title", Op: OpNotContains, Value: "draft"},
		"url^=http://x/":                {Field: "url", Op: OpPrefix, Value: "http://x/"},
		"indexable=false":               {Field: "indexable", Op: OpEq, Value: "false"},
		"canonical:null":                {Field: "canonical", Op: OpIsNull},
		"h1:notnull":                    {Field: "h1", Op: OpNotNull},
		"content_type:in:text/html,a/b": {Field: "content_type", Op: OpIn, Values: []any{"text/html", "a/b"}},
		"depth:in:1, 2":                 {Field: "depth", Op: OpIn, Values: []any{"1", "2"}},
	}
	for in, want := range cases {
		got, err := ParseCond(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got, in)
	}
	for _, bad := range []string{"", "=x", "no operator", "Bad-Field=1", "a b=1"} {
		_, err := ParseCond(bad)
		require.ErrorIs(t, err, ErrInvalid, bad)
	}
}

func TestParseSort(t *testing.T) {
	s, err := ParseSort("-status_code")
	require.NoError(t, err)
	require.Equal(t, Sort{Field: "status_code", Desc: true}, s)
	s, err = ParseSort("url")
	require.NoError(t, err)
	require.Equal(t, Sort{Field: "url"}, s)
	_, err = ParseSort("url desc")
	require.ErrorIs(t, err, ErrInvalid)
}

func TestPage(t *testing.T) {
	o, l, err := Page(10, 0)
	require.NoError(t, err)
	require.Equal(t, 10, o)
	require.Equal(t, DefaultLimit, l)
	_, _, err = Page(0, MaxLimit+1)
	require.ErrorIs(t, err, ErrInvalid)
}
