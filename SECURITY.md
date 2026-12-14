# Security policy

## Supported versions

Security fixes go into the latest release. PeakFocal Crawler is at 0.1.0; there are no older supported lines.

## Reporting a vulnerability

Please do not open a public issue. Report it privately through GitHub's private vulnerability reporting on this repository (the **Security** tab, then **Report a vulnerability**), or by email to srini@peakfocal.com if that is not available to you. Include the version (`peakfocal version`), the platform, what an attacker can do and how to reproduce it. You should get an answer within a week; fixes are released as soon as they are ready, with credit if you want it.

## What is in scope

PeakFocal fetches untrusted web content, so these matter most:

- Escaping the network policy: making a `strict` crawl, a redirect or a renderer subrequest reach loopback, private, link-local or cloud metadata addresses.
- Crawled content running in the desktop app's window, or crawled HTML in a report escaping its sandbox.
- An MCP tool call reaching outside the data or export directory, running commands, or changing the network policy.
- Secrets (passwords, proxy credentials, secret headers, API keys) written to a crawl file, a profile, a log or anything sent to an LLM provider.
- Parsing crashes or resource exhaustion from a hostile site beyond the documented limits (20 MB per response, 30 s per request).
- The release pipeline: tampering with archives, installers or the checksums file.

Out of scope: attacks that need an already compromised machine or a malicious local profile you chose to load, and a site's own behaviour towards its visitors.

## Design notes

PeakFocal has no telemetry and makes no network connections except the ones listed in [docs/user/faq.md](docs/user/faq.md). The threat model and safety rules are in docs/HANDOFF.md section 12 and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).
