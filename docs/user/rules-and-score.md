# Rules and the AI Readiness score

## Findings

A finding is one rule that fired, with every URL it fired on. Each has an id, a category, a severity (`error`, `warning` or `notice`), its URLs, what was observed with evidence (the raw or rendered value that triggered it), the rule, why it matters, how to fix it and how a re-crawl can confirm the fix. Every rule links to the search engine documentation or published standard it rests on; PeakFocal does not invent SEO rules.

Deterministic findings come from the crawl data alone and are reproducible: the same crawl file gives the same findings. Inferred assessments (from the optional `assess` command, using a language model) are stored and reported separately, carry a confidence, and never count toward the score.

Thresholds (such as the longest title) are defaults, not facts. Change them in a profile (`[rules]` in the [configuration](configuration.md)) or with `peakfocal findings <file> --rerun --threshold RULE_ID.name=value`, and turn rules off with `--disable RULE_ID`.

The full catalogue, generated from the code, with each rule's severity, category, thresholds and documentation links: [docs/RULES.md](../RULES.md).

## The AI Readiness score

`peakfocal report` computes a 0 to 100 score in four categories: AI crawler access, content extractability, structured data and internal discoverability. Only deterministic findings count. A check that could not run (for example rendering checks in a crawl without rendering) is listed as not assessed rather than passed or failed. Two reports from one crawl file give the same score.

The weights and the reasoning behind them are in the rubric: [docs/RUBRIC.md](../RUBRIC.md). They are proposed and await the owner's approval; `--rubric file.json` scores with your own rubric.

What the score is not: it is this tool's own diagnostic framework. It does not predict search rankings, AI citations or whether any AI system will use a site.

## AI access and robots.txt

The AI access audit reads robots.txt for the AI user agents in an editable data file (each entry names its vendor documentation and the date it was checked), plus usage-preference signals (`Content-Signal`, `Content-Usage`) and llms.txt. robots.txt and usage preferences state a site owner's wishes; they do not guarantee that a crawler stays out, that content is or is not used for training, or that a site is cited. Findings about llms.txt are notices only, because publishing one does not make any AI system use or cite a site.
