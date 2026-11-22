// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"regexp"
	"strings"
	"unicode"
)

// Parity compares a Markdown file a site serves (negotiated with Accept:
// text/markdown, linked as an alternate, or a .md twin) with the main
// content this tool extracted from the page's HTML (handoff section 9,
// Markdown parity). The algorithm is deterministic:
//
//  1. Both texts are reduced to words: Markdown syntax is removed (link
//     and image targets, emphasis and heading markers, table pipes,
//     fences), text is lower-cased and split on anything that is not a
//     letter or a digit.
//  2. Coverage is the share of the HTML main content's distinct word
//     3-grams (single words when it has fewer than three) that also occur
//     in the served Markdown. 1 means every phrase of the main content is
//     there; extra text in the served file does not lower it.
//  3. A section is missing when a heading of the main content (ATX "#"
//     headings of the extracted Markdown) appears neither as a heading
//     nor as a phrase in the served Markdown, compared as normalised
//     words.
//
// Whether a coverage is "materially different" is the rule's threshold
// (MARKDOWN_PARITY_GAP), not part of the comparison.
type ParityResult struct {
	// Compared is false when either side is empty; Note says why.
	Compared bool     `json:"compared"`
	Note     string   `json:"note,omitempty"`
	Coverage float64  `json:"coverage"`
	Missing  []string `json:"missing_sections,omitempty"`
	// MainShingles is the number of distinct phrases compared.
	MainShingles int `json:"main_shingles"`
}

var (
	mdImage   = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLink    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdRefDef  = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]:\s*\S+.*$`)
	mdHeading = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$`)
	mdURL     = regexp.MustCompile(`<?https?://[^\s>)]+>?`)
)

// Words reduces Markdown to lower-case words.
func Words(md string) []string {
	s := mdImage.ReplaceAllString(md, "$1")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdRefDef.ReplaceAllString(s, "")
	s = mdURL.ReplaceAllString(s, " ")
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Headings returns the ATX headings of a Markdown text, in order.
func Headings(md string) []string {
	var out []string
	inFence := false
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := mdHeading.FindStringSubmatch(line); m != nil {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

func shingles(words []string) map[string]bool {
	set := map[string]bool{}
	if len(words) < 3 {
		for _, w := range words {
			set[w] = true
		}
		return set
	}
	for i := 0; i+3 <= len(words); i++ {
		set[words[i]+" "+words[i+1]+" "+words[i+2]] = true
	}
	return set
}

// Parity compares served Markdown with the extracted main content.
func Parity(served, main string) ParityResult {
	mainWords, servedWords := Words(main), Words(served)
	switch {
	case len(mainWords) == 0:
		return ParityResult{Note: "the page's main content is empty"}
	case len(servedWords) == 0:
		return ParityResult{Note: "the served Markdown is empty"}
	}
	want := shingles(mainWords)
	have := shingles(servedWords)
	if len(mainWords) < 3 {
		have = map[string]bool{}
		for _, w := range servedWords {
			have[w] = true
		}
	}
	found := 0
	for s := range want {
		if have[s] {
			found++
		}
	}
	res := ParityResult{Compared: true, Coverage: float64(found) / float64(len(want)), MainShingles: len(want)}
	servedText := " " + strings.Join(servedWords, " ") + " "
	servedHeads := map[string]bool{}
	for _, h := range Headings(served) {
		servedHeads[strings.Join(Words(h), " ")] = true
	}
	seen := map[string]bool{}
	for _, h := range Headings(main) {
		norm := strings.Join(Words(h), " ")
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		if !servedHeads[norm] && !strings.Contains(servedText, " "+norm+" ") {
			res.Missing = append(res.Missing, h)
		}
	}
	return res
}
