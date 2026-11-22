// SPDX-License-Identifier: Apache-2.0

package markdown

import "unicode/utf8"

// TokenHeuristic describes how EstimateTokens counts, for reports and
// stored records. Counts are estimates, never a tokenizer's output.
const TokenHeuristic = "estimate: characters / 4, rounded up (OpenAI's rule of thumb for English text; " +
	"https://help.openai.com/en/articles/4936856-understanding-and-counting-tokens)"

// TokenEstimateURL is the source of the heuristic.
const TokenEstimateURL = "https://help.openai.com/en/articles/4936856-understanding-and-counting-tokens"

// EstimateTokens estimates the tokens a language model would read for s:
// its characters (Unicode code points) divided by four, rounded up.
// OpenAI documents "one token generally corresponds to ~4 characters of
// text for common English text"; real tokenizers differ by model and
// language, and markup or non-English text usually costs more tokens per
// character, so every count is labelled an estimate.
func EstimateTokens(s string) int64 {
	n := int64(utf8.RuneCountInString(s))
	return (n + 3) / 4
}

// EstimateTokensBytes is EstimateTokens for a byte slice.
func EstimateTokensBytes(b []byte) int64 {
	n := int64(utf8.RuneCount(b))
	return (n + 3) / 4
}
