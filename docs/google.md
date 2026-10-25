# Google search

`pagelode google` returns Google's organic results, and the AI Overview when you ask for it, at the cost of one plain HTTP request per search. This page explains how.

```sh
pagelode google best coffee london
pagelode google --ai-overview why is the sky blue
pagelode google --json --ai-overview 'how do tides work'
curl -sS localhost:8083/google -H 'content-type: application/json' -d '{"query":"how do tides work","aiOverview":true}'
```

## 1. Plain HTTP gets a wall

Ask Google for `/search` with a Chrome-like HTTP client and you get a page saying JavaScript is required. Run the same search in a real browser and you get results, because Google's JavaScript upgrades the `__Secure-ENID` cookie. That upgraded cookie is the only thing the next request needs: replayed over plain HTTP from the same IP, it gets real results ([measurements](browser-service.md#google-which-cookie-the-replay-needs)).

So the browser is used to **mint** cookies, and searches **replay** them.

## 2. Minting a cookie

A mint is one Google search in the browser service, on a fresh browser identity that is deleted afterwards, so every mint produces a new cookie. PageLode keeps the session it ends with: the cookies, Chrome's request headers, and the exact proxy URL.

- With `PAGELODE_PROXY_URL` containing a `{session}` placeholder, each mint gets its own proxy session, and so its own exit IP.
- A mint that lands on an IP Google has already flagged gets `/sorry` and the next mint tries a new session. A plain HTTP request cannot spot these IPs in advance: it caught only 3 of 30 in testing.
- Headless Chrome works: the browser service launches it with its normal, non-`HeadlessChrome` user agent.

## 3. The pool

Minted cookies go into a pool, stored in the `pagelode.google_cookies` table when `PAGELODE_DATABASE_URL` is set (in memory otherwise, so a one-shot CLI call always mints). Each cookie serves 40 searches (`PAGELODE_GOOGLE_COOKIE_SEARCHES`), counting the one that minted it, because in testing the first cookies stopped working on their 41st search, at any pace.

Stock the pool ahead of time so searches never wait for a browser:

```sh
pagelode google --fill-pool 1000
```

A process uses only the cookies that match its own setup: proxied cookies when `PAGELODE_PROXY_URL` is set, direct ones when it is not, since a cookie only works from the IP that minted it.

## 4. A search

```mermaid
flowchart LR
    Q[query] --> T{cookie in pool?}
    T -- yes --> R[replay over HTTP through the cookie's proxy]
    T -- no --> M[mint in the browser] --> P
    R --> P[parse results, and the AI Overview if asked]
    R -- "wall or /sorry" --> T
    P --> G[resolve google.com/goto links]
```

The search takes the least-used cookie and replays it. Without `--ai-overview` it asks for the web-only results page (`udm=14`), which is a third smaller. If the replay fails, PageLode tries up to three cookies before minting a new one.

## 5. Reading the page

- **Results** are the links under `#rso` that have an `<h3>` title, in page order, skipping Google's own links and duplicates. The snippet comes from the result's `[data-sncf]` text.
- **The AI Overview** is the block around the `AI Overview` heading. Google only renders its first sections; the rest arrives as HTML inside inline `jsl.dh(…)` scripts, which PageLode fills in itself. Labels, buttons, images, citation chips and the disclaimer are removed, the citations become a `sources` list, and the rest is converted to Markdown.
- **Links** in both point at opaque `google.com/goto?url=…` redirects. PageLode follows them all over one connection through the search's proxy, without the Google cookie, so they do not use up the cookie's searches. A link that fails to resolve keeps its goto URL.

Pages are requested with `hl=en`, since the labels PageLode looks for are English.

## 6. When Google pushes back

Google refuses in two different ways, and they mean different things:

| Answer | Means | PageLode |
|---|---|---|
| JavaScript wall | this cookie is used up | retires the cookie, tries the next |
| `/sorry` (HTTP 429) | this IP is rate-limited | with a proxy: retires that cookie, tries the next. Without one: fails the search and keeps every cookie, because they all share the blocked IP |

From a single IP, Google answered `/sorry` after a few hundred mints in quick succession. Proxies avoid that by giving every cookie its own IP.

## 7. Scale and cost

Measured with Evomi mobile proxies; [details](browser-service.md#google-cookie-pool-measurements).

| | Figure |
|---|---|
| Mint | about 31 a minute with 12 workers; 43% of attempts succeeded, the rest landed on IPs Google had already flagged |
| Replay success | 77% per attempt (100 at once, no retries); failures were IP-level (`/sorry`, proxy errors), never a rejected cookie |
| Replay speed | 12.6 searches per second at 100 at once; p50 1.5 s |
| Traffic | about 245 KB per results page on the wire, 162 KB web-only; about 1.2 MB per minted cookie |
| Cost | estimated $0.60 (web-only) to $0.85 (with AI Overview) per 1,000 successful searches at $2.20/GB mobile, against $0.30–$1.00 at Serper; not yet measured end to end |

Residential IPs did not work: 30 of 31 mints through Evomi core residential got `/sorry`. How long a cookie keeps working before its proxy IP rotates away has not been measured.

## Reference

`--json` and the API return:

| Field | Meaning |
|---|---|
| `query` | The query, trimmed |
| `results` | `{position, title, url, snippet}` per organic result |
| `aiOverview` | With `--ai-overview`: `found`, `markdown`, `sources` (`{title, url}`) |
| `provider` | `replay` for a pooled cookie, `patchright` for a fresh mint |

The CLI prints the overview, then numbered results, and exits non-zero when there were neither. The API answers `400` for a missing `query`, `408` on timeout, `429` when the queue is full, and `502` when the browser search was blocked or failed.
