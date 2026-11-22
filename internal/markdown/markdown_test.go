// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const article = `<!DOCTYPE html><html><head><title>Lemon cake</title></head><body>
<nav><a href="/">Home</a> <a href="/about">About</a> <a href="/shop">Shop</a></nav>
<article>
<h1>Lemon cake</h1>
<p>Lemon cake is a simple bake that rewards patience. Cream the butter and sugar until pale,
then add the eggs one at a time, beating well after each one so the batter stays smooth.</p>
<h2>Ingredients</h2>
<ul><li>200 g butter</li><li>200 g sugar</li><li>4 eggs</li><li>2 lemons</li></ul>
<p>Fold in the flour and the zest of both lemons. Bake for forty minutes and test with a skewer.
While it is still warm, pour over a syrup made from the lemon juice and more sugar. See the
<a href="/recipes/syrup">syrup recipe</a> for the details and some <em>important</em> tips.</p>
</article>
<footer>Copyright Acme Widgets. All rights reserved.</footer>
</body></html>`

func TestExtractKeepsMainContent(t *testing.T) {
	u, err := url.Parse("http://127.0.0.1/recipes/lemon-cake")
	require.NoError(t, err)
	res, err := Extract(context.Background(), strings.NewReader(article), u)
	require.NoError(t, err)
	require.False(t, res.LowConfidence)
	require.Equal(t, MethodReadability, res.Method)
	require.Contains(t, res.Markdown, "## Ingredients")
	require.Contains(t, res.Markdown, "- 200 g butter")
	require.Contains(t, res.Markdown, "[syrup recipe](http://127.0.0.1/recipes/syrup)")
	require.Contains(t, res.Markdown, "*important*")
	require.NotContains(t, res.Markdown, "All rights reserved", "footer boilerplate removed")
}

func TestExtractEmptyPage(t *testing.T) {
	u, err := url.Parse("http://127.0.0.1/empty")
	require.NoError(t, err)
	res, err := Extract(context.Background(), strings.NewReader("<html><body><div id=root></div></body></html>"), u)
	require.NoError(t, err)
	require.True(t, res.LowConfidence)
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Convert(ctx, "<p>x</p>")
	require.ErrorIs(t, err, context.Canceled)
}

func TestTooLarge(t *testing.T) {
	require.Empty(t, TooLarge(MaxExtractBytes))
	require.Empty(t, TooLarge(0))
	require.Contains(t, TooLarge(MaxExtractBytes+1), "4 MB limit")
}
