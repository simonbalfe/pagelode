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
- `redirectChain`: when the page was loaded over plain HTTP, the requested URL followed by every redirect hop (at most 10 redirects); omitted otherwise
- `variants`: with `toggles`, one `{label, content}` per captured switch state, such as `monthly` and `annual`, each as clean Markdown; omitted otherwise
- `tech`: with `tech`, the technologies detected on the fetched page as `{name, category, confidence, evidence}`; see [technology detection](check.md#technology-detection). Omitted otherwise

`maxChars` limits the returned Markdown in Unicode characters. It defaults to 12000; `0` returns the whole page. A negative value returns `400`.

`mode` is `auto` (default), `article`, or `full`; see [content extraction](architecture.md#content-extraction). An unknown value returns `400`.

`scroll` is the number of screens (0 to 50, default 0) the browser scrolls before extraction so lazily loaded sections appear. It only affects pages rendered in the browser. A value outside the range returns `400`.

`engine` is `auto` (default: HTTP first, browser when needed), `http` (never render; a page that needs the browser returns `outcome: "needs_browser"`), or `browser` (always render, skipping HTTP). An unknown value returns `400`.

`waitFor` is a CSS selector (at most 500 characters) the browser waits up to 10 s for before reading a rendered page, for example `"a[href^='tel:'],a[href^='mailto:']"` on directories that load contacts late. It only affects pages rendered in the browser.

When the browser-like HTTP request gets HTTP 403, 429, or 503, PageLode retries once with a plain HTTP/1.1 client (`provider: "plain"`) before rendering, because some sites block clients that imitate Chrome but serve plain ones.

PDF responses return their text with `contentType: "pdf"`. Text comes from `pdftotext` (poppler-utils), which must be on `PATH`; the Docker image installs it. A PDF with no text layer returns `outcome: "scanned_pdf"`.

`imageAlt` (default `false`) writes each image that has alt text as `[img: alt]` inline. `keepChrome` (default `false`) appends the page header and navigation text as `## Header` and the footer text as `## Footer` instead of dropping them, after `maxChars` truncation. Both apply to `content` and every variant. Contacts already present in the kept header or footer are not repeated under `## Contacts outside the main content`.

`toggles` (default `false`) skips HTTP, renders in the browser, clicks the page's monthly/annual style switch, and returns each state in `variants`; see [toggle capture](browser-service.md#toggle-capture). Combining it with `engine: "http"` returns `400`.

`blockAssets` (default `false`) makes every browser render of the request skip images, fonts, media, and video hosts, including scrolled and toggled renders; see [asset blocking](browser-service.md#asset-blocking). `/check` and `/map` take the same field. `PAGELODE_BROWSER_BLOCK_ASSETS=true` turns it on for every request.

`tech` (default `false`) adds the `tech` array, detected from the HTML, headers, and cookies the extraction already fetched; it costs no extra request.

The API serves the same operations as the CLI:

| Endpoint | CLI equivalent | Body |
|---|---|---|
| `POST /extract` | `pagelode <URL>` | `{"url", "maxChars", "mode", "scroll", "engine", "waitFor", "imageAlt", "keepChrome", "toggles", "blockAssets", "tech"}` |
| `POST /check` | `pagelode check` | `{"url", "tech", "english", "noRender", "blockAssets"}` |
| `POST /map` | `pagelode map` | `{"url", "limit", "maxDurationMs", "subdomains", "include", "exclude", "depth", "render", "explore", "types", "blockAssets"}` |
| `POST /discover` | `pagelode map endpoints` | `{"url", "waitMs", "profile", "stealth", "scripts", "verbose"}` or `{"har", "scripts"}` for an offline capture |
| `POST /emails` | `pagelode emails` | `{"url", "maxPages", "maxEmails", "maxDurationMs", "profile", "render", "addresses"}` |
| `POST /google` | `pagelode google` | `{"query", "aiOverview"}` |
| `GET /healthz` | none | none |

`extract batch`, `emails --input`, `profile login`, and `version` have no API form. Request fields, status codes, and response formats are described in [domain checks](check.md), [site mapping](map.md), [endpoint discovery](discovery.md), [email finding](emails.md), and [Google search](google.md).
