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

## 8. Without a browser

Findings only; PageLode does not use either route yet.

### Basic page for old phones: no token needed

Google sends a no-JavaScript results page to old feature phones, with no wall and no cookie upgrade. One plain HTTP request with a Nokia user agent gets results:

```http
GET /search?q=how+do+tides+work&sca_esv=1&hl=en&ie=utf8&oe=utf8
User-Agent: Nokia6230i/2.0 (03.80) Profile/MIDP-2.0 Configuration/CLDC-1.1
Accept: */*
Cookie: CONSENT=YES+
```

Measured through fresh Evomi mobile IPs, one request each, no cookie from Google:

| Client | User agent | Result |
|---|---|---|
| `curl` | one of `Nokia6230i`, `Nokia7610`, `NokiaN72`, picked at random per request | 6 of 10 got results, 4 got `/sorry`; `NokiaN72` is refused, see below |
| tls-client, Chrome 103 profile | `Nokia6230i` | 10 of 10 got results |
| tls-client, Chrome 152 profile | `Nokia6230i` | 9 of 10 got results, 1 got `/sorry` |
| `curl --compressed` | `Nokia6230i` | 5 of 5 got results |

#### Which user agents work

80 user agents were tried through tls-client with the Chrome 152 profile, 5 fresh IPs each, with `Nokia6230i` as the control in each run. Google answers a user agent in one of four ways, and the answer is the same on all 5 IPs:

| Answer | Meaning | Examples |
|---|---|---|
| Results (basic page) | allowed | see below |
| 200, "Update your browser" (2.3 KB) | recognised, not supported | other Nokia models (`Nokia6300`, `Nokia6233`, `NokiaN95`, `Nokia311`), Motorola RAZR, BlackBerry 8800, LG, Siemens, Windows CE IE, webOS TouchPad, PSP |
| 403 Forbidden | blocked by name | `Browser/NetFront/3.3` strings, Opera 8.65 on Windows CE (the old SearXNG trick), old Android, Kindle, Nintendo DSi |
| `/sorry` | treated as a bot | `NokiaN72`, Opera Mini, KaiOS, Lynx, w3m, Links, ELinks, Dillo, NetSurf, old desktop IE and Firefox, `curl`, `Wget` |

Google matches the device name, not the full string:

- **Nokia: a fixed list of models.** `Nokia6230i`, `Nokia6230`, `Nokia6280` and `Nokia7610` work with any version and suffix, even the bare `Nokia6230i`. Other real models and made-up ones (`Nokia1234`) get "Update your browser".
- **Samsung: any `SAMSUNG-GT-` model.** `GT-E1200`, `GT-E1080`, `GT-C3300K`, `GT-E2121B` and the made-up `GT-E9999` all work, with `NetFront/3.5` or `4.2`. `SAMSUNG-SGH-E250` does not.
- **Sony Ericsson:** `SonyEricssonK800i/R1KG Profile/MIDP-2.0 Configuration/CLDC-1.1` works, but the same string with `Browser/NetFront/3.3` gets 403.
- `Profile/MIDP-2.0 Configuration/CLDC-1.1` alone, or after an unknown device name, gets "Update your browser".

Working user agents:

```text
Nokia6230i/2.0 (03.80) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia6230/2.0 (05.50) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia6280/2.0 (03.60) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia7610/2.0 (5.0509.0) SymbianOS/7.0s Series60/2.1 Profile/MIDP-2.0 Configuration/CLDC-1.0
Nokia7610/2.0 (7.0642.0) SymbianOS/7.0s Series60/2.1 Profile/MIDP-2.0 Configuration/CLDC-1.0
SAMSUNG-GT-E1200/E1200XXKL1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-E1080/E1080XXJA1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-C3300K/C3300KXXKC1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-E2121B/E2121BXXJD1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/4.2
SonyEricssonK800i/R1KG Profile/MIDP-2.0 Configuration/CLDC-1.1
```

The JavaScript wall never appeared for any of them: Google either serves the basic page or refuses outright.

- Each result is a `div.zMzFAb` with title `a.fuLhoc span.CVA68e`, snippet `div.taTFJ span.FrIlee`, and a link `/url?q=<real url>&…`, so no goto resolution is needed.
- A page is 22–37 KB decompressed but 4.5–7.4 KB on the wire with gzip, plus about 1.3 KB of response headers, against 162–245 KB for the replayed page. With a new connection per search, an estimated $0.02–0.04 per 1,000 successful searches at $2.20/GB; the TLS handshake share is not measured.
- There is no AI Overview, so `--ai-overview` still needs minted cookies.
- IP limits still apply: an IP Google has flagged gets `/sorry` here too.
- The `CONSENT=YES+` cookie is copied from SearXNG; whether it is needed was not tested.
- SearXNG's engine ([`searx/engines/google.py`](https://github.com/searxng/searxng/blob/master/searx/engines/google.py), [discussion](https://github.com/searxng/searxng/issues/6359)) requests `/wml/search` instead. That endpoint answered 403 to all 20 requests, with both Chrome and Android TLS profiles.
- Google has closed user-agent loopholes like this before, so it may stop working without notice.

### Generating the cookie in a JavaScript runtime: rejected

The wall runs a BotGuard virtual machine ("SearchGuard") that writes an `SG_SS` cookie, then reloads the URL with `&sei=<id>`; that request upgrades `__Secure-ENID`. Running the wall's scripts in goja with stub `window`, `document` and `navigator` objects produced an `SG_SS` of the right shape and length (1,069–1,272 characters) in 70–250 ms, but the follow-up request got `/sorry`, while real browsers on the same proxy pool got results.

Others report the same: an `SG_SS` generated in Node is rejected with a 429 that also flags the IP for a while ([searxng#5286](https://github.com/searxng/searxng/issues/5286)). The same thread reports that the token encodes a slice of a JavaScript error stack trace, so a runtime would likely need Chrome's exact `Error.stack` format as well as every browser property the VM reads.

| Source | What it covers |
|---|---|
| [Sec-CH-Lemon/google-search-guard-vm-reversing](https://github.com/Sec-CH-Lemon/google-search-guard-vm-reversing) | The browser properties the VM reads, its opcodes, and the `SG_SS` fields; analysis only, not a solver |
| [RayenMlayeh/gsearch, F-0002](https://github.com/RayenMlayeh/gsearch/blob/main/docs/findings/F-0002-serp-js-gate-sg-ss.md) | The wall, the `SG_SS` cookie format, and where Google decides to block |
| [LuanRT/BgUtils](https://github.com/LuanRT/BgUtils) | YouTube's BotGuard run in jsdom; YouTube accepts its tokens |

## Reference

`--json` and the API return:

| Field | Meaning |
|---|---|
| `query` | The query, trimmed |
| `results` | `{position, title, url, snippet}` per organic result |
| `aiOverview` | With `--ai-overview`: `found`, `markdown`, `sources` (`{title, url}`) |
| `provider` | `replay` for a pooled cookie, `patchright` for a fresh mint |

The CLI prints the overview, then numbered results, and exits non-zero when there were neither. The API answers `400` for a missing `query`, `408` on timeout, `429` when the queue is full, and `502` when the browser search was blocked or failed.
