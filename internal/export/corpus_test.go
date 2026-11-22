// SPDX-License-Identifier: Apache-2.0

package export

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCorpusFileName(t *testing.T) {
	safe := regexp.MustCompile(`^[a-z0-9-]+-[0-9a-f]{8}\.md$`)
	for _, u := range []string{"https://example.com/", "https://example.com/products/widget-a", "https://example.com/caf%C3%A9?x=1&y=2",
		"https://example.com/../../etc/passwd", "https://EXAMPLE.com/" + strings.Repeat("a/", 200), "not a url \\ :*?"} {
		name := CorpusFileName(u)
		assert.Regexp(t, safe, name, u)
		assert.LessOrEqual(t, len(name), MaxSlug+12, u)
		assert.Equal(t, name, CorpusFileName(u), "stable")
	}
	assert.Equal(t, "example-com-products-widget-a-", CorpusFileName("https://example.com/products/widget-a")[:30])
	assert.NotEqual(t, CorpusFileName("https://example.com/a?b"), CorpusFileName("https://example.com/a-b"), "the hash keeps similar slugs apart")
}

func TestYAMLString(t *testing.T) {
	assert.Equal(t, `"a \"quoted\" <title> & more\n"`, yamlString("a \"quoted\" <title> & more\n"))
}
