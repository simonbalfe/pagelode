---
type: Reference
title: Browser routing
description: Rule-by-rule account of how PageLode classifies responses and decides when extraction and email loading escalate to the browser service.
tags: [routing, browser, classification, fetch]
sources:
  - resource: ../pkg/fetch/orchestrator.go
    title: Extraction waterfall
  - resource: ../pkg/fetch/classify.go
    title: Response classifier
  - resource: ../pkg/fetch/signatures.json
    title: Shared block signatures
  - resource: ../pkg/emails/loader.go
    title: Email page loader
generated: { by: human:simon, at: 2026-10-26T04:26:53Z }
---
# Browser routing

This document describes exactly how PageLode decides whether a page needs a browser. Every browser runs in the single Node browser service (`browser-service/`). [architecture.md](architecture.md) gives the overview; this page is the rule-by-rule breakdown.

Three pathways make the decision:

| Pathway | Entry point | Decision code |
|---|---|---|
| `/extract` and `pagelode <url>` | `fetch.Service.Extract` | `pkg/fetch/orchestrator.go` |
| `/emails` and `pagelode emails` | `emails.Loader.Load` | `pkg/emails/loader.go` |
| `/discover` and `pagelode map endpoints` | `discovery.Service` | `pkg/discovery/service.go`; one browser capture, no escalation or route memory; see [discovery](discovery.md#loading-and-limits) |

Extraction and email loading use the same classifier (`fetch.Classify`) and route memory (`fetch.Routes`), persisted in Postgres (`internal/store`) when `PAGELODE_DATABASE_URL` is set.

## Loaders

| Provider | Library | Cost | Role |
|---|---|---|---|
| `replay` | `bogdanfinn/tls-client` with a browser-harvested session: same proxy IP, cookies, and Chrome headers | Cheapest | Tried first when a browser render has recorded a clearance for the host; see [clearance replay](browser-service.md#clearance-replay) |
| `tls` | `bogdanfinn/tls-client` with a Chrome TLS profile | Cheapest | Tried unless a route is remembered |
| `lightpanda` | [Lightpanda](browser-service.md#lightpanda) in the browser service (`engine: "lightpanda"`), one short-lived process per render | Low | JavaScript shells and incomplete HTTP pages, before Chrome; never blocked pages |
| `patchright` | Patchright in the browser service, called over HTTP by `browser` through the challenge `Solver` (`browser.Solver`), which solves Google `/sorry` and DataDome challenges reported by the service when `CAPSOLVER_API_KEY` is set | High | JavaScript shells, challenge pages, protected domains, and every other HTTP failure |
| `capsolver` | CapSolver from the HTTP response: `DatadomeSliderTask` for a DataDome captcha or device check, `AntiCloudflareTask` for a Cloudflare challenge; tls-client then fetches the page with the solved cookie through the same sticky proxy | Highest | Optional; runs only for vendors it can solve (see [anti-bot vendors](#anti-bot-vendors)). Needs `CAPSOLVER_API_KEY` and a sticky authenticated proxy that CapSolver can log in to |

The cookies and user agent from the HTTP attempt are passed to each browser fallback. HTTP uses the current browser identity's proxy, so both share one exit IP; see [identities and rotation](browser-service.md#identities-and-rotation).

## Classification

`fetch.Classify` runs after every attempt. The checks run in this order, and the first match wins. Block patterns and challenge signals come from `pkg/fetch/signatures.json`, shared with the browser service.

| Order | Condition | Result |
|---|---|---|
| 1 | Status 404 or 410 | `dead` |
| 2 | A challenge signal: a `challenge` fact from the browser service, header `cf-mitigated: challenge`, or a final URL containing `__cf_chl_` | `blocked` |
| 3 | Non-HTML response with status ≥ 500 | `retryable` |
| 4 | Non-HTML response otherwise | `accept` |
| 5 | A high-confidence block signature in the first 500,000 bytes | `blocked` |
| 6 | Status 401, 403, 429, 503, or 520–530 | `blocked` |
| 7 | Any other status ≥ 400 | `retryable` |
| 8 | Empty HTML | `needs_render` (score 10) |
| 9 | HTML that cannot be parsed | `retryable` |
| 10 | No `<body>` | `needs_render` (score 10) |
| 11 | Under 2,500 visible characters and a short block pattern in the first 30,000 bytes | `blocked` |
| 12 | Rendered by Patchright, and the title matches a dead-page title | `dead` |
| 13 | Rendered by Patchright | `accept` |
| 14 | Render score ≥ 10 | `needs_render` |
| 15 | The title matches a dead-page title | `dead` |
| 16 | Everything else | `accept` |

Challenge signal reasons are "<vendor> challenge remained after browser settling", "Cloudflare challenge header", and "challenge URL __cf_chl_". HTTP documents carry response headers; browser documents carry the last main-frame document's headers.

### Anti-bot vendors

Every attempt records the anti-bot vendor in `antiBot`, so failures can be grouped by vendor and CapSolver runs only where it can help. A `blocked` verdict takes the vendor of the signature that matched (`vendor` in `pkg/fetch/signatures.json`). Otherwise `fetch.DetectAntiBot` names the vendor from response headers and cookies (`anti_bot` in the same file), which also labels pages that are protected but loaded:

| Vendor | Headers | Cookie name prefixes |
|---|---|---|
| `cloudflare` | `cf-ray`, `cf-mitigated` | `__cf_bm`, `cf_clearance` |
| `datadome` | `x-datadome`, `x-dd-b` | `datadome` |
| `imperva` | `x-iinfo` | `incap_ses_`, `visid_incap_`, `reese84` |
| `akamai` | `akamai-grn` | `_abck`, `bm_sz`, `ak_bmsc` |
| `perimeterx` | | `_px3`, `_pxhd`, `_pxvid` |
| `aws-waf` | `x-amzn-waf-action` | `aws-waf-token` |
| `sucuri` | `x-sucuri-id`, `x-sucuri-block` | |
| `kasada` | `x-kpsdk-ct` | |

A vendor name alone never blocks a page: most protected pages load normally. Only a challenge or block signature, or a blocking status, makes the result `blocked`.

Visible text is the `<body>` text with `script`, `style`, `noscript`, `svg`, and `template` removed and whitespace collapsed. It is measured in Unicode characters.

### High-confidence block signatures

| Label | Match |
|---|---|
| Cloudflare challenge form | `challenge-form` followed by `__cf_chl_f_tk=`, or `/cdn-cgi/challenge-platform/…orchestrate` |
| Cloudflare firewall response | `<span class="cf-error-code">` containing four digits |
| Akamai reference block | `Reference #<n>.<hex>.<n>.<hex>` |
| PerimeterX challenge | `window._pxAppId =` or `captcha.px-cdn.net` |
| DataDome challenge | `captcha-delivery.com` |
| Imperva challenge | The block page's `_Incapsula_Resource?SWUDNSAI=` or `?CWUDNSAI=` frame, or `Incapsula incident ID`. The `_Incapsula_Resource?SWJIYLWA=` tracking script is on every page of an Imperva site, so it is not a block on its own; on the 10,000-URL run it marked 8 normal pages as blocked |
| Google JavaScript wall | `emsg=SG_REL` query parameter |
| Sucuri firewall | `Sucuri WebSite Firewall` |
| Anubis challenge | `id="anubis_challenge"`, or the title `Making sure you're not a bot` |

### Short block patterns

These patterns are checked only when the page has under 2,500 visible characters, so that ordinary pages mentioning these words are not treated as blocked.

| Label | Match |
|---|---|
| Cloudflare interstitial | `<title>Just a moment`, or `checking your browser` |
| Human verification | `please verify you are human`, or `verifying that you are human` |
| Access denial | `access denied`, `pardon our interruption`, or `request unsuccessful` |
| CAPTCHA challenge | `class="g-recaptcha"`, `class="h-captcha"`, or `complete the captcha` |
| LiteSpeed bot verification | `id="lsrecaptcha-form"`, or `verifying that you are not a robot` |
| Imperva JavaScript challenge | An empty page whose only content is the `_Incapsula_Resource?SWJIYLWA=` script |

All patterns are case-insensitive.

### Dead-page titles

Pages that answer `200` but are not the requested page are `dead`, so they stop the waterfall instead of being returned as content or rendered. The title is the browser's when it reports one, otherwise the HTML `<title>`. A JavaScript shell is scored first, so a shell whose placeholder title looks like an error still renders.

| Label | Match |
|---|---|
| Soft 404 title | Starts with `404` or `Error 404`; `404` followed within 30 characters by `not found`; `page not found`; or the Spanish, German, French, Italian, Russian, Dutch, or Polish equivalent |
| Parked domain title | `<domain> for sale` or `<domain> is for sale` at the start, `domain for sale`, `your domain is expired`, `this domain has expired`, `this domain is parked`, or `this domain may be for sale` |

"Cars for sale" and similar listing titles do not match, because the parked-domain rule needs a domain name before `for sale` or the word `domain`.

### Render score

The signals add together. A total of 10 or more classifies the page as `needs_render`. Every attempt records its score as `renderScore` in the attempt evidence.

| Points | Signal | Visible text condition |
|---:|---|---|
| 10 | `<noscript>` text says JavaScript is required (`enable javascript`, `javascript is required`, `requires javascript`, `javascript to run`) | Any |
| 10 | `#__NEXT_DATA__`, `#__NUXT_DATA__`, `[data-reactroot]`, or `[data-react-root]` is present | Under 1,000 |
| 10 | `#app`, `#root`, `#__next`, or `#__nuxt` has no visible text | Under 500 |
| 6 | 4 or more `script[src]` elements | Under 500 |
| 5 | An inline script calls `appendChild`, `replaceChildren`, `insertAdjacentHTML`, `createElement`, or `document.write` | Under 500 |
| 5 | No `p`, `h1`–`h6`, `article`, `section`, `li`, `td`, or `pre` elements, and at least one `script[src]` | Any |
| 5 | Minimal visible text | Under 50 |

A single strong signal (10 points) is enough to trigger rendering. Weak signals must combine: for example, 4 or more external scripts (6) plus inline DOM mutation (5) reaches 11.

## Extraction waterfall

```mermaid
flowchart TD
    Start[Extract URL] --> Replay{Clearance stored?}
    Replay -- usable --> Done[Return content]
    Replay -- dead --> Dead[Return dead]
    Replay -- "none, error, or unusable (clearance forgotten)" --> Memory{"Patchright route remembered, or protected domain?"}
    Memory -- Yes --> PP[Browser service: patchright]
    Memory -- No --> TLS[HTTP via tls-client]

    PP -- usable --> Done
    PP -- dead --> Dead
    PP -- error or unusable --> CS[CapSolver]

    TLS -- usable --> Done
    TLS -- dead --> Dead
    TLS -- "certificate rejected" --> Failed
    TLS -- "DataDome challenge" --> CSF[CapSolver first]
    CSF -- usable --> Done
    CSF -- "not usable" --> P
    TLS -- "blocked, retryable, or other error" --> P[Browser service: patchright]
    TLS -- "needs_render, no content, thin, or a client-rendered app (held)" --> LP[Browser service: lightpanda]

    LP -- "usable, not thin, and outweighs any held HTTP content" --> Done
    LP -- "usable, adds nothing to a held client-app page" --> Held[Return held HTTP content]
    LP -- dead --> Dead
    LP -- "error, unusable, thin, or not longer than a held thin page" --> P

    P -- "usable, and outweighs any held HTTP content" --> Done
    P -- "usable but adds nothing to the held HTTP content" --> Held
    P -- dead --> Dead
    P -- "error or unusable, HTTP content held" --> Held
    P -- "error or unusable, nothing held" --> CS
    CS -- usable --> Done
    CS -- dead --> Dead
    CS -- not configured or unusable --> Failed[Return failed]
```

1. **Clearance replay.** When a browser render has stored a clearance for the host, tls-client replays it (provider `replay`). Usable content is returned and `dead` stops the waterfall. Anything else forgets the clearance and continues.
2. **Remembered route.** When the host has a remembered `patchright` route or matches a protected domain, the browser service runs first. Content is returned if usable, `dead` stops the waterfall, and anything else, including a transport error, goes to CapSolver. The HTTP step never runs. `--toggles` (API `toggles`) starts at Chrome the same way, so the switch can be clicked, but its success is not remembered as the host's route.
3. **HTTP.** `tls-client` loads the page, following at most 10 redirects within `PAGELODE_HTTP_TIMEOUT`, and the classifier sorts the result. The requested URL and every redirect hop are returned as `redirectChain`. A redirect that changes scheme (`http` to `https` or back) continues on a second tls-client that shares the cookie jar, because tls-client caches its transports by `host:443` for both schemes: on one client, `http://sharpist.com` redirecting to `https://sharpist.com/` failed with `protocol negotiated`. A `429` or `503` that carries `Retry-After` and no anti-bot vendor is loaded once more after the stated wait (seconds or an HTTP date, capped at 60 s); the retry is skipped when the wait would pass the request deadline, and the second response is routed as below.
4. **Usable content.** The result is `accept` and content extraction produced something. For text (`text/*`, JSON, JavaScript, XML, and every `+xml` type such as RSS and Atom feeds), the body must not be blank. For a PDF, the text extracted from it must not be blank; a scanned PDF without a text layer has none. For HTML, `extract.HTML` must return non-blank Markdown. Any other content type is not usable.
5. **Routing from the HTTP result.**
   - `dead` stops the waterfall.
   - A DataDome challenge goes to CapSolver first when it is configured, and to Chrome if that fails. Chrome cannot pass a DataDome captcha on its own, and solving it in the browser needs a user agent CapSolver accepts.
   - Other `blocked` and `retryable` results go to Chrome (`patchright`) with the HTTP session.
   - A certificate the HTTP client rejects (unknown authority, wrong host name, or expired) ends the waterfall as `failed`; Chrome rejects the same certificates. Every other transport error goes to Chrome.
   - `needs_render` goes to Lightpanda first.
   - An `accept` result whose content extraction comes back empty also goes to Lightpanda first.
   - An `accept` result that may be incomplete is held and rendered too, by Lightpanda first. It may be incomplete when it is thin (under 500 readable characters with three or more `script[src]` tags; attempt outcome `thin`) or when the page is a client-rendered app whose components can fill in after load (attempt detail "client-rendered app; comparing with the browser render"). The app markers are `#__NEXT_DATA__`, `#__NUXT_DATA__`, `[data-reactroot]`, `[data-react-root]`, `#__next`, `#__nuxt`, `#root`, `#app`, `react-app`, `react-partial`, `astro-island`, `[ng-version]`, and inline `self.__next_f` or `window.__NUXT__` data. Client-app holding needs a configured browser service.
6. **Lightpanda.** Skipped when `PAGELODE_LIGHTPANDA_TIMEOUT_MS` is `0`. Its HTML is classified like an HTTP page, so a shell it could not fill in is still `needs_render`. `dead` stops the waterfall. Usable content is returned when it is not thin and outweighs any held HTTP content (see the next rule). When a held client-app page is not outweighed, the held HTTP content is returned without Chrome (attempt detail "rendered page adds no meaningful content to HTTP; kept HTTP"). When a held thin page is not outweighed, Chrome renders it (attempt detail "rendered page has no more content than HTTP; trying Chrome"). Everything else, including errors, timeouts, and `blocked`, goes on to Chrome with the original HTTP session. A Lightpanda result records no route and no clearance.
7. **Chrome.** Usable content is returned when it outweighs any held HTTP content; otherwise the held HTTP content is returned (patchright attempt detail "rendered page adds no meaningful content to HTTP; kept HTTP"). `dead` stops the waterfall. Anything else returns the held HTTP content when there is one and otherwise escalates to CapSolver.
8. **CapSolver.** Skipped when it is not configured, was already tried, HTTP content is held (HTTP was answered, so there is no challenge to solve), or the page's anti-bot vendor is one CapSolver cannot solve (only `datadome` and `cloudflare` are). Otherwise it fetches the page again through its own proxy and only pays for a solve when that fetch is challenged:
   - no challenge on the solver's IP: the page is returned as fetched, with no solve;
   - DataDome captcha or device check: the captcha URL is built from the page's `dd` configuration and solved with `DatadomeSliderTask`; `t=bv` means DataDome has banned the IP and is not sent;
   - Cloudflare challenge page (`/cdn-cgi/challenge-platform/`): solved with `AntiCloudflareTask`; a Cloudflare firewall block (error 1020 and similar) has no challenge and is not sent;
   - anything else fails without calling CapSolver.

   Its result is returned if usable, `dead` if dead, and `failed` in every other case. A `failed` result names the last engine that ran as its `provider`.

### Rules

- **Each provider runs at most once per request.**
- **Outweighing held content.** A render replaces a held client-app page only when its Markdown is at least 200 characters and 10% longer. On a 10,000-URL Common Crawl run, 289 of the 540 renders that replaced held HTTP content added under 200 characters or under 10%, and when Lightpanda found nothing new, Chrome added meaningful content on 9 of 170 pages. A render replaces a held thin page when its Markdown is longer at all.
- **Browser limits.** Go sends at most `PAGELODE_BROWSER_NODE_SLOTS` Chrome renders and, separately, `PAGELODE_LIGHTPANDA_NODE_SLOTS` Lightpanda renders to each browser service node at once, so cheap Lightpanda renders never wait behind slow Chrome renders. The service queues each engine separately too (`BROWSER_SERVICE_CONCURRENCY` for Chrome, `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY` for Lightpanda, `BROWSER_SERVICE_MAX_WAITING` for each queue). Its `429 saturated` reply becomes `fetch.ErrSaturated` in Go and counts as an `error` attempt; an unreachable node set becomes `limit.ErrUnavailable`, and a cancelled context also counts as an `error` attempt. The waterfall then moves on to the next step.
- **Route learning.** A Chrome result that is returned records `patchright` for the hostname, valid for `PAGELODE_ROUTE_TTL`, and records the browser session as the host's clearance. HTTP, replay, Lightpanda, and CapSolver successes are not recorded, and neither is a render that lost to held HTTP content.
- **Batch and other loaders.** `extract batch` hands pages to its browser stage without the HTTP verdict, so that stage renders with Chrome directly. Email finding, discovery, `map`, and Google search also use Chrome only.
- **Evidence.** Every attempt is recorded with its provider, outcome, status, duration, classification, reason, render score, and anti-bot vendor (`antiBot`).
- **CapSolver measurements** (26 October 2026, Evomi GB proxies): `AntiCloudflareTask` solved 0 of 10 Cloudflare challenges, so Cloudflare stays Chrome-first. CapSolver could not log in to Evomi's core residential gateway (`proxy authentication failed`) but accepted Evomi mobile. A live DataDome challenge could not be produced through a proxy CapSolver accepts, so the DataDome path is covered by tests only. Imperva (`AntiImpervaTaskProxyless`) returned a token that the site still answered with 403, so Imperva is not sent to CapSolver.

## Route memory

`fetch.Routes.Preferred` resolves a hostname as follows:

1. Lowercase the hostname and remove any trailing dot.
2. If the host matches a `PAGELODE_PROTECTED_DOMAINS` entry exactly, or is a subdomain of one, use Patchright. Protected domains never expire.
3. Otherwise use the learned entry if it has not expired. Expired entries are deleted when read.

With `PAGELODE_DATABASE_URL` set, learned routes and clearances are written through to Postgres and loaded at start with expired rows pruned, so they survive restarts and separate CLI runs. A failed write is logged and does not stop the request. Without it they last only for the process. See [configuration](configuration.md#database).

## Email loader

The email crawler loads each page through `emails.Loader`, not the orchestrator. Its `render` option and page priority change the rules.

```mermaid
flowchart TD
    Start[Load page] --> Profile{Saved profile?}
    Profile -- Yes --> PR[Browser capture with profile]
    Profile -- No --> Skip{"render=always, or Patchright route or protected domain and render!=never?"}
    Skip -- Yes --> P[Browser capture]
    Skip -- No --> HTTP[HTTP via tls-client]
    HTTP -- dead --> ReturnHTTP[Return HTTP document]
    HTTP -- "usable, and render=never or no browser needed" --> ReturnHTTP
    HTTP -- "render=never, otherwise" --> Fail[Error: page unavailable over HTTP]
    HTTP -- otherwise --> P
    P -- usable --> Return[Return rendered page]
    P -- "saturated or cancelled" --> Stop[Return that error]
    P -- other failure --> CS{CapSolver configured?}
    CS -- Yes --> Solve[CapSolver]
    CS -- No --> Fail2[Error: page unavailable after browser fallback]
```

### Usable

`usable` requires a status below 400 and a classification other than `blocked`, `retryable`, or `dead`. Unlike the orchestrator, it accepts `needs_render` documents and does not require non-empty extracted content.

### Needs a browser

In `auto` mode, `needsBrowser` decides whether a usable HTTP page still needs rendering. It runs these checks in order:

1. A non-HTML document, or HTML that already contains at least one email address: no browser.
2. The classifier returned `needs_render`: browser.
3. An inline script contains `fetch(`, `xmlhttprequest`, or `axios`: browser.
4. The URL is a priority page and the page has at least one `script[src]`: browser. Priority pages are URLs containing `contact`, `team`, `staff`, `directory`, `people`, `about`, `location`, or `support`.
5. Otherwise: no browser.

### Other differences from the orchestrator

- There is no clearance replay step.
- If the context is cancelled or the browser service is saturated, the load stops and returns that error instead of trying CapSolver.
- Browser captures wait until the page goes quiet, for at most 500 ms after loading, so that network traffic can be observed.
- Every usable browser capture without a profile records its provider in route memory.
- Profile loads always use the browser service and never record routes.

## HTTP coverage benchmark

How many pages HTTP alone can serve, and what the browser is asked to do with the rest. Measured on 19 October 2026 on an Apple M4 Pro from a UK home IP without a proxy: 10,000 distinct page URLs from the Common Crawl sample in `data/commoncrawl.duckdb` (9,360 hosts), sent to `pagelode serve` with 400 requests in flight (`PAGELODE_MAX_CONCURRENCY=400`) and the browser service unreachable, so every result is the HTTP attempt.

| Result of the HTTP attempt | URLs | Share | Would the browser help? |
|---|---:|---:|---|
| Content extracted over HTTP | 8,082 | 80.8% | Not needed |
| JavaScript shell (`needs_render`) | 553 | 5.5% | Yes |
| Blocked or challenge | 457 | 4.6% | Yes |
| Timeout (30 s HTTP client limit) | 174 | 1.7% | Rarely |
| HTML fetched but nothing extractable | 155 | 1.6% | Sometimes |
| Dead page (404/410) | 146 | 1.5% | No; the waterfall already stops |
| Domain does not exist | 118 | 1.2% | No |
| Non-HTML response (PDF, image, other files) | 113 | 1.1% | No |
| Bad TLS certificate | 73 | 0.7% | No |
| Server error (5xx) | 49 | 0.5% | Rarely |
| Other transport errors | 39 | 0.4% | Unknown |
| Connection refused or reset | 19 | 0.2% | No |
| HTTP client fails with `protocol negotiated` | 17 | 0.2% | No; a tls-client transport-cache bug. Same-host `http` to `https` redirects hit it and now switch clients (step 3 above) |
| Other 4xx | 5 | 0.1% | Rarely |

- **Throughput:** 10,000 URLs in 105 s, 95 URLs/s overall and about 130 URLs/s before the slowest requests; the tail is the 30 s client timeout. HTTP attempt latency: p50 1.06 s, p90 2.9 s, p99 30 s.
- **Escalation that cannot help:** the current waterfall sends every transport error, non-HTML or empty extraction, and 5xx to the browser. About 9% of URLs fall in those rows, against 10.1% that genuinely need a browser.
- **Fixes this points to:** retry over HTTP/1.1 on `protocol negotiated`; end `no such host`, refused connections, and certificate errors as failed without a browser; stop non-HTML responses at HTTP; retry 5xx over HTTP once before rendering. See [Katana notes](katana.md#suggested-order).
- **Earlier mixed run:** with the browser service enabled at `BROWSER_SERVICE_CONCURRENCY=32`, the service process exited after about 60 s on an unhandled Patchright rejection (`Network.setCacheDisabled` on a closed session), failing every later browser render. The service needs a process-level guard for rejections that escape a render.
