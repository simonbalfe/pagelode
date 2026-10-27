---
type: Reference
title: HTTP API
description: Endpoints, request fields and response shape of the pagelode serve HTTP API and their CLI equivalents.
tags: [api, http, extract]
sources:
  - resource: ../internal/api/
    title: API server package
generated: { by: human:simon, at: 2026-10-25T21:59:27Z }
---
# HTTP API

`pagelode serve` starts the API on `PORT` (default `8083`).

```sh
curl -sS http://localhost:8083/extract \
  -H 'content-type: application/json' \
  -d '{"url":"https://example.com"}'
```

The `/extract` response contains:

- `content`: the page as clean Markdown
- `title`: the page title
- `links`: same-site links found on the page
- `provider`: the loader that succeeded, or for a `failed` or `dead` result the last loader that ran
- `attempts`: what PageLode tried and why it escalated, including the anti-bot vendor seen on each response (`antiBot`, for example `cloudflare` or `datadome`)

`maxChars` limits the returned Markdown in Unicode characters. It defaults to 12000; `0` returns the whole page. A negative value returns `400`.

`mode` is `auto` (default), `article`, or `full`; see [content extraction](architecture.md#content-extraction). An unknown value returns `400`.

`scroll` is the number of screens (0 to 50, default 0) the browser scrolls before extraction so lazily loaded sections appear. It only affects pages rendered in the browser. A value outside the range returns `400`.

`engine` is `auto` (default: HTTP first, browser when needed), `http` (never render; a page that needs the browser returns `outcome: "needs_browser"`), or `browser` (always render, skipping HTTP). An unknown value returns `400`.

`waitFor` is a CSS selector (at most 500 characters) the browser waits up to 10 s for before reading a rendered page, for example `"a[href^='tel:'],a[href^='mailto:']"` on directories that load contacts late. It only affects pages rendered in the browser.

When the browser-like HTTP request gets HTTP 403, 429, or 503, PageLode retries once with a plain HTTP/1.1 client (`provider: "plain"`) before rendering, because some sites block clients that imitate Chrome but serve plain ones.

PDF responses return their text with `contentType: "pdf"`. Text comes from `pdftotext` (poppler-utils), which must be on `PATH`; the Docker image installs it. A PDF with no text layer returns `outcome: "scanned_pdf"`.

The API serves the same operations as the CLI:

| Endpoint | CLI equivalent | Body |
|---|---|---|
| `POST /extract` | `pagelode <URL>` | `{"url", "maxChars", "mode", "scroll", "engine", "waitFor"}` |
| `POST /map` | `pagelode map` | `{"url", "limit", "maxDurationMs", "subdomains", "include", "exclude", "depth", "render", "explore"}` |
| `POST /discover` | `pagelode map endpoints` | `{"url", "waitMs", "profile", "stealth", "verbose"}` or `{"har"}` for an offline capture |
| `POST /emails` | `pagelode emails` | `{"url", "maxPages", "maxEmails", "maxDurationMs", "profile", "render"}` |
| `POST /google` | `pagelode google` | `{"query", "aiOverview"}` |
| `GET /healthz` | none | none |

`extract batch`, `emails --input`, `profile login`, and `version` have no API form. Request fields, status codes, and response formats are described in [site mapping](map.md), [endpoint discovery](discovery.md), [email finding](emails.md), and [Google search](google.md).
