---
type: Reference
title: PageLode architecture
description: Internal design of PageLode covering the request lifecycle, loaders, browser service boundary, classification, extraction, concurrency and deployment.
tags: [architecture, fetch, browser, deployment]
sources:
  - resource: ../pkg/fetch/
    title: Extraction core
  - resource: ../pkg/browser/
    title: Browser service client
  - resource: ../internal/
    title: CLI, API and store wiring
  - resource: ../browser-service/src/
    title: Node browser service
  - resource: ../compose.yaml
    title: Compose deployment
generated: { by: anthropic/claude-opus, at: 2026-10-27T21:00:00Z }
---
# PageLode architecture

This document describes PageLode's internal design, request lifecycle, browser boundary, escalation policy, and operational limits.

## Design goals

PageLode is designed around five constraints:

- Keep orchestration and extraction in Go.
- Use the cheapest loader capable of returning real content.
- Run every browser in one place: the Node browser service.
- Never accept a challenge page or empty application shell as successful content.
- Bound request size, execution time, queue depth, browser concurrency, and output size.

## System overview

![PageLode extract components: callers, Go service, HTTP and browser engines, outside services, and Postgres](assets/extract-architecture.svg)

The orchestrator tries the engines in order: 1 replay, 2 HTTP (with one plain HTTP/1.1 retry when HTTP is blocked), 3 Lightpanda, 4 Patchright, 5 CapSolver. Batch workers skip Lightpanda. The [extraction algorithm](#extraction-algorithm) gives every step and exit.

```mermaid
flowchart LR
    Caller[API client] --> API[Go HTTP API]
    API --> Limit[Extraction limiter]
    Limit --> Route[Route memory + clearances]
    Route <--> State[(Postgres, when PAGELODE_DATABASE_URL is set)]
    Route --> Orchestrator[Waterfall orchestrator]

    Orchestrator --> TLS[tls-client: replay and HTTP]
    Orchestrator --> Captcha[Go captcha wrapper]
    Captcha --> Bridge[Go browser client + identities]
    Bridge <-->|HTTP JSON| Service[Node browser service]
    Service --> Patchright[Patchright + Chrome]
    Orchestrator --> Solver[CapSolver API]
    Solver --> Solved[Solved session over tls-client]

    TLS --> Classifier[Response classifier]
    Patchright --> Classifier
    Solved --> Classifier
    Classifier --> Extractor[Go content extraction]
    Extractor --> Result[Markdown + links + evidence]
    Result --> Caller
```

The Go process owns every product decision, including proxy sessions and identity rotation. The browser service can render a URL and return browser facts (HTML, cookies, headers, a remaining challenge), but it cannot choose targets, select routes, extract content, or decide whether a result is acceptable. The same application graph serves one-shot CLI requests and the long-running HTTP API.

## Extraction algorithm

This is the full path of one `POST /extract` or `pagelode <URL>` request, in the order `fetch.Service.Extract` (`pkg/fetch/orchestrator.go`) runs it. Every fetch below is an *attempt*: it is classified (see [classification](#classification)), recorded in `attempts`, and, when accepted, passed to *resolve* (step 5).

```mermaid
flowchart TD
    Start[Request] --> Validate{"Valid URL, mode, engine, scroll, waitFor?"}
    Validate -- No --> Bad[400 / error]
    Validate -- Yes --> Slot{Extraction slot free?}
    Slot -- No --> Busy[429]
    Slot -- Yes --> Engine{engine}
    Engine -- browser --> Chrome
    Engine -- "auto or http" --> Replay{Stored clearance for host?}
    Replay -- "yes, resolves" --> Done[Return result]
    Replay -- "no or fails" --> Route{Host remembered as needing Chrome?}
    Route -- yes --> Chrome
    Route -- no --> TLS[HTTP attempt: Chrome TLS profile]
    TLS -- "rejected certificate" --> Failed[Return failed]
    TLS -- "accepted and resolves" --> Done
    TLS -- "blocked with 403, 429, 503" --> Plain[Plain HTTP/1.1 attempt]
    Plain -- resolves --> Done
    Plain -- "does not resolve" --> Next
    TLS -- dead --> Dead[Return dead]
    TLS -- "non-HTML that cannot be read" --> Failed
    TLS -- "held, needs render, blocked, retryable, error" --> Next{engine = http?}
    Next -- yes --> HTTPOnly["Return held HTTP content, or needs_browser"]
    Next -- no --> LP{"Lightpanda configured and page was a shell or held?"}
    LP -- "yes, resolves" --> Done
    LP -- "no or not resolved" --> DD{"DataDome block and CapSolver solves it?"}
    DD -- "yes, resolves" --> Done
    DD -- "no or not resolved" --> Chrome[Patchright render]
    Chrome -- resolves --> Remember[Remember Chrome route and clearance] --> Done
    Chrome -- dead --> Dead
    Chrome -- "not resolved" --> Solver{"CapSolver configured, not tried, nothing held, vendor supported?"}
    Solver -- "yes, resolves" --> Done
    Solver -- "no or not resolved" --> Settle{HTTP content held?}
    Settle -- yes --> Held[Return held HTTP content]
    Settle -- no --> Failed
```

1. **Validate.** The URL must be absolute HTTP(S) (a bare domain gets `https://`). `mode` must be `auto`, `article`, or `full`; `engine` must be `auto`, `http`, or `browser`; `scroll` must be 0 to 50; `waitFor` at most 500 characters; `maxChars` not negative. Anything else is a `400` (API) or an error (CLI).
2. **Admit.** The extraction limiter grants a slot or queues the request; a full queue returns `429`. See [concurrency](#concurrency-and-backpressure).
3. **Pick the engine.** `engine: "browser"` skips straight to Patchright (step 10). `auto` and `http` continue below.
4. **Replay.** If a browser render stored a clearance (cookies, user agent, headers) for this host, fetch over tls-client with it (provider `replay`). A resolved page or a `dead` page ends the request; otherwise the clearance is forgotten and the request continues.
5. **Resolve** (runs after every accepted attempt):
   - **PDF:** text through `pdftotext -layout`. Text returns `contentType: "pdf"`; no text layer returns `scanned_pdf`; a `pdftotext` error returns `failed`. A PDF never goes to a browser.
   - **Text:** returned as is; empty text continues as unresolved.
   - **HTML:** run [content extraction](#content-extraction). Empty Markdown marks the attempt `empty` and continues. An HTTP page that may be incomplete is *held* instead of returned: a thin page (under 500 readable characters with three or more `script[src]`, outcome `thin`) or a client-rendered app when a browser is configured. A held page is later returned if no render beats it (step 12).
   - Otherwise the Markdown, title, links, and attempts are returned with `outcome: "ok"`.
6. **Skip HTTP for known hosts.** A host remembered as needing Patchright (route memory or `PAGELODE_PROTECTED_DOMAINS`) skips steps 7 and 8.
7. **HTTP attempt** (provider `tls`): tls-client with a Chrome 150 TLS and HTTP/2 fingerprint and Chrome's navigation headers (`sec-ch-ua*`, `sec-fetch-*`, `priority`, `en-US`), through the identity's proxy. Bodies are capped at 12 MiB, 64 MiB for PDFs.
   - A rejected certificate ends the request `failed`; Chrome rejects the same certificates.
   - Accepted content goes to resolve (step 5).
   - `blocked` with HTTP 403, 429, or 503: one **plain attempt** (provider `plain`) with Go's standard HTTP/1.1 client and a non-browser user agent, because some sites block clients that imitate Chrome but serve plain ones. If it resolves, the request ends.
   - `dead` ends the request; an accepted non-HTML response that did not resolve ends it `failed`.
   - A page that was held or classified `needs_render` is marked for Lightpanda; `blocked`, `retryable`, and errors go on without it.
8. **HTTP-only stop.** With `engine: "http"`, return the held HTTP content if there is one, otherwise `outcome: "needs_browser"`.
9. **Lightpanda** (only when configured and step 7 held the page or saw a JavaScript shell). A resolved render ends the request. A held client app whose render adds no meaningful content returns the held HTTP content. A thin render, or a render no better than a held thin page, goes on to Chrome.
10. **DataDome first.** When the anti-bot vendor seen so far is DataDome and CapSolver supports it, CapSolver runs before Chrome. A resolved result ends the request.
11. **Patchright render** through the browser service (`POST /v1/render`): Chrome with the host's identity and sticky proxy, cookies from the session, `domcontentloaded`, challenge settling when hinted, `waitFor` when given, a quiet wait of at most `settle_ms`, optional scrolling, and the bodies of up to 10 same-site iframes appended to the HTML.
    - Resolved: if Patchright itself produced the result, the host is remembered as a Chrome route and its session stored as a clearance (step 4 on later requests). When HTTP content is held, the render wins only if it is longer than a held thin page, or at least 200 characters and 10% longer than a held client app; otherwise the held content is returned.
    - `dead` ends the request; a browser at capacity in a batch run returns a capacity error so the job is retried.
12. **CapSolver** only when it is configured, not yet tried, nothing is held, and the vendor is one it solves (Cloudflare after Chrome). A resolved result ends the request.
13. **Settle.** Return the held HTTP content if any (`outcome: "ok"`); otherwise `outcome: "failed"` with `provider` set to the last loader tried.

Every loader produces the same internal `fetch.Document` shape, so classification and extraction do not depend on the transport. Batch runs split this path: `ExtractHTTP` does steps 1–7 and queues pages that need a browser, and `ExtractBrowser` does steps 11–13. [Browser routing](browser-routing.md) gives the exact routing rules and the measurements behind them.

## The loaders

### Profiled HTTP and clearance replay

The first attempt uses `bogdanfinn/tls-client` with a current Chrome TLS profile and browser-like request headers. It is the preferred path because it avoids using a browser. When a browser render has stored a clearance for the host, the same client first replays it (provider `replay`).

The loader returns the status code, final URL, response headers, detected content type, response body, effective user agent, and portable cookies for possible browser escalation. PDF bytes are kept and turned into text by `pdftotext -layout` (poppler-utils, installed in the Docker image) when the attempt resolves; a PDF with no text layer returns `scanned_pdf`. Responses are capped at 12 MiB, PDFs at 64 MiB. Fresh sessions send Chrome 150's navigation headers; a replayed clearance sends the headers the browser used. It uses the current browser identity's proxy, so HTTP and the browser share one exit IP. A certificate it rejects (unknown authority, wrong host name, or expired) ends the request as `failed` without a browser render, because Chrome rejects the same certificates.

### Plain HTTP retry

When the profiled HTTP attempt is `blocked` with HTTP 403, 429, or 503, one attempt goes out with Go's standard library client (provider `plain`): HTTP/1.1 only, user agent `Mozilla/5.0 (compatible; PageLode/1.0)`, `accept: */*`, and the identity's proxy. A bench from outside the US saw sites that answered a plain Python client but blocked the Chrome fingerprint; see the [contact pages bench](contact-pages-bench.md). It costs one request and runs before any render.

### Lightpanda

JavaScript shells and HTTP pages that may be incomplete go to Lightpanda before Chrome. Lightpanda runs scripts against a DOM without layout or rendering, so a render costs one short-lived process of tens of megabytes instead of a Chrome tab. The browser service runs it (`engine: "lightpanda"`) through the identity's proxy, bounded by `PAGELODE_LIGHTPANDA_TIMEOUT_MS`, with its own slots and queue so it never waits behind Chrome renders. Its HTML is classified like an HTTP page; anything it cannot render goes on to Patchright. When it renders a held client-rendered app and adds no meaningful content, the HTTP content is returned without Chrome. Pages HTTP found blocked skip it, because its user agent cannot pass as Chrome. See [browser routing](browser-routing.md#extraction-waterfall).

### Patchright

Patchright handles JavaScript shells, challenge pages, protected domains, and every other HTTP failure. It runs in a separate Node + Hono browser service (`browser-service/`) because Patchright's maintained API is in the JavaScript ecosystem. Results keep the provider name `patchright`.

For an ordinary render, Go sends an identity key and a concrete proxy URL. The service leases that warm browser identity: a persistent Chrome context bound to that proxy, launched with the timezone and languages of the proxy's exit IP. It opens a fresh page, applies the cookies, and renders the page. Only when the page shows a challenge hint (a 401, 403, 429, or 503 status, an `x-datadome` or `cf-mitigated: challenge` header, a `__cf_chl_` URL, or a challenge title) does it try to settle a challenge. It then waits until the page goes quiet, at most `settle_ms`, and returns HTML, updated cookies, response headers, and any challenge that remains. A render with a named profile launches that profile's own persistent context instead. See [browser service](browser-service.md#waiting-for-the-page).

When `CAPSOLVER_API_KEY` is set, the challenge `Solver` in `browser` wraps every browser render. When the service reports a Google `/sorry` reCAPTCHA or DataDome `challenge`, it is solved in Go through the identity's proxy and rendered again with the solved cookie; see [captchas](browser-service.md#captchas).

### CapSolver

CapSolver solves the two challenges it handles reliably from an HTTP response: DataDome captchas and device checks (`DatadomeSliderTask`) and Cloudflare challenge pages (`AntiCloudflareTask`). The anti-bot vendor recorded on every attempt decides when it runs: a DataDome challenge at HTTP goes to CapSolver before Chrome, a Cloudflare challenge goes to Chrome first and CapSolver only after Chrome fails, and other vendors (Imperva, Akamai, PerimeterX, Anubis, LiteSpeed, Sucuri) never reach it. The Go client fetches the page over tls-client through a sticky solver proxy, returns it without a solve when that fetch is not challenged, builds the task (the DataDome captcha URL from the page's `dd` configuration), polls within the extraction deadline, and fetches the target with the solved cookie through the same proxy. A DataDome `t=bv` page (IP banned) and a Cloudflare firewall block are never sent. See [browser routing](browser-routing.md#anti-bot-vendors).

It is disabled unless both `CAPSOLVER_API_KEY` and an authenticated solver proxy are available. API keys and proxy credentials are never included in attempt logs. The same key also enables the Google and DataDome solving above, which needs no separate solver proxy.

## Browser service boundary

```mermaid
sequenceDiagram
    participant O as Go orchestrator
    participant C as Go browser client
    participant S as Browser service
    participant B as Patchright browser

    O->>C: Fetch URL with session
    C->>S: POST /v1/render (JSON, bearer token)
    S->>B: Lease identity, open page
    S->>B: Apply cookies and proxy
    S->>B: Navigate and settle
    B-->>S: HTML, URL, title, cookies, status
    S-->>C: JSON render result
    C-->>O: fetch.Document
```

`browser` is the Go client. It calls these routes:

| Go method | Route | Use |
|---|---|---|
| `Fetch` | `POST /v1/render` | Render a page for extraction |
| `Capture` | `POST /v1/render` with `capture` and optional `profile` | Render and record network traffic for discovery and email finding |
| `CreateSession` | `POST /v1/sessions` | Open a browser session with a CDP URL (`profile login`) |
| `CloseSession` | `DELETE /v1/sessions/{id}` | Close a session and save its profile |

- Requests carry `PAGELODE_BROWSER_TOKEN` as a bearer token. Anonymous renders carry an `identity` key and a concrete `proxy_url` derived from `PAGELODE_PROXY_URL`; see [identities and rotation](browser-service.md#identities-and-rotation).
- Every render sends `settle_ms` from `PAGELODE_BROWSER_SETTLE_MS` and capture limits from `fetch.MaxCapture*` (200 requests, 256 KiB per body, 2 MiB total).
- The render timeout comes from the request deadline, capped at 45 seconds.
- Errors use `{"error":{"code","message"}}`. A `429 saturated` response becomes `fetch.ErrSaturated` in Go.
- Responses larger than 32 MiB are rejected.

The boundary deliberately exposes browser facts rather than extraction policy. Block signatures and challenge markers live in one file, `pkg/fetch/signatures.json`, read by both Go and the service. The full API, sessions, identities, and container are documented in [browser service](browser-service.md).

## Classification

Classification occurs after every attempt and returns one of five states:

| State | Meaning | Typical next action |
|---|---|---|
| `accept` | The response contains usable content | Extract it |
| `needs_render` | The response resembles a JavaScript shell | Try the browser service |
| `blocked` | The response contains strong challenge evidence | On HTTP 403, 429, or 503, retry once with a plain HTTP/1.1 client; otherwise try the browser service |
| `retryable` | The response failed without proving it is permanently absent | Escalate |
| `dead` | The target returned 404 or 410, or a `200` page whose title marks it as a soft 404 or a parked domain | Stop |

Block detection combines a challenge signal (a `challenge` fact from the service, a `cf-mitigated: challenge` header, or a `__cf_chl_` URL), HTTP status, and structural signatures for Cloudflare, Akamai, PerimeterX, DataDome, Imperva, Google, Sucuri, Anubis, CAPTCHA pages, and short access-denial responses. Soft 404 and parked-domain titles (`dead_titles` in `pkg/fetch/signatures.json`) are checked after render scoring, so a JavaScript shell still renders.

JavaScript-render detection uses weighted evidence rather than a single text check. Signals include hydration markers, empty application roots, script-heavy documents with little visible text, inline DOM mutation, missing semantic content, and explicit JavaScript requirements. A score of 10 or more triggers rendering.

```mermaid
stateDiagram-v2
    [*] --> InspectStatus
    InspectStatus --> Dead: 404 or 410
    InspectStatus --> Blocked: challenge signal, signature, or protected status
    InspectStatus --> Retryable: other error status
    InspectStatus --> InspectBody: successful HTML
    InspectStatus --> Accept: supported non-HTML text
    InspectBody --> Blocked: short challenge content
    InspectBody --> NeedsRender: render score >= 10
    InspectBody --> Dead: soft 404 or parked-domain title
    InspectBody --> Accept: usable document
```

## Content extraction

Accepted HTML remains in Go for deterministic processing:

1. Parse the document with GoQuery, decode protected emails in place (Cloudflare `/cdn-cgi/l/email-protection#…` links and `data-cfemail` elements, including entity-encoded addresses, and Finalsite `insertEmail(id, reversedDomain, reversedUser)` scripts), and remove overlays: dialogs, `role="dialog"` and `aria-modal` regions, and cookie-consent containers. With `--image-alt` (API `imageAlt`), every image with alt text becomes `[img: alt]` before conversion. With `--keep-chrome` (API `keepChrome`), the text of page-level headers and navigation and of footers is collected here, deduplicated and joined with ` | `, and appended as `## Header` and `## Footer` after the content.
2. Attempt article extraction with Readeck's Go Readability implementation.
3. Build the cleaned page: the body without navigation, asides, scripts, styles, frames, `hidden` elements (except `hidden="until-found"`, which browsers reveal on search), images without alt text, and small `aria-hidden` decorations; `aria-hidden` regions with 200 or more characters stay because frameworks wrap real content in them. Page-level `header` and `footer` elements go, but ones inside or containing `main`, `article`, or `[role=main]` stay, because they carry titles, bylines, and sometimes the whole page. A form is dropped only when it holds under half the body's text, so ASP.NET WebForms pages that wrap the whole body in one `<form>` survive. Contacts removed here come back in step 7.
4. In `auto` mode, return the cleaned page, so tables, captions, references, listings, and sections that Readability discards are kept. Readability's article is returned instead only when the cleaned page is shorter than the article and holds under 80% of its words, which happens when a site puts its content in a region the cleaning removes. `article` always returns the article and `full` always returns the cleaned page. An article under 250 characters counts as no article.
5. Resolve every link against the page URL and convert tables to Markdown tables.
6. Add selected JSON-LD and page-description facts, including a `Contact:` line for any node (or nested `contactPoint`, `employee`, `member`, `department`, `subOrganization`) with a `telephone` or `email`.
7. In `auto` and `full` modes, scan the whole page before cleaning (including overlays) for `tel:` and `mailto:` links and phone or email text. Any contact not already in the Markdown or in the `--keep-chrome` header and footer sections is appended under `## Contacts outside the main content`, labelled with its enclosing block, or with the nearest heading when that block is short. This keeps footer, sidebar, and modal contact details that cleaning or the article cut removes.
8. Collect, normalize, deduplicate, and sort up to 100 same-site links.
9. Limit returned Markdown to 12,000 Unicode characters by default; `--max-chars` and the API's `maxChars` change the limit, and `0` removes it.

An HTTP result that may be incomplete is held while the browser renders the page: a thin page (fewer than 500 readable characters and three or more `script[src]` tags, attempt outcome `thin`) or a client-rendered app (React, Next.js, Nuxt, Astro, or Angular markers, or GitHub's `react-app` components). A rendered thin page is returned when its Markdown is longer. A rendered client-app page is returned only when its Markdown is at least 200 characters and 10% longer; otherwise the held HTTP content is, and so it is when the browser fails. The [routing rules](browser-routing.md#extraction-waterfall) list the markers and the measurements behind the threshold.

```mermaid
flowchart LR
    HTML[Accepted HTML] --> Parse[GoQuery DOM]
    Parse --> Clean[Cleaned page]
    Parse --> Readability[Readability article]
    Clean --> Choose{"auto: cleaned page unless it lost the article"}
    Readability --> Choose
    Choose --> Markdown[HTML to Markdown]
    Parse --> Structured[Selected JSON-LD facts]
    Parse --> Links[Same-site links]
    Structured --> Combine[Compose result]
    Markdown --> Combine
    Links --> Combine
```

## Route memory

When the browser service succeeds, PageLode remembers `patchright` for the hostname and stores the browser session as a clearance for replay. A later request to the same host can replay the clearance or begin at the browser instead of repeating an HTTP attempt that is likely to fail.

Entries expire after `PAGELODE_ROUTE_TTL`. When `PAGELODE_DATABASE_URL` is set, routes, clearances, and identity generations are written through to Postgres (`internal/store`) and loaded at start, so they survive restarts, separate CLI runs, and are shared by every process on that database. Without it they live only in the process. Configured protected domains are pre-seeded to Patchright, and subdomains inherit their parent-domain rule.

## Concurrency and backpressure

```mermaid
flowchart LR
    Requests[Incoming requests] --> EL[Extraction limiter]
    EL -->|up to PAGELODE_MAX_CONCURRENCY| Work[Active waterfalls]
    EL -->|bounded wait queue| Queue[Waiting requests]
    Queue --> Work
    Queue -->|queue full| Reject[HTTP 429]
    Work --> Fast[HTTP work]
    Work --> LQ[Lightpanda queue]
    LQ -->|up to BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY| Light[Lightpanda renders]
    Work --> BQ[Browser service queue]
    BQ -->|up to BROWSER_SERVICE_CONCURRENCY| Browsers[Patchright renders]
    BQ -->|queue full| Saturated[429 saturated: error attempt]
```

The extraction limiter bounds complete request lifetimes, with up to `PAGELODE_MAX_WAITING` waiting requests, and the API rejects overload instead of allowing unbounded memory growth. Go sends at most `PAGELODE_BROWSER_NODE_SLOTS` Chrome renders and `PAGELODE_LIGHTPANDA_NODE_SLOTS` Lightpanda renders to each browser service node at once; the service also queues each engine itself (`BROWSER_SERVICE_CONCURRENCY`, `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY`, `BROWSER_SERVICE_MAX_WAITING`). A `429 saturated` reply counts as an `error` attempt. An unreachable node is skipped for 15 seconds and the render retried once on the next node; with no reachable node the render fails with `limit.ErrUnavailable`.

Request contexts carry deadlines through the API, orchestrator, loaders, and browser service request.

## Package map

Importable packages live under `pkg/`; app-only wiring lives under `internal/`; `cmd/pagelode` holds only `main`.

| Path | Responsibility |
|---|---|
| `cmd/pagelode` | Process entry point; calls `internal/cli` |
| `internal/cli` | Command parsing, help, environment configuration (`config.go`), process wiring, HTTP lifecycle, graceful shutdown |
| `internal/api` | HTTP contract, validation, timeouts, health reporting |
| `internal/store` | Postgres persistence generated by sqlc (`schema.sql`, `queries.sql`): routes, clearances, identity generations, the Google cookie pool, `emails --input` results, and batch job counts |
| `pkg/fetch` | The extraction core: loader-neutral document, session, and capture values (`page.go`, `capture.go`); the bounded concurrency `Limiter` (`ErrSaturated`); the profiled HTTP loader (`http.go`); block, render, retry, dead, and accept decisions with the embedded `signatures.json` shared with the browser service (`classify.go`, `signatures.go`); the waterfall with attempt evidence (`orchestrator.go`); expiring per-host routes and clearances; Readability, Markdown, links, and structured data (`extract.go`) |
| `pkg/browser` | HTTP client for the browser service: render, capture, sessions, identity keys and rotation (`identity.go`), proxy URL templates (`proxy.go`), renders on a one-off identity that is deleted afterwards (`oneoff.go`); the challenge `Solver` for Google `/sorry` and DataDome (`solver.go`) and the CapSolver client with the Cloudflare solved-session handoff over tls-client (`capsolver.go`) |
| `pkg/browser/browsertest` | Starts the real browser service with `node` for gated integration tests |
| `pkg/sitemap` | Site mapping crawl and URL collection from sitemaps and links; script endpoints via `pkg/jsscan`, simhash near-duplicate detection, and URL shapes and templates |
| `pkg/discovery` | Data-endpoint discovery from one browser capture, HAR analysis, endpoint grouping, optional unverified script endpoints |
| `pkg/jsscan` | Pure-Go JavaScript endpoint scanner, library-file skipping, and page script selection shared by `sitemap` and `discovery` |
| `pkg/emails` | Email-finding crawl, page loading policy, address extraction |
| `pkg/google` | Google search: the cookie pool (`pool.go`), replay-then-mint search (`google.go`), organic results (`serp.go`), AI Overview parsing with deferred-slot filling (`overview.go`, `deferred.go`), and `google.com/goto` resolution (`resolve.go`); see [Google search](google.md) |
| `pkg/batch` | Two-stage bulk extraction on River job queues (`http`, `browser`), per-host limits, rolling JSONL.gz output; see [batch scraping](batch.md) |
| `browser-service/src` | Node + Hono browser service: Patchright renders, identities, sessions, profiles, request validation |

## Failure behaviour

Each attempt records its provider, duration, status, classification, render score, and a concise detail. Transport errors are evidence too. PageLode returns a structured `failed` or `dead` result when the waterfall completes without usable content; its `provider` is the last engine that ran. Malformed API requests and capacity failures use HTTP error statuses.

This separation makes an extraction failure observable without pretending that block-page HTML is valid content.

## Deployment model

The provided `compose.yaml` runs three containers:

| Service | Image | Contents |
|---|---|---|
| `pagelode` | root `Dockerfile` | Static Go binary with `pkg/fetch/signatures.json` embedded; no browser or Node. `PAGELODE_DATABASE_URL` points at `postgres`. Listens on `8083` |
| `browser` | `browser-service/Dockerfile` | `node:24` on Debian trixie (Lightpanda 1.0.2 needs glibc 2.38, newer than bookworm's) with Google Chrome running headed on an Xvfb display, plus fluxbox, PulseAudio, Mesa, fonts, and a pinned Lightpanda binary. Listens on `127.0.0.1:8090` |
| `postgres` | `postgres:17` | Routes, clearances, identity generations, email results, and batch jobs, on the `postgres-data` volume |

PageLode reaches the browser service at `http://browser:8090`. Both containers share `BROWSER_SERVICE_TOKEN`. Browser identities and profiles persist in the `browser-data` volume at `/data`, and `BROWSER_TZ` sets the browser container's `TZ`. The browser image builds from the repository root (`docker build -f browser-service/Dockerfile .`) so it can copy `pkg/fetch/signatures.json`. The PageLode image defaults to `pagelode serve`; supplying a URL instead runs a one-shot extraction.

```mermaid
flowchart TB
    subgraph PL[pagelode container]
        Go[PageLode Go process :8083]
    end
    subgraph BR[browser container]
        Service[Node browser service :8090] --> Chrome[Headed Google Chrome on Xvfb]
    end
    Go -->|HTTP + bearer token| Service
    Go --> PG[(postgres container, postgres-data volume)]
    BR --> Volume[(browser-data volume /data)]
```

Orchestration stays in Go; the browser service only renders, and the headed Chrome desktop lives in its own image.

## Endpoint discovery

`POST /discover` runs one browser-service capture and returns an endpoint breakdown. Capture starts before navigation and uses the existing proxies and classifier; it does not escalate or learn routes. The API and CLI also accept offline HAR captures. See [discovery.md](discovery.md) for the contract, module map, and limits.

## Email finding

`pagelode emails` and `POST /emails` are a separate pathway from `/extract`. The email service crawls a site within page, address, and duration limits, prioritizing contact, team, and about pages plus sitemap entries. Each page goes through its own loader instead of the extraction orchestrator:

```mermaid
flowchart LR
    Crawl[Email crawler] --> Loader[Email loader]
    Loader -->|render auto or never| HTTP[tls-client]
    Loader -->|"render always, Patchright route, or protected domain"| Patchright[Browser service capture]
    Loader -->|saved profile| Patchright
    HTTP -->|JS shell, blocked, or dynamic contact data| Patchright
    Patchright -->|unusable, no profile| Solver[CapSolver]
    HTTP --> Extract[Address extraction]
    Patchright --> Extract
    Solver --> Extract
```

The loader shares the same HTTP client, browser service client, CapSolver client, route memory, and proxy settings as extraction, so the Cloudflare and proxy behavior in [configuration](configuration.md#passing-cloudflare-challenges) applies here too. Hosts already known to need Patchright, and protected domains, skip HTTP. `render: never` stops after HTTP. A saturated browser service stops the page load. The loader reads full HTML and captured JSON responses rather than the Markdown output, because contact details often sit in headers, footers, and API responses. See [emails.md](emails.md) for the contract and limits.

## Current limitations

- Scanned PDFs are reported as `scanned_pdf`; there is no OCR.
- Without `PAGELODE_DATABASE_URL`, route memory and clearances live only in the process and are lost on exit.
- Browser processes are reused through the browser service's warm identity pool. Interactive browser sessions exist only as raw CDP sessions on the browser service.
- Challenge interaction is intentionally small and cannot solve every protection system.
- Proxy credentials are supported. The browser service matches timezone and languages to the proxy exit IP, but proxy quality and browser fingerprint coherence remain deployment concerns.
- There is no authentication layer in front of the PageLode HTTP API yet. The browser service accepts a bearer token.

The planned path from the existing OpenExtract service is documented in [migration.md](migration.md).
