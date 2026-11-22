// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"strings"
)

// Line-diff limits for the raw-versus-rendered comparison. The comparison
// is a display aid; the per-field diff the checks use is computed by the
// crawler (service RepDiff).
const (
	// MaxDiffLines caps the lines of each side.
	MaxDiffLines = 20000
	// maxEdit bounds the Myers search; more different documents fall
	// back to marking lines that do not occur in the other document.
	maxEdit = 1500
	// longLine is the length above which a document is treated as
	// minified and broken between adjacent tags before comparing.
	longLine = 400
)

// SideLine is one line of one side of a comparison.
type SideLine struct {
	// No is the 1-based line number in this side.
	No   int    `json:"no"`
	Text string `json:"text"`
	// Changed marks a line the other side does not have.
	Changed bool `json:"changed,omitempty"`
}

// splitLines splits a document into lines, breaking between adjacent
// tags first when it has very long lines (minified HTML or a serialised
// DOM), and reports whether it did.
func splitLines(doc string) ([]string, bool) {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	lines := strings.Split(doc, "\n")
	broken := false
	for _, l := range lines {
		if len(l) > longLine {
			broken = true
			break
		}
	}
	if broken {
		lines = strings.Split(strings.ReplaceAll(doc, "><", ">\n<"), "\n")
	}
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, broken
}

// diffLines marks the lines of a and b that are not in a longest common
// subsequence (Myers' algorithm, bounded by maxEdit edits). Lines are
// compared with surrounding spaces trimmed, so a change of indentation
// alone is not a change.
func diffLines(a, b []string) (ma, mb []bool) {
	ma, mb = make([]bool, len(a)), make([]bool, len(b))
	ka, kb := keys(a), keys(b)
	if !myers(ka, kb, ma, mb) {
		// Too different for a bounded search: mark lines that do not
		// occur in the other document at all.
		marks(ka, kb, ma)
		marks(kb, ka, mb)
	}
	return ma, mb
}

func keys(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimSpace(l)
	}
	return out
}

func marks(a, b []string, m []bool) {
	n := map[string]int{}
	for _, s := range b {
		n[s]++
	}
	for i, s := range a {
		if n[s] > 0 {
			n[s]--
			continue
		}
		m[i] = true
	}
}

// myers fills ma and mb with the lines outside a shortest edit script.
// It returns false when more than maxEdit edits would be needed. Common
// leading and trailing lines are matched first; the trace keeps 2d+1
// entries per step, so memory stays under maxEdit squared integers.
func myers(a, b []string, ma, mb []bool) bool {
	lo := 0
	for lo < len(a) && lo < len(b) && a[lo] == b[lo] {
		lo++
	}
	ha, hb := len(a), len(b)
	for ha > lo && hb > lo && a[ha-1] == b[hb-1] {
		ha--
		hb--
	}
	a, b = a[lo:ha], b[lo:hb]
	n, m := len(a), len(b)
	maxD := min(n+m, maxEdit)
	off := maxD + 1
	v := make([]int, 2*maxD+3)
	var trace [][]int
	found := -1
	for d := 0; d <= maxD && found < 0; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
		// The state after step d: diagonals -d..d.
		snap := make([]int, 2*d+1)
		copy(snap, v[off-d:off+d+1])
		trace = append(trace, snap)
	}
	if found < 0 {
		return false
	}
	at := func(d, k int) int { return trace[d][k+d] }
	x, y := n, m
	for d := found; d > 0; d-- {
		k := x - y
		var pk int
		if k == -d || (k != d && at(d-1, k-1) < at(d-1, k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(d-1, pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
		}
		if x == px {
			mb[lo+py] = true // b[py] was inserted
		} else {
			ma[lo+px] = true // a[px] was deleted
		}
		x, y = px, py
	}
	return true
}

// compareDocs turns two documents into the two sides of a comparison.
func compareDocs(raw, rendered string) (left, right []SideLine, reformatted, cut bool) {
	a, ra := splitLines(raw)
	b, rb := splitLines(rendered)
	if len(a) > MaxDiffLines {
		a, cut = a[:MaxDiffLines], true
	}
	if len(b) > MaxDiffLines {
		b, cut = b[:MaxDiffLines], true
	}
	ma, mb := diffLines(a, b)
	left = make([]SideLine, len(a))
	for i, l := range a {
		left[i] = SideLine{No: i + 1, Text: l, Changed: ma[i]}
	}
	right = make([]SideLine, len(b))
	for i, l := range b {
		right[i] = SideLine{No: i + 1, Text: l, Changed: mb[i]}
	}
	return left, right, ra || rb, cut
}
