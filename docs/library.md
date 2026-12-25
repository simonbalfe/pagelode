---
type: Reference
title: Using PageLode as a library
description: Overview of PageLode's importable Go packages under pkg/ with an example of fetching a page.
tags: [library, go, packages]
sources:
  - resource: ../pkg/fetch/
    title: Fetch package
  - resource: ../pkg/browser/
    title: Browser client package
  - resource: ../pkg/sitemap/
    title: Site mapping package
  - resource: ../pkg/discovery/
    title: Discovery package
  - resource: ../pkg/jsscan/
    title: JavaScript endpoint scanner package
  - resource: ../pkg/emails/
    title: Email finding package
  - resource: ../pkg/batch/
    title: Batch package
  - resource: ../pkg/site/
    title: Domain triage package
  - resource: ../pkg/tech/
    title: Technology detection package
generated: { by: human:simon, at: 2026-10-20T23:51:05Z }
---
# Using PageLode as a library

The packages under `pkg/` are importable; `internal/` holds the app's CLI, HTTP API, config, and Postgres store.

| Package | Contents |
|---|---|
| `fetch` | Loader-neutral documents, sessions, and captures; the profiled HTTP loader (`NewHTTPClient`, `WithTimeout`, redirect chain in `Document.RedirectChain`); classification; the HTTP-then-browser waterfall with per-host routes and clearances (`Result.Document` and `Result.Plain` keep the raw HTML for callers); HTML-to-Markdown extraction (`ExtractHTML` with `MarkdownOptions`); the bounded concurrency `Limiter` |
| `browser` | Client for the Node browser service, which must be running from `browser-service/`; identities, proxy URL templates, the challenge `Solver`, and the CapSolver client |
| `sitemap` | Site mapping, simhash near-duplicate detection, URL shapes and templates, and `ClassifyPages` page-type selection (about, pricing, contact, products, and more) from a page's links |
| `discovery` | Data-endpoint discovery from browser captures and HAR files, with optional unverified endpoints from the page's scripts |
| `jsscan` | Pure-Go JavaScript endpoint scanner (call sites with methods, template and concatenation placeholders, Katana's endpoint regex), library-file skipping, and page script selection |
| `emails` | Email-finding crawl |
| `batch` | Two-stage bulk extraction on River job queues that writes rolling JSONL.gz files |
| `site` | Domain triage on top of the `fetch` waterfall: `New(service).Check` reports live, dead, parked, placeholder, blocked, or unrelated-redirect status with redirect type, Cloudflare, anti-bot vendor, JavaScript rendering, language, English version, DNS, and evidence; `Technologies(result)` runs `tech` on a fetch result |
| `tech` | `Detect(Input)` technology detection from HTML, headers, and cookies: Wappalyzer fingerprints plus chat, cookie consent, ecommerce, BNPL, booking, video, CDN, anti-bot, and captcha signatures |

```sh
go get github.com/simonbalfe/pagelode
```

```go
package main

import (
	"context"
	"fmt"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

func main() {
	client := fetch.NewHTTPClient("")
	doc, err := client.Fetch(context.Background(), "https://example.com", fetch.Session{})
	if err != nil {
		panic(err)
	}
	fmt.Println(doc.StatusCode, doc.Title)
}
```
